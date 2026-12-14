package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestLegacyUpstreamStatsAreSeparatedOnUpgrade(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	legacy := persistedState{
		Counters: counters{
			UpstreamRequests: 136,
			UpstreamOK:       129,
			UpstreamFailed:   6,
		},
		RecentRequests: []recentRequest{},
	}
	body, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}

	state, err := openState(path)
	if err != nil {
		t.Fatal(err)
	}
	defer state.close()
	snapshot := state.snapshot()

	if snapshot.StatsVersion != currentStatsVersion {
		t.Fatalf("statsVersion = %d", snapshot.StatsVersion)
	}
	if snapshot.Counters.UpstreamRequests != 0 || snapshot.Counters.UpstreamOK != 0 ||
		snapshot.Counters.UpstreamNotFound != 0 || snapshot.Counters.UpstreamFailed != 0 {
		t.Fatalf("upstream counters must restart for the new taxonomy: %#v", snapshot.Counters)
	}
	if snapshot.LegacyUpstream == nil || snapshot.LegacyUpstream.Requests != 136 ||
		snapshot.LegacyUpstream.OK != 129 || snapshot.LegacyUpstream.Failed != 6 {
		t.Fatalf("legacy counters = %#v", snapshot.LegacyUpstream)
	}
}
