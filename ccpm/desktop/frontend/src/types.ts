// Mirrors the Go DTOs in desktop/services. Kept hand-written (rather than importing
// the generated wailsjs models) so component code stays decoupled from binding churn.

export interface AssetCounts {
  skills: number
  agents: number
  commands: number
  rules: number
  hooks: number
  plugins: number
}

export interface Profile {
  name: string
  dir: string
  authMethod: string
  preset: string
  createdAt: string
  lastUsed: string
  isDefault: boolean
  counts: AssetCounts
}

export interface Preset {
  id: string
  label: string
  description: string
  sourceUrl: string
  keyRequired: boolean
}

export type Layer = 'host' | 'global' | 'profile' | 'managed'

export interface CascadeAsset {
  kind: string
  name: string
  layer: Layer
  source: string
  shadowedIn?: Layer[]
}

export interface CascadeSetting {
  key: string
  layer: Layer
  contributors: Layer[]
  value: string
  merged: boolean
}

export interface Cascade {
  profile: string
  assets: CascadeAsset[]
  settings: CascadeSetting[]
}

export type CompareStatus = 'same' | 'changed' | 'only-left' | 'only-right'

// One name in one category, side by side. An absent side has value '' and layer ''.
export interface CompareRow {
  name: string
  status: CompareStatus
  left: string
  leftLayer: Layer | ''
  right: string
  rightLayer: Layer | ''
}

export interface CompareCategory {
  id: string
  label: string
  // Values are secrets (env vars): mask until the user reveals them.
  secret: boolean
  rows: CompareRow[]
}

export interface Comparison {
  left: string
  right: string
  // Non-empty when nothing could be compared (an unknown profile).
  message: string
  categories: CompareCategory[]
}

export interface UsageTokens {
  input: number
  output: number
  cacheCreation: number
  cacheRead: number
  total: number
}
export interface UsageDay {
  date: string
  total: number
  messages: number
  cost: number
}
export interface UsageNamed {
  name: string
  total: number
  cost: number
}
export interface UsageSession {
  id: string
  cwd: string
  branch: string
  lastTs: string
  total: number
  messages: number
}
export interface Usage {
  profile: string
  window: string
  trackingEnabled: boolean
  totals: UsageTokens
  messages: number
  cost: number
  costUnknown: boolean
  byDay: UsageDay[]
  byModel: UsageNamed[]
  byProject: UsageNamed[]
  sessions: UsageSession[]
}

export interface Block {
  start: string
  end: string
  lastActivity: string
  total: number
  cost: number
  messages: number
  isActive: boolean
  burnTokensPerMin: number
  costPerHour: number
  remainingMinutes: number
  projectedTotal: number
  projectedCost: number
  /** Same meaning as Usage.costUnknown, carried per block since blocks load on their own. */
  costUnknown: boolean
}

export interface HealthResult {
  available: boolean
  ccpmPath: string
  output: string
  error: string
}

export interface CmdResult {
  ok: boolean
  output: string
  error: string
  ccpmPath: string
}

/** One item an import bundle would run, or that changes where Claude Code connects. */
export interface BundleRunnable {
  kind: 'hook' | 'command' | 'env' | 'mcp'
  source: string
  detail: string
}

/** A value the exporter stripped: settings env (server '') or an MCP server's env/header. */
export interface BundlePlaceholder {
  file: string
  project: string
  server: string
  field: string
  key: string
}

/** `ccpm import-bundle --dry-run --json`: the trust preview before importing. */
export interface BundlePreview {
  name: string
  runnables: BundleRunnable[]
  placeholders: BundlePlaceholder[]
}

export interface PermissionView {
  allow: string[]
  ask: string[]
  deny: string[]
  mode: string
}
export interface PluginView {
  name: string
  enabled: boolean
}
export interface EnvVar {
  key: string
  value: string
}
export interface McpView {
  name: string
  type: string
  sources: string[]
  // True when this profile holds the server at profile scope — the only rows
  // mutate.removeMCP can take out of it; the service refuses the rest.
  removable: boolean
}
export interface Details {
  profile: string
  permissions: PermissionView
  plugins: PluginView[]
  env: EnvVar[]
  mcp: McpView[]
}

export interface SettingKV {
  key: string
  value: string
}

export interface UpdateInfo {
  available: boolean
  current: string
  latest: string
  notes: string
  url: string
  assetUrl: string
  assetName: string
}

export interface UpdateProgress {
  phase: string
  percent: number
}

/** Why a profile has no limit reading. Empty string means it does have one. */
export type LimitsReason = '' | 'no-data' | 'not-subscription-account'

export interface LimitWindow {
  key: string
  label: string
  usedPercentage: number
  /** Unix seconds; 0 when Claude Code reported no reset clock. */
  resetsAt: number
  /** The reset has passed with no newer reading: show unknown, not the old figure. */
  expired: boolean
}

export interface ProfileLimits {
  profile: string
  account: string
  plan: string
  /** False means render the unavailable state and explain `reason` — never a 0% ring. */
  available: boolean
  reason: LimitsReason
  /** Unix seconds the reading was captured. Always show this; the numbers are not live. */
  capturedAt: number
  windows: LimitWindow[]
  /** Key of the window nearest its limit; empty when neither has a current reading. */
  closest: string
}

/** How the notch reveals itself. Whether it shows at all is `railOn`. */
export type RailMode = 'always' | 'hover'
export type RailEdge = 'right' | 'left' | 'top' | 'bottom'
/** Which usage window is the big ring; the values are the window keys. */
export type RailMain = 'five_hour' | 'seven_day'

export interface DesktopPrefs {
  /** Master switch. `railMode` keeps the reveal while off, so on restores it. */
  railOn: boolean
  railMode: RailMode
  railEdge: RailEdge
  /** Draw the percentage under each ring. */
  railPercent: boolean
  railMain: RailMain
  /** Explicit choices only — a profile absent from this map is enabled. */
  railProfiles: Record<string, boolean>
  /** Show the menu bar item. */
  trayOn: boolean
  /** Draw the headroom meter over the Dock icon. */
  dockMeter: boolean
  theme: string
  /** Opt-in notifications, off until asked for. */
  notifySessionEnd: boolean
  limitAlerts: boolean
  /** Percentage a limit window warns at, 1-99. */
  limitAlertThreshold: number
}

// --- History -------------------------------------------------------------
// Mirrors ccpm/desktop/services/history.go and ccpm/internal/transcript.

export type BlockKind = 'text' | 'thinking' | 'tool_use' | 'tool_result' | 'image' | 'unknown'

export interface TurnBlock {
  kind: BlockKind
  /** Populated only for `unknown`, so the UI can name what it could not render. */
  rawType?: string
  text?: string
  toolName?: string
  toolUseId?: string
  /** Truncated tool input or output; the full body is fetched on expand. */
  preview?: string
  fullBytes: number
  truncated: boolean
  isError?: boolean
}

export interface Turn {
  index: number
  uuid?: string
  role: 'user' | 'assistant'
  timestamp?: string
  model?: string
  isSidechain: boolean
  isMeta: boolean
  blocks: TurnBlock[]
}

export interface HistorySession {
  id: string
  title: string
  cwd: string
  branch: string
  model: string
  /** Deduped usage-bearing assistant lines — not the reader's turn count. */
  responses: number
  turns: number
  tokens: number
  cost: number
  firstTs: string
  lastTs: string
  /** False when the transcript has been pruned; the row shows but cannot open. */
  openable: boolean
}

export interface HistoryPage {
  turns: Turn[]
  total: number
  offset: number
  unknownBlocks: number
  skippedLines: number
  /** Index a jump-to-turn landed on, or -1. */
  targetIndex: number
}

export interface HistoryToolBody {
  body: string
  fullBytes: number
  truncated: boolean
}

export type HitSource = 'text' | 'tool_use' | 'tool_result'

export interface SearchHit {
  profile: string
  sessionId: string
  title?: string
  cwd?: string
  relPath: string
  mtime: number
  turnUuid?: string
  role: string
  timestamp?: string
  source: HitSource
  toolName?: string
  /** True when the hit is in one of the session's subagent transcripts. */
  subagent: boolean
  /**
   * The snippet arrives pre-split. Go offsets are byte-based and JS strings are
   * UTF-16, so an offset crossing the bridge would mis-highlight any snippet
   * containing a non-ASCII character.
   */
  before: string
  match: string
  after: string
  /** Further matches in this same message beyond the one shown. */
  more: number
}

export interface SearchResult {
  hits: SearchHit[]
  sessions: number
  /** A floor, not a total: scanning stops at each session's quota. */
  matches: number
  truncated: boolean
  droppedSessions: number
  unreadable: number
  cancelled: boolean
}

/** Where a status line segment sits. Mirrors the Go service's string form so
 *  the frontend never has to know the enum's numbering. */
export type StatusLineRow = 'off' | 'row1' | 'row2'

/** A segment's catalog entry. Carries no position — that lives in
 *  StatusLineBuckets, because position is ordered and a per-segment tag could
 *  not express the order of segments within a row. */
export interface StatusLineSegment {
  key: string
  label: string
  description: string
}

/** One layout: the keys on each row in render order, plus the hidden ones.
 *  Order is significant — it is the order the status line prints. */
export interface StatusLineBuckets {
  row1: string[]
  row2: string[]
  off: string[]
}

export interface StatusLineConfig {
  profile: string
  /** True when this profile has its own layout rather than following the global default. */
  hasOverride: boolean
  /** Whether `ccpm run` injects the status line at all — the separate
   *  `ccpm config set statusline` switch. Segments are configurable either way. */
  enabled: boolean
  /** The catalog, in canonical order: every segment, with its labels. */
  segments: StatusLineSegment[]
  /** What this profile actually renders. */
  layout: StatusLineBuckets
  /** The global default it would fall back to, so the UI can switch scope
   *  without a second round trip. */
  global: StatusLineBuckets
}

// --- Terminal ------------------------------------------------------------
// Mirrors ccpm/desktop/services/terminal.go.

export interface TerminalSession {
  id: string
  profile: string
  cwd: string
  title: string
  running: boolean
  /** Meaningful once running is false; -1 means a signal ended it. */
  exitCode: number
}

export interface TerminalAttach {
  session: TerminalSession
  /** Buffered scrollback, base64 (a PTY read can split a UTF-8 sequence). */
  data: string
  /** Byte count `data` ends at; live chunks with seq <= this are already in it. */
  seq: number
}

/** Payload of the terminal:data:<id> event. */
export interface TerminalChunk {
  data: string
  seq: number
}
