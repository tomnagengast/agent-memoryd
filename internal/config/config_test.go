package config

import (
	"path/filepath"
	"testing"
	"time"
)

// Write goes through writeDefaultTo, which builds the on-disk JSON manually.
// This round-trip guards against a Config field being added to Load/MarshalJSON
// but dropped by the writer, which would silently discard user customization.
func TestWriteLoadRoundTrip(t *testing.T) {
	t.Setenv("MEMORYD_HOME", filepath.Join(t.TempDir(), "memoryd"))
	cfg := Default()
	cfg.EmbedderProvider = "ollama"
	cfg.SummarizerTimeout = 7 * time.Minute
	cfg.EmbedderTimeout = 45 * time.Second
	cfg.LockTimeout = 9 * time.Second
	cfg.PollInterval = 25 * time.Second
	cfg.IdleAfter = 3 * time.Minute
	cfg.BackfillInterval = 42 * time.Minute

	if err := Write("", cfg); err != nil {
		t.Fatalf("write config: %v", err)
	}
	got, err := Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	if got.EmbedderProvider != cfg.EmbedderProvider {
		t.Errorf("embedder_provider: got %q, want %q", got.EmbedderProvider, cfg.EmbedderProvider)
	}
	durations := []struct {
		name string
		got  time.Duration
		want time.Duration
	}{
		{"summarizer_timeout", got.SummarizerTimeout, cfg.SummarizerTimeout},
		{"embedder_timeout", got.EmbedderTimeout, cfg.EmbedderTimeout},
		{"lock_timeout", got.LockTimeout, cfg.LockTimeout},
		{"poll_interval", got.PollInterval, cfg.PollInterval},
		{"idle_after", got.IdleAfter, cfg.IdleAfter},
		{"backfill_interval", got.BackfillInterval, cfg.BackfillInterval},
	}
	for _, d := range durations {
		if d.got != d.want {
			t.Errorf("%s: got %s, want %s", d.name, d.got, d.want)
		}
	}
}
