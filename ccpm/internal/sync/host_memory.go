package sync

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/nitin-1926/claude-code-profile-manager/ccpm/internal/defaultclaude"
)

// hostMemoryImport is the line Claude Code itself suggests. It stopped loading
// ~/.claude/CLAUDE.md for a session whose CLAUDE_CONFIG_DIR is set, so a
// profile reaches the host's instructions only by importing them.
const hostMemoryImport = "@~/.claude/CLAUDE.md\n"

// ensureHostMemoryImport gives a profile with no CLAUDE.md of its own one that
// imports the host's, and reports whether it wrote one. An import rather than a
// symlink, so instructions saved to the profile's memory stay in the profile. A
// CLAUDE.md the profile already has, even an empty one, is never touched:
// whether it imports the host's is its owner's call.
func ensureHostMemoryImport(profileDir string) (bool, error) {
	host, err := defaultclaude.DefaultDir()
	if err != nil {
		return false, err
	}
	if fi, err := os.Stat(filepath.Join(host, "CLAUDE.md")); err != nil || !fi.Mode().IsRegular() {
		return false, nil // nothing to import
	}
	// O_EXCL also refuses a dangling symlink, so this never writes through one.
	f, err := os.OpenFile(filepath.Join(profileDir, "CLAUDE.md"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, err = f.WriteString(hostMemoryImport)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err == nil, err
}

// importHostMemory runs ensureHostMemoryImport for a cascade pass. A failure only
// warns, so it can never block a launch.
func importHostMemory(profileDir, profileName string, quiet bool) {
	wrote, err := ensureHostMemoryImport(profileDir)
	switch {
	case err != nil:
		fmt.Fprintf(os.Stderr, "Warning: could not import ~/.claude/CLAUDE.md into profile %q: %v\n", profileName, err)
	case wrote && !quiet:
		fmt.Fprintf(os.Stderr, "ccpm: profile %q now imports ~/.claude/CLAUDE.md, which Claude Code no longer loads for it on its own. An empty CLAUDE.md in the profile opts out.\n", profileName)
	}
}
