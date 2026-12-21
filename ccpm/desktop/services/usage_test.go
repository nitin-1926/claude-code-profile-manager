//go:build darwin

package services

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nitin-1926/claude-code-profile-manager/ccpm/internal/usage"
)

// The Usage tab loads blocks apart from Usage, so each block has to say its own
// cost is unknown. Borrowing Usage.CostUnknown showed $0.00 for a custom-endpoint
// profile until Usage loaded, and for good if it failed. The check reads the JSON
// the frontend gets, where the flag must sit beside the block's own fields.
func TestBlocksCarryCostUnknownOnCustomEndpoint(t *testing.T) {
	name := syntheticProfile(t)
	// Blocks only cover recent activity.
	proj := filepath.Join(profileDir(name), "projects", usage.EncodeCwd("/repo"))
	if err := os.MkdirAll(proj, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	line := asstLine(t, "a1", "", "sess", "msg_a1", "hi", now, false)
	if err := os.WriteFile(filepath.Join(proj, "sess.jsonl"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}

	blocks := func() []map[string]any {
		t.Helper()
		bs, err := NewUsage().Blocks(name)
		if err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(bs)
		if err != nil {
			t.Fatal(err)
		}
		var got []map[string]any
		if err := json.Unmarshal(b, &got); err != nil {
			t.Fatal(err)
		}
		if len(got) == 0 {
			t.Fatal("no blocks: the fixture's recent line was not read")
		}
		return got
	}

	for _, b := range blocks() {
		if b["costUnknown"] != false || b["isActive"] != true {
			t.Fatalf("Anthropic profile block: %v", b)
		}
	}
	setBaseURL(t, name)
	for _, b := range blocks() {
		if b["costUnknown"] != true || b["cost"] != 0.0 {
			t.Errorf("custom endpoint block: %v", b)
		}
	}
}
