// Single seam between the React app and the generated Wails bindings. Components
// import from here, never from ../wailsjs directly, so binding-path churn and the
// `as unknown as` casts stay in one place.
import { List as ProfilesList, Get as ProfileGet, Presets as ProfilePresets } from '../../wailsjs/go/services/Profiles'
import { Get as CascadeGet } from '../../wailsjs/go/services/CascadeService'
import { Compare as CompareProfiles } from '../../wailsjs/go/services/CompareService'
import { Get as UsageGet, Blocks as UsageBlocks } from '../../wailsjs/go/services/UsageService'
import { Doctor } from '../../wailsjs/go/services/HealthService'
import { All as LimitsAll, Get as LimitsGet } from '../../wailsjs/go/services/LimitsService'
import { Get as PrefsGet, SetAlerts, SetNotch, SetRailProfile } from '../../wailsjs/go/services/PrefsService'
import {
  Clone as MClone,
  Rename as MRename,
  Remove as MRemove,
  OpenFolder as MOpenFolder,
  CreateInTerminal as MCreate,
  CreateFromPreset as MCreateFromPreset,
  ImportInTerminal as MImport,
  AddAsset as MAddAsset,
  RemoveAsset as MRemoveAsset,
  AddStdioMCP as MAddStdioMCP,
  AddHTTPMCP as MAddHTTPMCP,
  RemoveMCP as MRemoveMCP,
  TogglePlugin as MTogglePlugin,
  InstallPlugin as MInstallPlugin,
  RemovePlugin as MRemovePlugin,
  SetSetting as MSetSetting,
  AddPermission as MAddPermission,
  RemovePermission as MRemovePermission,
  SetPermissionMode as MSetMode,
  SetEnv as MSetEnv,
  UnsetEnv as MUnsetEnv,
  ExportProfile as MExportProfile,
  PreviewBundle as MPreviewBundle,
  ImportBundle as MImportBundle,
} from '../../wailsjs/go/services/MutateService'
import {
  Sessions as HistorySessions,
  Transcript as HistoryTranscript,
  TranscriptAround as HistoryTranscriptAround,
  ToolBody as HistoryToolBodyFn,
  Search as HistorySearch,
  CancelSearch as HistoryCancelSearch,
  Resume as HistoryResume,
  OpenInProfile as HistoryOpenInProfile,
} from '../../wailsjs/go/services/HistoryService'
import {
  Get as StatusLineGet,
  Set as StatusLineSet,
  Reset as StatusLineReset,
} from '../../wailsjs/go/services/StatusLineService'
import {
  Start as TerminalStart,
  List as TerminalList,
  Attach as TerminalAttachFn,
  Write as TerminalWrite,
  Resize as TerminalResize,
  Close as TerminalClose,
} from '../../wailsjs/go/services/TerminalService'
import { Get as DetailsGet } from '../../wailsjs/go/services/DetailsService'
import { Get as SettingsGet } from '../../wailsjs/go/services/SettingsService'
import { Check as UpdaterCheck, Install as UpdaterInstall, Version as UpdaterVersion } from '../../wailsjs/go/services/Updater'
import { PickBundle, PickDirectory, PickExportPath, RequestNotificationPermission } from '../../wailsjs/go/main/App'
import { EventsOn, BrowserOpenURL } from '../../wailsjs/runtime/runtime'
import type {
  Block,
  BundlePreview,
  Cascade,
  CmdResult,
  Comparison,
  DesktopPrefs,
  Details,
  HealthResult,
  HistoryPage,
  HistorySession,
  HistoryToolBody,
  Preset,
  Profile,
  ProfileLimits,
  SearchResult,
  SettingKV,
  StatusLineConfig,
  TerminalAttach,
  TerminalChunk,
  TerminalSession,
  UpdateInfo,
  UpdateProgress,
  Usage,
} from '@/types'

// Wails runs every bound call on its own goroutine, so two terminal writes sent
// in the same tick can reach the PTY swapped (xterm sends a query's replies
// back to back). Each session's writes wait for the one before.
const terminalWrites = new Map<string, Promise<void>>()

export const api = {
  profiles: {
    list: () => ProfilesList() as unknown as Promise<Profile[]>,
    get: (name: string) => ProfileGet(name) as unknown as Promise<Profile | null>,
    presets: () => ProfilePresets() as unknown as Promise<Preset[]>,
  },
  cascade: {
    get: (name: string) => CascadeGet(name) as unknown as Promise<Cascade>,
  },
  compare: {
    get: (left: string, right: string) => CompareProfiles(left, right) as unknown as Promise<Comparison>,
  },
  usage: {
    get: (name: string, window: string) => UsageGet(name, window) as unknown as Promise<Usage>,
    blocks: (name: string) => UsageBlocks(name) as unknown as Promise<Block[]>,
  },
  limits: {
    all: () => LimitsAll() as unknown as Promise<ProfileLimits[]>,
    get: (name: string) => LimitsGet(name) as unknown as Promise<ProfileLimits>,
  },
  prefs: {
    get: () => PrefsGet() as unknown as Promise<DesktopPrefs>,
    setNotch: (p: DesktopPrefs) => SetNotch(p as never) as unknown as Promise<DesktopPrefs>,
    setAlerts: (p: DesktopPrefs) => SetAlerts(p as never) as unknown as Promise<DesktopPrefs>,
    setRailProfile: (name: string, enabled: boolean) =>
      SetRailProfile(name, enabled) as unknown as Promise<DesktopPrefs>,
  },
  health: {
    doctor: () => Doctor() as unknown as Promise<HealthResult>,
  },
  history: {
    sessions: (profile: string) => HistorySessions(profile) as unknown as Promise<HistorySession[]>,
    // relPath selects one of the session's subagent transcripts; "" is the
    // session's own. The service matches it against an allowlist built from the
    // index, so this is never an arbitrary path.
    transcript: (profile: string, id: string, relPath: string, offset: number, limit: number) =>
      HistoryTranscript(profile, id, relPath, offset, limit) as unknown as Promise<HistoryPage>,
    transcriptAround: (profile: string, id: string, relPath: string, turnUuid: string, limit: number) =>
      HistoryTranscriptAround(profile, id, relPath, turnUuid, limit) as unknown as Promise<HistoryPage>,
    toolBody: (profile: string, id: string, relPath: string, turnUuid: string, blockIndex: number) =>
      HistoryToolBodyFn(profile, id, relPath, turnUuid, blockIndex) as unknown as Promise<HistoryToolBody>,
    search: (profile: string, query: string, token: string, includeToolResults: boolean) =>
      HistorySearch(profile, query, token, includeToolResults) as unknown as Promise<SearchResult>,
    cancelSearch: (token: string) => HistoryCancelSearch(token) as unknown as Promise<void>,
    // Opens the session in an embedded terminal and resolves to it; validation
    // failures reject.
    resume: (profile: string, id: string) => HistoryResume(profile, id) as unknown as Promise<TerminalSession>,
    openInProfile: (source: string, target: string, id: string) =>
      HistoryOpenInProfile(source, target, id) as unknown as Promise<TerminalSession>,
  },
  // Embedded terminals. Sessions live in Go and outlive any view: a view
  // attaches (scrollback + seq), then follows onData, dropping chunks whose
  // seq <= the attach seq.
  terminal: {
    start: (profile: string, cwd: string, args: string[]) =>
      TerminalStart(profile, cwd, args) as unknown as Promise<TerminalSession>,
    list: () => TerminalList() as unknown as Promise<TerminalSession[]>,
    attach: (id: string) => TerminalAttachFn(id) as unknown as Promise<TerminalAttach>,
    write: (id: string, data: string): Promise<void> => {
      const next = (terminalWrites.get(id) ?? Promise.resolve())
        .catch(() => undefined)
        .then(() => TerminalWrite(id, data) as unknown as Promise<void>)
      terminalWrites.set(id, next)
      const clear = () => {
        if (terminalWrites.get(id) === next) terminalWrites.delete(id)
      }
      next.then(clear, clear)
      return next
    },
    resize: (id: string, cols: number, rows: number) =>
      TerminalResize(id, cols, rows) as unknown as Promise<void>,
    close: (id: string) => TerminalClose(id) as unknown as Promise<void>,
    onData: (id: string, cb: (c: TerminalChunk) => void): (() => void) =>
      EventsOn(`terminal:data:${id}`, cb as (...args: unknown[]) => void),
    onExit: (id: string, cb: (code: number) => void): (() => void) =>
      EventsOn(`terminal:exit:${id}`, cb as (...args: unknown[]) => void),
    // Fires when any session starts, exits, or closes.
    onChanged: (cb: () => void): (() => void) => EventsOn('terminal:changed', cb),
    // A session started outside the window (a menu bar click) asking to be shown.
    onOpen: (cb: (t: TerminalSession) => void): (() => void) =>
      EventsOn('terminal:open', cb as (...args: unknown[]) => void),
  },
  statusline: {
    get: (profile: string) => StatusLineGet(profile) as unknown as Promise<StatusLineConfig>,
    // profile '' targets the global default; a name writes that profile's
    // override. The three lists must together name every segment exactly once —
    // the CLI rejects anything else rather than guessing.
    set: (profile: string, row1: string[], row2: string[], off: string[]) =>
      StatusLineSet(profile, row1, row2, off) as unknown as Promise<CmdResult>,
    reset: (profile: string) => StatusLineReset(profile) as unknown as Promise<CmdResult>,
  },
  details: {
    get: (name: string) => DetailsGet(name) as unknown as Promise<Details>,
  },
  settings: {
    get: (name: string) => SettingsGet(name) as unknown as Promise<SettingKV[]>,
  },
  pickDirectory: () => PickDirectory() as unknown as Promise<string>,
  // Native save / open dialogs; resolve to '' when cancelled.
  pickExportPath: (profile: string) => PickExportPath(profile) as unknown as Promise<string>,
  pickBundle: () => PickBundle() as unknown as Promise<string>,
  requestNotificationPermission: () => RequestNotificationPermission() as unknown as Promise<boolean>,
  mutate: {
    clone: (src: string, dst: string) => MClone(src, dst) as unknown as Promise<CmdResult>,
    rename: (oldName: string, newName: string) => MRename(oldName, newName) as unknown as Promise<CmdResult>,
    remove: (name: string) => MRemove(name) as unknown as Promise<CmdResult>,
    openFolder: (name: string) => MOpenFolder(name) as unknown as Promise<CmdResult>,
    createInTerminal: (name: string) => MCreate(name) as unknown as Promise<CmdResult>,
    createFromPreset: (name: string, preset: string, key: string) =>
      MCreateFromPreset(name, preset, key) as unknown as Promise<CmdResult>,
    importInTerminal: () => MImport() as unknown as Promise<CmdResult>,
    addAsset: (kind: string, path: string, profile: string) =>
      MAddAsset(kind, path, profile) as unknown as Promise<CmdResult>,
    removeAsset: (kind: string, name: string, profile: string) =>
      MRemoveAsset(kind, name, profile) as unknown as Promise<CmdResult>,
    addStdioMCP: (name: string, command: string, profile: string) =>
      MAddStdioMCP(name, command, profile) as unknown as Promise<CmdResult>,
    addHTTPMCP: (name: string, url: string, profile: string) =>
      MAddHTTPMCP(name, url, profile) as unknown as Promise<CmdResult>,
    removeMCP: (name: string, profile: string) => MRemoveMCP(name, profile) as unknown as Promise<CmdResult>,
    togglePlugin: (plugin: string, enable: boolean, profile: string) =>
      MTogglePlugin(plugin, enable, profile) as unknown as Promise<CmdResult>,
    installPlugin: (plugin: string, profile: string) =>
      MInstallPlugin(plugin, profile) as unknown as Promise<CmdResult>,
    removePlugin: (plugin: string, profile: string) =>
      MRemovePlugin(plugin, profile) as unknown as Promise<CmdResult>,
    setSetting: (key: string, value: string, profile: string) =>
      MSetSetting(key, value, profile) as unknown as Promise<CmdResult>,
    addPermission: (bucket: string, rule: string, profile: string) =>
      MAddPermission(bucket, rule, profile) as unknown as Promise<CmdResult>,
    removePermission: (rule: string, profile: string) =>
      MRemovePermission(rule, profile) as unknown as Promise<CmdResult>,
    setPermissionMode: (mode: string, profile: string) =>
      MSetMode(mode, profile) as unknown as Promise<CmdResult>,
    setEnv: (kv: string, profile: string) => MSetEnv(kv, profile) as unknown as Promise<CmdResult>,
    unsetEnv: (key: string, profile: string) => MUnsetEnv(key, profile) as unknown as Promise<CmdResult>,
    exportProfile: (name: string, path: string, includeSecrets: boolean) =>
      MExportProfile(name, path, includeSecrets) as unknown as Promise<CmdResult>,
    // Restores nothing: what the bundle runs and which values are placeholders.
    previewBundle: (path: string) => MPreviewBundle(path) as unknown as Promise<BundlePreview>,
    // Passes --trust-bundle: call only after the user confirmed previewBundle's list.
    importBundle: (path: string, name: string) => MImportBundle(path, name) as unknown as Promise<CmdResult>,
  },
  updater: {
    check: () => UpdaterCheck() as unknown as Promise<UpdateInfo>,
    install: () => UpdaterInstall() as unknown as Promise<void>,
    // The running version, local — no GitHub request, unlike check().
    version: () => UpdaterVersion() as unknown as Promise<string>,
  },
  // Subscribe to the Go watcher's debounced change signal. Returns an unsubscribe fn.
  onChanged: (cb: () => void): (() => void) => EventsOn('ccpm:changed', cb),
  // Subscribe to updater download/install progress. Returns an unsubscribe fn.
  onUpdateProgress: (cb: (p: UpdateProgress) => void): (() => void) =>
    EventsOn('updater:progress', cb as (...args: unknown[]) => void),
  openURL: (url: string) => BrowserOpenURL(url),
}
