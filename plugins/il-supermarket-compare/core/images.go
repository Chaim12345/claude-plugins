package core

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

var (
	imgMu    sync.Mutex
	imgCache = map[string]map[string]imageEntry{} // dataDir -> barcode -> entry
)

// Product photos. The price files have none, so a photo is looked up by barcode, in order:
//  1. Rami Levy's product CDN, which serves photos by item code (85% of a random sample of
//     packaged goods; a missing product returns HTTP 403, never a placeholder image).
//  2. Open Food Facts, an open database (CC BY-SA photos), via its API.
//
// Source 1 belongs to a retailer. Its terms likely don't allow reuse in a public app, so get
// permission (or switch it off with UseChainImages=false) before publishing to the app stores.
var UseChainImages = true

const ramiLevyImage = "https://img.rami-levy.co.il/product/{code}/small.jpg"

// ImageSources are the direct URL templates clients may try in order before calling ResolveImage.
var ImageSources = []string{ramiLevyImage}

// where ResolveImage looks; variables so that tests can point them at a local server
var (
	chainPhoto = ramiLevyImage
	offProduct = "https://world.openfoodfacts.org/api/v2/product/%s.json?fields=image_front_small_url,image_small_url"
)

// Open Food Facts allows 100 product reads a minute; a fast scroll through items without photos must
// not go past that.
const offPerMinute = 60

var offCalls []time.Time // guarded by imgMu

func offAllowed() bool {
	imgMu.Lock()
	defer imgMu.Unlock()
	for len(offCalls) > 0 && time.Since(offCalls[0]) > time.Minute {
		offCalls = offCalls[1:]
	}
	if len(offCalls) >= offPerMinute {
		return false
	}
	offCalls = append(offCalls, time.Now())
	return true
}

// CachedImage is what an earlier lookup found: the URL ("" = no source has one) and whether there was
// a lookup recent enough to trust.
func CachedImage(dataDir, code string) (string, bool) {
	imgMu.Lock()
	defer imgMu.Unlock()
	e, ok := cacheFor(dataDir)[code]
	if !ok || time.Since(time.Unix(e.At, 0)) >= 30*24*time.Hour {
		return "", false
	}
	return e.URL, true
}

var barcodeRx = regexp.MustCompile(`^\d{7,14}$`)

// ResolveImage returns a photo URL for a barcode, or "" if none is known. Results, including misses,
// are cached under dataDir/images.json, so each barcode is looked up at most once a month. A lookup
// that failed (no network, a busy server) is not an answer and is not cached.
func ResolveImage(ctx context.Context, client *http.Client, dataDir, code string) (string, error) {
	if !barcodeRx.MatchString(code) {
		return "", nil
	}
	if u, ok := CachedImage(dataDir, code); ok {
		return u, nil
	}
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	url := ""
	if UseChainImages {
		u := strings.ReplaceAll(chainPhoto, "{code}", code)
		ok, err := isImage(ctx, client, u)
		if err != nil {
			return "", err
		}
		if ok {
			url = u
		}
	}
	if url == "" {
		if !offAllowed() {
			return "", nil
		}
		var err error
		if url, err = openFoodFacts(ctx, client, code); err != nil {
			return "", err
		}
	}
	imgMu.Lock()
	cache := cacheFor(dataDir)
	cache[code] = imageEntry{URL: url, At: time.Now().Unix()}
	saveImageCache(dataDir, cache)
	imgMu.Unlock()
	return url, nil
}

func isImage(ctx context.Context, c *http.Client, u string) (bool, error) {
	req, _ := http.NewRequestWithContext(ctx, "HEAD", u, nil)
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.Do(req)
	if err != nil {
		return false, err
	}
	resp.Body.Close()
	if resp.StatusCode == 429 || resp.StatusCode >= 500 {
		return false, fmt.Errorf("image server: HTTP %d", resp.StatusCode)
	}
	return resp.StatusCode == 200 && strings.HasPrefix(resp.Header.Get("Content-Type"), "image/"), nil
}

func openFoodFacts(ctx context.Context, c *http.Client, code string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf(offProduct, code), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		return "", nil // they do not have the product: an answer
	}
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("Open Food Facts: HTTP %d", resp.StatusCode)
	}
	var r struct {
		Product struct {
			Front string `json:"image_front_small_url"`
			Any   string `json:"image_small_url"`
		} `json:"product"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r); err != nil {
		return "", err
	}
	if r.Product.Front != "" {
		return r.Product.Front, nil
	}
	return r.Product.Any, nil
}

type imageEntry struct {
	URL string `json:"u"`
	At  int64  `json:"t"`
}

// cacheFor returns the in-memory cache for dir, loading it from disk once. Call with imgMu held.
func cacheFor(dir string) map[string]imageEntry {
	if m, ok := imgCache[dir]; ok {
		return m
	}
	m := loadImageCache(dir)
	imgCache[dir] = m
	return m
}

func loadImageCache(dir string) map[string]imageEntry {
	m := map[string]imageEntry{}
	if b, err := os.ReadFile(filepath.Join(dir, "images.json")); err == nil {
		json.Unmarshal(b, &m)
	}
	return m
}

func saveImageCache(dir string, m map[string]imageEntry) {
	os.MkdirAll(dir, 0o755)
	writeJSON(filepath.Join(dir, "images.json"), m)
}
