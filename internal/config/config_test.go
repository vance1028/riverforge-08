package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestDefault(t *testing.T) {
	c := Default()
	if err := c.Validate(); err != nil {
		t.Fatalf("default config should validate: %v", err)
	}
	if c.Archive.BatchSize <= 0 {
		t.Fatal("batch size must be positive")
	}
	if !c.IsAllowed(".png") {
		t.Fatal("default should allow .png")
	}
}

func TestLoadConfig_Valid(t *testing.T) {
	dir := t.TempDir()
	c := Default()
	c.Inputs.ImageRoot = filepath.Join(dir, "data")
	c.Output.Manifest = filepath.Join(dir, "m.csv")
	c.Output.ExceptionReport = filepath.Join(dir, "e.csv")
	c.Output.AuditLog = filepath.Join(dir, "a.log")
	c.State.Checkpoint = filepath.Join(dir, "s.json")
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if loaded.Archive.Root != c.Archive.Root {
		t.Fatalf("root mismatch: %q vs %q", loaded.Archive.Root, c.Archive.Root)
	}
	if loaded.Archive.BatchSize != c.Archive.BatchSize {
		t.Fatalf("batch size not preserved")
	}
}

func TestLoadConfig_MissingFile(t *testing.T) {
	if _, err := Load("/no/such/config.json"); err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestLoadConfig_ValidationFail(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "c.json")
	// archive.root intentionally empty -> validation must fail.
	content := `{"archive":{"root":"","structure":"{edition}/{category}/{author}","naming_pattern":"{edition}_{category}_{author}_{seq}","allowed_formats":[".png"],"min_width":0,"min_height":0,"batch_size":10,"strict_resolution":true},"inputs":{"image_root":"./data"},"output":{"manifest":"m.csv","exception_report":"e.csv","audit_log":"a.log"},"state":{"checkpoint":"s.json"},"dedup":{"fields":["edition","category","author","title"],"cross_edition":true}}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected validation error for empty root")
	}
}
