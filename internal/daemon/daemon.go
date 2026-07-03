package daemon

import (
	"context"
	"log/slog"
	"time"

	"github.com/tomnagengast/agent-memoryd/internal/config"
	"github.com/tomnagengast/agent-memoryd/internal/embedder"
	"github.com/tomnagengast/agent-memoryd/internal/ingest"
	"github.com/tomnagengast/agent-memoryd/internal/ingeststate"
	"github.com/tomnagengast/agent-memoryd/internal/memory"
	"github.com/tomnagengast/agent-memoryd/internal/spool"
	"github.com/tomnagengast/agent-memoryd/internal/summarizer"
)

type Daemon struct {
	Config config.Config
	Store  memory.API
	Log    *slog.Logger
}

func (d Daemon) Run(ctx context.Context) error {
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.Config.PollInterval <= 0 {
		d.Config.PollInterval = 10 * time.Second
	}
	if d.Config.BackfillInterval <= 0 {
		d.Config.BackfillInterval = 15 * time.Minute
	}
	if err := d.Once(ctx); err != nil {
		d.Log.Warn("initial daemon pass failed", "error", err)
	}
	d.backfill(ctx)
	ticker := time.NewTicker(d.Config.PollInterval)
	defer ticker.Stop()
	backfillTicker := time.NewTicker(d.Config.BackfillInterval)
	defer backfillTicker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := d.Once(ctx); err != nil {
				d.Log.Warn("daemon pass failed", "error", err)
			}
		case <-backfillTicker.C:
			d.backfill(ctx)
		}
	}
}

// backfill embeds records that are missing vectors, so records added while
// the embedder was unreachable (boot ordering, Ollama restarts) self-heal
// without a manual reindex. Skipped entirely when no embedder is configured,
// since Backfill scans every record to find pending rows.
func (d Daemon) backfill(ctx context.Context) {
	if !d.embedderConfigured() {
		return
	}
	count, err := d.Store.Backfill(ctx)
	if err != nil {
		if d.Log != nil {
			d.Log.Warn("embedding backfill failed", "error", err)
		}
		return
	}
	if count == 0 {
		return
	}
	if d.Log != nil {
		d.Log.Info("backfilled embeddings", "embedded", count)
	}
	if optErr := d.Store.Optimize(ctx); optErr != nil {
		if d.Log != nil {
			d.Log.Warn("daemon: optimize after backfill failed", "error", optErr)
		}
	}
}

func (d Daemon) embedderConfigured() bool {
	return embedder.EffectiveProvider(embedder.ProviderConfig{
		Provider: d.Config.EmbedderProvider,
		Command:  d.Config.EmbedderCommand,
	}) != embedder.ProviderDisabled
}

func (d Daemon) Once(ctx context.Context) (err error) {
	statePath := config.IngestStatePath(d.Config.Root)
	state, err := ingeststate.Load(statePath)
	if err != nil {
		return err
	}
	defer func() {
		if saveErr := state.Save(statePath); err == nil && saveErr != nil {
			err = saveErr
		}
	}()

	agent := summarizer.CommandAgent{
		Command: d.Config.SummarizerCommand,
		Timeout: d.Config.SummarizerTimeout,
	}
	gitEvents, err := spool.ProcessGit(ctx, d.Config.SpoolDir, d.Store, agent, d.Config.MemoryContextLimit, state)
	if err != nil {
		return err
	}
	scanner := ingest.Scanner{
		Roots:              d.Config.TranscriptRoots,
		IdleAfter:          d.Config.IdleAfter,
		NotBefore:          d.transcriptNotBefore(),
		Summarizer:         agent,
		MemoryContextLimit: d.Config.MemoryContextLimit,
		State:              state,
	}
	sessions, err := scanner.Scan(ctx, d.Store)
	if err != nil {
		return err
	}
	if d.Log != nil && (gitEvents > 0 || sessions > 0) {
		d.Log.Info("processed memory inputs", "git_events", gitEvents, "sessions", sessions)
	}

	// Optimize after each pass so that ingested records are FTS-durable across
	// process restarts. This is cheap (~0.4 ms) when nothing changed.
	if optErr := d.Store.Optimize(ctx); optErr != nil {
		if d.Log != nil {
			d.Log.Warn("daemon: optimize after pass failed", "error", optErr)
		}
	}
	return nil
}

func (d Daemon) transcriptNotBefore() time.Time {
	manifest, err := config.LoadManifest(d.Config.Root)
	if err != nil {
		return time.Time{}
	}
	return manifest.CreatedAt
}
