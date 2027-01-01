package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestProjects(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CC_DATA", dir)
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"apps":[{"id":"a","slug":"a","name":"Alpha","version":"1.0.0"},{"id":"b","slug":"b","name":"Beta","version":"2.0.0"}]}`))
	}))
	old := catalogueURL
	catalogueURL = web.URL
	defer func() { catalogueURL = old }()
	p := &Projects{}
	p.load()
	if err := p.refresh(); err != nil {
		t.Fatal(err)
	}
	count := func(p *Projects, st string) int { return p.list()["counts"].(map[string]int)[st] }
	if count(p, "done") != 2 {
		t.Fatal("store apps should be finished")
	}
	if p.save(Project{Name: "  Mine ", Status: "doing"}) != nil || p.save(Project{ID: "a", Status: "doing", Note: "n"}) != nil {
		t.Fatal("save")
	}
	if p.save(Project{Name: "", Status: "doing"}) == nil || p.save(Project{Name: "x", Status: "zzz"}) == nil || p.save(Project{ID: "own-none", Name: "x", Status: "done"}) == nil {
		t.Fatal("bad projects must be refused")
	}
	if p.remove("b") == nil {
		t.Fatal("a store app cannot be deleted")
	}
	web.Close()
	q := &Projects{} // a restart without internet
	q.load()
	if q.refresh() == nil {
		t.Fatal("expected an error offline")
	}
	if count(q, "done") != 1 || count(q, "doing") != 2 || q.f.Own[0].Name != "Mine" {
		t.Fatal(q.list())
	}
	if q.remove(q.f.Own[0].ID) != nil || count(q, "doing") != 1 {
		t.Fatal("delete")
	}
	// a damaged file is never written over
	f := filepath.Join(dir, "projects.json")
	os.WriteFile(f, []byte("{broken"), 0o600)
	d := &Projects{}
	d.load()
	if d.save(Project{Name: "x", Status: "done"}) == nil {
		t.Fatal("wrote over a damaged file")
	}
	if b, _ := os.ReadFile(f); string(b) != "{broken" {
		t.Fatal("damaged file changed")
	}
}
