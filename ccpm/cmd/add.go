package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"strings"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/nitin-1926/claude-code-profile-manager/ccpm/internal/claude"
	"github.com/nitin-1926/claude-code-profile-manager/ccpm/internal/config"
	"github.com/nitin-1926/claude-code-profile-manager/ccpm/internal/credentials"
	"github.com/nitin-1926/claude-code-profile-manager/ccpm/internal/defaultclaude"
	"github.com/nitin-1926/claude-code-profile-manager/ccpm/internal/picker"
	"github.com/nitin-1926/claude-code-profile-manager/ccpm/internal/presets"
	"github.com/nitin-1926/claude-code-profile-manager/ccpm/internal/profile"
	"github.com/nitin-1926/claude-code-profile-manager/ccpm/internal/profilelife"
	"github.com/nitin-1926/claude-code-profile-manager/ccpm/internal/settingsmerge"
	profilesync "github.com/nitin-1926/claude-code-profile-manager/ccpm/internal/sync"
	"github.com/nitin-1926/claude-code-profile-manager/ccpm/internal/wizard"
)

var addCmd = &cobra.Command{
	Use:   "add <name>",
	Short: "Create a new profile and set up authentication",
	Long: `Creates a new Claude Code profile directory and guides you through OAuth or API key authentication.

With --preset the profile runs against a third-party provider instead, using
that provider's own API key and billing. See ` + "`ccpm preset list`" + `. The key is
prompted for and kept in the OS keychain; to script it, pipe it on stdin:

  ccpm add router --preset openrouter
  printf '%s\n' "$KEY" | ccpm add router --preset openrouter

A preset profile skips the import wizard. Assets in ~/.claude still cascade in
at launch, and ` + "`ccpm import`" + ` works as usual.`,
	Args: cobra.ExactArgs(1),
	RunE: runAdd,
}

var addPresetID string

func init() {
	addCmd.Flags().StringVar(&addPresetID, "preset", "", "create the profile from a provider preset (see `ccpm preset list`)")
	rootCmd.AddCommand(addCmd)
}

func runAdd(cmd *cobra.Command, args []string) error {
	name := args[0]

	if err := profile.ValidateName(name); err != nil {
		return err
	}

	var preset *presets.Preset
	if addPresetID != "" {
		p, err := presets.Get(addPresetID)
		if err != nil {
			return err
		}
		preset = &p
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	if _, exists := cfg.Profiles[name]; exists {
		return fmt.Errorf("profile %q already exists", name)
	}
	// Before any prompt, so a dir an interrupted add left fails fast.
	if err := profileDirFree(cfg, name); err != nil {
		return err
	}

	// One buffered reader for every prompt: a second reader over os.Stdin
	// would miss whatever the first had already buffered from a piped script.
	// The wizard's own bufio.NewReader returns this same reader.
	stdin := bufio.NewReader(os.Stdin)

	// A preset is always api_key: the credential ccpm injects is the only one
	// the profile holds, so no cached claude.ai login can stand in for it.
	authMethod := "api_key"
	if preset == nil {
		authMethod, err = pickAuthMethod(stdin)
		if err != nil {
			return err
		}
	}

	// Drop settings/MCP fragments and manifest refs left under this name by a
	// profile removed with an older ccpm, which never cleaned them up:
	// otherwise the new profile silently inherits that profile's MCP servers
	// (tokens included) and settings. Every profilelife/manifest step below
	// takes the config lock (profilelife's contract): editManifest is a
	// read-modify-write, and a concurrent locked command's install entry
	// would otherwise be lost. The lock is held per step, never across a prompt.
	if err := withConfigLock(func() error { return profilelife.Remove(name) }); err != nil {
		return fmt.Errorf("clearing leftover state for %q: %w", name, err)
	}

	// Create profile directory
	dir, err := profile.Create(name)
	if err != nil {
		return err
	}

	// rollback undoes completed steps in reverse when a later step fails, so
	// an aborted add never leaves an orphan profile dir or a ghost keychain
	// entry behind. Cleared once config.Save commits the profile.
	// profilelife.Remove drops anything the import wizard wrote under this
	// name (settings/MCP fragments, manifest refs), so a later profile with
	// the same name does not inherit it.
	rollback := []func(){
		func() { _ = profile.Remove(name) },
		func() { _ = withConfigLock(func() error { return profilelife.Remove(name) }) },
	}
	runRollback := func() {
		for i := len(rollback) - 1; i >= 0; i-- {
			rollback[i]()
		}
	}

	bold := color.New(color.Bold)
	green := color.New(color.FgGreen, color.Bold)

	// Import-source wizard: offer to seed the new profile from ~/.claude or
	// another existing profile before we hit the auth step. Failures here
	// are surfaced as warnings — the profile is already created and the
	// user can still import later.
	existing := config.ProfileNames(cfg)
	// Skipped for a preset: the wizard reads stdin, which would swallow a piped
	// key, and nothing it imports is needed before the first launch.
	if preset == nil && (defaultclaude.Exists() || len(existing) > 0) {
		fmt.Println()
		decision, err := wizard.PromptImportSource(stdin, os.Stdout, existing, defaultclaude.Exists())
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: import wizard failed: %v\n", err)
		} else if decision.Source != wizard.SourceScratch {
			if err := withConfigLock(func() error { return applyImportDecision(dir, name, decision, cfg) }); err != nil {
				fmt.Fprintf(os.Stderr, "Warning: import step failed: %v\n", err)
			}
		}
	}

	switch authMethod {
	case "oauth":
		fmt.Println()
		bold.Println("OAuth Authentication")
		fmt.Println("Claude Code will launch now. Run /login inside to authenticate.")
		fmt.Println("After logging in, type /exit or press Ctrl+C to return to ccpm.")
		fmt.Println()

		if err := claude.Spawn(dir); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: claude exited with error: %v\n", err)
		}

		reportOAuthLogin(dir, name)
		// claude's login may have written a dir-namespaced keychain entry; if
		// the add later aborts, clean it up alongside the dir (best-effort).
		rollback = append(rollback, func() { _ = credentials.DeleteMacKeychainOAuth(dir) })

	case "api_key":
		var key string
		if preset != nil && !preset.KeyRequired {
			key = preset.KeyValue
		} else {
			fmt.Println()
			bold.Println("API Key Authentication")
			keyLabel := "Anthropic"
			if preset != nil {
				keyLabel = preset.Label
			}
			fmt.Printf("Enter your %s API key: ", keyLabel)

			if term.IsTerminal(int(os.Stdin.Fd())) {
				keyBytes, err := term.ReadPassword(int(os.Stdin.Fd()))
				fmt.Println()
				if err != nil {
					runRollback()
					return fmt.Errorf("reading API key: %w", err)
				}
				key = strings.TrimSpace(string(keyBytes))
			} else {
				line, err := stdin.ReadString('\n')
				key = strings.TrimSpace(line)
				if err != nil && !errors.Is(err, io.EOF) {
					// Surface real I/O errors (broken pipe, EOF mid-read) instead
					// of collapsing them into the generic "API key cannot be
					// empty" path below.
					runRollback()
					return fmt.Errorf("reading API key: %w", err)
				}
			}

			if err := validateAPIKey(key); err != nil {
				runRollback()
				return err
			}
		}

		store := newKeystore()
		if err := store.SetAPIKey(name, key); err != nil {
			runRollback()
			return fmt.Errorf("storing API key: %w", err)
		}
		rollback = append(rollback, func() { _ = store.DeleteAPIKey(name) })

		if preset != nil {
			green.Printf("✓ Profile %q set up for %s\n", name, preset.Label)
		} else {
			green.Printf("✓ Profile %q authenticated via API key\n", name)
		}
	}

	// Persist the new profile under the global lock (re-loading config inside
	// the lock so a concurrent ccpm command can't clobber this addition). The
	// lock is taken here, after all interactive prompts, so the user choosing
	// an auth method doesn't block other commands.
	var isFirstProfile bool
	if err := withConfigLock(func() error {
		freshCfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("reloading config: %w", err)
		}
		// A provider profile can't be the machine default; see applySetDefault.
		isFirstProfile = len(freshCfg.Profiles) == 0 && preset == nil
		freshCfg.AddProfile(name, dir, authMethod)
		if preset != nil {
			p := freshCfg.Profiles[name]
			p.Preset, p.KeyEnv, p.Env = preset.ID, preset.KeyEnv, maps.Clone(preset.Env)
			freshCfg.Profiles[name] = p
		}
		if isFirstProfile {
			freshCfg.DefaultProfile = name
		}
		return config.Save(freshCfg)
	}); err != nil {
		// The profile never made it into config.json — undo the dir and any
		// keychain entries so nothing orphaned lingers (a ghost dir here used
		// to survive until the next `ccpm add` with the same name).
		runRollback()
		return fmt.Errorf("saving config: %w", err)
	}

	if isFirstProfile {
		green.Printf("✓ Set as default profile (first profile)\n")
	}

	// Apply global installs (skills, etc.) to the new profile
	if err := withConfigLock(func() error { return profilesync.ApplyGlobals(dir, name) }); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: could not apply global installs: %v\n", err)
	}

	if preset != nil {
		fmt.Printf("\n%s\nCompatibility and billing are %s's own: %s\n", preset.Description, preset.Label, preset.SourceURL)
	}
	fmt.Printf("\nRun claude with this profile:\n  ccpm run %s\n", name)
	return nil
}

// reportOAuthLogin verifies the login `claude /login` just performed and
// reports it. It asks the credential checker (as `ccpm auth refresh` does)
// rather than stat-ing .credentials.json: on macOS the login lives in the
// Keychain and that file never exists.
func reportOAuthLogin(dir, name string) bool {
	status := checkCredentials(dir, name, "oauth")
	if !status.Valid {
		fmt.Fprintf(os.Stderr, "Warning: could not verify the OAuth login for %q: %s\n", name, status.Detail)
		fmt.Fprintln(os.Stderr, "You may need to run: ccpm auth refresh", name)
		return false
	}
	color.New(color.FgGreen, color.Bold).Printf("✓ Profile %q authenticated via OAuth (%s)\n", name, status.Detail)
	return true
}

// pickAuthMethod asks the user to choose OAuth vs API key. Uses the interactive
// picker in a TTY; falls back to the legacy 1/2 numeric prompt when not, so CI
// and piped-stdin callers keep working.
func pickAuthMethod(stdin *bufio.Reader) (string, error) {
	choice, err := picker.Select("Choose authentication method", []picker.Option{
		{Value: "oauth", Label: "OAuth", Description: "browser login via `claude /login`"},
		{Value: "api_key", Label: "API Key", Description: "paste an Anthropic API key"},
	})
	if err == nil {
		return choice, nil
	}
	if !errors.Is(err, picker.ErrNonInteractive) {
		return "", err
	}

	fmt.Println("Choose authentication method:")
	fmt.Println("  1) OAuth (browser login via claude /login)")
	fmt.Println("  2) API Key (enter your Anthropic API key)")
	fmt.Print("Enter choice [1/2]: ")
	line, err := stdin.ReadString('\n')
	if line == "" && err != nil {
		return "", fmt.Errorf("no input received")
	}
	raw := strings.TrimSpace(line)
	switch raw {
	case "1", "oauth", "":
		return "oauth", nil
	case "2", "api_key", "api-key", "apikey":
		return "api_key", nil
	default:
		return "", fmt.Errorf("invalid choice %q, expected 1 or 2", raw)
	}
}

// applyImportDecision runs the import the wizard selected against the newly
// created profile directory. After any successful import we re-materialize
// settings + MCP so the new profile is launch-ready.
func applyImportDecision(profileDir, profileName string, d wizard.Decision, cfg *config.Config) error {
	switch d.Source {
	case wizard.SourceDefault:
		if _, err := defaultclaude.Import(profileDir, defaultclaude.ImportOptions{
			Targets:     d.Targets,
			Dedupe:      true,
			ProfileName: profileName,
		}); err != nil {
			return err
		}
		if err := mergeImportedSettings(profileDir); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: settings merge failed: %v\n", err)
		}
	case wizard.SourceProfile:
		srcProfile, ok := cfg.Profiles[d.ProfileName]
		if !ok {
			return fmt.Errorf("source profile %q not found", d.ProfileName)
		}
		if err := importFromProfile(d.ProfileName, srcProfile.Dir, profileName, profileDir, d.Targets, false, true); err != nil {
			return err
		}
	}

	if err := settingsmerge.MaterializeAll(profileDir, profileName, ""); err != nil {
		return fmt.Errorf("materializing profile settings: %w", err)
	}
	return nil
}
