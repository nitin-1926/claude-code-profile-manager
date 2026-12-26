# ADR 0001: Optional ccpm cloud account and sync

- Status: Proposed (design only, not implemented). Decisions 7 (usage merge), 13, 16 and the zstd dependency were not put to the maintainer; they are drafted from the code and need confirmation.
- Date: 2026-12-26
- Deciders: maintainer, via a grill-me design session

## Context

Users want to sign in on a new machine and get their ccpm setup back: profiles, settings, shared assets, and optionally usage history and transcripts. Logins (Claude OAuth credentials, provider API keys) must not sync; each machine signs in to Claude itself. Everything must run free. Today ccpm has one user (the maintainer); paid tiers may follow later.

Measured on the maintainer's machine:

- `~/.ccpm/share` is 52 KB. Profile config is a few hundred KB.
- Transcripts are 4.8 GB raw across 1,399 files. Compressed one file at a time: gzip -9 gives 2.6x (about 1.8 GB), zstd level 11 gives 5.0x (about 965 MB). Base64 screenshots are 34% of the bytes.
- Home-directory paths appear in profile `settings.json` (hooks, statusLine, permissions, autoMode), `installs.json` (86), and transcript folder names.
- 77 of 79 skills in the work profile are symlinks into `~/.claude/skills`, which totals 6.2 MB.
- `claude --resume` appends to the same session file: 26 of 81 transcripts checked contain more than one sitting.

## Decision

### Account and infrastructure

1. A hosted ccpm account on Cloudflare. A TypeScript Worker handles auth and metadata, D1 holds accounts, devices, revisions and tombstones, and R2 holds the encrypted blobs. The code lives in `cloud/` in this repo, is served at a `*.workers.dev` URL (override: `CCPM_CLOUD_URL`), and is deployed with wrangler from the maintainer's machine only. Secrets live in wrangler secrets.
2. Sign-in is with Google only, using the `openid email` scopes: a loopback redirect with PKCE, or the device code flow on headless machines. The Worker verifies the Google ID token and issues its own session.
3. TOTP is mandatory. It is set up when the account is created, entered once per new machine, and comes with 10 one-time backup codes.
4. Sign-up is limited to Google emails listed in a Worker secret.
5. Sessions do not expire. `ccpm cloud devices` lists each machine and `ccpm cloud devices revoke <id>` cuts one off.

### Encryption

6. Keys are held by the server and encryption runs on the client. Each account has a data key stored in D1, wrapped by a master key kept as a Worker secret. On each push or pull, after the session is checked, the Worker returns the data key and R2 temporary credentials scoped to the user's prefix. The client encrypts with AES-GCM, reusing `internal/vault`, and talks to R2 directly, so file bytes never pass through the Worker. The data key is held in memory for that one command and never written to disk, so no key rotation is needed.

### What syncs

7. The user chooses categories:
   - profiles and settings (on by default)
   - shared assets and the installs manifest (on by default)
   - plugin and marketplace lists, plus desktop preferences (on by default)
   - usage stats (off by default). The store keeps per-session and per-day totals (`sessions.json`, `daily.json`, `history.json`), not per-message rows. The merge rule is to be decided: union session records by session id, then recompute the daily totals from them. Sessions whose transcripts are also synced must not be counted twice once the pulling machine ingests them.
   - transcripts (off by default; capped at 1 GB compressed)
8. Transcripts are compressed per session with zstd (`klauspost/compress`, pure Go, a new dependency). When over the cap, the oldest sessions are evicted from the cloud only. Screenshots are kept, because stripping them could break `--resume`.
9. A transcript resumed on two machines is kept twice. The local copy keeps its id, and the cloud copy is saved beside it under a new id, titled "(from <machine>)".
10. Secret values in env vars and MCP headers become placeholders in the cloud copy, using the same redaction as `ccpm export`. A new machine prompts once for each missing value.
11. Never synced: Claude credentials, keychain and vault data, the cloud session, `.claude.json`, caches, backups, and the server-signed policy and remote-settings files. Uploads take files only from an allowlist, never a denylist.
12. Host assets in `~/.claude` that profiles link to are synced as content and relinked on pull.
13. The source of truth is ccpm's inputs: share fragments (`share/settings/<p>.json` and `<p>.owned.json`, `share/mcp/*.json`) and `installs.json`. Then each profile's `settings.json` with the keys ccpm materializes removed. `.ccpm-materialized.json` lists those keys; today that is only `permissions`. The rest of `settings.json` (hooks, statusLine, enabledPlugins, autoMode, and so on) is owned by the profile and syncs as its own item. Pull re-materializes settings.

### Paths

14. Paths inside a profile are stored relative to the profile, and paths inside `~/.ccpm` relative to `~/.ccpm`. All other paths are stored relative to home. These tokens exist only in the cloud copy: pull expands them to absolute paths, because permissions and autoMode rules are not shell-expanded. Transcript folders are renamed the same way. `ccpm cloud map <old> <new>` re-files a project that lives somewhere else on the new machine.

### Sync behavior

15. Sync is manual only: `ccpm cloud login | push | pull | status | profiles | map | devices | history | restore | logout | delete-account`. The name `ccpm sync` is already taken by host-install cascading.
16. An item is one profile record, one install entry, one share fragment, one asset (a skill, agent, command or hook), or one profile's settings remainder. It is never a whole multi-profile file like `config.json` or `installs.json`. The fields `last_used`, `dir` and `auth_method` stay local to the machine. Each item has a revision. A push is refused if the cloud moved since the last pull. Pull applies changes made on only one side, and for items changed on both sides prompts: keep local, take cloud, or show diff.
17. Deletions push tombstones, which expire after 90 days. Transcripts are exempt. Claude Code prunes them locally (`cleanupPeriodDays`, 30 days by default; 365 in the work profile), and a pruned session must never delete the cloud copy or another machine's copy. Pull keeps each transcript's original mtime so that pulled sessions are not pruned the moment they land. Pulling a tombstone for a locally modified item prompts. Pulling the deletion of a whole profile always prompts.
18. The cloud keeps the last 10 revisions of each config item. Transcripts keep only the latest version. Every pull backs up the local files it replaces to `.bak`.
19. Each machine tracks a subset of profiles, chosen at first pull and changeable with `ccpm cloud profiles`. If a cloud profile has the same name as a different local profile, the user chooses: link, replace (after `ccpm backup`), or keep separate (renamed to work-2).
20. Every pull that adds or changes something runnable shows a diff and needs an explicit yes on that machine. Runnable means what `bundleRunnables` (cmd/export.go) already treats as runnable, extended to host assets written into `~/.claude` (hooks, plus scripts inside skills) and to plugin and marketplace sources. No flag bypasses this.
21. The CLI and the desktop app ship together. All logic is in a portable `internal/cloud` package; the desktop app adds a thin Cloud page on top of it.

## Consequences

- The backend can read all synced data, including up to 1 GB of unredacted transcripts, which contain anything ever pasted into a session. A breach of the backend, or of the Google account plus the TOTP device, exposes that data. The trust gate (20) is the only barrier against code injected that way.
- It is free while usage stays within Cloudflare's free tier: 100k Worker requests a day, 10 ms CPU per request, 10 GB of R2, and 500 MB of D1. Overage is billed to the card on file, not blocked. Whether enabling R2 requires a card is unverified.
- The transcript cap is already nearly full (about 965 MB at zstd level 11), so eviction will run from the first push.
- There is a new runtime dependency (`klauspost/compress`) and a new deployable (`cloud/`).

## Rejected alternatives

- User's own GitHub repo, or a synced folder: zero infra, but the hosted account was preferred.
- End-to-end encryption (a passphrase, a recovery key, or device linking): rejected in favor of logging in without managing a key.
- Supabase free tier: projects pause after 7 idle days.
- Google Drive appdata: Drive's terms require Google's prior written consent for backups.
- Automatic sync and a background daemon: manual sync was preferred.

## Phases

These are the build order inside one release (Q13 ships the CLI and the desktop app together), not separate releases.

1. Auth and config: the Worker, Google sign-in, TOTP, the allowlist and devices. Then config push and pull with revisions, conflicts, tombstones, path tokens, redaction and the trust gate, the host assets that profiles link to, and the CLI. Host assets belong here because 77 of the 86 paths in `installs.json` point into `~/.claude/skills`.
2. Plugin lists and the profile picker.
3. Usage stats merge.
4. Transcripts: zstd, the cap with eviction, fork-on-divergence, and `cloud map`.
5. The desktop Cloud page, then docs, `ccpm-context.md` and the changelog.

## To verify before or during phase 1

- Whether enabling R2 needs a payment method.
- Google's device flow for headless machines with the `openid email` scopes (not yet researched).
- Whether R2 temporary credentials can be minted within the Worker's free CPU budget.
- Whether a forked transcript (new filename, old `sessionId` inside its lines) resumes correctly. Also whether Resume works after re-filing on a machine with a different username, given that transcript lines keep their old `cwd`. Test both in a temporary `CLAUDE_CONFIG_DIR`.
