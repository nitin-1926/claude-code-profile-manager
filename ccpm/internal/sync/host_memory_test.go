package sync

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureHostMemoryImport(t *testing.T) {
	setup := func(t *testing.T, hostMemory bool) string {
		t.Helper()
		tmp := t.TempDir()
		t.Setenv("HOME", tmp)
		t.Setenv("USERPROFILE", tmp)
		if hostMemory {
			if err := os.MkdirAll(filepath.Join(tmp, ".claude"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(tmp, ".claude", "CLAUDE.md"), []byte("host rules\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		profile := filepath.Join(tmp, ".ccpm", "profiles", "work")
		if err := os.MkdirAll(profile, 0o700); err != nil {
			t.Fatal(err)
		}
		return profile
	}
	read := func(t *testing.T, p string) string {
		t.Helper()
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	t.Run("writes the import once", func(t *testing.T) {
		profile := setup(t, true)
		for i, want := range []bool{true, false} {
			wrote, err := ensureHostMemoryImport(profile)
			if err != nil || wrote != want {
				t.Fatalf("call %d: wrote=%v err=%v, want wrote=%v", i, wrote, err, want)
			}
		}
		if got := read(t, filepath.Join(profile, "CLAUDE.md")); got != hostMemoryImport {
			t.Errorf("CLAUDE.md = %q, want %q", got, hostMemoryImport)
		}
	})

	t.Run("leaves the profile's own file alone", func(t *testing.T) {
		profile := setup(t, true)
		for _, own := range []string{"profile rules\n", ""} {
			p := filepath.Join(profile, "CLAUDE.md")
			if err := os.WriteFile(p, []byte(own), 0o600); err != nil {
				t.Fatal(err)
			}
			if wrote, err := ensureHostMemoryImport(profile); err != nil || wrote {
				t.Fatalf("wrote=%v err=%v over an existing %q", wrote, err, own)
			}
			if got := read(t, p); got != own {
				t.Errorf("CLAUDE.md = %q, want it untouched as %q", got, own)
			}
		}
	})

	t.Run("nothing to import", func(t *testing.T) {
		profile := setup(t, false)
		if wrote, err := ensureHostMemoryImport(profile); err != nil || wrote {
			t.Fatalf("wrote=%v err=%v with no host CLAUDE.md", wrote, err)
		}
		if _, err := os.Lstat(filepath.Join(profile, "CLAUDE.md")); !os.IsNotExist(err) {
			t.Errorf("a CLAUDE.md appeared with nothing to import: %v", err)
		}
	})

	t.Run("does not write through a dangling symlink", func(t *testing.T) {
		profile := setup(t, true)
		target := filepath.Join(t.TempDir(), "elsewhere.md")
		if err := os.Symlink(target, filepath.Join(profile, "CLAUDE.md")); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		if wrote, err := ensureHostMemoryImport(profile); err != nil || wrote {
			t.Fatalf("wrote=%v err=%v through a symlink", wrote, err)
		}
		if _, err := os.Stat(target); !os.IsNotExist(err) {
			t.Errorf("the symlink target was created: %v", err)
		}
	})

	// Both cascade entry points honour the same switch as host adoption.
	t.Run("follows the adoption switch", func(t *testing.T) {
		for _, skip := range []bool{true, false} {
			profile := setup(t, true)
			if err := EnsureHostAdoption(profile, "work", skip); err != nil {
				t.Fatal(err)
			}
			_, err := os.Stat(filepath.Join(profile, "CLAUDE.md"))
			if exists := err == nil; exists == skip {
				t.Errorf("EnsureHostAdoption(skip=%v): CLAUDE.md exists=%v", skip, exists)
			}

			profile = setup(t, true)
			if err := ApplyGlobalsWithOptions(profile, "work", Options{SkipHostAdoption: skip, QuietAdoption: true}); err != nil {
				t.Fatal(err)
			}
			_, err = os.Stat(filepath.Join(profile, "CLAUDE.md"))
			if exists := err == nil; exists == skip {
				t.Errorf("ApplyGlobalsWithOptions(skip=%v): CLAUDE.md exists=%v", skip, exists)
			}
		}
	})
}
