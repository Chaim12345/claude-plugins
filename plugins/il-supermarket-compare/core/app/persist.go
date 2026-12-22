package app

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/Chaim12345/claude-plugins/plugins/il-supermarket-compare/core/shop"
)

// state.json is rewritten on every tap, so the two big things that rarely change are kept apart:
// the price moves (thousands of rows, written after a sync) and the catalog curation (written by
// the catalog tools).

func (e *Engine) write(name string, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	tmp := filepath.Join(e.dir, name+".tmp")
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, filepath.Join(e.dir, name))
	}
}

func (e *Engine) read(name string, v any) bool {
	b, err := os.ReadFile(filepath.Join(e.dir, name))
	return err == nil && json.Unmarshal(b, v) == nil
}

func (e *Engine) save()        { e.write("state.json", e.st) }
func (e *Engine) saveChanges() { e.write("changes.json", e.st.Changes) }
func (e *Engine) saveCur()     { e.write("curation.json", e.st.Cur) }

// loadState reads the saved files. Versions up to 2.1 kept everything in state.json: what is found
// there is moved to its own file.
func (e *Engine) loadState() {
	e.read("state.json", &e.st)
	var old struct {
		Changes []Change       `json:"changes"`
		Cur     *shop.Curation `json:"cur"`
	}
	e.read("state.json", &old)
	var changes []Change
	if e.read("changes.json", &changes) {
		e.st.Changes = changes
	} else if len(old.Changes) > 0 {
		e.st.Changes = old.Changes
		e.saveChanges()
	}
	cur := shop.NewCuration()
	if e.read("curation.json", cur) {
		e.st.Cur = cur
	} else if old.Cur != nil {
		e.st.Cur = old.Cur
		e.saveCur()
	}
}
