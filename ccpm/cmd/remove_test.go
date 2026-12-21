package cmd

import (
	"bytes"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fatih/color"

	"github.com/nitin-1926/claude-code-profile-manager/ccpm/internal/profile"
)

// An add or import-bundle killed between creating the profile dir and saving
// config leaves the dir with no config entry. `ccpm remove` must clean it up
// under the usual confirmation rules, with everything else an interrupted
// add may have written under the name.
func TestRemove_UnregisteredProfileDir(t *testing.T) {
	lc := lifecycleSandbox(t)
	dir, err := profile.Create("half")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "settings.json"), `{"model":"opus"}`)
	writeFragments(t, "half")
	if err := lc.store.SetAPIKey("half", "sk-ant-half"); err != nil {
		t.Fatal(err)
	}
	lc.oauth[dir] = `{"claudeAiOauth":{"accessToken":"half-login"}}`

	if err := runRemove(removeCmd, []string{"half"}); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("non-TTY remove without --force: error = %v, want the confirmation refusal", err)
	}
	if !exists(dir) {
		t.Fatal("unregistered dir deleted without confirmation")
	}

	forceRemove = true
	// The success line is colored, and color writes to color.Output.
	var out bytes.Buffer
	oldOutput := color.Output
	color.Output = &out
	t.Cleanup(func() { color.Output = oldOutput })
	if err := runRemove(removeCmd, []string{"half"}); err != nil {
		t.Fatalf("remove --force of an unregistered dir: %v", err)
	}
	if exists(dir) {
		t.Fatalf("unregistered profile dir %s survived remove", dir)
	}
	if !strings.Contains(out.String(), "unregistered") {
		t.Errorf("remove did not say the dir was unregistered:\n%s", out.String())
	}
	for _, f := range fragmentFiles("half") {
		if exists(f) {
			t.Errorf("fragment %s survived remove", f)
		}
	}
	if _, err := lc.store.GetAPIKey("half"); err == nil {
		t.Error("API key stored under the name survived remove")
	}
	if !slices.Contains(lc.oauthDeleted, dir) {
		t.Errorf("OAuth keychain entry for %s not deleted: %v", dir, lc.oauthDeleted)
	}
}

// Falling back to the disk must never reach a dir that is not an
// unregistered profile: a case-insensitive volume maps "OLD" onto registered
// "old", and a name is a path under ~/.ccpm/profiles.
func TestRemove_UnregisteredFallbackSparesOtherDirs(t *testing.T) {
	lc := lifecycleSandbox(t)
	oldDir := lc.addProfile(t, "old", "oauth")
	forceRemove = true
	for _, name := range []string{"OLD", "..", "../share"} {
		if err := runRemove(removeCmd, []string{name}); err == nil || !strings.Contains(err.Error(), "not found") {
			t.Errorf("remove %q: error = %v, want not found", name, err)
		}
	}
	for _, dir := range []string{oldDir, filepath.Join(lc.home, ".ccpm", "share")} {
		if !exists(dir) {
			t.Errorf("%s deleted", dir)
		}
	}
}

// add and import-bundle hitting such a dir must say how to clear it.
func TestCreateOverUnregisteredDirNamesRemove(t *testing.T) {
	lc := lifecycleSandbox(t)
	if _, err := profile.Create("half"); err != nil {
		t.Fatal(err)
	}
	hint := "run `ccpm remove half`"
	if err := runAdd(addCmd, []string{"half"}); err == nil || !strings.Contains(err.Error(), hint) {
		t.Errorf("add: error = %v, want it to name %q", err, hint)
	}
	bundle := filepath.Join(lc.home, "half.ccpm.tar.gz")
	writeBundle(t, bundle, map[string]string{"settings.json": `{"model":"opus"}`})
	setFlag(t, importBundleCmd, "profile", "half")
	if err := runImportBundle(importBundleCmd, []string{bundle}); err == nil || !strings.Contains(err.Error(), hint) {
		t.Errorf("import-bundle: error = %v, want it to name %q", err, hint)
	}
}
