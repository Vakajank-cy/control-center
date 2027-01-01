package main

// Projects: every app in the App Store counts as finished by itself; your own projects
// (not in the store) are added, edited and moved between states on the page.

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const storeBase = "https://vakajank-cy.github.io/vakajank-cy-github-io/store/"

// a variable so the tests can use a local server
var catalogueURL = storeBase + "apps.json"

type Project struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Status  string `json:"status"` // done, doing, planned, paused
	Note    string `json:"note,omitempty"`
	Store   bool   `json:"store,omitempty"`
	Version string `json:"version,omitempty"`
	Date    string `json:"date,omitempty"`
	URL     string `json:"url,omitempty"`
}

type storeApp struct {
	ID      string `json:"id"`
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Date    string `json:"date"`
}

// projectFile is projects.json: your own projects, and what you changed about the store apps.
type projectFile struct {
	Own    []Project         `json:"own"`
	Status map[string]string `json:"status"`
	Notes  map[string]string `json:"notes"`
}

type Projects struct {
	mu    sync.Mutex
	f     projectFile
	apps  []storeApp
	fresh time.Time // when the App Store list was last read from the internet
	// false when projects.json exists but could not be read: never write over it then
	writable bool
}

var validStatus = map[string]bool{"done": true, "doing": true, "planned": true, "paused": true}

func (p *Projects) load() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.f, p.writable = projectFile{}, true
	b, err := os.ReadFile(filepath.Join(dataDir(), "projects.json"))
	if os.IsNotExist(err) {
		if b = findSeed(); b != nil && json.Unmarshal(trimBOM(b), &p.f) == nil {
			p.clean()
			p.write()
		}
	} else if err != nil || json.Unmarshal(trimBOM(b), &p.f) != nil {
		p.writable = false
	}
	p.clean()
	if b, err := os.ReadFile(filepath.Join(dataDir(), "store-apps.json")); err == nil {
		json.Unmarshal(b, &p.apps)
	}
}

func (p *Projects) clean() {
	if p.f.Status == nil {
		p.f.Status = map[string]string{}
	}
	if p.f.Notes == nil {
		p.f.Notes = map[string]string{}
	}
	for i := range p.f.Own {
		if p.f.Own[i].ID == "" {
			p.f.Own[i].ID = newID()
		}
		if !validStatus[p.f.Own[i].Status] {
			p.f.Own[i].Status = "planned"
		}
		p.f.Own[i].Store = false
	}
}

// findSeed: the first time, take the list from my-projects.json next to the program
// or in "Claude projektai\Control Center" on any drive.
func findSeed() []byte {
	var places []string
	if exe, err := os.Executable(); err == nil {
		places = append(places, filepath.Join(filepath.Dir(exe), "my-projects.json"))
	}
	for _, d := range listDrives() {
		places = append(places, filepath.Join(d.Root, "Claude projektai", "Control Center", "my-projects.json"))
	}
	for _, f := range places {
		if b, err := os.ReadFile(f); err == nil {
			return b
		}
	}
	return nil
}

func newID() string { b := make([]byte, 6); rand.Read(b); return "own-" + hex.EncodeToString(b) }

// write saves through a temporary file, so a power cut cannot leave half a list. Call with the lock held.
func (p *Projects) write() error {
	if !p.writable {
		return errors.New("projects.json is damaged; fix or delete it in " + dataDir())
	}
	os.MkdirAll(dataDir(), 0o700)
	b, err := json.MarshalIndent(p.f, "", "  ")
	if err != nil {
		return err
	}
	name := filepath.Join(dataDir(), "projects.json")
	if err := os.WriteFile(name+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(name+".tmp", name)
}

// refresh reads the App Store list. Without internet the last saved list stays.
func (p *Projects) refresh() error {
	resp, err := client.Get(catalogueURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var d struct {
		Apps []storeApp `json:"apps"`
	}
	if resp.StatusCode != 200 {
		return errors.New("App Store: " + resp.Status)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&d); err != nil {
		return err
	}
	if len(d.Apps) == 0 {
		return errors.New("App Store: empty list")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.apps, p.fresh = d.Apps, time.Now()
	b, _ := json.Marshal(d.Apps)
	os.MkdirAll(dataDir(), 0o700)
	return os.WriteFile(filepath.Join(dataDir(), "store-apps.json"), b, 0o600)
}

func (p *Projects) list() map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	all := make([]Project, 0, len(p.apps)+len(p.f.Own))
	for _, a := range p.apps {
		q := Project{ID: a.ID, Name: a.Name, Status: "done", Note: p.f.Notes[a.ID], Store: true, Version: a.Version, Date: a.Date}
		if a.Slug != "" {
			q.URL = storeBase + a.Slug + "/"
		}
		if s := p.f.Status[a.ID]; validStatus[s] {
			q.Status = s
		}
		all = append(all, q)
	}
	all = append(all, p.f.Own...)
	counts := map[string]int{"done": 0, "doing": 0, "planned": 0, "paused": 0}
	for _, q := range all {
		counts[q.Status]++
	}
	sort.SliceStable(all, func(i, j int) bool { return strings.ToLower(all[i].Name) < strings.ToLower(all[j].Name) })
	return map[string]any{"list": all, "counts": counts, "total": len(all), "storeRead": !p.fresh.IsZero(), "damaged": !p.writable}
}

func clip(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}

// save adds a project (empty ID) or changes one. A store app keeps its name; only its state and note change.
func (p *Projects) save(q Project) error {
	if !validStatus[q.Status] {
		return errors.New("unknown status")
	}
	q.Name, q.Note = clip(q.Name, 80), clip(q.Note, 300)
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, a := range p.apps {
		if a.ID == q.ID {
			oldS, oldN := p.f.Status[q.ID], p.f.Notes[q.ID]
			delete(p.f.Status, q.ID)
			delete(p.f.Notes, q.ID)
			if q.Status != "done" {
				p.f.Status[q.ID] = q.Status
			}
			if q.Note != "" {
				p.f.Notes[q.ID] = q.Note
			}
			err := p.write()
			if err != nil {
				p.f.Status[q.ID], p.f.Notes[q.ID] = oldS, oldN
			}
			return err
		}
	}
	if q.Name == "" {
		return errors.New("name")
	}
	old := append([]Project(nil), p.f.Own...)
	n := Project{ID: q.ID, Name: q.Name, Status: q.Status, Note: q.Note}
	if n.ID == "" {
		n.ID = newID()
		p.f.Own = append(p.f.Own, n)
	} else {
		found := false
		for i := range p.f.Own {
			if p.f.Own[i].ID == n.ID {
				p.f.Own[i], found = n, true
			}
		}
		if !found {
			return errors.New("not found")
		}
	}
	err := p.write()
	if err != nil {
		p.f.Own = old
	}
	return err
}

func (p *Projects) remove(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	old := p.f.Own
	var keep []Project
	for _, q := range old {
		if q.ID != id {
			keep = append(keep, q)
		}
	}
	if len(keep) == len(old) {
		return errors.New("not found")
	}
	p.f.Own = keep
	err := p.write()
	if err != nil {
		p.f.Own = old
	}
	return err
}

func (s *Server) projectRoutes(api func(string, bool, func(http.ResponseWriter, *http.Request))) {
	reply := func(w http.ResponseWriter, err error) {
		if err != nil {
			jsonOut(w, 400, map[string]string{"error": err.Error()})
			return
		}
		jsonOut(w, 200, map[string]bool{"ok": true})
	}
	api("/api/project/save", true, func(w http.ResponseWriter, r *http.Request) {
		var q Project
		if err := readJSON(r, &q); err != nil {
			reply(w, err)
			return
		}
		reply(w, s.projects.save(q))
	})
	api("/api/project/delete", true, func(w http.ResponseWriter, r *http.Request) {
		var q Project
		readJSON(r, &q)
		reply(w, s.projects.remove(q.ID))
	})
}
