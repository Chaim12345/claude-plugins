package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// StoreRef is a branch the user wants compared.
type StoreRef struct {
	Chain     string   `json:"chain"`    // portal key: shufersal, carrefour, RamiLevi, osherad, ...
	StoreID   string   `json:"store_id"` // as in the chain's Stores file
	ChainName string   `json:"chain_name"`
	Branch    string   `json:"branch"`
	Address   string   `json:"address"`
	Lat       *float64 `json:"lat"`
	Lon       *float64 `json:"lon"`
	Approx    bool     `json:"approx"` // coordinates are a city-centre fallback
	// Alt are other listings of the same shop (same chain name, within DuplicateKm), often on another
	// portal: tried in order when this one publishes nothing.
	Alt []StoreRef `json:"alt,omitempty"`
}

type Config struct {
	Stores    []StoreRef `json:"stores"`
	Areas     []Area     `json:"areas"`
	MinStores int        `json:"min_stores"`
}

// Event reports sync progress. Phase: "check", "download", "cached", "parse", "skip", "promo-parse", "promo-skip", "build", "done".
type Event struct {
	Phase   string `json:"phase"`
	Store   string `json:"store,omitempty"`
	File    string `json:"file,omitempty"`
	Bytes   int64  `json:"bytes,omitempty"`
	Items   int    `json:"items,omitempty"`
	Message string `json:"message,omitempty"`
	Millis  int64  `json:"ms,omitempty"`
}

type Syncer struct {
	DataDir string       // raw/ holds downloaded files, shared by every catalog
	Catalog string       // catalog file name inside DataDir (default catalog.json)
	Client  *http.Client // nil = default with a 5 minute timeout
	OnEvent func(Event)  // optional; may be called from several goroutines
	mu      sync.Mutex
}

func (s *Syncer) emit(e Event) {
	if s.OnEvent != nil {
		s.mu.Lock()
		s.OnEvent(e)
		s.mu.Unlock()
	}
}

// Sync checks every store's portal for its newest PriceFull file, downloads only files it doesn't
// already have, parses them in parallel and writes catalog.json. A store that fails is skipped and
// listed in Catalog.Skipped; Sync only errors if no store at all could be loaded.
func (s *Syncer) Sync(ctx context.Context, cfg Config) (*Catalog, error) {
	start := time.Now()
	raw := filepath.Join(s.DataDir, "raw")
	if err := os.MkdirAll(raw, 0o755); err != nil {
		return nil, err
	}
	if cfg.MinStores <= 0 {
		cfg.MinStores = 3
	}

	results := make([]result, len(cfg.Stores))
	cfg.Stores = append([]StoreRef(nil), cfg.Stores...) // an alternate listing may replace an entry

	// One goroutine per chain: chains in parallel, a chain's own stores in sequence over one login session.
	byChain := map[string][]int{}
	for i, st := range cfg.Stores {
		byChain[st.Chain] = append(byChain[st.Chain], i)
	}
	var wg sync.WaitGroup
	for chain, idxs := range byChain {
		wg.Add(1)
		go func(chain string, idxs []int) {
			defer wg.Done()
			portal, err := NewPortal(chain, s.Client)
			for _, i := range idxs {
				if err != nil {
					results[i].err = err
					continue
				}
				results[i].path, results[i].file, results[i].err = s.fetch(ctx, portal, cfg.Stores[i], raw, "PriceFull", portal.LatestPriceFull)
				if results[i].err == nil {
					// A missing or broken promo file only means no deals for this store.
					var perr error
					results[i].promoPath, results[i].promoFile, perr = s.fetch(ctx, portal, cfg.Stores[i], raw, "PromoFull", portal.LatestPromoFull)
					if perr != nil {
						s.emit(Event{Phase: "promo-skip", Store: cfg.Stores[i].key(), Message: perr.Error()})
					}
				}
			}
		}(chain, idxs)
	}
	wg.Wait()

	// A branch that published nothing may be listed again under another portal: try those listings.
	for i := range cfg.Stores {
		if results[i].err == nil {
			continue
		}
		for _, alt := range cfg.Stores[i].Alt {
			portal, err := NewPortal(alt.Chain, s.Client)
			if err != nil {
				continue
			}
			var r result
			r.path, r.file, r.err = s.fetch(ctx, portal, alt, raw, "PriceFull", portal.LatestPriceFull)
			if r.err != nil {
				continue
			}
			if pp, pf, perr := s.fetch(ctx, portal, alt, raw, "PromoFull", portal.LatestPromoFull); perr == nil {
				r.promoPath, r.promoFile = pp, pf
			}
			s.emit(Event{Phase: "alt", Store: cfg.Stores[i].key(), Message: "using " + alt.key()})
			results[i] = r
			cfg.Stores[i] = alt
			break
		}
	}
	// A cancelled or timed-out sync must not replace a whole catalog with the part it got to.
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// Still nothing: a branch keeps its last downloaded file for a few days rather than vanishing.
	for i := range cfg.Stores {
		if results[i].err == nil {
			continue
		}
		st := cfg.Stores[i]
		for _, ref := range append([]StoreRef{st}, st.Alt...) {
			path, file := cached(raw, ref, "PriceFull")
			if path == "" {
				continue
			}
			r := result{path: path, file: file}
			r.promoPath, r.promoFile = cached(raw, ref, "PromoFull")
			s.emit(Event{Phase: "stale", Store: st.key(), File: file, Message: results[i].err.Error()})
			results[i], cfg.Stores[i] = r, ref
			break
		}
	}

	// Nothing new since the last catalog? Then the answer is the catalog we already have.
	if prev, err := LoadCatalogFile(s.catalogPath()); err == nil && prev.Version == CatalogVersion && unchanged(prev, cfg, results) {
		s.emit(Event{Phase: "done", Message: "unchanged", Items: len(prev.Products), Millis: time.Since(start).Milliseconds()})
		return prev, nil
	}

	// Parse in parallel.
	data := make([]*StoreData, len(cfg.Stores))
	var skipped []string
	var pwg sync.WaitGroup
	var smu sync.Mutex
	for i, r := range results {
		st := cfg.Stores[i]
		label := st.ChainName + " " + st.Branch
		if r.err != nil {
			smu.Lock()
			skipped = append(skipped, fmt.Sprintf("%s: %v", label, r.err))
			smu.Unlock()
			s.emit(Event{Phase: "skip", Store: st.key(), Message: r.err.Error()})
			continue
		}
		pwg.Add(1)
		go func(i int, r result) {
			defer pwg.Done()
			t := time.Now()
			f, err := os.Open(r.path)
			if err == nil {
				var items []Item
				items, err = ParsePriceFile(f)
				f.Close()
				if err == nil && len(items) == 0 {
					err = errors.New("the price file lists no products")
				}
				if err == nil {
					sd := &StoreData{Store: st.toStore(r.file), Items: items}
					if r.promoPath != "" {
						sd.Promos = s.parsePromos(r.promoPath, st)
						if sd.Promos != nil {
							sd.Store.PromoFile = r.promoFile
						}
					}
					data[i] = sd
					s.emit(Event{Phase: "parse", Store: st.key(), Items: len(items), Millis: time.Since(t).Milliseconds()})
					return
				}
			}
			smu.Lock()
			skipped = append(skipped, fmt.Sprintf("%s: %v", label, err))
			smu.Unlock()
			os.Remove(r.path) // a corrupt download shouldn't be reused
		}(i, r)
	}
	pwg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var stores []StoreData
	var keys []string
	for i, d := range data {
		if d != nil {
			stores = append(stores, *d)
			keys = append(keys, cfg.Stores[i].Chain)
		}
	}
	if len(stores) == 0 {
		return nil, errors.New("no store could be loaded: " + strings.Join(skipped, "; "))
	}

	t := time.Now()
	products := BuildCatalog(stores, min(cfg.MinStores, len(stores)), keys)
	cat := &Catalog{
		Version:     CatalogVersion,
		PriceDate:   priceDate(stores),
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Skipped:     skipped,
		Areas:       cfg.Areas,
		Categories:  UsedCategories(products),
		Products:    products,
		Images:      ImageSources,
	}
	cat.Promos, cat.PromoStats = BuildPromos(stores, products)
	cat.PromoNotes = BuildNotes(stores, products)
	if cat.Skipped == nil {
		cat.Skipped = []string{}
	}
	for _, sd := range stores {
		sig := Signals(sd)
		sd.Store.HasSold, sd.Store.HasChg = sig.HasSold, sig.HasChg
		cat.Stores = append(cat.Stores, sd.Store)
	}
	s.emit(Event{Phase: "build", Items: len(products), Millis: time.Since(t).Milliseconds()})

	if err := writeJSON(s.catalogPath(), cat); err != nil {
		return nil, err
	}
	s.emit(Event{Phase: "done", Items: len(products), Millis: time.Since(start).Milliseconds()})
	return cat, nil
}

// parsePromos reads a downloaded PromoFull file; a corrupt one is deleted and ignored.
func (s *Syncer) parsePromos(path string, st StoreRef) *PromoFile {
	f, err := os.Open(path)
	if err == nil {
		var pf *PromoFile
		pf, err = ParsePromoFile(f)
		f.Close()
		if err == nil {
			s.emit(Event{Phase: "promo-parse", Store: st.key(), Items: len(pf.Promos)})
			return pf
		}
	}
	s.emit(Event{Phase: "promo-skip", Store: st.key(), Message: err.Error()})
	os.Remove(path)
	return nil
}

// fetch returns the local path of the store's newest PriceFull, downloading it only if it's new.
func (s *Syncer) fetch(ctx context.Context, p Portal, st StoreRef, raw, kind string, latest func(context.Context, string) (FileRef, error)) (string, string, error) {
	s.emit(Event{Phase: "check", Store: st.key()})
	f, err := latest(ctx, st.StoreID)
	if err != nil {
		return "", "", err
	}
	name := safeName(f.Name)
	if !strings.HasSuffix(name, ".gz") && !strings.HasSuffix(name, ".xml") {
		name += ".gz"
	}
	dst := filepath.Join(raw, st.Chain+"_"+name)
	if _, err := os.Stat(dst); err == nil {
		s.emit(Event{Phase: "cached", Store: st.key(), File: f.Name})
		return dst, f.Name, nil
	}
	t := time.Now()
	rc, err := p.Open(ctx, f)
	if err != nil {
		return "", "", err
	}
	defer rc.Close()
	out, err := os.CreateTemp(raw, ".dl-*") // unique: two syncs may fetch the same file at once
	if err != nil {
		return "", "", err
	}
	tmp := out.Name()
	n, err := io.Copy(out, rc)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = checkDownload(tmp)
	}
	if err != nil {
		os.Remove(tmp)
		return "", "", err
	}
	if err := os.Rename(tmp, dst); err != nil {
		return "", "", err
	}
	s.emit(Event{Phase: "download", Store: st.key(), File: f.Name, Bytes: n, Millis: time.Since(t).Milliseconds()})
	pruneOld(raw, st.Chain+"_", st.StoreID, kind, dst)
	return dst, f.Name, nil
}

// checkDownload rejects what a portal sends in place of a file (an empty body, an error page), so it
// is not kept as this file and is downloaded again next time.
func checkDownload(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	in, err := openXML(f)
	if err != nil {
		return err
	}
	head := make([]byte, 512)
	n, err := io.ReadFull(in, head)
	if n == 0 {
		return fmt.Errorf("the portal sent an empty file: %w", err)
	}
	if low := bytes.ToLower(head[:n]); bytes.Contains(low, []byte("<!doctype html")) || bytes.Contains(low, []byte("<html")) {
		return errors.New("the portal sent a web page instead of the file")
	}
	return nil
}

// maxStale is how long a branch's last download may stand in for one that cannot be fetched.
const maxStale = 4 * 24 * time.Hour

// cached returns the store's most recent download of one kind that is not older than maxStale.
func cached(dir string, st StoreRef, kind string) (path, file string) {
	prefix := st.Chain + "_"
	ents, _ := os.ReadDir(dir)
	var newest time.Time
	for _, e := range ents {
		name := e.Name()
		if !strings.HasPrefix(name, prefix) || !forStore(name, st.StoreID) || !strings.Contains(name, kind) {
			continue
		}
		info, err := e.Info()
		if err != nil || time.Since(info.ModTime()) > maxStale || !info.ModTime().After(newest) {
			continue
		}
		newest, path, file = info.ModTime(), filepath.Join(dir, name), strings.TrimPrefix(name, prefix)
	}
	return path, file
}

// pruneOld deletes this store's older downloads of one kind (PriceFull or PromoFull) so the phone doesn't fill up.
func pruneOld(dir, prefix, storeID, kind, keep string) {
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		p := filepath.Join(dir, e.Name())
		if p != keep && strings.HasPrefix(e.Name(), prefix) && forStore(e.Name(), storeID) && strings.Contains(e.Name(), kind) {
			os.Remove(p)
		}
	}
}

func safeName(n string) string {
	return strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == ':' || r == '?' || r == '&' {
			return '_'
		}
		return r
	}, n)
}

func (st StoreRef) key() string { return st.Chain + ":" + st.StoreID }

// unchanged reports whether every store resolved to the same file the previous catalog was built from.
type result struct {
	path, file string
	err        error
	promoPath  string // "" = the store has no PromoFull file (never an error)
	promoFile  string
}

func unchanged(prev *Catalog, cfg Config, results []result) bool {
	if len(prev.Stores) != len(cfg.Stores) || len(prev.Areas) != len(cfg.Areas) {
		return false
	}
	for i, r := range results {
		if r.err != nil || prev.Stores[i].ID != cfg.Stores[i].key() || prev.Stores[i].File != r.file || prev.Stores[i].PromoFile != r.promoFile {
			return false
		}
	}
	return true
}

func (st StoreRef) toStore(file string) Store {
	return Store{ID: st.key(), Chain: st.ChainName, Branch: st.Branch, Address: st.Address, Lat: st.Lat, Lon: st.Lon,
		Approx: st.Approx, File: file, FileTime: fileStamp(file)}
}

// priceDate is the newest file's date, as YYYY-MM-DD.
func priceDate(stores []StoreData) string {
	best := ""
	for _, s := range stores {
		if len(s.Store.FileTime) >= 8 && s.Store.FileTime > best {
			best = s.Store.FileTime
		}
	}
	if best == "" {
		return time.Now().Format("2006-01-02")
	}
	return best[:4] + "-" + best[4:6] + "-" + best[6:8]
}

func writeJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp := path + ".part"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *Syncer) catalogPath() string {
	name := s.Catalog
	if name == "" {
		name = "catalog.json"
	}
	return filepath.Join(s.DataDir, name)
}

// LoadCatalog reads the default catalog.json written by Sync.
func LoadCatalog(dataDir string) (*Catalog, error) {
	return LoadCatalogFile(filepath.Join(dataDir, "catalog.json"))
}

func LoadCatalogFile(path string) (*Catalog, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Catalog
	return &c, json.Unmarshal(b, &c)
}
