package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Config is the full runtime configuration loaded from a JSON file.
type Config struct {
	Archive ArchiveConfig `json:"archive"`
	Inputs  InputsConfig  `json:"inputs"`
	Output  OutputConfig  `json:"output"`
	State   StateConfig   `json:"state"`
	Dedup   DedupConfig   `json:"dedup"`
}

// ArchiveConfig controls archive layout, naming and validation thresholds.
type ArchiveConfig struct {
	Root             string   `json:"root"`
	Structure        string   `json:"structure"`
	NamingPattern    string   `json:"naming_pattern"`
	AllowedFormats   []string `json:"allowed_formats"`
	MinWidth         int      `json:"min_width"`
	MinHeight        int      `json:"min_height"`
	BatchSize        int      `json:"batch_size"`
	StrictResolution bool     `json:"strict_resolution"`
}

// InputsConfig points at the image catalog tree and reference rosters.
type InputsConfig struct {
	ImageRoot   string `json:"image_root"`
	ArtistList  string `json:"artist_list"`
	MemberSheet string `json:"member_sheet"`
}

// OutputConfig configures manifest, exception report and audit log paths.
type OutputConfig struct {
	Manifest        string `json:"manifest"`
	ExceptionReport string `json:"exception_report"`
	AuditLog        string `json:"audit_log"`
}

// StateConfig configures the checkpoint file used for resume / idempotency.
type StateConfig struct {
	Checkpoint string `json:"checkpoint"`
}

// DedupConfig configures duplicate-detection fields and cross-edition behavior.
type DedupConfig struct {
	Fields       []string `json:"fields"`
	CrossEdition bool     `json:"cross_edition"`
}

// Default returns a fully populated default configuration.
func Default() *Config {
	return &Config{
		Archive: ArchiveConfig{
			Root:             "./archive",
			Structure:        "{edition}/{category}/{author}",
			NamingPattern:    "{edition}_{category}_{author}_{seq}",
			AllowedFormats:   []string{".jpg", ".jpeg", ".png", ".gif", ".tif", ".tiff"},
			MinWidth:         2000,
			MinHeight:        1500,
			BatchSize:        500,
			StrictResolution: true,
		},
		Inputs: InputsConfig{
			ImageRoot: "./data",
		},
		Output: OutputConfig{
			Manifest:        "./output/manifest.csv",
			ExceptionReport: "./output/exceptions.csv",
			AuditLog:        "./output/audit.log",
		},
		State: StateConfig{
			Checkpoint: "./output/state.json",
		},
		Dedup: DedupConfig{
			Fields:       []string{"edition", "category", "author", "title"},
			CrossEdition: true,
		},
	}
}

// Load reads a JSON config file, applies defaults and validates it.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}
	cfg := Default()
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// Validate checks required fields and normalizes allowed formats.
func (c *Config) Validate() error {
	if c.Archive.Root == "" {
		return fmt.Errorf("archive.root is required")
	}
	if c.Archive.Structure == "" {
		return fmt.Errorf("archive.structure is required")
	}
	if c.Archive.NamingPattern == "" {
		return fmt.Errorf("archive.naming_pattern is required")
	}
	if len(c.Archive.AllowedFormats) == 0 {
		return fmt.Errorf("archive.allowed_formats is empty")
	}
	if c.Archive.MinWidth < 0 || c.Archive.MinHeight < 0 {
		return fmt.Errorf("archive.min_width/min_height must be >= 0")
	}
	if c.Archive.BatchSize <= 0 {
		c.Archive.BatchSize = 500
	}
	if c.Inputs.ImageRoot == "" {
		return fmt.Errorf("inputs.image_root is required")
	}
	if c.Output.Manifest == "" {
		return fmt.Errorf("output.manifest is required")
	}
	if c.Output.ExceptionReport == "" {
		return fmt.Errorf("output.exception_report is required")
	}
	if c.Output.AuditLog == "" {
		return fmt.Errorf("output.audit_log is required")
	}
	if c.State.Checkpoint == "" {
		return fmt.Errorf("state.checkpoint is required")
	}
	if len(c.Dedup.Fields) == 0 {
		return fmt.Errorf("dedup.fields is empty")
	}
	for i, f := range c.Archive.AllowedFormats {
		lf := strings.ToLower(f)
		if !strings.HasPrefix(lf, ".") {
			return fmt.Errorf("allowed format %q must start with '.'", f)
		}
		c.Archive.AllowedFormats[i] = lf
	}
	return nil
}

// IsAllowed reports whether a (lower-cased, dot-prefixed) format is permitted.
func (c *Config) IsAllowed(format string) bool {
	f := strings.ToLower(format)
	for _, a := range c.Archive.AllowedFormats {
		if a == f {
			return true
		}
	}
	return false
}
