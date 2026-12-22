package app

import (
	"math"
	"slices"
	"time"

	"github.com/Chaim12345/claude-plugins/plugins/il-supermarket-compare/core/shop"
)

// SetTarget asks for a notice only once a product costs agorot or less, and follows it. 0 goes back
// to a notice on any drop.
func (e *Engine) SetTarget(code string, agorot int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if agorot <= 0 {
		delete(e.st.Targets, code)
	} else {
		if e.st.Targets == nil {
			e.st.Targets = map[string]int{}
		}
		e.st.Targets[code] = agorot
		if !slices.Contains(e.st.Watch, code) {
			e.st.Watch = append(e.st.Watch, code)
		}
	}
	e.save()
}

// history: the product's recorded price moves, newest first. Called with e.mu held.
func (e *Engine) history(code string, max int) []string {
	out := []string{}
	names := map[string]int{}
	for i, s := range e.ix.Stores {
		names[s.ID] = i
	}
	for k := len(e.st.Changes) - 1; k >= 0 && len(out) < max; k-- {
		c := e.st.Changes[k]
		i, ok := names[c.Store]
		if c.Code != code || !ok {
			continue
		}
		day := c.Day
		if t, err := time.Parse("2006-01-02", c.Day); err == nil {
			day = t.Format("2.1")
		}
		arrow := "▼"
		if c.To > c.From {
			arrow = "▲"
		}
		out = append(out, day+" "+arrow+" "+e.ix.StoreName(i)+": "+shop.Money(float64(c.To))+" ₪ (היה "+shop.Money(float64(c.From))+")")
	}
	return out
}

// oldFile says when a branch's prices are from, if they are two days or more behind the newest
// branch's (its file could not be fetched, or it stopped publishing). Called with e.mu held.
func (e *Engine) oldFile(store int) string {
	day := func(s string) (time.Time, bool) {
		if len(s) < 8 {
			return time.Time{}, false
		}
		t, err := time.Parse("20060102", s[:8])
		return t, err == nil
	}
	newest := ""
	for _, s := range e.ix.Stores {
		newest = max(newest, s.FileTime)
	}
	a, ok := day(e.ix.Stores[store].FileTime)
	b, ok2 := day(newest)
	if !ok || !ok2 || b.Sub(a) < 48*time.Hour {
		return ""
	}
	return "מחירון מ־" + a.Format("2.1")
}

// PairView: the basket shared between the two branches that do best together.
type PairView struct {
	A       string   `json:"a"`
	B       string   `json:"b"`
	Total   string   `json:"total"`
	Saving  string   `json:"saving"` // against the best single branch; "" when it only adds products
	More    int      `json:"more"`   // products the best single branch does not have
	AtB     []string `json:"atB"`    // what to buy at B; the rest at A
	Missing []string `json:"missing"`
}

// worthAStop: a second branch is only suggested for this much saving (agorot), or to get more items.
const worthAStop = 500

func (e *Engine) pair(cmp shop.Comparison) *PairView {
	p := cmp.Pair
	if p == nil || len(cmp.Rows) == 0 {
		return nil
	}
	best := cmp.Rows[0]
	more := len(p.Missing) < len(best.Missing)
	saving := float64(best.Total) - math.Round(p.Total)
	if !more && (len(p.Missing) > len(best.Missing) || saving < worthAStop) {
		return nil
	}
	v := &PairView{A: e.ix.StoreName(p.A), B: e.ix.StoreName(p.B), Total: shop.Money(p.Total), AtB: p.AtB, Missing: p.Missing}
	if more {
		v.More = len(best.Missing) - len(p.Missing)
	} else {
		v.Saving = shop.Money(saving)
	}
	return v
}
