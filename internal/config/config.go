package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Config struct {
	Root               string        `json:"root"`
	StorePath          string        `json:"store_path"`
	ZvecPath           string        `json:"zvec_path"`
	SpoolDir           string        `json:"spool_dir"`
	TranscriptRoots    []string      `json:"transcript_roots"`
	SummarizerCommand  []string      `json:"summarizer_command"`
	SummarizerTimeout  time.Duration `json:"summarizer_timeout"`
	EmbedderProvider   string        `json:"embedder_provider"`
	EmbedderModel      string        `json:"embedder_model"`
	EmbedderURL        string        `json:"embedder_url"`
	EmbedderCommand    []string      `json:"embedder_command"`
	EmbedderTimeout    time.Duration `json:"embedder_timeout"`
	EmbeddingDim       int           `json:"embedding_dim"`
	SearchFTSWeight    float64       `json:"search_fts_weight"`
	SearchVectorWeight float64       `json:"search_vector_weight"`
	LockTimeout        time.Duration `json:"lock_timeout"`
	MemoryContextLimit int           `json:"memory_context_limit"`
	PollInterval       time.Duration `json:"poll_interval"`
	IdleAfter          time.Duration `json:"idle_after"`
	BackfillInterval   time.Duration `json:"backfill_interval"`
}

func (c Config) MarshalJSON() ([]byte, error) {
	type diskConfig struct {
		Root               string   `json:"root"`
		StorePath          string   `json:"store_path"`
		ZvecPath           string   `json:"zvec_path"`
		SpoolDir           string   `json:"spool_dir"`
		TranscriptRoots    []string `json:"transcript_roots"`
		SummarizerCommand  []string `json:"summarizer_command"`
		SummarizerTimeout  string   `json:"summarizer_timeout"`
		EmbedderProvider   string   `json:"embedder_provider"`
		EmbedderModel      string   `json:"embedder_model"`
		EmbedderURL        string   `json:"embedder_url"`
		EmbedderCommand    []string `json:"embedder_command"`
		EmbedderTimeout    string   `json:"embedder_timeout"`
		EmbeddingDim       int      `json:"embedding_dim"`
		SearchFTSWeight    float64  `json:"search_fts_weight"`
		SearchVectorWeight float64  `json:"search_vector_weight"`
		LockTimeout        string   `json:"lock_timeout"`
		MemoryContextLimit int      `json:"memory_context_limit"`
		PollInterval       string   `json:"poll_interval"`
		IdleAfter          string   `json:"idle_after"`
		BackfillInterval   string   `json:"backfill_interval"`
	}
	return json.Marshal(diskConfig{
		Root:               c.Root,
		StorePath:          c.StorePath,
		ZvecPath:           c.ZvecPath,
		SpoolDir:           c.SpoolDir,
		TranscriptRoots:    c.TranscriptRoots,
		SummarizerCommand:  c.SummarizerCommand,
		SummarizerTimeout:  c.SummarizerTimeout.String(),
		EmbedderProvider:   c.EmbedderProvider,
		EmbedderModel:      c.EmbedderModel,
		EmbedderURL:        c.EmbedderURL,
		EmbedderCommand:    c.EmbedderCommand,
		EmbedderTimeout:    c.EmbedderTimeout.String(),
		EmbeddingDim:       c.EmbeddingDim,
		SearchFTSWeight:    c.SearchFTSWeight,
		SearchVectorWeight: c.SearchVectorWeight,
		LockTimeout:        c.LockTimeout.String(),
		MemoryContextLimit: c.MemoryContextLimit,
		PollInterval:       c.PollInterval.String(),
		IdleAfter:          c.IdleAfter.String(),
		BackfillInterval:   c.BackfillInterval.String(),
	})
}

func Default() Config {
	root := dataRoot()
	return Config{
		Root:      root,
		StorePath: filepath.Join(root, "memories.jsonl"), // legacy, used for migration only
		ZvecPath:  filepath.Join(root, "zvec"),
		SpoolDir:  filepath.Join(root, "spool"),
		TranscriptRoots: []string{
			filepath.Join(homeDir(), ".claude", "projects"),
			filepath.Join(homeDir(), ".codex", "sessions"),
			filepath.Join(homeDir(), ".local", "share", "opencode"),
		},
		SummarizerCommand: []string{
			"codex",
			"exec",
			"--sandbox",
			"read-only",
			"--skip-git-repo-check",
			"--ephemeral",
			"-",
		},
		SummarizerTimeout:  5 * time.Minute,
		EmbedderProvider:   "disabled",
		EmbedderModel:      "nomic-embed-text",
		EmbedderURL:        "http://127.0.0.1:11434",
		EmbedderCommand:    nil,
		EmbedderTimeout:    30 * time.Second,
		EmbeddingDim:       768,
		SearchFTSWeight:    0.5,
		SearchVectorWeight: 0.5,
		LockTimeout:        5 * time.Second,
		MemoryContextLimit: 12,
		PollInterval:       10 * time.Second,
		IdleAfter:          2 * time.Minute,
		BackfillInterval:   15 * time.Minute,
	}
}

func Load() (Config, error) {
	cfg := Default()
	path := ConfigPath(cfg.Root)
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return cfg, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	var disk struct {
		Root               string   `json:"root"`
		StorePath          string   `json:"store_path"`
		ZvecPath           string   `json:"zvec_path"`
		SpoolDir           string   `json:"spool_dir"`
		TranscriptRoots    []string `json:"transcript_roots"`
		SummarizerCommand  []string `json:"summarizer_command"`
		SummarizerTimeout  string   `json:"summarizer_timeout"`
		EmbedderProvider   string   `json:"embedder_provider"`
		EmbedderModel      string   `json:"embedder_model"`
		EmbedderURL        string   `json:"embedder_url"`
		EmbedderCommand    []string `json:"embedder_command"`
		EmbedderTimeout    string   `json:"embedder_timeout"`
		EmbeddingDim       int      `json:"embedding_dim"`
		SearchFTSWeight    float64  `json:"search_fts_weight"`
		SearchVectorWeight float64  `json:"search_vector_weight"`
		LockTimeout        string   `json:"lock_timeout"`
		MemoryContextLimit int      `json:"memory_context_limit"`
		PollInterval       string   `json:"poll_interval"`
		IdleAfter          string   `json:"idle_after"`
		BackfillInterval   string   `json:"backfill_interval"`
	}
	if err := json.Unmarshal(data, &disk); err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}
	if disk.Root != "" {
		cfg.Root = expand(disk.Root)
	}
	if disk.StorePath != "" {
		cfg.StorePath = expand(disk.StorePath)
	}
	if disk.ZvecPath != "" {
		cfg.ZvecPath = expand(disk.ZvecPath)
	}
	if disk.SpoolDir != "" {
		cfg.SpoolDir = expand(disk.SpoolDir)
	}
	if disk.TranscriptRoots != nil {
		cfg.TranscriptRoots = make([]string, 0, len(disk.TranscriptRoots))
		for _, root := range disk.TranscriptRoots {
			cfg.TranscriptRoots = append(cfg.TranscriptRoots, expand(root))
		}
	}
	if disk.SummarizerCommand != nil {
		cfg.SummarizerCommand = append([]string(nil), disk.SummarizerCommand...)
	}
	if disk.SummarizerTimeout != "" {
		d, err := time.ParseDuration(disk.SummarizerTimeout)
		if err != nil {
			return Config{}, fmt.Errorf("parse summarizer_timeout: %w", err)
		}
		cfg.SummarizerTimeout = d
	}
	if disk.EmbedderProvider != "" {
		cfg.EmbedderProvider = disk.EmbedderProvider
	}
	if disk.EmbedderModel != "" {
		cfg.EmbedderModel = disk.EmbedderModel
	}
	if disk.EmbedderURL != "" {
		cfg.EmbedderURL = disk.EmbedderURL
	}
	if disk.EmbedderCommand != nil {
		cfg.EmbedderCommand = append([]string(nil), disk.EmbedderCommand...)
	}
	if disk.EmbedderTimeout != "" {
		d, err := time.ParseDuration(disk.EmbedderTimeout)
		if err != nil {
			return Config{}, fmt.Errorf("parse embedder_timeout: %w", err)
		}
		cfg.EmbedderTimeout = d
	}
	if disk.EmbeddingDim > 0 {
		cfg.EmbeddingDim = disk.EmbeddingDim
	}
	if disk.SearchFTSWeight != 0 {
		cfg.SearchFTSWeight = disk.SearchFTSWeight
	}
	if disk.SearchVectorWeight != 0 {
		cfg.SearchVectorWeight = disk.SearchVectorWeight
	}
	if disk.LockTimeout != "" {
		d, err := time.ParseDuration(disk.LockTimeout)
		if err != nil {
			return Config{}, fmt.Errorf("parse lock_timeout: %w", err)
		}
		cfg.LockTimeout = d
	}
	if disk.MemoryContextLimit > 0 {
		cfg.MemoryContextLimit = disk.MemoryContextLimit
	}
	if disk.PollInterval != "" {
		d, err := time.ParseDuration(disk.PollInterval)
		if err != nil {
			return Config{}, fmt.Errorf("parse poll_interval: %w", err)
		}
		cfg.PollInterval = d
	}
	if disk.IdleAfter != "" {
		d, err := time.ParseDuration(disk.IdleAfter)
		if err != nil {
			return Config{}, fmt.Errorf("parse idle_after: %w", err)
		}
		cfg.IdleAfter = d
	}
	if disk.BackfillInterval != "" {
		d, err := time.ParseDuration(disk.BackfillInterval)
		if err != nil {
			return Config{}, fmt.Errorf("parse backfill_interval: %w", err)
		}
		cfg.BackfillInterval = d
	}
	return cfg, nil
}

func WriteDefault(path string) error {
	cfg := Default()
	if path == "" {
		path = ConfigPath(cfg.Root)
	}
	return writeDefaultTo(path, cfg)
}

func Write(path string, cfg Config) error {
	if path == "" {
		path = ConfigPath(cfg.Root)
	}
	return writeDefaultTo(path, cfg)
}

func ConfigPath(root string) string {
	return filepath.Join(root, "config.json")
}

func dataRoot() string {
	if root := os.Getenv("MEMORYD_HOME"); root != "" {
		return expand(root)
	}
	return filepath.Join(homeDir(), ".local", "share", "memoryd")
}

func homeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return home
}

func expand(path string) string {
	if strings.HasPrefix(path, "~/") {
		return filepath.Join(homeDir(), path[2:])
	}
	return os.ExpandEnv(path)
}
