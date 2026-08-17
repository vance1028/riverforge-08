package naming

import (
	"path/filepath"
	"strconv"
	"strings"
)

// ExtractFields returns the ordered list of {placeholders} found in tmpl.
func ExtractFields(tmpl string) []string {
	var fields []string
	i := 0
	for i < len(tmpl) {
		start := strings.Index(tmpl[i:], "{")
		if start < 0 {
			break
		}
		i += start + 1
		end := strings.Index(tmpl[i:], "}")
		if end < 0 {
			break
		}
		fields = append(fields, tmpl[i:i+end])
		i += end + 1
	}
	return fields
}

// Sanitize replaces filesystem-unsafe characters and trims the result.
func Sanitize(s string) string {
	r := strings.NewReplacer(
		"/", "_", "\\", "_", ":", "_", "*", "_",
		"?", "_", "\"", "_", "<", "_", ">", "_", "|", "_",
	)
	clean := strings.TrimSpace(r.Replace(s))
	if clean == "" {
		clean = "unknown"
	}
	// Keep individual path segments reasonably short while preserving UTF-8.
	if len([]rune(clean)) > 120 {
		clean = string([]rune(clean)[:120])
	}
	return clean
}

// Build renders a naming pattern, substituting sanitized fields and {seq}.
func Build(pattern string, fields map[string]string, seq int) string {
	out := pattern
	for k, v := range fields {
		out = strings.ReplaceAll(out, "{"+k+"}", Sanitize(v))
	}
	seqStr := ""
	if seq > 0 {
		seqStr = strconv.Itoa(seq)
	}
	out = strings.ReplaceAll(out, "{seq}", seqStr)
	return collapseUnderscores(out)
}

func collapseUnderscores(s string) string {
	for strings.Contains(s, "__") {
		s = strings.ReplaceAll(s, "__", "_")
	}
	return strings.Trim(s, "_")
}

// ResolveTarget joins the archive root, the resolved directory structure and
// the built filename into a single archive target path.
func ResolveTarget(root, structure, pattern string, fields map[string]string, seq int, ext string) string {
	dir := structure
	for k, v := range fields {
		dir = strings.ReplaceAll(dir, "{"+k+"}", Sanitize(v))
	}
	dir = collapseUnderscores(dir)
	name := Build(pattern, fields, seq) + ext
	return filepath.Join(root, dir, name)
}
