package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	core "github.com/Chaim12345/claude-plugins/plugins/il-supermarket-compare/core"
	"github.com/Chaim12345/claude-plugins/plugins/il-supermarket-compare/core/shop"
)

// State written by 2.1 kept price moves and curation inside state.json; nothing may be lost.
func TestStateFilesMigrate(t *testing.T) {
	dir := t.TempDir()
	old := `{"cart":{"1":2},"changes":[{"day":"2026-12-01","code":"1","store":"a:1","from":500,"to":400}],"cur":{"names":{"1":"clean"}}}`
	os.WriteFile(filepath.Join(dir, "state.json"), []byte(old), 0o644)
	for round := 1; round <= 2; round++ {
		e, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		<-e.loaded
		if e.st.Cart["1"] != 2 || len(e.st.Changes) != 1 || e.st.Cur.Names["1"] != "clean" {
			t.Fatalf("open %d: cart %v, changes %v, names %v", round, e.st.Cart, e.st.Changes, e.st.Cur.Names)
		}
		e.AddQty("2", 1) // rewrites state.json without the two big parts
		e.AddQty("2", -1)
		var m map[string]any
		b, _ := os.ReadFile(filepath.Join(dir, "state.json"))
		if err := json.Unmarshal(b, &m); err != nil || m["changes"] != nil || m["cur"] != nil {
			t.Fatalf("state.json still carries changes or curation: %s", b)
		}
	}
}

func TestTarget(t *testing.T) {
	e, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	<-e.loaded
	e.SetTarget("x", 1200)
	if len(e.st.Watch) != 1 || e.st.Targets["x"] != 1200 {
		t.Fatalf("watch %v targets %v", e.st.Watch, e.st.Targets)
	}
	e.ToggleWatch("x")
	if len(e.st.Watch) != 0 || len(e.st.Targets) != 0 {
		t.Fatalf("unfollowing must drop the target: %v %v", e.st.Watch, e.st.Targets)
	}
}

func TestOldFile(t *testing.T) {
	e := &Engine{ix: &shop.Index{Stores: []core.Store{{FileTime: "202612220600"}, {FileTime: "202612210300"}, {FileTime: "202612180300"}, {}}}}
	for i, want := range []string{"", "", "מחירון מ־18.12", ""} {
		if got := e.oldFile(i); got != want {
			t.Errorf("store %d: %q, want %q", i, got, want)
		}
	}
}

func TestPairNeedsAReason(t *testing.T) {
	e := &Engine{ix: &shop.Index{}}
	if e.pair(shop.Comparison{}) != nil {
		t.Fatal("no pair without two branches")
	}
}
