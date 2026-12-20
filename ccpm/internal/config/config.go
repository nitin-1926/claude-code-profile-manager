package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/nitin-1926/claude-code-profile-manager/ccpm/internal/atomicwrite"
)

const (
	configVersion = "1"
	ccpmDir       = ".ccpm"
	configFile    = "config.json"
	providersFile = "providers.json"

	// FilePerm is the mode used for every ccpm-owned file on disk. User-only
	// read/write (0600) so nothing under ~/.ccpm leaks to other local users
	// on a shared host — config.json reveals profile paths and auth methods,
	// profile fragments can contain `env` entries carrying tokens, etc.
	FilePerm os.FileMode = 0600

	// DirPerm is the mode used for every ccpm-owned directory. 0700 mirrors
	// FilePerm's intent and prevents another local user from listing or
	// traversing profile/vault/share subtrees.
	DirPerm os.FileMode = 0700
)

type ProfileConfig struct {
	Name       string            `json:"name"`
	Dir        string            `json:"dir"`
	AuthMethod string            `json:"auth_method"` // "oauth" or "api_key"
	CreatedAt  string            `json:"created_at"`
	LastUsed   string            `json:"last_used"`
	Env        map[string]string `json:"env,omitempty"`
	// KeyEnv marks a third-party provider profile and names the variable its
	// keystore key launches under. Empty means an ordinary profile, whose key
	// (if any) launches as ANTHROPIC_API_KEY.
	KeyEnv string `json:"key_env,omitempty"`
	// Preset is the internal/presets id the profile was created from, for
	// display. Launches read Env and KeyEnv only, so a profile outlives a preset
	// dropped by a later release.
	Preset string `json:"preset,omitempty"`
	// StatusLine overrides Settings.StatusLine for sessions launched under this
	// profile. nil means "no override" — fall back to the global default.
	StatusLine *StatusLineLayout `json:"statusline,omitempty"`
}

// providerIdentity is the part of a ProfileConfig that ccpm 0.8 and older do
// not know. Those versions load config.json into a struct without these fields
// and save it back on every `ccpm run`, which turned a provider profile into an
// ordinary API-key profile: launched without the conflict stripping that keeps
// host credentials away from a third-party endpoint. Save mirrors them into
// providers.json, which old binaries never open, and Load puts them back.
// CreatedAt ties an entry to one profile: an old binary that removes the
// profile and adds another under the same name stamps a new created_at, and
// that profile must not inherit the provider's identity.
type providerIdentity struct {
	KeyEnv    string `json:"key_env,omitempty"`
	Preset    string `json:"preset,omitempty"`
	CreatedAt string `json:"created_at"`
}

// StatusLineLayout records which segments `ccpm statusline` renders and on
// which of its two rows. It is plain data with no behaviour: the segment
// catalog, the defaults, and the resolution rules live in internal/statusline,
// which imports this package. Keeping the shape here and the logic there is
// what lets both `package cmd` and the darwin-only desktop services share one
// definition without an import cycle.
//
// Off is stored explicitly rather than inferred as "listed in neither row".
// Without it there is no way to tell a segment the user switched off from one
// that did not exist when they configured their layout, so every segment added
// in a later ccpm version would be silently invisible to everyone who had ever
// opened the picker. A known segment in none of the three buckets is new, and
// internal/statusline places it at its catalog default.
//
// Order within a row is significant and preserved as stored. Both UIs keep it:
// the desktop app has move up/down controls, and the picker preserves an order
// already set rather than re-sorting to catalog order.
type StatusLineLayout struct {
	Row1 []string `json:"row1"`
	Row2 []string `json:"row2"`
	Off  []string `json:"off,omitempty"`
}

type Settings struct {
	CheckDefaultDrift bool `json:"check_default_drift,omitempty"`
	// CascadeAutoAdopt controls whether `ccpm run` / `ccpm sync` automatically
	// scan ~/.claude/<asset>/ for entries not registered in the manifest and
	// link them into every profile. Pointer to distinguish "explicitly
	// disabled" (false) from "not set" (nil), since the default is on.
	// Use Settings.CascadeAutoAdoptEnabled() to read the resolved value.
	CascadeAutoAdopt *bool `json:"cascade_auto_adopt,omitempty"`
	// DefaultStatusLine controls whether `ccpm run` injects a default
	// statusLine command (`ccpm statusline`) into a launched profile that has
	// none, so every session shows which profile is active plus usage/limit
	// windows in the Claude Code TUI. Pointer to distinguish "explicitly
	// disabled" (false) from "not set" (nil), since the default is on.
	// Use Settings.StatusLineEnabled() to read the resolved value.
	DefaultStatusLine *bool `json:"default_statusline,omitempty"`
	// UsageTracking controls whether `ccpm run` injects a SessionEnd hook
	// (`ccpm usage sync`) into a launched profile so its per-profile token
	// usage store stays warm after every session. Pointer to distinguish
	// "explicitly disabled" (false) from "not set" (nil). Unlike the statusline,
	// the default is OFF (opt-in): the hook mutates the profile's Claude Code
	// settings and spawns a process per session, and `ccpm usage` already does a
	// lazy catch-up on demand, so warming is an optimization, not a requirement.
	// Use Settings.UsageTrackingEnabled() to read the resolved value.
	UsageTracking *bool `json:"usage_tracking,omitempty"`
	// StatusLine is the global default segment layout for `ccpm statusline`,
	// overridable per profile via ProfileConfig.StatusLine. nil means the user
	// has never configured one, which is also the signal
	// `ccpm config set statusline true` uses to offer the picker exactly once.
	// Resolve it with statusline.Resolve rather than reading it directly.
	StatusLine *StatusLineLayout `json:"statusline,omitempty"`
}

// StatusLineEnabled returns the resolved value of the default-statusLine
// setting. Defaults to true when unset so launched sessions show the active
// profile out of the box; an explicit false in config.json turns the
// auto-injection off (an already-injected statusLine is left in place — clear
// it per profile with `ccpm settings statusline "" --profile <name>`).
func (s Settings) StatusLineEnabled() bool {
	if s.DefaultStatusLine == nil {
		return true
	}
	return *s.DefaultStatusLine
}

// UsageTrackingEnabled returns the resolved value of the usage-tracking
// setting. Defaults to false when unset (opt-in): enable it with
// `ccpm config set usage_tracking true` to have `ccpm run` install the
// SessionEnd hook that keeps each profile's usage store warm.
func (s Settings) UsageTrackingEnabled() bool {
	if s.UsageTracking == nil {
		return false
	}
	return *s.UsageTracking
}

// CascadeAutoAdoptEnabled returns the resolved value of the cascade auto-adopt
// setting. Defaults to true when the field is unset so users get the cascade
// behavior out of the box; an explicit false in config.json turns it off.
func (s Settings) CascadeAutoAdoptEnabled() bool {
	if s.CascadeAutoAdopt == nil {
		return true
	}
	return *s.CascadeAutoAdopt
}

type Config struct {
	Version        string                   `json:"version"`
	DefaultProfile string                   `json:"default_profile"`
	Profiles       map[string]ProfileConfig `json:"profiles"`
	Settings       Settings                 `json:"settings,omitempty"`
}

func BaseDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("getting home directory: %w", err)
	}
	return filepath.Join(home, ccpmDir), nil
}

func DefaultPath() (string, error) {
	base, err := BaseDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, configFile), nil
}

func ProfilesDir() (string, error) {
	base, err := BaseDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "profiles"), nil
}

// LockPath returns the path to the advisory lock file that serializes
// credential- and config-mutating commands. See internal/lock.
func LockPath() (string, error) {
	base, err := BaseDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, ".lock"), nil
}

func VaultDir() (string, error) {
	base, err := BaseDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "vault"), nil
}

func EnsureDirs() error {
	base, err := BaseDir()
	if err != nil {
		return err
	}
	dirs := []string{
		base,
		filepath.Join(base, "profiles"),
		filepath.Join(base, "vault"),
		filepath.Join(base, "share"),
		filepath.Join(base, "share", "skills"),
		filepath.Join(base, "share", "agents"),
		filepath.Join(base, "share", "commands"),
		filepath.Join(base, "share", "rules"),
		filepath.Join(base, "share", "hooks"),
		filepath.Join(base, "share", "mcp"),
		filepath.Join(base, "share", "settings"),
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, DirPerm); err != nil {
			return fmt.Errorf("creating directory %s: %w", d, err)
		}
	}
	return nil
}

func ProfileNames(cfg *Config) []string {
	names := make([]string, 0, len(cfg.Profiles))
	for n := range cfg.Profiles {
		names = append(names, n)
	}
	return names
}

func Load() (*Config, error) {
	path, err := DefaultPath()
	if err != nil {
		return nil, err
	}

	data, err := atomicwrite.ReadFile(path)
	if os.IsNotExist(err) {
		return &Config{
			Version:  configVersion,
			Profiles: make(map[string]ProfileConfig),
		}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading config: %w", err)
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}
	if cfg.Profiles == nil {
		cfg.Profiles = make(map[string]ProfileConfig)
	}
	restoreProviderIdentity(&cfg, filepath.Join(filepath.Dir(path), providersFile))
	return &cfg, nil
}

// restoreProviderIdentity refills key_env and preset that an older ccpm dropped
// from config.json. Only a profile with both fields empty and the entry's
// created_at is touched, since that is all an old writer leaves behind; a
// profile the sidecar names but config.json no longer has stays gone. A missing or unreadable sidecar
// restores nothing and is not an error: most configs have no provider profile.
func restoreProviderIdentity(cfg *Config, sidecarPath string) {
	data, err := atomicwrite.ReadFile(sidecarPath)
	if err != nil {
		return
	}
	var ids map[string]providerIdentity
	if json.Unmarshal(data, &ids) != nil {
		return
	}
	for name, id := range ids {
		p, ok := cfg.Profiles[name]
		if !ok || p.KeyEnv != "" || p.Preset != "" || p.CreatedAt != id.CreatedAt {
			continue
		}
		p.KeyEnv, p.Preset = id.KeyEnv, id.Preset
		cfg.Profiles[name] = p
	}
}

func Save(cfg *Config) error {
	path, err := DefaultPath()
	if err != nil {
		return err
	}

	if err := EnsureDirs(); err != nil {
		return err
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling config: %w", err)
	}

	// The sidecar mirrors config.json exactly, so a key_env cleared here is not
	// restored by the next Load. With no provider profile it is deleted rather
	// than left as an empty file in every ~/.ccpm.
	ids := make(map[string]providerIdentity)
	for name, p := range cfg.Profiles {
		if p.KeyEnv != "" || p.Preset != "" {
			ids[name] = providerIdentity{KeyEnv: p.KeyEnv, Preset: p.Preset, CreatedAt: p.CreatedAt}
		}
	}
	sidecarPath := filepath.Join(filepath.Dir(path), providersFile)
	sidecar := atomicwrite.DeleteFile(sidecarPath)
	if len(ids) > 0 {
		idData, err := json.MarshalIndent(ids, "", "  ")
		if err != nil {
			return fmt.Errorf("marshaling provider profiles: %w", err)
		}
		sidecar = atomicwrite.WriteFile(sidecarPath, idData, FilePerm)
	}

	// Atomic, crash-safe write via the shared atomicwrite package: it stages to
	// a crypto-random temp name (so two concurrent ccpm processes can't clobber
	// each other's temp file) and renames into place, rolling back on failure.
	// FilePerm is 0600 so the config (which lists every profile path + auth
	// method) is not readable by other local users on shared hosts. The sidecar
	// is committed first: a crash between the two renames then leaves either an
	// entry for a profile config.json does not have yet, which Load ignores, or
	// a config.json whose own key_env still stands, never a stale entry that
	// brings back a key_env this Save cleared.
	if err := atomicwrite.Apply([]atomicwrite.FileChange{
		sidecar,
		atomicwrite.WriteFile(path, data, FilePerm),
	}); err != nil {
		return fmt.Errorf("saving config: %w", err)
	}
	return nil
}

// CustomEndpoint reports whether the profile sends requests somewhere other
// than Anthropic's API, so Anthropic's price table says nothing about its cost.
func (p ProfileConfig) CustomEndpoint() bool { return p.Env["ANTHROPIC_BASE_URL"] != "" }

func (c *Config) AddProfile(name, dir, authMethod string) {
	c.Profiles[name] = ProfileConfig{
		Name:       name,
		Dir:        dir,
		AuthMethod: authMethod,
		CreatedAt:  time.Now().UTC().Format(time.RFC3339),
		LastUsed:   time.Now().UTC().Format(time.RFC3339),
	}
}

func (c *Config) RemoveProfile(name string) {
	if c.DefaultProfile == name {
		c.DefaultProfile = ""
	}
	delete(c.Profiles, name)
}

func (c *Config) RenameProfile(oldName, newName, newDir string) {
	p, ok := c.Profiles[oldName]
	if !ok {
		return
	}
	p.Name = newName
	p.Dir = newDir
	delete(c.Profiles, oldName)
	c.Profiles[newName] = p
	if c.DefaultProfile == oldName {
		c.DefaultProfile = newName
	}
}

func (c *Config) UpdateLastUsed(name string) {
	if p, ok := c.Profiles[name]; ok {
		p.LastUsed = time.Now().UTC().Format(time.RFC3339)
		c.Profiles[name] = p
	}
}
