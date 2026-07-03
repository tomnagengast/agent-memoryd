package daemon

import (
	"context"
	"errors"
	"testing"

	"github.com/tomnagengast/agent-memoryd/internal/config"
	"github.com/tomnagengast/agent-memoryd/internal/memory"
)

// fakeStore implements memory.API and records Backfill/Optimize calls.
type fakeStore struct {
	backfillCalls int
	backfillCount int
	backfillErr   error
	optimizeCalls int
}

func (f *fakeStore) Add(context.Context, memory.AddRequest) (memory.Record, error) {
	return memory.Record{}, nil
}

func (f *fakeStore) Get(context.Context, string) (memory.Record, error) {
	return memory.Record{}, nil
}

func (f *fakeStore) Search(context.Context, memory.SearchRequest) ([]memory.SearchResult, error) {
	return nil, nil
}

func (f *fakeStore) Forget(context.Context, string) error { return nil }

func (f *fakeStore) List(context.Context) ([]memory.Record, error) { return nil, nil }

func (f *fakeStore) Status(context.Context) (memory.Status, error) { return memory.Status{}, nil }

func (f *fakeStore) Backfill(context.Context) (int, error) {
	f.backfillCalls++
	return f.backfillCount, f.backfillErr
}

func (f *fakeStore) Optimize(context.Context) error {
	f.optimizeCalls++
	return nil
}

func (f *fakeStore) Close() error { return nil }

func TestBackfillSkippedWhenEmbedderDisabled(t *testing.T) {
	store := &fakeStore{backfillCount: 3}
	d := Daemon{
		Config: config.Config{EmbedderProvider: "disabled"},
		Store:  store,
	}
	d.backfill(context.Background())
	if store.backfillCalls != 0 {
		t.Fatalf("expected no backfill calls with disabled embedder, got %d", store.backfillCalls)
	}
}

func TestBackfillRunsWhenEmbedderConfigured(t *testing.T) {
	store := &fakeStore{backfillCount: 3}
	d := Daemon{
		Config: config.Config{EmbedderProvider: "ollama"},
		Store:  store,
	}
	d.backfill(context.Background())
	if store.backfillCalls != 1 {
		t.Fatalf("expected 1 backfill call, got %d", store.backfillCalls)
	}
	if store.optimizeCalls != 1 {
		t.Fatalf("expected optimize after productive backfill, got %d calls", store.optimizeCalls)
	}
}

func TestBackfillRunsWithCommandEmbedder(t *testing.T) {
	store := &fakeStore{}
	d := Daemon{
		Config: config.Config{EmbedderCommand: []string{"my-embedder"}},
		Store:  store,
	}
	d.backfill(context.Background())
	if store.backfillCalls != 1 {
		t.Fatalf("expected 1 backfill call with command embedder, got %d", store.backfillCalls)
	}
}

func TestBackfillSkipsOptimizeWhenNothingEmbedded(t *testing.T) {
	store := &fakeStore{backfillCount: 0}
	d := Daemon{
		Config: config.Config{EmbedderProvider: "ollama"},
		Store:  store,
	}
	d.backfill(context.Background())
	if store.optimizeCalls != 0 {
		t.Fatalf("expected no optimize when nothing embedded, got %d calls", store.optimizeCalls)
	}
}

func TestBackfillErrorSkipsOptimize(t *testing.T) {
	store := &fakeStore{backfillCount: 3, backfillErr: errors.New("embedder offline")}
	d := Daemon{
		Config: config.Config{EmbedderProvider: "ollama"},
		Store:  store,
	}
	d.backfill(context.Background())
	if store.backfillCalls != 1 {
		t.Fatalf("expected 1 backfill call, got %d", store.backfillCalls)
	}
	if store.optimizeCalls != 0 {
		t.Fatalf("expected no optimize after failed backfill, got %d calls", store.optimizeCalls)
	}
}
