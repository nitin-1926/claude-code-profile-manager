# ccpm

**Run multiple Claude Code accounts in parallel. Fully isolated. One command.**

[![CI](https://github.com/nitin-1926/claude-code-profile-manager/actions/workflows/ci.yml/badge.svg)](https://github.com/nitin-1926/claude-code-profile-manager/actions/workflows/ci.yml)
[![npm](https://img.shields.io/npm/v/@ngcodes/ccpm)](https://www.npmjs.com/package/@ngcodes/ccpm)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

ccpm (Claude Code Profile Manager) keeps multiple Claude Code profiles isolated on one machine. Each profile has its own credentials, settings, MCP servers, plugins, skills, and memory. Open two terminals, run two accounts.

## Why

Claude Code reads its config from a single directory (`~/.claude`), so without ccpm you can only be signed into one account at a time. ccpm gives every profile its own config directory and sets `CLAUDE_CONFIG_DIR` when launching claude. Two terminals, two profiles, zero conflicts.

## Install

### CLI

```bash
# npm
npm i -g @ngcodes/ccpm

# go
go install github.com/nitin-1926/claude-code-profile-manager/ccpm@latest

# curl (macOS / Linux)
curl -fsSL https://raw.githubusercontent.com/nitin-1926/claude-code-profile-manager/main/scripts/install.sh | sh

# source
git clone https://github.com/nitin-1926/claude-code-profile-manager.git
cd claude-code-profile-manager/ccpm
go build -o ccpm .
./ccpm --version
```

### Desktop (macOS)

```bash
curl -fsSL https://raw.githubusercontent.com/nitin-1926/claude-code-profile-manager/main/scripts/install-desktop.sh | sh
```

A native app over the same engine. The installer picks your chip, verifies the checksum and puts **CCPM** in Applications, and the app updates itself from then on. A downloadable `.dmg` is coming soon. The app uses the `ccpm` CLI for changes, so install the CLI too. More in the [desktop app docs](https://ccpm.nitingupta.xyz/docs#desktop).

## Quick start

```bash
# Create profiles (each prompts for OAuth or API key)
ccpm add personal
ccpm add work

# Run in parallel
ccpm run personal    # terminal 1
ccpm run work        # terminal 2

# Check status
ccpm list
```

Sample output:

```
NAME       AUTH      STATUS
personal   oauth     ✓ nitin@gmail.com
work       api_key   ✓ sk-ant-...7f2k   ★
```

## Changelog

Release highlights and fixes: **[ccpm.nitingupta.xyz/changelog](https://ccpm.nitingupta.xyz/changelog)**.

## Key features

- **Parallel sessions**: run different Claude Code accounts in different terminals at the same time.
- **OAuth + API key** per profile, with credentials in the OS keychain.
- **Provider presets**: `ccpm add <name> --preset <id>` runs a profile on Ollama, OpenRouter, DeepSeek, Z.ai, Kimi or DeepInfra with that provider's own API key and billing. Each provider's compatibility is its own claim, and some Claude Code features may behave differently; `ccpm preset list` links each provider's page.
- **Per-profile assets**: skills, agents, commands, rules, hooks, plugins, MCP servers, and settings install globally, per-profile, or per-project.
- **MCP transports**: stdio, HTTP, SSE. `ccpm mcp auth <server> --profile <p>` completes OAuth in the right profile.
- **Permissions and hooks** without hand-editing JSON.
- **IDE default**: `ccpm set-default` pins a profile for direct `claude` launches (VS Code, Cursor, Antigravity). On macOS this is set system-wide via a LaunchAgent.
- **Encrypted vault**: AES-256-GCM credential backups with a master key in your OS keychain.

## Commands

| Command                                                   | Description                                                          |
| --------------------------------------------------------- | -------------------------------------------------------------------- |
| `ccpm add <name>`                                         | Create a new profile (OAuth or API key) via an interactive wizard    |
| `ccpm add <name> --preset <id>`                           | Create a profile on a third-party provider, with its own API key     |
| `ccpm preset list`                                        | List the provider presets and link each provider's page              |
| `ccpm run <name> [args...]`                               | Launch claude with the profile (unknown flags forward to claude)     |
| `ccpm use <name>`                                         | Set the profile for the current shell session                        |
| `ccpm list` / `ls`                                        | List profiles with auth status (`--json` for machine-readable output) |
| `ccpm status [name]`                                      | System overview, or auth health for one profile                      |
| `ccpm rename <old> <new>`                                 | Rename a profile (migrates keychain entries and plugin paths)        |
| `ccpm remove <name>` / `rm`                               | Delete a profile (`--force` to skip confirm)                         |
| `ccpm clone <src> <new>`                                  | Duplicate a profile (assets + settings + auth; `--no-auth` available) |
| `ccpm set-default [name]` / `ccpm unset-default`          | Pin or clear the default profile for direct `claude` launches        |
| `ccpm prompt`                                             | Print the active profile name for a shell prompt (PS1 / starship)    |
| `ccpm statusline configure`                               | Choose which status line segments show, and on which of its two rows |
| `ccpm usage [name]`                                       | Token usage from a profile's transcripts (dashboard; `--plain`, `--json`); `--all` adds every profile's plan limits side by side |
| `ccpm diff <a> <b>`                                       | Compare two profiles (assets, settings keys, env names, MCP, plugins) |
| `ccpm sync`                                               | Re-apply global installs into one or all profiles                    |
| `ccpm doctor`                                             | Health check: env, auth, drift, symlinks, cascade (`--fix` prunes symlinks) |
| `ccpm export / import-bundle`                             | Share a profile as a `.tar.gz` (secret values stripped) and restore it |
| `ccpm consolidate`                                        | Audit (and optionally `--fix`) asset drift across scopes             |
| `ccpm default fingerprint update / check`                 | Record or diff the `~/.claude` drift baseline                        |
| `ccpm trust add / remove / list`                          | Grant/revoke trust for project `.claude/` hooks, permissions, MCP    |
| `ccpm import default / from-profile`                      | Import assets from `~/.claude` or clone from another ccpm profile    |
| `ccpm skill / agent / command / rule add|remove|list|link`| Manage per-profile or global Claude Code asset trees                 |
| `ccpm plugin list / enable / disable / install / remove`  | Marketplaces + per-profile activation; `gc` cleans the shared cache  |
| `ccpm hooks add / remove / list`                          | Manage hook entries in profile settings                              |
| `ccpm mcp add / remove / list / import / auth`            | Manage MCP servers (stdio, http, sse) at global/profile/project scope |
| `ccpm env set / unset / list`                             | Persist env vars per profile (injected at `ccpm run`)                |
| `ccpm permissions allow / ask / deny / remove / list / mode` | Manage `permissions.*` rules and defaultMode                       |
| `ccpm sessions list <profile>`                            | List a profile's sessions for the current directory (`--all` for every project) |
| `ccpm sessions port <id> --from <A> --to <B>`             | Copy a session into another profile and print the command that continues it there |
| `ccpm settings set / get / apply / show / statusline / outputstyle` | Manage Claude Code settings per profile                    |
| `ccpm auth status / refresh / backup / restore`           | Manage authentication and the encrypted vault                        |
| `ccpm config set / get`                                   | `cascade_auto_adopt`, `check_default_drift`, `statusline`, `usage_tracking`, `default_dir` (get-only) |
| `ccpm shell-init`                                         | Print the shell hook (zsh / bash / fish / powershell)                |
| `ccpm completion <shell>`                                 | Generate a shell completion script (bash / zsh / fish / powershell)  |
| `ccpm uninstall`                                          | Remove all profiles, keychain entries, vault, and `~/.ccpm/`         |
| `ccpm version`                                            | Print the version; `--check-latest` checks GitHub for a newer CLI release (opt-in) |

Full command reference and guides: **[ccpm.nitingupta.xyz/docs](https://ccpm.nitingupta.xyz/docs)**.

`ccpm run` intercepts five flags before forwarding to claude: `--ccpm-env KEY=VAL` (one-shot env override, repeatable), `--no-auto-adopt` (skip the host-asset cascade scan), `--no-statusline` (skip injecting the default status line for this launch), `--help`, `--version`. Use `--` to forward `--help` or `--version` to claude.

## How it works

1. `ccpm add` creates `~/.ccpm/profiles/<name>/` with its own config and credentials.
2. `ccpm run` merges shared settings/MCP fragments, sets `CLAUDE_CONFIG_DIR`, and execs `claude`.
3. Each terminal gets a completely isolated Claude Code instance.

Assets install globally (`--global`, stored in `~/.ccpm/share/`) or per-profile (`--profile <name>`). For settings, the cross-profile baseline is the native `~/.claude/settings.json`; ccpm merges it into every profile at launch. Per-repo overrides in `./.claude/settings.json` are honored automatically.

No daemons. No patches. No magic.

## Privacy and security

ccpm is 100% local. It never collects data or phones home, and it makes no network requests except the opt-in `ccpm version --check-latest` release check.

- API keys live in the OS keychain (macOS Keychain, Linux Secret Service, Windows Credential Manager).
- Vault backups use AES-256-GCM with a master key in your OS keychain.
- All data lives in `~/.ccpm/`. No telemetry, no analytics, no tracking.

## Platform support

| Feature            | macOS ✓ verified                         | Windows ⚠ experimental                    | Linux ⚠ experimental |
| ------------------ | ---------------------------------------- | ----------------------------------------- | -------------------- |
| OAuth per-profile  | Keychain entry namespaced by profile dir | wincred entry, same namespacing model     | `.credentials.json`  |
| API key storage    | Keychain                                 | Credential Manager                        | Secret Service       |
| Parallel sessions  | Yes                                      | Yes                                       | Yes                  |
| Shared asset dedup | Symlinks                                 | Symlinks (Developer Mode) or copy         | Symlinks             |
| Shell hook         | zsh, bash, fish                          | PowerShell                                | zsh, bash, fish      |
| `set-default` (system-wide GUI) | LaunchAgent + `launchctl setenv` | Keychain / identity only              | Keychain / identity only |

> Requires **Claude Code v2.1.56+** on macOS for OAuth isolation. `ccpm doctor` warns when your Claude Code is too old.

## MCP authentication model

1. **Env-var MCPs** (e.g. `GITHUB_TOKEN`): isolated per profile. Configure with `ccpm mcp add <name> --env KEY=VALUE --profile <p>`.
2. **OAuth MCPs**: isolated, because tokens cache inside `<CLAUDE_CONFIG_DIR>/.claude.json` which is per-profile.
3. **Globally-cached MCPs** (servers that write to `~/.config/<service>` or a non-namespaced OS keychain entry): **shared** across profiles. ccpm cannot isolate them.

## Known limitations

- **IDE extensions ignore `CLAUDE_CONFIG_DIR`**: VS Code, Cursor, and Antigravity launch claude directly. Use `ccpm set-default` to pin a profile for them. macOS is system-wide; Linux and Windows keep keychain and identity sync but no LaunchAgent equivalent yet.
- **Windows without Developer Mode**: ccpm falls back to copying shared assets instead of symlinking and writes a marker at `~/.ccpm/.windows-copy-fallback`.
- **Globally-cached MCP servers** cannot be isolated per profile (see the MCP auth model).
- **Headless Linux**: `go-keyring` requires D-Bus and a secret service. API-key profiles need one running.

## Contributing

Open an issue first to discuss what you want to change, then fork, branch, test (`cd ccpm && go test ./...`), and open a PR.

## License

MIT

## Author

Built by [Nitin Gupta](https://x.com/nitingupta__7).
