//go:build darwin

package services

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// syntheticProfile points $HOME at a scratch directory containing exactly one
// registered, empty profile, and returns its name.
//
// The DTO-shape guards below used to read the machine's real ~/.ccpm and skip
// when it had no profiles — so on a clean CI runner 12 of the package's tests
// skipped, including the nil-slice guard itself. The invariant they protect
// (a nil slice marshals to null and blanks the frontend) is exactly the kind
// that regresses unnoticed, and it was being checked only on the maintainer's
// laptop.
//
// An empty profile is also the stronger fixture for this: every list really is
// empty, so any path that forgets to initialise a slice returns nil rather than
// being accidentally covered by real data.
func syntheticProfile(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // os.UserHomeDir reads this on Windows

	const name = "synthetic"
	dir := filepath.Join(home, ".ccpm", "profiles", name)
	if err := os.MkdirAll(filepath.Join(dir, "projects"), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := map[string]any{
		"version":         "1",
		"default_profile": name,
		"profiles": map[string]any{
			name: map[string]any{
				"name": name, "dir": dir, "auth_method": "oauth",
				"created_at": "2026-01-01T00:00:00Z", "last_used": "2026-01-01T00:00:00Z",
			},
		},
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".ccpm", "config.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	// Confirm the fixture is actually visible through the same path the
	// services use, rather than trusting the layout.
	ps, err := NewProfiles().List()
	if err != nil || len(ps) != 1 || ps[0].Name != name {
		t.Fatalf("synthetic profile not registered: %v %+v", err, ps)
	}
	return name
}

// assertNoNullArrays fails if any of the named JSON array fields serialized to
// null. Go nil slices marshal to null, which makes the frontend's .length/.map
// throw and blank the window — this is the regression guard for that bug.
func assertNoNullArrays(t *testing.T, v interface{}, fields ...string) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	s := string(b)
	for _, f := range fields {
		if strings.Contains(s, `"`+f+`":null`) {
			t.Errorf("field %q serialized to null (nil slice) — frontend would crash. JSON: %s", f, s)
		}
	}
}

func TestDetailsNoNullArrays(t *testing.T) {
	name := syntheticProfile(t)
	// The MCP list comes from the CLI; a failed listing is now an error, so
	// pin it to an empty one rather than depending on a ccpm being installed.
	fakeCCPM(t, `echo '[]'`)
	d, err := NewDetails().Get(name)
	if err != nil {
		t.Fatalf("Details.Get: %v", err)
	}
	assertNoNullArrays(t, d, "plugins", "env", "mcp", "allow", "ask", "deny")
	if d.Permissions.Allow == nil || d.Permissions.Ask == nil || d.Permissions.Deny == nil {
		t.Error("permission buckets must be non-nil slices")
	}
	if d.Plugins == nil || d.Env == nil || d.Mcp == nil {
		t.Error("plugins/env/mcp must be non-nil slices")
	}
}

// The import trust preview maps both lists; a CLI that prints null for one,
// or fails outright, must still hand the frontend arrays.
func TestBundlePreviewNoNullArrays(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	fakeCCPM(t, `echo '{"name":"x","runnables":null,"placeholders":null}'`)
	p, err := NewMutate().PreviewBundle("/tmp/x.ccpm.tar.gz")
	if err != nil {
		t.Fatalf("PreviewBundle: %v", err)
	}
	assertNoNullArrays(t, p, "runnables", "placeholders")

	fakeCCPM(t, `echo 'Error: reading gzip: invalid header' >&2; exit 1`)
	p, err = NewMutate().PreviewBundle("/tmp/x.ccpm.tar.gz")
	if err == nil || !strings.Contains(err.Error(), "invalid header") {
		t.Errorf("PreviewBundle on a CLI failure: error = %v, want the CLI's message", err)
	}
	assertNoNullArrays(t, p, "runnables", "placeholders")
}

func TestUsageNoNullArrays(t *testing.T) {
	name := syntheticProfile(t)
	for _, win := range []string{"all", "7d", "30d"} {
		u, err := NewUsage().Get(name, win)
		if err != nil {
			t.Fatalf("Usage.Get(%s): %v", win, err)
		}
		assertNoNullArrays(t, u, "byDay", "byModel", "byProject", "sessions")
	}
}

func TestPresetsNoNullArrays(t *testing.T) {
	got := NewProfiles().Presets()
	assertNoNullArrays(t, map[string]any{"presets": got}, "presets")
	if len(got) == 0 {
		t.Fatal("no presets offered")
	}
	for _, p := range got {
		if p.ID == "" || p.Label == "" || p.SourceURL == "" {
			t.Errorf("incomplete preset: %+v", p)
		}
	}
}

func TestLimitsNoNullArrays(t *testing.T) {
	name := syntheticProfile(t)
	l, err := NewLimits().Get(name)
	if err != nil {
		t.Fatalf("Limits.Get: %v", err)
	}
	assertNoNullArrays(t, l, "windows")

	all, err := NewLimits().All()
	if err != nil {
		t.Fatalf("Limits.All: %v", err)
	}
	for _, p := range all {
		assertNoNullArrays(t, p, "windows")
	}
}

func TestCascadeNoNullArrays(t *testing.T) {
	name := syntheticProfile(t)
	c, err := NewCascade().Get(name)
	if err != nil {
		t.Fatalf("Cascade.Get: %v", err)
	}
	assertNoNullArrays(t, c, "assets", "settings")
}

func TestCompareNoNullArrays(t *testing.T) {
	name := syntheticProfile(t)
	c, err := NewCompare().Compare(name, name)
	if err != nil {
		t.Fatalf("Compare: %v", err)
	}
	assertNoNullArrays(t, c, "categories", "rows")
	if len(c.Categories) == 0 {
		t.Error("Compare of a known profile returned no categories")
	}
}

func TestSettingsReturnsSlice(t *testing.T) {
	name := syntheticProfile(t)
	s, err := NewSettings().Get(name)
	if err != nil {
		t.Fatalf("Settings.Get: %v", err)
	}
	if s == nil {
		t.Error("Settings.Get must return a non-nil slice")
	}
	b, _ := json.Marshal(s)
	if string(b) == "null" {
		t.Error("Settings.Get serialized to null")
	}
}

// TestUnknownProfileSafe ensures services return safe empty values (not nil
// slices, not errors) for a profile that doesn't exist.
func TestUnknownProfileSafe(t *testing.T) {
	const ghost = "definitely-not-a-real-profile-xyz"
	d, err := NewDetails().Get(ghost)
	if err != nil {
		t.Fatalf("Details.Get(ghost): %v", err)
	}
	assertNoNullArrays(t, d, "plugins", "env", "mcp", "allow", "ask", "deny")

	c, err := NewCascade().Get(ghost)
	if err != nil {
		t.Fatalf("Cascade.Get(ghost): %v", err)
	}
	assertNoNullArrays(t, c, "assets", "settings")

	cmp, err := NewCompare().Compare(ghost, ghost)
	if err != nil {
		t.Fatalf("Compare(ghost): %v", err)
	}
	assertNoNullArrays(t, cmp, "categories")
	if cmp.Message == "" {
		t.Error("Compare(ghost) must say why nothing was compared")
	}

	u, err := NewUsage().Get(ghost, "all")
	if err != nil {
		t.Fatalf("Usage.Get(ghost): %v", err)
	}
	_ = u

	h := NewHistory()
	rows, err := h.Sessions(ghost)
	if err != nil {
		t.Fatalf("History.Sessions(ghost): %v", err)
	}
	if rows == nil {
		t.Error("History.Sessions must return a non-nil slice")
	}
	// An unknown profile is an error now, not an empty success — but the point
	// of this file is that the DTO returned ALONGSIDE an error is still safe to
	// marshal, since Wails sends both.
	page, _ := h.Transcript(ghost, "any", "", 0, 10)
	if page.Turns == nil {
		t.Error("History.Transcript must return a non-nil Turns slice even when it errors")
	}
	res, err := h.Search(ghost, "q", "tok", false)
	if err != nil {
		t.Fatalf("History.Search(ghost): %v", err)
	}
	if res.Hits == nil {
		t.Error("History.Search must return a non-nil Hits slice")
	}

	sl := NewStatusLine().Get(ghost)
	assertNoNullArrays(t, sl, "segments", "row1", "row2", "off")
	if sl.HasOverride {
		t.Error("a profile that does not exist cannot have a status line override")
	}
}

func TestTerminalNoNullArrays(t *testing.T) {
	b, err := json.Marshal(NewTerminal().List())
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "[]" {
		t.Errorf("an empty session list marshalled to %s, want []", b)
	}
}

func TestStatusLineNoNullArrays(t *testing.T) {
	for _, name := range []string{syntheticProfile(t), ""} {
		c := NewStatusLine().Get(name)
		// row1/row2/off appear inside both Layout and Global, so naming them
		// once covers both nested objects.
		assertNoNullArrays(t, c, "segments", "row1", "row2", "off")
		if len(c.Segments) == 0 {
			t.Errorf("StatusLine.Get(%q) returned no segments — the Settings section would render empty", name)
		}
		for _, s := range c.Segments {
			if s.Label == "" {
				t.Errorf("segment %q has no label", s.Key)
			}
		}
		// Every catalog segment must be placed exactly once, in each layout.
		// A segment in none would be invisible in the UI with no way to switch
		// it back on; one in two would render twice.
		for _, b := range []StatusLineBuckets{c.Layout, c.Global} {
			placed := map[string]int{}
			for _, bucket := range [][]string{b.Row1, b.Row2, b.Off} {
				for _, k := range bucket {
					placed[k]++
				}
			}
			for _, s := range c.Segments {
				if placed[s.Key] != 1 {
					t.Errorf("StatusLine.Get(%q): segment %q placed %d times, want exactly 1", name, s.Key, placed[s.Key])
				}
			}
			if len(placed) != len(c.Segments) {
				t.Errorf("StatusLine.Get(%q): layout names %d keys, catalog has %d", name, len(placed), len(c.Segments))
			}
		}
	}
}
