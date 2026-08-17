package naming

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestSanitize(t *testing.T) {
	if got := Sanitize("a/b:c"); got != "a_b_c" {
		t.Fatalf("got %q", got)
	}
	if got := Sanitize(""); got != "unknown" {
		t.Fatalf("empty should become unknown, got %q", got)
	}
	if got := Sanitize("  trim  "); got != "trim" {
		t.Fatalf("got %q", got)
	}
}

func TestBuild_Standard(t *testing.T) {
	fields := map[string]string{"edition": "09", "category": "油画", "author": "张三", "title": "春风"}
	got := Build("{edition}_{category}_{author}_{seq}", fields, 3)
	if !strings.Contains(got, "09") || !strings.Contains(got, "张三") {
		t.Fatalf("got %q", got)
	}
	if !strings.HasSuffix(got, "_3") {
		t.Fatalf("seq suffix missing: %q", got)
	}
}

func TestBuild_Sanitize(t *testing.T) {
	fields := map[string]string{"edition": "09", "category": "a/b", "author": "c:d", "title": "x"}
	got := Build("{edition}_{category}_{author}_{seq}", fields, 1)
	if strings.ContainsAny(got, "/:") {
		t.Fatalf("not sanitized: %q", got)
	}
}

func TestResolveTarget(t *testing.T) {
	fields := map[string]string{"edition": "09", "category": "油画", "author": "张三", "title": "春风"}
	got := ResolveTarget("/archive", "{edition}/{category}/{author}", "{edition}_{category}_{author}_{seq}", fields, 1, ".png")
	want := filepath.Join("/archive", "09", "油画", "张三", "09_油画_张三_1.png")
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestExtractFields(t *testing.T) {
	got := ExtractFields("{edition}/{category}/{author}")
	if len(got) != 3 || got[0] != "edition" || got[2] != "author" {
		t.Fatalf("got %v", got)
	}
}
