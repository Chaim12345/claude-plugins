// Package app is the whole app's logic and state in Go: the place and the branches, the cart, club
// cards, syncs, the catalog index, deals, the basket comparison and the AI work. The native UI
// (Kotlin/Compose, via the droid package) only draws what it returns: every method answers with
// JSON shaped for one screen, with prices already formatted and labels in Hebrew.
package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	core "github.com/Chaim12345/claude-plugins/plugins/il-supermarket-compare/core"
	"github.com/Chaim12345/claude-plugins/plugins/il-supermarket-compare/core/ai"
	"github.com/Chaim12345/claude-plugins/plugins/il-supermarket-compare/core/shop"
)

// Place is where the user shops.
type Place struct {
	Name   string  `json:"name"`
	Lat    float64 `json:"lat"`
	Lon    float64 `json:"lon"`
	Radius float64 `json:"radius"`
}

// State is everything the user set, saved in state.json.
type State struct {
	Place   *Place             `json:"place,omitempty"`
	Cart    map[string]float64 `json:"cart"`
	Off     []string           `json:"off"`  // store ids left out of the comparison
	Club    shop.Club          `json:"club"` // chains whose club card the user has
	Watch   []string           `json:"watch"`
	Freq    map[string]int     `json:"freq"` // times each product went into the cart
	AI      ai.Config          `json:"ai"`
	Usage   Usage              `json:"usage"`
	Images  bool               `json:"images"` // show product photos
	Lists   []List             `json:"lists"`
	Checked map[string]bool    `json:"checked"`           // in-store checklist ticks
	Photos  map[string]string  `json:"photos,omitempty"`  // product -> the user's own photo (a file in <dir>/photos)
	Targets map[string]int     `json:"targets,omitempty"` // watched product -> the price (agorot) worth a notice
	Notices []Notice           `json:"notices"`           // watched products that got cheaper
	Changes []Change           `json:"-"`                 // price moves, last 30 days (changes.json)
	Cur     *shop.Curation     `json:"-"`                 // cleaned names and merged barcodes (curation.json)
}

// Usage counts today's classification requests against the daily cap.
type Usage struct {
	Day string `json:"day"`
	N   int    `json:"n"`
}

// Event is pushed to the UI when something changed in the background.
type Event struct {
	Type string `json:"type"` // "sync", "catalog", "state", "ai"
	Msg  string `json:"msg,omitempty"`
	Done int    `json:"done,omitempty"`
	Of   int    `json:"of,omitempty"`
}

// OnPanic receives a recovered panic from a background goroutine (droid logs it to a file).
var OnPanic = func(string) {}

// safe is deferred at the top of every goroutine: a bug in one background job is logged, not fatal.
func safe(what string) {
	if r := recover(); r != nil {
		OnPanic(what + ": " + fmt.Sprint(r) + "\n" + string(debug.Stack()))
	}
}

// Engine is the app. One per process (see droid).
type Engine struct {
	dir string
	cl  *ai.Client

	mu       sync.RWMutex
	st       State
	ix       *shop.Index
	deals    *dealSet // the deals at the active branches, the model's answers applied
	dealsKey string
	todoMu   sync.Mutex
	todo     catalogTodo
	store    *ai.Store
	verdicts *ai.Verdicts

	syncing  bool
	syncMsg  string
	syncErr  string
	syncStop context.CancelFunc
	aiRun    *aiStatus
	aiStop   context.CancelFunc
	building bool
	aiwg     sync.WaitGroup // the AI delta that follows a sync
	loaded   chan struct{}  // closed once the saved catalog has been read at start-up
	log      ring

	emit func(Event)
}

type aiStatus struct {
	Kind  string `json:"kind"` // "enrich", "check"
	Done  int    `json:"done"`
	Of    int    `json:"of"`
	Added int    `json:"added"`
	Err   string `json:"err,omitempty"`
	At    int64  `json:"at,omitempty"`
	Live  bool   `json:"live"`
}

// Open loads the saved state, the AI records and the last catalog (indexed in the background).
func Open(dir string) (*Engine, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	e := &Engine{dir: dir, cl: ai.DefaultClient, emit: func(Event) {}, loaded: make(chan struct{})}
	e.st = State{Cart: map[string]float64{}, Club: shop.Club{}, Freq: map[string]int{}, AI: ai.DefaultConfig(), Images: true}
	e.loadState()
	if e.st.Cart == nil {
		e.st.Cart = map[string]float64{}
	}
	if e.st.Club == nil {
		e.st.Club = shop.Club{}
	}
	if e.st.Freq == nil {
		e.st.Freq = map[string]int{}
	}
	if e.st.Cur == nil {
		e.st.Cur = shop.NewCuration()
	}
	e.st.Cur.Fill()
	st, err := ai.OpenStore(dir)
	if err != nil {
		return nil, err
	}
	e.store, e.verdicts = st, ai.OpenVerdicts(dir)
	go func() {
		defer close(e.loaded)
		defer safe("load catalog")
		e.loadCatalog(false)
	}()
	e.logf("app", "start")
	return e, nil
}

// SetEmitter sets where background events go (the UI's listener).
func (e *Engine) SetEmitter(f func(Event)) {
	e.mu.Lock()
	e.emit = f
	e.mu.Unlock()
}

func (e *Engine) send(ev Event) {
	e.mu.RLock()
	f := e.emit
	e.mu.RUnlock()
	f(ev)
}

// loadCatalog reads catalog.json and builds the index; afterSync starts the AI work.
func (e *Engine) loadCatalog(afterSync bool) {
	b, err := os.ReadFile(filepath.Join(e.dir, "catalog.json"))
	if err != nil {
		return
	}
	e.mu.Lock()
	e.building = true
	cur := e.st.Cur.Clone()
	e.mu.Unlock()
	ix, err := shop.Load(b, e.store.Records(), cur)
	e.mu.Lock()
	e.building = false
	if err == nil {
		old := e.ix
		e.ix, e.deals, e.dealsKey = ix, nil, ""
		e.remapAliases(ix.Alias)
		if afterSync && old != nil && old.Cat.GeneratedAt != ix.Cat.GeneratedAt {
			e.diff(old, ix) // which prices moved, and notices for watched products
			e.saveChanges()
			e.save()
		}
	} else {
		e.logf("catalog", "שגיאה: %v", err)
	}
	e.mu.Unlock()
	e.send(Event{Type: "catalog"})
	if afterSync {
		e.aiwg.Add(1)
		go func() { defer e.aiwg.Done(); defer safe("ai"); e.autoAI() }()
	}
}

// active: the indexes of the stores being compared.
func (e *Engine) active() []int {
	if e.ix == nil {
		return nil
	}
	var out []int
	for i, s := range e.ix.Stores {
		if !slices.Contains(e.st.Off, s.ID) {
			out = append(out, i)
		}
	}
	return out
}

// dealSet is what the screens derive from one build of the deals, so that a tap does not redo it.
type dealSet struct {
	ix          *shop.Index
	all         []*shop.Deal
	one         []*shop.Deal // one per chain and product
	best, stock []*shop.Deal
	checked     int // flagged "check at the till" that are still real

	indexOnce sync.Once
	index     []IndexRow // price index per branch, filled when Home first asks
}

func (e *Engine) dealsCacheKey() string {
	var club []string
	for k, v := range e.st.Club {
		if v {
			club = append(club, k)
		}
	}
	sort.Strings(club)
	return strings.Join(e.st.Off, ",") + "|" + strings.Join(club, ",")
}

// dealsNow: the deals at the active branches, built once per catalog / branches / club cards.
func (e *Engine) dealsNow() *dealSet {
	// the usual case needs only the read lock, so screens don't queue behind each other
	e.mu.RLock()
	d := e.deals
	fresh := d != nil && d.ix == e.ix && e.dealsKey == e.dealsCacheKey()
	e.mu.RUnlock()
	if fresh {
		return d
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ix == nil {
		return &dealSet{}
	}
	key := e.dealsCacheKey()
	if e.deals == nil || e.deals.ix != e.ix || e.dealsKey != key {
		now := time.Now()
		d := &dealSet{ix: e.ix, all: e.ix.BuildDeals(e.active(), e.st.Club, now)}
		e.verdicts.Apply(d.all, now)
		d.one = shop.OnePerChainProduct(d.all)
		d.best, d.stock = shop.BestOfWeek(d.one, 10, 3), shop.StockUp(d.one, 10)
		for _, x := range d.all {
			if x.Confidence == "check" && x.Verdict == "real" && x.AI != "no" {
				d.checked++
			}
		}
		e.deals, e.dealsKey = d, key
	}
	return e.deals
}

// ---------- the place and sync ----------

const nearbyMax = 18

// SetPlace saves where the user shops and syncs its branches.
func (e *Engine) SetPlace(p Place) {
	if p.Radius <= 0 {
		p.Radius = 4
	}
	e.mu.Lock()
	e.st.Place, e.st.Off = &p, nil
	e.save()
	e.mu.Unlock()
	e.Sync()
}

// Sync downloads whatever is new for the place's branches and rebuilds the catalog, in the background.
func (e *Engine) Sync() {
	e.mu.Lock()
	if e.syncing || e.st.Place == nil {
		e.mu.Unlock()
		return
	}
	p := *e.st.Place
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	e.syncing, e.syncMsg, e.syncErr, e.syncStop = true, "מחפש סניפים…", "", cancel
	e.mu.Unlock()
	e.send(Event{Type: "sync", Msg: "מחפש סניפים…"})
	go func() {
		defer safe("sync")
		defer cancel()
		err := e.syncNow(ctx, p)
		if err == nil {
			// the new catalog is read and compared with the old one (price moves, notices) before
			// the sync counts as finished: RefreshNow must not load it a second time in parallel,
			// which would make the comparison see two equal catalogs and lose the notices
			e.loadCatalog(true)
		}
		e.mu.Lock()
		e.syncing, e.syncStop = false, nil
		if err != nil {
			e.syncErr = err.Error()
		}
		msg := e.syncErr
		e.mu.Unlock()
		if err != nil {
			e.send(Event{Type: "sync", Msg: msg})
			return
		}
		e.send(Event{Type: "sync"})
	}()
}

func (e *Engine) syncNow(ctx context.Context, p Place) error {
	t0 := time.Now()
	e.logf("sync", "start: %s (%.3f, %.3f) r=%.0f", p.Name, p.Lat, p.Lon, p.Radius)
	e.discover(ctx)
	d, err := core.LoadDirectory(e.dir)
	if err != nil {
		return err
	}
	near := d.Nearby(p.Lat, p.Lon, p.Radius, nearbyMax)
	if len(near) == 0 {
		return errors.New("אין סניפים מוכרים בטווח הזה. נסו מרחק גדול יותר.")
	}
	cfg := core.ConfigFor(near, p.Name, p.Lat, p.Lon)
	parsed := 0
	s := &core.Syncer{DataDir: e.dir, OnEvent: func(ev core.Event) {
		if (ev.Phase == "skip" || ev.Phase == "alt") && ev.Message != "" {
			e.logf("portal", "%s %s: %s", ev.Phase, ev.Store, ev.Message) // a branch's file failed, or another listing was used
		}
		msg := ""
		switch ev.Phase {
		case "download", "cached", "skip":
			msg = "בודק מחירונים חדשים…"
		case "parse":
			parsed++
			msg = "מעבד מחירונים… " + itoa(parsed) + " סניפים"
		case "build":
			msg = "בונה את הקטלוג…"
		default:
			return
		}
		e.mu.Lock()
		e.syncMsg = msg
		e.mu.Unlock()
		e.send(Event{Type: "sync", Msg: msg})
	}}
	_, err = s.Sync(ctx, cfg)
	if err != nil {
		e.logf("sync", "נכשל: %v", err)
	} else {
		e.logf("sync", "הסתיים: %d סניפים, %.1f שניות", len(near), time.Since(t0).Seconds())
	}
	return err
}

// CancelSync stops a running sync.
func (e *Engine) CancelSync() {
	e.mu.Lock()
	if e.syncStop != nil {
		e.syncStop()
	}
	e.mu.Unlock()
}

// Geocode finds an address: {"found":bool,"lat":..,"lon":..}.
func (e *Engine) Geocode(q string) (lat, lon float64, ok bool, err error) {
	g := core.NewGeocoder(filepath.Join(e.dir, "geocode.json"))
	ll, ok, err := g.LookupAddress(context.Background(), q)
	g.Save()
	return ll[0], ll[1], ok, err
}

// ---------- the cart and settings ----------

// SetQty sets a cart quantity (0 removes it) and returns the number of items in the cart.
func (e *Engine) SetQty(code string, q float64) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.setQty(code, q)
}

// AddQty changes a cart quantity by delta, so quick taps add up instead of overwriting each other
// with what the screen last showed.
func (e *Engine) AddQty(code string, delta float64) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.setQty(code, e.st.Cart[code]+delta)
}

func (e *Engine) setQty(code string, q float64) int {
	if q <= 0 {
		delete(e.st.Cart, code)
	} else {
		if _, had := e.st.Cart[code]; !had {
			e.st.Freq[code]++
		}
		e.st.Cart[code] = q
	}
	e.save()
	return len(e.st.Cart)
}

func (e *Engine) ClearCart() {
	e.mu.Lock()
	e.st.Cart, e.st.Checked = map[string]float64{}, nil
	e.save()
	e.mu.Unlock()
}

// ToggleStore includes or leaves out a branch.
func (e *Engine) ToggleStore(id string) {
	e.mu.Lock()
	if i := slices.Index(e.st.Off, id); i >= 0 {
		e.st.Off = slices.Delete(e.st.Off, i, i+1)
	} else {
		e.st.Off = append(e.st.Off, id)
	}
	e.save()
	e.mu.Unlock()
}

func (e *Engine) SetClub(chain string, on bool) {
	e.mu.Lock()
	e.st.Club[chain] = on
	e.save()
	e.mu.Unlock()
}

func (e *Engine) ToggleWatch(code string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if i := slices.Index(e.st.Watch, code); i >= 0 {
		e.st.Watch = slices.Delete(e.st.Watch, i, i+1)
		delete(e.st.Targets, code)
		e.save()
		return false
	}
	e.st.Watch = append(e.st.Watch, code)
	e.save()
	return true
}

func (e *Engine) SetImages(on bool) {
	e.mu.Lock()
	e.st.Images = on
	e.save()
	e.mu.Unlock()
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// RefreshNow syncs the saved place and waits for it (the daily background job), then runs the AI
// delta. Returns "" or the error.
func (e *Engine) RefreshNow(timeoutSec int) string {
	<-e.loaded // the saved catalog first: the new one is compared with it
	e.Sync()
	deadline := time.Now().Add(time.Duration(timeoutSec) * time.Second)
	for time.Now().Before(deadline) {
		e.mu.RLock()
		busy, err := e.syncing, e.syncErr
		e.mu.RUnlock()
		if !busy {
			if err != "" {
				return err
			}
			// the sync already loaded the catalog and started the AI delta: wait for it
			done := make(chan struct{})
			go func() { e.aiwg.Wait(); close(done) }()
			select {
			case <-done:
				return ""
			case <-time.After(time.Until(deadline)):
				e.StopAI()
				return "timeout"
			}
		}
		time.Sleep(time.Second)
	}
	e.CancelSync()
	return "timeout"
}
