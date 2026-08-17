package validate

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckFormat(t *testing.T) {
	if !CheckFormat(".png", []string{".png", ".jpg"}) {
		t.Fatal(".png should be allowed")
	}
	// CheckFormat is intentionally case-insensitive on both sides.
	if !CheckFormat(".PNG", []string{".PNG"}) {
		t.Fatal(".PNG should match case-insensitively")
	}
	if CheckFormat(".txt", []string{".png"}) {
		t.Fatal(".txt should not be allowed")
	}
}

func writePNGFile(t *testing.T, path string, w, h int) {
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

func TestReadDimensions_PNG(t *testing.T) {
	p := filepath.Join(t.TempDir(), "i.png")
	writePNGFile(t, p, 64, 48)
	w, h, err := ReadDimensions(p)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if w != 64 || h != 48 {
		t.Fatalf("got %dx%d", w, h)
	}
}

func TestReadDimensions_Invalid(t *testing.T) {
	p := filepath.Join(t.TempDir(), "i.png")
	if err := os.WriteFile(p, []byte("not an image"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ReadDimensions(p); err == nil {
		t.Fatal("expected decode error for non-image content")
	}
}

func TestCheckResolution(t *testing.T) {
	if !CheckResolution(3000, 2000, 2000, 1500) {
		t.Fatal("should pass")
	}
	if CheckResolution(1000, 2000, 2000, 1500) {
		t.Fatal("should fail on width")
	}
	if CheckResolution(3000, 1000, 2000, 1500) {
		t.Fatal("should fail on height")
	}
	if !CheckResolution(1, 1, 0, 0) {
		t.Fatal("zero threshold should pass")
	}
}
