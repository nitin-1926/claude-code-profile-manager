import { lazy, Suspense, useEffect, useRef, useState } from 'react'
import type { CmdResult, Profile, TerminalSession } from '@/types'
import { tildePath, timeAgo } from '@/lib/format'
import { cn } from '@/lib/utils'
import { api } from '@/lib/api'
import { useCommand } from '@/lib/useCommand'
import { useGuarded } from '@/lib/useGuarded'
import { useToast } from '@/components/ui/Toast'
import { PromptModal, ConfirmModal } from '@/components/ui/Modal'
import { validateProfileName } from '@/lib/validate'
import { Copy, FolderOpen, KeyRound, type LucideIcon, Pencil, Play, Trash2, Upload } from 'lucide-react'
import { OverviewTab } from './tabs/OverviewTab'
import { CascadeTab } from './tabs/CascadeTab'
import { CompareTab } from './tabs/CompareTab'
import { UsageTab } from './tabs/UsageTab'
import { HistoryTab } from './tabs/HistoryTab'
import { HealthTab } from './tabs/HealthTab'
import { AssetsTab } from './tabs/AssetsTab'
import { McpPluginsTab } from './tabs/McpPluginsTab'
import { PermissionsTab } from './tabs/PermissionsTab'
import { SettingsTab } from './tabs/SettingsTab'
import { ErrorBoundary } from './ui/ErrorBoundary'
import { ExportModal } from './BundleDialogs'

const TABS = [
  { id: 'Overview', enabled: true },
  { id: 'Cascade', enabled: true },
  { id: 'Compare', enabled: true },
  { id: 'Assets', enabled: true },
  { id: 'MCP & Plugins', enabled: true },
  { id: 'Permissions', enabled: true },
  { id: 'Settings', enabled: true },
  { id: 'Usage', enabled: true },
  { id: 'History', enabled: true },
  { id: 'Terminal', enabled: true },
  { id: 'Health', enabled: true },
] as const

type Dialog = null | 'clone' | 'rename' | 'delete' | 'export'

// Lazy: xterm is most of the bundle and only this tab needs it.
const TerminalTab = lazy(() => import('./tabs/TerminalTab').then((m) => ({ default: m.TerminalTab })))

export function ProfileView({
  profile,
  names,
  onMutated,
  onSelect,
  refreshKey,
}: {
  profile: Profile
  names: string[]
  /** Resolves once the profile list has been re-read. */
  onMutated: () => Promise<void>
  onSelect: (name: string) => void
  /** Changes when the user hits the title-bar refresh. */
  refreshKey: number
}) {
  const [tab, setTab] = useState<string>('Overview')
  const [dialog, setDialog] = useState<Dialog>(null)
  // The terminal to show when the Terminal tab opens: the one Run or a
  // History resume just started, else the one last picked there. Held here
  // because every tab switch remounts TerminalTab.
  const [termFocus, setTermFocus] = useState<string | null>(null)
  // Disables Run while Start is pending; a double click otherwise started two
  // sessions.
  const [starting, setStarting] = useState(false)
  const toast = useToast()
  const guard = useGuarded('Run')
  const { run } = useCommand()

  // Select the new name only after the refreshed list contains it. Selecting
  // first made App fall back to profiles[0] for a frame, remounting every tab
  // (a full History scan) under an unrelated profile.
  async function mutateAndSelect(action: string, call: () => Promise<CmdResult>, next: string) {
    const ok = await run(action, call)
    await onMutated()
    if (ok) onSelect(next)
  }

  // Open in profile resumes under the target profile, and a menu bar run names
  // any profile: a terminal lives on its own profile's tab, so switch to it.
  function openTerminal(t: TerminalSession) {
    setTermFocus(t.id)
    setTab('Terminal')
    if (t.profile !== profile.name) onSelect(t.profile)
  }
  const openRef = useRef(openTerminal)
  openRef.current = openTerminal
  useEffect(() => api.terminal.onOpen((t) => openRef.current(t)), [])

  const launch = guard(async () => {
    if (starting) return
    setStarting(true)
    try {
      openTerminal(await api.terminal.start(profile.name, '', []))
    } finally {
      setStarting(false)
    }
  })

  async function openFolder() {
    const r = await api.mutate.openFolder(profile.name)
    if (!r.ok) toast({ kind: 'error', title: 'Could not open folder', desc: r.error })
  }

  return (
    <div className="flex h-full flex-col">
      <header className="shrink-0 px-6 pt-4">
        <div className="flex items-center gap-3">
          <h1 className="text-lg font-semibold tracking-tight">{profile.name}</h1>
          <span
            className={cn(
              'inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium',
              profile.authMethod ? 'bg-secondary/15 text-secondary' : 'bg-muted text-muted-foreground',
            )}
          >
            <KeyRound className="size-3" />
            {profile.authMethod || 'no auth'}
          </span>
          {profile.isDefault && (
            <span className="rounded-full bg-primary/15 px-2 py-0.5 text-[11px] font-medium text-primary">
              default
            </span>
          )}

          <div className="ml-auto flex items-center gap-1.5">
            <ActionButton
              primary
              icon={Play}
              label="Run"
              title="Launch Claude Code with this profile"
              onClick={launch}
              disabled={starting}
            />
            <ActionButton icon={Copy} label="Clone" title="Clone this profile" onClick={() => setDialog('clone')} />
            <IconButton icon={Upload} title="Export profile to a shareable bundle" onClick={() => setDialog('export')} />
            <IconButton icon={FolderOpen} title="Open profile folder" onClick={openFolder} />
            <IconButton icon={Pencil} title="Rename profile" onClick={() => setDialog('rename')} />
            <IconButton icon={Trash2} title="Delete profile" danger onClick={() => setDialog('delete')} />
          </div>
        </div>
        <p className="mt-1 text-xs text-muted-foreground">
          last used {timeAgo(profile.lastUsed)} · {tildePath(profile.dir)}
        </p>

        <nav className="mt-4 flex gap-0.5 border-b border-border">
          {TABS.map((t) => {
            const active = t.id === tab
            return (
              <button
                key={t.id}
                disabled={!t.enabled}
                onClick={() => t.enabled && setTab(t.id)}
                className={cn(
                  'relative -mb-px rounded-t-md px-3 py-1.5 text-xs transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
                  active
                    ? 'font-medium text-foreground'
                    : t.enabled
                      ? 'cursor-pointer text-muted-foreground hover:text-foreground'
                      : 'cursor-default text-muted-foreground/40',
                )}
              >
                {t.id}
                {active && <span className="absolute inset-x-2 -bottom-px h-0.5 rounded-full bg-primary" />}
              </button>
            )
          })}
        </nav>
      </header>

      <div className="min-h-0 flex-1 overflow-y-auto">
        {/* Keyed on the profile so switching profiles REMOUNTS the tab rather
            than re-rendering it with new props.

            Every tab clears its stale state in an effect, and effects run after
            render — so the first frame under the new profile still shows the
            previous one's. HistoryTab hands TranscriptReader the old session
            (firing a cross-profile fetch that then errors), UsageTab keeps the
            old 5-hour block, and SettingsTab's status-line editor kept pending
            edits whose Save button would have written them to the newly
            selected profile. Remounting removes the whole class at one line,
            and no tab has state worth preserving across a profile switch.

            The per-fetch generation guards inside the tabs stay: they cover
            overlapping loads WITHIN one profile, which a key cannot. */}
        <ErrorBoundary key={profile.name} resetKey={`${profile.name}:${tab}:${refreshKey}`}>
          {tab === 'Overview' && <OverviewTab profile={profile} />}
          {tab === 'Cascade' && <CascadeTab profile={profile.name} />}
          {tab === 'Compare' && <CompareTab profile={profile.name} names={names} />}
          {tab === 'Assets' && <AssetsTab profile={profile.name} onMutated={onMutated} />}
          {tab === 'MCP & Plugins' && <McpPluginsTab profile={profile.name} onMutated={onMutated} />}
          {tab === 'Permissions' && <PermissionsTab profile={profile.name} onMutated={onMutated} />}
          {tab === 'Settings' && <SettingsTab profile={profile.name} onMutated={onMutated} />}
          {tab === 'Usage' && <UsageTab profile={profile.name} />}
          {tab === 'History' && <HistoryTab profile={profile.name} onResume={openTerminal} />}
          {tab === 'Terminal' && (
            <Suspense fallback={null}>
              <TerminalTab profile={profile.name} focus={termFocus} onSelect={setTermFocus} />
            </Suspense>
          )}
          {tab === 'Health' && <HealthTab />}
        </ErrorBoundary>
      </div>

      {/* dialogs */}
      <PromptModal
        open={dialog === 'clone'}
        title={`Clone "${profile.name}"`}
        label="New profile name"
        placeholder="e.g. work-staging"
        confirmLabel="Clone"
        validate={(v) => validateProfileName(v, names)}
        onCancel={() => setDialog(null)}
        onConfirm={async (dst) => {
          setDialog(null)
          await mutateAndSelect('Clone', () => api.mutate.clone(profile.name, dst), dst)
        }}
      />
      <PromptModal
        open={dialog === 'rename'}
        title={`Rename "${profile.name}"`}
        label="New name"
        initial={profile.name}
        confirmLabel="Rename"
        validate={(v) => (v === profile.name ? 'Enter a different name' : validateProfileName(v, names))}
        onCancel={() => setDialog(null)}
        onConfirm={async (next) => {
          setDialog(null)
          await mutateAndSelect('Rename', () => api.mutate.rename(profile.name, next), next)
        }}
      />
      <ExportModal open={dialog === 'export'} profile={profile.name} onClose={() => setDialog(null)} />
      <ConfirmModal
        open={dialog === 'delete'}
        title={`Delete "${profile.name}"`}
        message="This removes the profile, its assets, and its keychain credentials. This cannot be undone."
        requireText={profile.name}
        confirmLabel="Delete profile"
        onCancel={() => setDialog(null)}
        onConfirm={async () => {
          setDialog(null)
          await run('Delete', () => api.mutate.remove(profile.name))
          await onMutated()
        }}
      />
    </div>
  )
}

function ActionButton({
  icon: Icon,
  label,
  title,
  primary,
  onClick,
  disabled,
}: {
  icon: LucideIcon
  label: string
  title: string
  primary?: boolean
  onClick: () => void
  disabled?: boolean
}) {
  return (
    <button
      title={title}
      onClick={onClick}
      disabled={disabled}
      className={cn(
        'inline-flex cursor-pointer items-center gap-1.5 rounded-md px-2.5 py-1.5 text-xs font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-default disabled:opacity-50',
        primary
          ? 'bg-primary text-primary-foreground hover:bg-primary/90'
          : 'border border-border text-foreground hover:bg-accent',
      )}
    >
      <Icon className="size-3.5" />
      {label}
    </button>
  )
}

function IconButton({
  icon: Icon,
  title,
  danger,
  onClick,
}: {
  icon: LucideIcon
  title: string
  danger?: boolean
  onClick: () => void
}) {
  return (
    <button
      title={title}
      onClick={onClick}
      className={cn(
        'inline-flex size-7 cursor-pointer items-center justify-center rounded-md border border-border text-muted-foreground transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
        danger ? 'hover:bg-destructive/15 hover:text-destructive' : 'hover:bg-accent hover:text-foreground',
      )}
    >
      <Icon className="size-3.5" />
    </button>
  )
}
