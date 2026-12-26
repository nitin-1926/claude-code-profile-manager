# AGENTS.md — ccpm context for coding tools

This file is the canonical briefing for any coding assistant (Cursor, Claude Code, Codex, Copilot, etc.) touching this repository. Read it once at the start of a session and again if your task changes scope. Nothing in this file is load-bearing for runtime — it exists purely to make agents less wrong. Claude Code reads it through the one-line `@AGENTS.md` import in `CLAUDE.md`, so put project rules here, never in `CLAUDE.md`.

---

## 1. What ccpm is (and what it is not)

`ccpm` (Claude Code Profile Manager) is a Go CLI that lets a single machine run **multiple, isolated Claude Code accounts in parallel**. Each profile is a self-contained `CLAUDE_CONFIG_DIR` with its own credentials, skills, MCP servers, hooks, agents, commands, rules, and settings.

It is **not**:

- a fork of Claude Code,
- an IDE extension,
- a telemetry / SaaS product,
- a replacement for `go-keyring`, Anthropic's auth flow, or the MCP protocol.

It is an orchestration layer that composes the official `CLAUDE_CONFIG_DIR` env var, the OS keychain, filesystem symlinks, and JSON merge logic to give the user per-profile isolation without patching Claude Code itself.

## 2. Core mental model

- **`CLAUDE_CONFIG_DIR`** — Claude Code honors this env var as its config root. ccpm points it at `~/.ccpm/profiles/<name>/` per profile. This is how isolation happens.
- **Shared store (`~/.ccpm/share/`)** — the "source of truth" for content that can be used by more than one profile: `skills/`, `mcp/`, `settings/`. Profiles symlink into the store for skills; MCP and settings live as JSON **fragments** that are merged into each profile's `settings.json` at launch.
- **Fragments**:
  - `share/mcp/` — `global.json` (applies to every profile) and `<profile>.json` (one profile).
  - `share/settings/` — **only** `<profile>.json` (per-profile). There is no ccpm-managed global settings fragment; the cross-profile baseline is the host `~/.claude/settings.json` file, merged in at `MaterializeAll` time.
- **Manifest (`~/.ccpm/installs.json`)** — tracks every installed skill / MCP / setting, its scope (`global`, `profile`, or `host`), and which profiles use it. Used by `ccpm sync`, `ccpm doctor`, and `ccpm skill/mcp list`. The `host` scope is reserved for entries auto-adopted from `~/.claude/<asset>/` by the cascade scanner — see §6 below.
- **Fingerprint (`~/.ccpm/default-claude-fingerprint.json`)** — SHA-256 hashes of files under `~/.claude` at the time of the last `ccpm import default`. Used for drift detection.

## 3. Profile lifecycle

1. `ccpm add <name>` creates `~/.ccpm/profiles/<name>/`.
2. If `~/.claude` exists or at least one other profile exists, the **import-source wizard** offers three options: start empty, import from `~/.claude`, or clone another profile.
3. Auth step: OAuth (browser login via `claude /login`) or API key (stored in the OS keychain via `go-keyring`).
4. `sync.ApplyGlobals` runs: shared skills are symlinked in, and `settingsmerge.MaterializeAll` writes a launch-ready `settings.json` and `.claude.json#mcpServers` for the new profile in one transaction.
5. `ccpm run <name>` execs `claude` with `CLAUDE_CONFIG_DIR` set. `ccpm use <name>` exports the env var into the current shell (requires the shell hook from `ccpm shell-init`).
6. `ccpm remove <name>` deletes the profile directory, removes the keystore entry, and (on macOS OAuth) removes the namespaced keychain entry.

## 4. Global vs per-profile assets

| Asset    | Cross-profile source                                                               | Profile path                                                   | Merge mechanism                               |
| -------- | ---------------------------------------------------------------------------------- | -------------------------------------------------------------- | --------------------------------------------- |
| Skills   | `~/.ccpm/share/skills/<name>` (global) or `~/.claude/skills/<name>` (host)         | `<profile>/skills/<name>` (link)                               | Symlink                                       |
| MCP      | `~/.ccpm/share/mcp/global.json` + `<profile>.json`                                 | `<profile>/.claude.json#mcpServers`                            | `settingsmerge.MaterializeAll`                |
| Settings | `~/.claude/settings.json` + `share/settings/<profile>.json`                        | `<profile>/settings.json`                                      | `settingsmerge.MaterializeAll` (owned-keys)   |
| Hooks    | `~/.ccpm/share/hooks/<name>` (global) or `~/.claude/hooks/<name>` (host)           | `<profile>/hooks/<name>` (link)                                | Symlink                                       |
| Agents   | `~/.ccpm/share/agents/<name>` (global) or `~/.claude/agents/<name>` (host)         | `<profile>/agents/<name>` (link)                               | Symlink (dedup import)                        |
| Commands | `~/.ccpm/share/commands/<name>` (global) or `~/.claude/commands/<name>` (host)     | `<profile>/commands/<name>` (link)                             | Symlink (dedup import)                        |
| Rules    | `~/.ccpm/share/rules/<name>` (global) or `~/.claude/rules/<name>` (host)           | `<profile>/rules/<name>` (link)                                | Symlink                                       |
| Plugins  | `~/.ccpm/share/plugins/cache/...` (global) or `~/.claude/plugins/cache/...` (host) | `<profile>/plugins/cache/...` + `installed_plugins.json` entry | Symlink + atomicwrite JSON merge              |

### 4a. Host-asset cascade (Project → Profile → Global → Host)

The `host` row in the table is automatic: on every `ccpm run` and `ccpm sync`, `internal/sync.EnsureHostAdoption` (and `ApplyGlobalsWithOptions` for sync) scans `~/.claude/<asset>/` for entries not yet in the manifest and links them into every profile, recording each as `scope=host` with `source="host:<absolute path>"`. This satisfies the user-facing model that **anything in `~/.claude/` is visible inside every profile**, without forcing users to import explicitly.

Precedence order — higher wins:

1. **Project**: `<repo>/.claude/<asset>/` — Claude Code's own loader handles this; ccpm doesn't merge it into the profile dir.
2. **Profile**: manifest entries with `scope=profile` for the active profile name.
3. **Global**: manifest entries with `scope=global`.
4. **Host**: manifest entries with `scope=host`, auto-adopted from `~/.claude/<asset>/`.

When two layers carry the same name, profile wins over host (the link target is checked before adoption — see `linkCascadeEntry` in `internal/sync/sync.go`). The doctor's "Host-asset cascade" section reports shadowed cases.

The cascade is opt-out:

- Persistent: `Settings.CascadeAutoAdopt *bool` in `~/.ccpm/config.json`. Default is `true`. Set via `ccpm config set cascade_auto_adopt false`.
- Per-call: `Options.SkipHostAdoption` (Go) / `--no-auto-adopt` flag on `ccpm run` and `ccpm sync`.

When extending the cascade to a new asset kind:

- Add the kind to `hostKindSpec` in `internal/sync/host_adopt.go`.
- Add a `case` in `linkCascadeEntry` if the link path differs from the directory pattern.
- Add a row in the doctor's `computeHostCascadeSummary` plurals slice (`cmd/doctor.go`).
- Add a row in this AGENTS.md table.

## 5. Merge and precedence rules

`settingsmerge.MaterializeAll(profileDir, profileName, projectRoot)` is the canonical implementation. It writes **profile-scoped sources only**, lowest → highest (higher wins):

1. Keys already in `<profileDir>/settings.json` that ccpm did not write — what Claude Code or the user wrote in a session (`/model`, a permission rule, an in-session MCP server). These are preserved.
2. `~/.claude/settings.json` — the host/user file native Claude Code already uses. ccpm treats it as the shared baseline. **There is no ccpm-managed global settings fragment.**
3. `share/settings/<profileName>.json` — ccpm-managed per-profile fragment.
4. **Owned-keys override** — any leaf key path recorded in `share/settings/<profile>.owned.json` is re-applied from the profile fragment.

**Project and managed layers are never written into the profile.** Claude Code already reads a repo's `.claude/settings*.json` and `.mcp.json` from the working directory (behind its own trust prompt) and managed policy from the system directory. Copying them into the profile's user-scope file persisted them into every later session anywhere, including command-running keys like `apiKeyHelper` from an untrusted repo. `ComputeMerged` still layers project and managed settings on top for display (`ccpm settings show`, the desktop app); `projectRoot` is accepted but no longer affects what is written.

**Removals propagate.** `<profileDir>/.ccpm-materialized.json` (written in the same atomicwrite transaction) records sha256 fingerprints — never values, so no tokens — of what ccpm contributed. On the next rebuild a value still matching its fingerprint is ccpm's: it is rebuilt from its source, or removed if the source is gone (`ccpm mcp remove`, `settings unset`, a key deleted from the host). Anything unrecorded or changed since ccpm wrote it belongs to the user and is kept. Values a profile already held before the sidecar existed are never claimed, so upgrading loses nothing. Arrays still merge by replacement.

MCP merge: host `~/.claude.json#mcpServers` → `share/mcp/global.json` → `share/mcp/<profileName>.json`, plus servers already in the profile's `.claude.json` that ccpm did not write. Servers are compared as whole definitions. Isolation invariant (never iterate `share/mcp/*`) is still enforced and tested in `internal/settingsmerge/merge_test.go`.

## 6. Authentication matrix

| Method  | Platform               | Storage                                                                                                                                                 |
| ------- | ---------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------- |
| OAuth   | macOS ✓                | Login Keychain under service `Claude Code-credentials-<sha256(abs(CLAUDE_CONFIG_DIR))[:8]>`, account = OS user (Claude Code v2.1.56+)                   |
| OAuth   | Windows ⚠ experimental | Windows Credential Manager under the same namespaced service / OS-user account convention as macOS — **assumed identical, not yet verified on Windows** |
| OAuth   | Linux ⚠ experimental   | `<profileDir>/.credentials.json` (legacy fallback; libsecret handler not yet written)                                                                   |
| API key | All                    | `go-keyring` — service `ccpm`, account `<profile>`                                                                                                      |
| Vault   | All                    | AES-256-GCM under `~/.ccpm/vault/<profile>.enc`, master key in `go-keyring` (service `ccpm-vault`)                                                      |

**Provider preset profiles** (`ccpm add --preset`, table in `internal/presets`) are `api_key` profiles with `ProfileConfig.KeyEnv` set. The key stays in `go-keyring` under the same service and launches in the named variable. `KeyEnv != ""` is what turns on the isolation: `claude.execEnv` drops inherited routing variables and blanks the other credential variable, and `settingsmerge.profileSettings` strips them from the profile's `settings.json`, because Claude Code applies a settings `env` block over its process env. Verified against the real binary: an `ANTHROPIC_API_KEY` left in settings goes to the provider as `x-api-key` alongside the bearer token, and an `ANTHROPIC_BASE_URL` left there redirects the provider's key. `set-default` and `use` refuse these profiles, since a host `settings.json` default would route every profile through the provider.

Helpers live in `internal/credentials/`. `macos_keychain.go` (build-tagged `darwin`) is the verified reference implementation. `wincred_keychain.go` (build-tagged `windows`) mirrors the macOS surface against `go-keyring`'s wincred backend — theoretical until a Windows user exercises `ccpm set-default <oauth>` and reports back. A stub `macos_keychain_other.go` (build-tagged `!darwin && !windows`) keeps Linux + other builds compiling with no-ops; replace it with a libsecret handler when adding real Linux OAuth-isolation support.

## 7. MCP authentication model

Three categories — any new MCP-related feature must document which it targets.

1. **Env-var-based** — tokens live in the per-profile MCP fragment. Fully isolated.
2. **OAuth MCPs (cache in `.claude.json`)** — isolated automatically because `CLAUDE_CONFIG_DIR` is per-profile.
3. **Globally-cached MCPs (fixed-name `~/.config/<service>` or keychain entry)** — **shared** across profiles. Not fixable by ccpm. Documented in `README.md`.

## 8. Platform differences

- **macOS** (verified): OAuth isolation requires Claude Code `v2.1.56+`. `ccpm doctor` warns on older versions. `ccpm set-default` copies the namespaced keychain entry into the `~/.claude` slot under the OS-user account so IDE extensions pick up the right account.
- **Windows** (experimental): `syscall.Exec` is not available, so `claude.Exec` is split into `exec_unix.go` and `exec_windows.go`. The Windows path spawns a child and propagates the exit code. Symlinks require Developer Mode; `share.Link` falls back to a recursive copy and writes `~/.ccpm/.windows-copy-fallback`. OAuth isolation goes through `wincred_keychain.go` against Windows Credential Manager — assumed to use the same namespacing convention as macOS, awaiting Windows-host verification.
- **Linux** (experimental): Requires D-Bus and a running secret service (gnome-keyring or kwallet) for API-key profiles. OAuth isolation still uses the legacy `.credentials.json` fallback; replace `macos_keychain_other.go` with a libsecret implementation to bring it to parity with macOS / Windows.

## 9. Directory layout

```
~/.ccpm/
├── config.json                       # profile registry
├── installs.json                     # manifest
├── default-claude-fingerprint.json   # drift detection snapshot
├── .windows-copy-fallback            # present iff Windows couldn't symlink
├── share/
│   ├── skills/<name>/                # shared skill directory (source of truth)
│   ├── agents/<name>/                # shared agent directory
│   ├── commands/<name>/              # shared command directory
│   ├── mcp/{global,<profile>}.json   # MCP fragments
│   ├── settings/<profile>.json       # per-profile settings fragments (+ <profile>.owned.json sidecars)
│   └── plugins/
│       ├── marketplaces.json         # ccpm-owned registry of cloned marketplaces
│       ├── marketplaces/<name>/      # cloned marketplace repos (shared)
│       └── cache/<marketplace>/<plugin>/<version>/  # cached plugin trees (shared)
├── profiles/<name>/
│   ├── settings.json                 # materialized
│   ├── skills/<name>                 # symlink → share/skills/<name>
│   ├── plugins/
│   │   ├── installed_plugins.json    # ccpm writes (Claude Code-shaped v2)
│   │   ├── known_marketplaces.json   # ccpm writes
│   │   ├── marketplaces/<name>       # symlink → share/plugins/marketplaces/<name>
│   │   └── cache/<marketplace>/<plugin>/<version>  # symlink → share/plugins/cache/...
│   ├── .credentials.json             # OAuth (Linux/Windows)
│   └── .claude.json                  # Claude Code's own config
└── vault/<name>.enc                  # encrypted credential backup
```

## 10. Commands at a glance

| Command                                   | What it does                                                            | Side effects                                               |
| ----------------------------------------- | ----------------------------------------------------------------------- | ---------------------------------------------------------- |
| `ccpm add`                                | Create profile, optionally run import wizard, then auth                 | Writes profile dir, keychain entry, manifest               |
| `ccpm add --preset` / `ccpm preset list`  | Create a third-party provider profile; list the presets                 | As `add`, skipping the wizard; plus `env` and `key_env`    |
| `ccpm run`                                | Exec `claude` with `CLAUDE_CONFIG_DIR` set                              | Replaces current process on Unix                           |
| `ccpm use`                                | Print `export CLAUDE_CONFIG_DIR=...` for shell hook                     | Requires `ccpm shell-init` output in rc file               |
| `ccpm remove`                             | Delete profile dir, keychain entry, manifest references                 | Irreversible; also deletes the profile's vault backup      |
| `ccpm list` / `ccpm status`               | Read-only inventory                                                     | None                                                       |
| `ccpm doctor`                             | Check env, auth, claude version, diff vs `~/.claude`, symlink integrity | None (warnings never fail)                                 |
| `ccpm import default`                     | Copy/link targets from `~/.claude`                                      | Writes to share and profile dirs                           |
| `ccpm import from-profile`                | Clone assets from one profile into another                              | Writes to target profile dir                               |
| `ccpm skill / mcp / settings`             | CRUD against the shared store + manifest                                | Fragment writes + owned-keys sidecar                       |
| `ccpm auth status/refresh/backup/restore` | Auth lifecycle                                                          | On macOS OAuth, reads/writes the namespaced keychain entry |
| `ccpm set-default`                        | Point IDEs at a profile                                                 | On macOS OAuth, copies keychain into default slot          |

## 11. Invariants contributors must preserve

1. **MCP isolation** — `MaterializeAll` must only read `global.json` and `<profileName>.json`. Never iterate the whole directory. Regression test lives in `merge_test.go`.
2. **Windows build** — anything using `syscall.Exec`, `unix.*`, or POSIX signal files must be behind a `//go:build !windows` tag.
3. **macOS keychain access** — all `go-keyring` calls that target Claude Code's service name must go through `credentials.KeychainService(profileDir)` to avoid hard-coding the sha8 or using the wrong account.
4. **Owned-keys** — `ccpm settings set` and `ccpm settings apply` must call `settingsmerge.MarkOwned` / `MarkOwnedFromPatch`. Skipping this means user-set values get silently overwritten on `ccpm run`. Owned-keys live **per profile only** now; there is no global owned-keys sidecar.
5. **No ccpm-global settings layer** — the cross-profile settings baseline is `~/.claude/settings.json`, read directly by `settingsmerge.MaterializeAll` via `loadHostClaudeSettings`. Do not reintroduce `share/settings/global.json`, a `--global` flag on `ccpm settings set/apply`, or any mechanism that makes ccpm the authoritative store for shared defaults. If you need to share a value across profiles, edit the host file or use `ccpm settings set --profile` on each profile.
6. **Dedup by default on import** — `ccpm import default` and `ccpm add`-with-wizard default to `Dedupe=true` for skills/agents/commands. `--no-share` is the opt-out.
7. **No network calls by default** — ccpm is local-first. The single exception is the explicitly opt-in release check (`ccpm version --check-latest`, results cached 24h under `os.UserCacheDir()`); it never runs implicitly and never blocks the command on failure. Never add telemetry, *implicit* update checks, background remote fetch, or any network access that the user did not directly request on that invocation.
8. **Failure modes never delete credentials** — `ccpm remove` (one profile's API key and OAuth entry) and `ccpm uninstall` (every profile's entries plus the vault master key) are the only commands allowed to delete a keychain entry.
9. **Multi-file writes go through `internal/atomicwrite`** — any command that updates two or more on-disk files as one logical operation must batch the writes into a single `atomicwrite.Apply` transaction so a crash or disk-full mid-merge cannot leave the system half-written. Examples already converted: `settingsmerge.MaterializeAll` (writes `<profile>/settings.json` + `<profile>/.claude.json`), and the asset add/remove flows (manifest write paired with explicit unwind of created symlinks). For pure single-file writes, `atomicwrite.Apply` with one change is fine and keeps the codebase consistent. The package refuses to overwrite symlinks via `Write` (security: prevents following an attacker-controlled link), supports `Symlink` change kind for transactional symlink lifecycle, and rolls back every committed change on any failure.
10. **Host-asset cascade is opt-out, not opt-in** — `Settings.CascadeAutoAdoptEnabled()` defaults to `true`. The expectation that anything in `~/.claude/<asset>/` becomes visible inside every profile is now part of the user contract; do not change the default to `false`, do not silently skip kinds, and do not reintroduce manifest-only resolution. The persistent `cascade_auto_adopt` setting and the per-call `--no-auto-adopt` flag are the only authorized opt-outs. If you add a new dedupable asset kind, register it in `internal/sync/host_adopt.go#hostKindSpec` and the doctor's plurals slice — otherwise it silently won't cascade.
11. **Profile-local always wins over host** — `linkCascadeEntry` (and `share.Link`'s same-target short-circuit) make sure a profile-scoped manifest entry's symlink isn't clobbered by a same-name host entry. Tests in `internal/sync/host_adopt_test.go` (`TestApplyGlobals_ProfileLocalWinsOverHost`) lock this in. If you change the cascade ordering, update both the test and the doctor's `computeHostCascadeSummary` shadowing logic in lockstep.

## 12. Known limitations tracked upstream

- macOS OAuth isolation depends on Claude Code v2.1.56+ keychain namespacing. We cannot backfill older versions.
- Globally-cached MCP servers can't be isolated without upstream changes from each MCP.
- Windows without Developer Mode silently falls back to copies; there is no workaround without admin.

## 13. Agent responsibilities

When you make any substantive change to this repository (bug fix, feature, build/CI change, refactor with observable behavior, documentation that changes facts), you MUST append a new entry to `SUMMARY.md` in the format the file defines. Rules:

- `SUMMARY.md` is a **local-only devlog** for the maintainer. It is listed in `.gitignore` and is never committed or pushed. Do not stage it, do not include it in any commit or PR, do not mention it in PR descriptions, and do not be alarmed when `git status` does not show it.
- Add the entry **in the same session as the change**, before declaring the task done — not as a separate follow-up turn. The intent that "code change" and "log entry" land together is preserved at the session boundary instead of the commit boundary.
- One entry per logically independent change. Do not batch unrelated fixes.
- Entries go at the top of the `## Log` section (reverse chronological).
- If a change is purely cosmetic (whitespace, typo, doc link rename), you may skip the log. When in doubt, write the entry.
- Never rewrite or delete past entries. Correct a factual mistake with a new entry referencing the old one.

The entry template is defined in `SUMMARY.md` itself (Type / Scope / Reasoning / Implementation summary, plus `Follow-ups deferred` when applicable); follow it exactly and don't invent a new shape.

Before you say a task is done, do this self-check: if any tracked file under `ccpm/**`, `scripts/**`, `docs/**`, or top-level docs has been modified in this session and you have not appended a `SUMMARY.md` entry covering it, you are not done. Append the entry first.

**Ask Me / docs grounding:** The public docs site streams answers from a Portkey prompt whose trusted context is `docs/lib/ai/ccpm-context.md` (loaded server-side for `POST /api/ask`). Whenever you change user-facing commands, flags, platform support, limitations, troubleshooting, or README/docs facts that users might ask about, update `docs/lib/ai/ccpm-context.md` in the same PR/session. Template copy for Portkey: `docs/lib/ai/PORTKEY_PROMPT.md`.

Secondary agent hygiene:

- Always run `go build ./...` and `GOOS=windows go build ./...` from `ccpm/` before finishing a change that touches Go code. Windows cross-compile is a non-negotiable CI step.
- Always run `go test ./...` after changes to `internal/settingsmerge`, `internal/defaultclaude`, `internal/credentials`, `internal/share`, `internal/wizard`.
- Prefer extending tests in place over writing new throwaway smoke tests.
- Never update `go-keyring`, `cobra`, or other top-level deps without flagging it in the SUMMARY entry.
- Never publish a release manually. Use `scripts/release.sh <patch|minor|major|X.Y.Z>` — it enforces the preflight (auth, clean tree, sync with origin, unused tag) and sequences tag push → goreleaser wait → `npm publish` in the correct order. If you change release mechanics, update both the script and this file in the same PR.

<!-- gitnexus:start -->
# GitNexus — Code Intelligence

This project is indexed by GitNexus as **claude-code-profile-manager** (6573 symbols, 19270 relationships, 562 execution flows).

> Index stale? Run `node .gitnexus/run.cjs analyze --index-only` from the project root — it auto-selects an available runner. No `.gitnexus/run.cjs` yet? Bootstrap with `npx`, `bunx`, or `pnpm dlx` — e.g. `bunx gitnexus@latest analyze` (npm 11 npx crash; #1939).

## Always Do

- **MUST run impact before editing.** Use `impact({target: "symbolName", direction: "upstream"})` or `node .gitnexus/run.cjs impact "symbolName" --direction upstream --repo .`; report callers, processes, and risk. Never substitute grep for graph analysis.
- **MUST analyze graph changes before committing.** Use `detect_changes({scope: "all"})` (MCP) or `node .gitnexus/run.cjs detect-changes --scope all --repo .` (CLI fallback). `partial: true` or `truncated: true` is not a clean check — a zero means unseen, not unaffected; re-run it. For regression review: `detect_changes({scope: "compare", base_ref: "main"})` or `node .gitnexus/run.cjs detect-changes --scope compare --base-ref "main" --repo .`.
- MUST warn on HIGH/CRITICAL `risk` pre-edit; never use `riskSharedAxes` to waive a HIGH/CRITICAL `risk` warning. Compare File/symbol: MCP File omits axes; Graph-RAG expands File.
- **MUST treat `risk: UNKNOWN` as unresolved, not as low.** An empty caller set is not evidence the symbol is unused — it can also mean the callers are not resolvable by the index (plain-object property access, dynamic dispatch, cross-language calls). `impact` pairs `UNKNOWN` with a `riskNote` saying so. Confirm with a text search before treating the symbol as safe to change or delete; do not proceed on the strength of a zero.
- **MUST use `query({search_query: "concept"})` for concepts/flows, `context({name: "symbolName"})` for a named symbol, or `impact` for blast radius, on read-only callers, dependencies, imports, or execution flow.** Graph first; text search only for empty/`UNKNOWN`/literals.
- For security review, `explain({target: "fileOrSymbol"})` lists taint findings (source→sink flows; needs `analyze --pdg`).

## Never Do

- NEVER edit a function, class, or method before MCP/CLI impact analysis.
- NEVER ignore HIGH or CRITICAL risk warnings from impact analysis, and never read `UNKNOWN` as an all-clear — it means the walk could not answer, which is the one verdict that requires confirming by other means.
- NEVER rename symbols with find-and-replace — use `rename` which understands the call graph.
- NEVER commit before MCP/CLI graph change analysis.

## Resources

| Resource | Use for |
| --- | --- |
| `gitnexus://repo/claude-code-profile-manager/context` | Codebase overview, check index freshness |
| `gitnexus://repo/claude-code-profile-manager/clusters` | All functional areas |
| `gitnexus://repo/claude-code-profile-manager/processes` | All execution flows |
| `gitnexus://repo/claude-code-profile-manager/process/{name}` | Step-by-step execution trace |

## CLI

| Task | Read this skill file |
| --- | --- |
| Understand architecture / "How does X work?" | `.claude/skills/gitnexus-exploring/SKILL.md` |
| Blast radius / "What breaks if I change X?" | `.claude/skills/gitnexus-impact-analysis/SKILL.md` |
| Trace bugs / "Why is X failing?" | `.claude/skills/gitnexus-debugging/SKILL.md` |
| Rename / extract / split / refactor | `.claude/skills/gitnexus-refactoring/SKILL.md` |
| Tools, resources, schema reference | `.claude/skills/gitnexus-guide/SKILL.md` |
| Index, status, clean, wiki CLI commands | `.claude/skills/gitnexus-cli/SKILL.md` |

<!-- gitnexus:end -->
