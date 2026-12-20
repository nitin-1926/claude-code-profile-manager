package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A config written before provider presets existed must load and save without
// gaining the new fields, and its profile must not read as a provider profile.
func TestConfigWithoutKeyEnvIsUnchanged(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)
	path := filepath.Join(tmp, ".ccpm", "config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	old := `{"version":"1","default_profile":"work","profiles":{"work":{"name":"work","dir":"/d","auth_method":"api_key","created_at":"a","last_used":"b","env":{"FOO":"bar"}}}}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	p := cfg.Profiles["work"]
	if p.KeyEnv != "" || p.Preset != "" || p.CustomEndpoint() {
		t.Fatalf("old profile read as a provider: %+v", p)
	}
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if s := string(data); strings.Contains(s, "key_env") || strings.Contains(s, "preset") {
		t.Fatalf("save added provider fields to an ordinary profile:\n%s", s)
	}
}

func TestLoadNonExistent(t *testing.T) {
	// Override home to a temp dir so Load() reads from a non-existent path
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp) // Windows

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() should succeed for missing config, got: %v", err)
	}
	if cfg.Version != configVersion {
		t.Errorf("Version = %q, want %q", cfg.Version, configVersion)
	}
	if cfg.Profiles == nil {
		t.Error("Profiles map should be initialized, got nil")
	}
	if len(cfg.Profiles) != 0 {
		t.Errorf("Profiles should be empty, got %d", len(cfg.Profiles))
	}
}

func TestSaveAndLoad(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)

	cfg := &Config{
		Version:        "1",
		DefaultProfile: "test",
		Profiles: map[string]ProfileConfig{
			"test": {
				Name:       "test",
				Dir:        filepath.Join(tmp, ".ccpm", "profiles", "test"),
				AuthMethod: "api_key",
				CreatedAt:  "2026-01-01T00:00:00Z",
				LastUsed:   "2026-01-01T00:00:00Z",
			},
		},
	}

	if err := Save(cfg); err != nil {
		t.Fatalf("Save() error: %v", err)
	}

	loaded, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	if loaded.DefaultProfile != "test" {
		t.Errorf("DefaultProfile = %q, want %q", loaded.DefaultProfile, "test")
	}
	if len(loaded.Profiles) != 1 {
		t.Fatalf("Profiles count = %d, want 1", len(loaded.Profiles))
	}

	p := loaded.Profiles["test"]
	if p.AuthMethod != "api_key" {
		t.Errorf("AuthMethod = %q, want %q", p.AuthMethod, "api_key")
	}
	if p.Dir != cfg.Profiles["test"].Dir {
		t.Errorf("Dir = %q, want %q", p.Dir, cfg.Profiles["test"].Dir)
	}
}

func TestSaveAtomicWrite(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)

	cfg := &Config{Version: "1", Profiles: map[string]ProfileConfig{}}
	if err := Save(cfg); err != nil {
		t.Fatalf("Save() error: %v", err)
	}

	// Verify no .tmp file left behind
	configDir := filepath.Join(tmp, ".ccpm")
	entries, _ := os.ReadDir(configDir)
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".tmp" {
			t.Errorf("Temp file left behind: %s", e.Name())
		}
	}
}

func TestLoadCorruptedJSON(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)

	// Write corrupt JSON
	configDir := filepath.Join(tmp, ".ccpm")
	os.MkdirAll(configDir, 0755)
	os.WriteFile(filepath.Join(configDir, "config.json"), []byte("{invalid"), 0644)

	_, err := Load()
	if err == nil {
		t.Fatal("Load() should fail on corrupted JSON")
	}
}

func TestAddProfile(t *testing.T) {
	cfg := &Config{Version: "1", Profiles: map[string]ProfileConfig{}}
	cfg.AddProfile("work", "/home/user/.ccpm/profiles/work", "oauth")

	p, ok := cfg.Profiles["work"]
	if !ok {
		t.Fatal("Profile 'work' not found after AddProfile")
	}
	if p.AuthMethod != "oauth" {
		t.Errorf("AuthMethod = %q, want %q", p.AuthMethod, "oauth")
	}
	if p.CreatedAt == "" {
		t.Error("CreatedAt should be set")
	}
}

func TestRemoveProfile(t *testing.T) {
	cfg := &Config{
		Version:        "1",
		DefaultProfile: "work",
		Profiles: map[string]ProfileConfig{
			"work": {Name: "work"},
		},
	}

	cfg.RemoveProfile("work")

	if _, ok := cfg.Profiles["work"]; ok {
		t.Error("Profile should be removed")
	}
	if cfg.DefaultProfile != "" {
		t.Errorf("DefaultProfile should be cleared when default is removed, got %q", cfg.DefaultProfile)
	}
}

func TestUpdateLastUsed(t *testing.T) {
	cfg := &Config{
		Version: "1",
		Profiles: map[string]ProfileConfig{
			"test": {Name: "test", LastUsed: "2020-01-01T00:00:00Z"},
		},
	}

	cfg.UpdateLastUsed("test")

	p := cfg.Profiles["test"]
	if p.LastUsed == "2020-01-01T00:00:00Z" {
		t.Error("LastUsed should be updated")
	}
}

func TestEnsureDirs(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)

	if err := EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs() error: %v", err)
	}

	for _, sub := range []string{"", "profiles", "vault", "share", "share/skills", "share/mcp", "share/settings"} {
		dir := filepath.Join(tmp, ".ccpm", sub)
		info, err := os.Stat(dir)
		if err != nil {
			t.Errorf("Directory %q should exist: %v", dir, err)
			continue
		}
		if !info.IsDir() {
			t.Errorf("%q should be a directory", dir)
		}
	}
}

func TestProfileNames(t *testing.T) {
	cfg := &Config{
		Version: "1",
		Profiles: map[string]ProfileConfig{
			"work":     {Name: "work"},
			"personal": {Name: "personal"},
		},
	}

	names := ProfileNames(cfg)
	if len(names) != 2 {
		t.Fatalf("expected 2 names, got %d", len(names))
	}

	found := make(map[string]bool)
	for _, n := range names {
		found[n] = true
	}
	if !found["work"] || !found["personal"] {
		t.Errorf("expected work and personal, got %v", names)
	}
}

func TestConfigJSONSerialization(t *testing.T) {
	cfg := &Config{
		Version:        "1",
		DefaultProfile: "",
		Profiles:       map[string]ProfileConfig{},
	}

	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("Marshal error: %v", err)
	}

	// Verify fields are present in JSON (not omitted)
	var raw map[string]interface{}
	json.Unmarshal(data, &raw)

	if _, ok := raw["version"]; !ok {
		t.Error("JSON should contain 'version' field")
	}
	if _, ok := raw["profiles"]; !ok {
		t.Error("JSON should contain 'profiles' field")
	}
}

// v08Config is config.json as ccpm 0.8.2 declares it (git show
// v0.8.2:ccpm/internal/config/config.go): no key_env, no preset. Every `ccpm
// run` of that binary loads into this shape and saves it back.
type v08Config struct {
	Version        string `json:"version"`
	DefaultProfile string `json:"default_profile"`
	Profiles       map[string]struct {
		Name       string            `json:"name"`
		Dir        string            `json:"dir"`
		AuthMethod string            `json:"auth_method"`
		CreatedAt  string            `json:"created_at"`
		LastUsed   string            `json:"last_used"`
		Env        map[string]string `json:"env,omitempty"`
		StatusLine *StatusLineLayout `json:"statusline,omitempty"`
	} `json:"profiles"`
	Settings Settings `json:"settings,omitempty"`
}

// providerSandbox saves a config holding one provider profile and one ordinary
// profile under a temp HOME and returns config.json's path.
func providerSandbox(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)
	cfg := &Config{Version: "1", DefaultProfile: "work", Profiles: map[string]ProfileConfig{
		"router": {Name: "router", Dir: filepath.Join(tmp, "router"), AuthMethod: "api_key", CreatedAt: "2026-12-01T09:00:00Z",
			Env: map[string]string{"ANTHROPIC_BASE_URL": "https://openrouter.ai/api"}, KeyEnv: "ANTHROPIC_AUTH_TOKEN", Preset: "openrouter"},
		"work": {Name: "work", Dir: filepath.Join(tmp, "work"), AuthMethod: "oauth", CreatedAt: "2026-11-02T10:00:00Z"},
	}}
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(tmp, ".ccpm", "config.json")
}

// An older ccpm rewrites config.json without key_env and preset. Load must put
// them back, or the provider profile launches as a plain API-key profile and
// host credentials are no longer stripped from it.
func TestProviderIdentitySurvivesOldWriter(t *testing.T) {
	path := providerSandbox(t)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var old v08Config
	if err := json.Unmarshal(data, &old); err != nil {
		t.Fatal(err)
	}
	if data, err = json.MarshalIndent(old, "", "  "); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "key_env") {
		t.Fatalf("0.8 writer kept key_env:\n%s", data)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if p := cfg.Profiles["router"]; p.KeyEnv != "ANTHROPIC_AUTH_TOKEN" || p.Preset != "openrouter" {
		t.Errorf("router lost its provider identity: %+v", p)
	}
	if p := cfg.Profiles["work"]; p.KeyEnv != "" || p.Preset != "" {
		t.Errorf("ordinary profile read as a provider: %+v", p)
	}
}

// A new binary that clears a profile's provider identity leaves config.json
// looking exactly like an old writer's, so the sidecar must forget it too.
func TestClearedProviderIdentityStaysCleared(t *testing.T) {
	path := providerSandbox(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	p := cfg.Profiles["router"]
	p.KeyEnv, p.Preset = "", ""
	cfg.Profiles["router"] = p
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	if cfg, err = Load(); err != nil {
		t.Fatal(err)
	}
	if p := cfg.Profiles["router"]; p.KeyEnv != "" || p.Preset != "" {
		t.Errorf("cleared provider identity came back: %+v", p)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), "providers.json")); !os.IsNotExist(err) {
		t.Errorf("sidecar kept with no provider profile left: %v", err)
	}
}

// A sidecar entry for a profile config.json does not have (removed by an older
// ccpm, say) must not bring the profile back.
func TestProviderSidecarIgnoresUnknownProfile(t *testing.T) {
	path := providerSandbox(t)
	sidecar := filepath.Join(filepath.Dir(path), "providers.json")
	if err := os.WriteFile(sidecar, []byte(`{"ghost":{"key_env":"ANTHROPIC_AUTH_TOKEN","preset":"openrouter"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg.Profiles["ghost"]; ok || len(cfg.Profiles) != 2 {
		t.Errorf("profiles = %v", ProfileNames(cfg))
	}
}

// An older ccpm that removes the provider profile and adds an ordinary one
// under the same name leaves a sidecar entry that is not about this profile.
func TestProviderSidecarSkipsRecreatedProfile(t *testing.T) {
	path := providerSandbox(t)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var old v08Config
	if err := json.Unmarshal(data, &old); err != nil {
		t.Fatal(err)
	}
	re := old.Profiles["router"]
	re.AuthMethod, re.Env, re.CreatedAt = "oauth", nil, "2026-12-20T18:00:00Z"
	old.Profiles["router"] = re
	if data, err = json.MarshalIndent(old, "", "  "); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if p := cfg.Profiles["router"]; p.KeyEnv != "" || p.Preset != "" {
		t.Errorf("recreated profile inherited the old provider identity: %+v", p)
	}
}

// The sidecar only repairs; a missing or corrupt one must never stop a load.
func TestProviderSidecarMissingOrCorrupt(t *testing.T) {
	path := providerSandbox(t)
	sidecar := filepath.Join(filepath.Dir(path), "providers.json")
	for name, write := range map[string]func() error{
		"corrupt": func() error { return os.WriteFile(sidecar, []byte("{not json"), 0o600) },
		"missing": func() error { return os.Remove(sidecar) },
	} {
		if err := write(); err != nil {
			t.Fatal(err)
		}
		cfg, err := Load()
		if err != nil {
			t.Errorf("%s sidecar: %v", name, err)
			continue
		}
		// config.json was written by a new binary, so it still has its own key_env.
		if p := cfg.Profiles["router"]; p.KeyEnv != "ANTHROPIC_AUTH_TOKEN" {
			t.Errorf("%s sidecar: router = %+v", name, p)
		}
	}
}
