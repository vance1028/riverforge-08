package dedup

import (
	"testing"

	"artarchive/internal/model"
)

func mkWork(id, edition, category, author, title string) *model.Work {
	return &model.Work{ID: id, Edition: edition, Category: category, Author: author, Title: title}
}

func TestFind_WithinEdition(t *testing.T) {
	works := []*model.Work{
		mkWork("a", "09", "油画", "张三", "春风"),
		mkWork("b", "09", "油画", "张三", "春风"),
	}
	r := Find(works, []string{"edition", "category", "author", "title"}, false, nil)
	if !r.DuplicateIDs["b"] {
		t.Fatal("expected b to be a duplicate")
	}
	if r.DuplicateIDs["a"] {
		t.Fatal("a should be kept")
	}
	if r.Reasons["b"] == "" {
		t.Fatal("duplicate reason should be populated")
	}
}

func TestFind_CrossEdition(t *testing.T) {
	works := []*model.Work{
		mkWork("a", "09", "油画", "张三", "春风"),
		mkWork("b", "10", "油画", "张三", "春风"),
		mkWork("c", "14", "油画", "张三", "春风"),
	}
	r := Find(works, []string{"edition", "category", "author", "title"}, true, nil)
	if !r.DuplicateIDs["b"] || !r.DuplicateIDs["c"] {
		t.Fatalf("expected later editions to be duplicates: %v", r.DuplicateIDs)
	}
	if r.DuplicateIDs["a"] {
		t.Fatal("earliest edition should be kept")
	}
}

func TestFind_NoDuplicate(t *testing.T) {
	works := []*model.Work{
		mkWork("a", "09", "油画", "张三", "春风"),
		mkWork("b", "09", "国画", "李四", "秋雨"),
	}
	r := Find(works, []string{"edition", "category", "author", "title"}, true, nil)
	if len(r.DuplicateIDs) != 0 {
		t.Fatalf("expected no duplicates, got %v", r.DuplicateIDs)
	}
}

func TestFind_StickyKeep(t *testing.T) {
	// "b" was already archived in a prior run; it must remain the keeper even
	// though "a" sorts before it by filename, so "a" stays a duplicate on resume.
	works := []*model.Work{
		mkWork("a", "09", "油画", "张三", "春风"),
		mkWork("b", "09", "油画", "张三", "春风"),
	}
	r := Find(works, []string{"edition", "category", "author", "title"}, false, map[string]bool{"b": true})
	if !r.DuplicateIDs["a"] {
		t.Fatal("a should be duplicate when b is sticky-kept")
	}
	if r.DuplicateIDs["b"] {
		t.Fatal("b should remain kept")
	}
}
