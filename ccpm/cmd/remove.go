package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/fatih/color"
	"github.com/spf13/cobra"

	"github.com/nitin-1926/claude-code-profile-manager/ccpm/internal/config"
	"github.com/nitin-1926/claude-code-profile-manager/ccpm/internal/profile"
	"github.com/nitin-1926/claude-code-profile-manager/ccpm/internal/profilelife"
	"github.com/nitin-1926/claude-code-profile-manager/ccpm/internal/vault"
)

var (
	forceRemove bool
)

var removeCmd = &cobra.Command{
	Use:               "remove <name>",
	Short:             "Delete a profile",
	Aliases:           []string{"rm"},
	Args:              cobra.ExactArgs(1),
	RunE:              runRemove,
	ValidArgsFunction: completeProfileNames,
}

func init() {
	removeCmd.Flags().BoolVarP(&forceRemove, "force", "f", false, "skip confirmation")
	rootCmd.AddCommand(removeCmd)
}

// unregisteredProfileDir returns name's profile dir when it is on disk under
// exactly that name with no config entry: what an add or import-bundle killed
// between creating the dir and saving config leaves behind. "" when there is
// none. The exact-name and same-file checks keep a case-insensitive volume
// from mapping "Work" onto registered "work"'s dir.
func unregisteredProfileDir(cfg *config.Config, name string) (string, error) {
	// Validated first: the name becomes a path under ~/.ccpm/profiles.
	if _, ok := cfg.Profiles[name]; ok || profile.ValidateName(name) != nil {
		return "", nil
	}
	dir, err := profile.GetDir(name)
	if err != nil {
		return "", err
	}
	entries, err := os.ReadDir(filepath.Dir(dir))
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.Name() == name && e.IsDir() }) {
		return "", nil
	}
	info, err := os.Stat(dir)
	if err != nil {
		return "", err
	}
	for _, p := range cfg.Profiles {
		if pi, err := os.Stat(p.Dir); err == nil && os.SameFile(info, pi) {
			return "", nil
		}
	}
	return dir, nil
}

// profileDirFree errors when a dir for name is already on disk. For an
// unregistered one the error says how to clear it.
func profileDirFree(cfg *config.Config, name string) error {
	exists, err := profile.Exists(name)
	if err != nil || !exists {
		return err
	}
	dir, err := unregisteredProfileDir(cfg, name)
	if err != nil {
		return err
	}
	if dir == "" {
		return fmt.Errorf("profile %q already exists", name)
	}
	return fmt.Errorf("profile directory %s already exists but is not registered (an interrupted add or import-bundle leaves one behind); run `ccpm remove %s` to delete it", dir, name)
}

func runRemove(cmd *cobra.Command, args []string) error {
	name := args[0]

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	// No other command can see a profile dir without a config entry, so
	// remove is how one gets cleaned up. It is never deleted unasked.
	orphan := ""
	if _, exists := cfg.Profiles[name]; !exists {
		if orphan, err = unregisteredProfileDir(cfg, name); err != nil {
			return err
		}
		if orphan == "" {
			return fmt.Errorf("profile %q not found", name)
		}
	}

	if cfg.DefaultProfile == name {
		color.New(color.FgYellow).Fprintf(os.Stderr, "Warning: %q is the default profile\n", name)
	}

	if !forceRemove {
		if !stdinIsTerminal() {
			return fmt.Errorf("refusing to remove %q without confirmation: stdin is not a terminal (re-run with --force)", name)
		}
		if orphan != "" {
			fmt.Printf("%q is not a registered profile, but its directory %s is still on disk. Remove it? This deletes all its data. [y/N]: ", name, orphan)
		} else {
			fmt.Printf("Remove profile %q? This deletes all profile data. [y/N]: ", name)
		}
		if strings.ToLower(readAnswer()) != "y" {
			fmt.Println("Cancelled.")
			return nil
		}
	}

	// Hold the global lock only for the mutation phase — not the y/N prompt
	// above — so a user pondering the confirmation doesn't block other ccpm
	// commands. Re-load config inside the lock so we delete from the freshest
	// state instead of clobbering a concurrent profile add/rename.
	return withConfigLock(func() error {
		freshCfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("reloading config: %w", err)
		}
		p, exists := freshCfg.Profiles[name]
		if !exists {
			// Re-checked under the lock: the dir may have been registered or
			// removed while the user answered.
			if p.Dir, err = unregisteredProfileDir(freshCfg, name); err != nil {
				return err
			}
			if p.Dir == "" {
				return fmt.Errorf("profile %q not found", name)
			}
		}

		// Name-keyed stores first (settings/MCP fragments, manifest refs): if
		// this transaction fails nothing has been deleted yet. Left behind,
		// they would be inherited by the next profile created with this name.
		if err := profilelife.Remove(name); err != nil {
			return fmt.Errorf("removing profile settings/MCP fragments and manifest refs: %w", err)
		}

		// Remove profile directory
		if err := profile.Remove(name); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: %v\n", err)
		}

		// Remove API key from keychain if applicable. An unregistered dir's
		// auth method is unknown, and an `add --preset` killed before saving
		// config has already stored one.
		if p.AuthMethod == "api_key" || !exists {
			store := newKeystore()
			if err := store.DeleteAPIKey(name); err != nil {
				fmt.Fprintf(os.Stderr, "Warning: could not remove API key from keychain: %v\n", err)
			}
		}

		// Remove the OAuth login Claude Code keyed to this dir's path. A
		// re-added profile with the same name gets the same dir → the same
		// keychain slot, and would silently be logged in as this account.
		// Deleted for api_key profiles too: `claude /login` run inside one
		// writes the same slot, and nothing else can ever use it.
		if err := deleteOAuthKeychain(p.Dir); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: could not remove OAuth keychain entry: %v\n", err)
		}

		// Remove vault backup
		v := vault.New(newKeystore())
		if err := v.Remove(name); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: could not remove vault backup: %v\n", err)
		}

		// Removing the default: stop pointing GUI/IDE claude (launchd env,
		// LaunchAgent that re-applies it at login) at the deleted dir, and
		// drop its API key from ~/.claude/settings.json.
		if freshCfg.DefaultProfile == name {
			releaseSystemDefault(p.AuthMethod == "api_key")
		}

		freshCfg.RemoveProfile(name)
		if err := config.Save(freshCfg); err != nil {
			return fmt.Errorf("saving config: %w", err)
		}

		if !exists {
			color.New(color.FgGreen, color.Bold).Printf("✓ Removed unregistered profile directory %s (%q had no config entry)\n", p.Dir, name)
			return nil
		}
		color.New(color.FgGreen, color.Bold).Printf("✓ Profile %q removed\n", name)
		return nil
	})
}
