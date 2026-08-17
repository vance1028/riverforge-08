package catalog

import (
	"os"
	"path/filepath"
	"testing"
)

func mkFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadArtists(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.csv")
	mkFile(t, p, "edition,category,name,title\n09,油画,张三,春风\n10,国画,李四,秋雨\n")
	artists, err := LoadArtists(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(artists) != 2 {
		t.Fatalf("got %d artists", len(artists))
	}
	if artists[0].Name != "张三" || artists[0].Title != "春风" {
		t.Fatalf("got %+v", artists[0])
	}
}

func TestLoadArtists_EmptyPath(t *testing.T) {
	artists, err := LoadArtists("")
	if err != nil {
		t.Fatal(err)
	}
	if artists != nil {
		t.Fatal("expected nil for empty path")
	}
}

func TestScanImageTree(t *testing.T) {
	dir := t.TempDir()
	mkFile(t, filepath.Join(dir, "09", "油画", "张三", "春风.png"), "img")
	mkFile(t, filepath.Join(dir, "10", "国画", "李四", "秋雨.png"), "img")
	// A file too shallow to identify should be skipped, not error.
	mkFile(t, filepath.Join(dir, "loose.png"), "img")
	works, err := ScanImageTree(dir, "{edition}/{category}/{author}")
	if err != nil {
		t.Fatal(err)
	}
	if len(works) != 2 {
		t.Fatalf("got %d works", len(works))
	}
	if works[0].Edition != "09" {
		t.Fatalf("first edition should be 09, got %q", works[0].Edition)
	}
	if works[0].Author != "张三" || works[0].Category != "油画" {
		t.Fatalf("got %+v", works[0])
	}
	if works[0].Format != ".png" {
		t.Fatalf("format %q", works[0].Format)
	}
}
