package validate

import (
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"strings"
)

// CheckFormat reports whether format is among the allowed formats.
func CheckFormat(format string, allowed []string) bool {
	f := strings.ToLower(format)
	for _, a := range allowed {
		if strings.ToLower(a) == f {
			return true
		}
	}
	return false
}

// ReadDimensions decodes only the image header to obtain pixel dimensions.
func ReadDimensions(path string) (width, height int, err error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return 0, 0, fmt.Errorf("decode config %s: %w", path, err)
	}
	return cfg.Width, cfg.Height, nil
}

// CheckResolution reports whether dimensions meet the minimum thresholds.
// A threshold of 0 disables the corresponding dimension check.
func CheckResolution(width, height, minWidth, minHeight int) bool {
	if minWidth > 0 && width < minWidth {
		return false
	}
	if minHeight > 0 && height < minHeight {
		return false
	}
	return true
}
