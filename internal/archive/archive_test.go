package archive

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"artarchive/internal/audit"
	"artarchive/internal/config"
)

func writePNG(t *testing.T, path string, w, h int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.Black)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func newCfg(t *testing.T) (*config.Config, string) {
	t.Helper()
	dir := t.TempDir()
	cfg := &config.Config{
		Archive: config.ArchiveConfig{
			Root:             filepath.Join(dir, "archive"),
			Structure:        "{edition}/{category}/{author}",
			NamingPattern:    "{edition}_{category}_{author}_{seq}",
			AllowedFormats:   []string{".png"},
			MinWidth:         0,
			MinHeight:        0,
			BatchSize:        100,
			StrictResolution: true,
		},
		Inputs: config.InputsConfig{ImageRoot: filepath.Join(dir, "data")},
		Output: config.OutputConfig{
			Manifest:        filepath.Join(dir, "out", "manifest.csv"),
			ExceptionReport: filepath.Join(dir, "out", "exceptions.csv"),
			AuditLog:        filepath.Join(dir, "out", "audit.log"),
		},
		State: config.StateConfig{Checkpoint: filepath.Join(dir, "out", "state.json")},
		Dedup: config.DedupConfig{Fields: []string{"edition", "category", "author", "title"}, CrossEdition: true},
	}
	return cfg, dir
}

func newEngine(t *testing.T, cfg *config.Config) *Engine {
	t.Helper()
	al, err := audit.Open(cfg.Output.AuditLog)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { al.Close() })
	eng, err := New(cfg, al)
	if err != nil {
		t.Fatal(err)
	}
	return eng
}

func countFiles(t *testing.T, root string) int {
	t.Helper()
	n := 0
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() {
			n++
		}
		return nil
	})
	return n
}

func TestPreview_DryRun(t *testing.T) {
	cfg, dir := newCfg(t)
	writePNG(t, filepath.Join(dir, "data", "09", "油画", "张三", "a.png"), 10, 10)
	writePNG(t, filepath.Join(dir, "data", "09", "油画", "李四", "b.png"), 10, 10)
	writePNG(t, filepath.Join(dir, "data", "10", "油画", "王五", "c.png"), 10, 10)
	eng := newEngine(t, cfg)
	rep, err := eng.Preview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if rep.ToMove != 3 {
		t.Fatalf("toMove=%d", rep.ToMove)
	}
	// Dry run must not create the archive root.
	if _, err := os.Stat(cfg.Archive.Root); !os.IsNotExist(err) {
		t.Fatal("archive root should not exist after preview")
	}
	if rep.PreviewPath == "" {
		t.Fatal("preview path should be set")
	}
}

func TestRun_MoveIdempotent(t *testing.T) {
	cfg, dir := newCfg(t)
	writePNG(t, filepath.Join(dir, "data", "09", "油画", "张三", "a.png"), 10, 10)
	writePNG(t, filepath.Join(dir, "data", "09", "油画", "李四", "b.png"), 10, 10)
	eng := newEngine(t, cfg)
	r1, err := eng.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if r1.Moved != 2 {
		t.Fatalf("first run moved=%d", r1.Moved)
	}
	if _, err := os.Stat(filepath.Join(dir, "data", "09", "油画", "张三", "a.png")); !os.IsNotExist(err) {
		t.Fatal("source file should have been moved away")
	}
	if got := countFiles(t, cfg.Archive.Root); got != 2 {
		t.Fatalf("archive count=%d after first run", got)
	}
	// Re-run with a fresh engine loading the same checkpoint: no new files.
	eng2 := newEngine(t, cfg)
	r2, err := eng2.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if r2.Moved != 2 {
		t.Fatalf("second run moved=%d", r2.Moved)
	}
	if got := countFiles(t, cfg.Archive.Root); got != 2 {
		t.Fatalf("archive count=%d after second run (duplicates created)", got)
	}
}

func TestRun_Resume(t *testing.T) {
	cfg, dir := newCfg(t)
	paths := []string{
		filepath.Join(dir, "data", "09", "油画", "张三", "a.png"),
		filepath.Join(dir, "data", "09", "油画", "李四", "b.png"),
		filepath.Join(dir, "data", "10", "油画", "王五", "c.png"),
		filepath.Join(dir, "data", "10", "油画", "赵六", "d.png"),
	}
	for _, p := range paths {
		writePNG(t, p, 10, 10)
	}
	eng := newEngine(t, cfg)
	plan, err := eng.BuildPlan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// Simulate an interrupted run: only the first half is executed.
	half := &Plan{Works: plan.Works, Records: plan.Records[:2], Issues: plan.Issues}
	if _, err := eng.Execute(context.Background(), half); err != nil {
		t.Fatal(err)
	}
	if got := countFiles(t, cfg.Archive.Root); got != 2 {
		t.Fatalf("after half-run count=%d", got)
	}
	// Resume from the checkpoint with a fresh engine.
	eng2 := newEngine(t, cfg)
	r, err := eng2.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if r.Moved != 4 {
		t.Fatalf("resume moved=%d", r.Moved)
	}
	if got := countFiles(t, cfg.Archive.Root); got != 4 {
		t.Fatalf("final count=%d", got)
	}
}

func TestRun_PartialFailure(t *testing.T) {
	cfg, dir := newCfg(t)
	p1 := filepath.Join(dir, "data", "09", "油画", "张三", "a.png")
	p2 := filepath.Join(dir, "data", "09", "油画", "李四", "b.png")
	p3 := filepath.Join(dir, "data", "09", "油画", "王五", "c.png")
	for _, p := range []string{p1, p2, p3} {
		writePNG(t, p, 10, 10)
	}
	eng := newEngine(t, cfg)
	plan, err := eng.BuildPlan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// Remove one source between planning and execution to force a move failure.
	if err := os.Remove(p2); err != nil {
		t.Fatal(err)
	}
	r, err := eng.Execute(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	if r.Moved != 2 {
		t.Fatalf("moved=%d", r.Moved)
	}
	if r.Failed != 1 {
		t.Fatalf("failed=%d", r.Failed)
	}
	exc, err := os.ReadFile(cfg.Output.ExceptionReport)
	if err != nil {
		t.Fatal(err)
	}
	if len(exc) == 0 {
		t.Fatal("exception report should not be empty")
	}
}

func TestRun_DedupCrossEdition(t *testing.T) {
	cfg, dir := newCfg(t)
	// Same author + category + title across two editions -> cross-edition dup.
	writePNG(t, filepath.Join(dir, "data", "09", "油画", "张三", "春风.png"), 10, 10)
	writePNG(t, filepath.Join(dir, "data", "10", "油画", "张三", "春风.png"), 10, 10)
	eng := newEngine(t, cfg)
	r, err := eng.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if r.Moved != 1 {
		t.Fatalf("moved=%d", r.Moved)
	}
	if r.Duplicates != 1 {
		t.Fatalf("duplicates=%d", r.Duplicates)
	}
	if got := countFiles(t, cfg.Archive.Root); got != 1 {
		t.Fatalf("archive count=%d", got)
	}
}

func TestExecute_CancelAndRecover(t *testing.T) {
	cfg, dir := newCfg(t)
	writePNG(t, filepath.Join(dir, "data", "09", "油画", "张三", "a.png"), 10, 10)
	writePNG(t, filepath.Join(dir, "data", "09", "油画", "李四", "b.png"), 10, 10)
	eng := newEngine(t, cfg)
	plan, err := eng.BuildPlan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // already cancelled
	if _, err := eng.Execute(ctx, plan); err == nil {
		t.Fatal("expected cancellation error")
	}
	if got := countFiles(t, cfg.Archive.Root); got != 0 {
		t.Fatalf("nothing should move under cancel, got %d", got)
	}
	// Recover on the same plan with a live context.
	r, err := eng.Execute(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	if r.Moved != 2 {
		t.Fatalf("moved=%d after recovery", r.Moved)
	}
}

func TestState_Concurrent(t *testing.T) {
	s, err := LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			id := fmt.Sprintf("id-%d", n)
			s.Set(StateItem{WorkID: id, Status: "moved"})
			s.Get(id)
		}(i)
	}
	wg.Wait()
	if len(s.Items) != 50 {
		t.Fatalf("items=%d", len(s.Items))
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
}
