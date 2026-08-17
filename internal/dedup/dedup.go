package dedup

import (
	"sort"
	"strings"

	"artarchive/internal/model"
)

// Result captures duplicate and keep decisions for a set of works.
type Result struct {
	DuplicateIDs map[string]bool
	KeepIDs      map[string]bool
	Reasons      map[string]string
}

func keyFor(w *model.Work, fields []string, dropEdition bool) string {
	parts := make([]string, 0, len(fields))
	for _, f := range fields {
		if dropEdition && f == "edition" {
			continue
		}
		switch f {
		case "edition":
			parts = append(parts, w.Edition)
		case "category":
			parts = append(parts, w.Category)
		case "author":
			parts = append(parts, w.Author)
		case "title":
			parts = append(parts, w.Title)
		default:
			parts = append(parts, "")
		}
	}
	return strings.Join(parts, "|")
}

// Find detects within-edition duplicates (identical configured-field key) and,
// when crossEdition is set, cross-edition duplicates (edition dropped from the
// key). The keep set marks works already finalized in a prior run so that
// dedup decisions stay stable across resumes (no keeper flipping).
func Find(works []*model.Work, fields []string, crossEdition bool, keep map[string]bool) *Result {
	if keep == nil {
		keep = map[string]bool{}
	}
	r := &Result{
		DuplicateIDs: map[string]bool{},
		KeepIDs:      map[string]bool{},
		Reasons:      map[string]string{},
	}

	within := map[string][]*model.Work{}
	for _, w := range works {
		k := keyFor(w, fields, false)
		within[k] = append(within[k], w)
	}
	for k, g := range within {
		if len(g) <= 1 {
			continue
		}
		sort.SliceStable(g, func(i, j int) bool {
			if keep[g[i].ID] != keep[g[j].ID] {
				return keep[g[i].ID]
			}
			return g[i].FileName < g[j].FileName
		})
		r.KeepIDs[g[0].ID] = true
		for _, w := range g[1:] {
			r.DuplicateIDs[w.ID] = true
			r.Reasons[w.ID] = "duplicate: " + k
		}
	}

	if crossEdition {
		cross := map[string][]*model.Work{}
		for _, w := range works {
			if r.DuplicateIDs[w.ID] {
				continue
			}
			k := keyFor(w, fields, true)
			cross[k] = append(cross[k], w)
		}
		for k, g := range cross {
			if len(g) <= 1 {
				continue
			}
			sort.SliceStable(g, func(i, j int) bool {
				if keep[g[i].ID] != keep[g[j].ID] {
					return keep[g[i].ID]
				}
				return model.EditionIndex(g[i].Edition) < model.EditionIndex(g[j].Edition)
			})
			r.KeepIDs[g[0].ID] = true
			for _, w := range g[1:] {
				r.DuplicateIDs[w.ID] = true
				r.Reasons[w.ID] = "cross-edition duplicate: " + k
			}
		}
	}
	return r
}
