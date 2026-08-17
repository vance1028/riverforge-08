package catalog

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"artarchive/internal/model"
	"artarchive/internal/naming"
)

// LoadArtists reads the participating-artist roster CSV with columns
// edition,category,name,title (title optional; header row optional).
func LoadArtists(path string) ([]model.Artist, error) {
	if path == "" {
		return nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	var artists []model.Artist
	for i, row := range rows {
		if i == 0 && isArtistHeader(row) {
			continue
		}
		if len(row) < 3 {
			continue
		}
		artists = append(artists, model.Artist{
			Edition:  strings.TrimSpace(row[0]),
			Category: strings.TrimSpace(row[1]),
			Name:     strings.TrimSpace(row[2]),
			Title:    fieldOr(row, 3, ""),
		})
	}
	return artists, nil
}

// LoadMembers reads the member academic data sheet CSV with columns
// name,member_id,title (id/title optional; header row optional).
func LoadMembers(path string) ([]model.Member, error) {
	if path == "" {
		return nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	var members []model.Member
	for i, row := range rows {
		if i == 0 && isMemberHeader(row) {
			continue
		}
		if len(row) < 1 {
			continue
		}
		members = append(members, model.Member{
			Name:     strings.TrimSpace(row[0]),
			MemberID: fieldOr(row, 1, ""),
			Title:    fieldOr(row, 2, ""),
		})
	}
	return members, nil
}

func isArtistHeader(row []string) bool {
	if len(row) == 0 {
		return false
	}
	h := strings.ToLower(strings.TrimSpace(row[0]))
	return h == "edition" || h == "届次"
}

func isMemberHeader(row []string) bool {
	if len(row) == 0 {
		return false
	}
	h := strings.ToLower(strings.TrimSpace(row[0]))
	return h == "name" || h == "姓名"
}

func fieldOr(row []string, idx int, def string) string {
	if idx < len(row) {
		return strings.TrimSpace(row[idx])
	}
	return def
}

// ScanImageTree walks the image catalog root and produces Works, deriving
// edition / category / author from the directory levels described by structure
// (e.g. "{edition}/{category}/{author}"). Results are deterministically sorted.
func ScanImageTree(root, structure string) ([]*model.Work, error) {
	fields := naming.ExtractFields(structure)
	dirFields := make([]string, 0, len(fields))
	for _, f := range fields {
		if f == "filename" {
			continue
		}
		dirFields = append(dirFields, f)
	}
	var works []*model.Work
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		seg := splitPath(rel)
		if len(seg)-1 < len(dirFields) {
			return nil // not deep enough to identify the work
		}
		values := map[string]string{}
		for i, f := range dirFields {
			values[f] = seg[i]
		}
		works = append(works, model.NewWork(path, values["edition"], values["category"], values["author"]))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(works, func(i, j int) bool {
		if model.EditionIndex(works[i].Edition) != model.EditionIndex(works[j].Edition) {
			return model.EditionIndex(works[i].Edition) < model.EditionIndex(works[j].Edition)
		}
		if works[i].Category != works[j].Category {
			return works[i].Category < works[j].Category
		}
		if works[i].Author != works[j].Author {
			return works[i].Author < works[j].Author
		}
		return works[i].FileName < works[j].FileName
	})
	return works, nil
}

func splitPath(p string) []string {
	p = filepath.ToSlash(p)
	parts := strings.Split(p, "/")
	out := make([]string, 0, len(parts))
	for _, s := range parts {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}
