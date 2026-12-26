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

# Devlog (`SUMMARY.md`) — non-negotiable

`SUMMARY.md` is the maintainer's **local-only devlog**. It is listed in `.gitignore` and is **never committed, staged, or pushed** — `git status` will not show it, and that is correct. Treat it as a personal append-only log that lives only on this machine.

Every substantive change to this repo (bug fix, feature, build/CI change, refactor with observable behavior, docs that change facts) MUST land with a new entry at the top of the `## Log` section in `SUMMARY.md`. The canonical rule and full template live in `AGENTS.md` (search "SUMMARY.md") and at the top of `SUMMARY.md` itself; this section exists so the rule is reliably loaded into every Claude Code session, since `CLAUDE.md` is the file Claude Code is guaranteed to read.

Hard rules:

- Write the entry **in the same session as the change**, before you declare the task done — not as a separate follow-up turn or "I'll log it next time."
- Do **not** `git add SUMMARY.md`, do not include it in any commit, do not mention it in PR descriptions. It is intentionally untracked.
- One entry per logically independent change. Do not batch unrelated work into one entry.
- Entries go at the **top** of `## Log` (reverse chronological).
- Use the entry template defined in `SUMMARY.md` (Type / Scope / Reasoning / Implementation summary, plus `Follow-ups deferred` when applicable). Don't invent a new shape.
- Only skip the log for purely cosmetic edits (whitespace, typo, doc link rename). When in doubt, write the entry.

Before you say a task is done, do this self-check: if any tracked file under `ccpm/**`, `scripts/**`, `docs/**`, or top-level docs has been modified in this session and you have not appended a `SUMMARY.md` entry covering it, you are not done. Append the entry first.

## Ask Me context (`docs/lib/ai/ccpm-context.md`)

The docs site’s **Ask Me** feature grounds answers in `docs/lib/ai/ccpm-context.md` (loaded server-side for `POST /api/ask`). Whenever you change **user-facing** behavior or facts — CLI commands/flags, platform support, limitations, troubleshooting, README or on-site docs that users rely on — update that file in the **same change** so the assistant does not drift. Portkey template variables and paste-instructions live in `docs/lib/ai/PORTKEY_PROMPT.md`.
