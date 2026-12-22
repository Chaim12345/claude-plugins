package core

import (
	"bytes"
	"compress/gzip"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDamagedFileKeepsEveryRow(t *testing.T) {
	row := func(code, name string) string {
		return "<Item><ItemCode>" + code + "</ItemCode><ItemName>" + name + "</ItemName><ItemPrice>5.90</ItemPrice></Item>"
	}
	doc := `<?xml version="1.0" encoding="utf-8"?><Root><Items>` +
		row("7290000000001", "a\x0bb\x1ac") +
		row("7290000000002", "x&#x1F;y&#3;z") +
		row("7290000000003", "\xe7\xec\xe1 3%") + // "חלב" in windows-1255
		row("7290000000004", "fat <3% and < 1") +
		row("7290000000005", "<![CDATA[salt & <pepper> ]]>") +
		row("7290000000006", "M&M's &amp; &#1488;") +
		`</Items></Root>`
	items, err := ParsePriceFile(strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 6 {
		t.Fatalf("got %d rows, want 6: %+v", len(items), items)
	}
	for i, want := range []string{"abc", "xyz", "חלב 3%", "fat <3% and < 1", "salt & <pepper>", "M&M's & א"} {
		if items[i].Name != want {
			t.Errorf("row %d name = %q, want %q", i, items[i].Name, want)
		}
	}
}

// A file cut off mid-download must still fail, not pass for a short one.
func TestTruncatedFileIsAnError(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	gz.Write([]byte("<Root><Items>" + strings.Repeat("<Item><ItemCode>7290000000001</ItemCode></Item>", 5000) + "</Items></Root>"))
	gz.Close()
	if _, err := ParsePriceFile(bytes.NewReader(buf.Bytes()[:buf.Len()/2])); err == nil {
		t.Fatal("truncated file parsed without an error")
	}
}

func TestCheckDownload(t *testing.T) {
	for body, ok := range map[string]bool{
		"":                             false,
		"<!DOCTYPE html><html></html>": false,
		"\n<HTML><body>busy</body>":    false,
		"<Root><Items></Items></Root>": true,
		"\xef\xbb\xbf<?xml?><Root/>":   true,
	} {
		p := filepath.Join(t.TempDir(), "f")
		os.WriteFile(p, []byte(body), 0o644)
		if got := checkDownload(p) == nil; got != ok {
			t.Errorf("checkDownload(%q) ok = %v, want %v", body, got, ok)
		}
	}
}

func TestOutliers(t *testing.T) {
	nan := math.NaN()
	check := func(prices []float64, chains []string, want ...int) {
		t.Helper()
		got := outliers(prices, chains)
		if len(got) != len(want) {
			t.Errorf("outliers(%v, %v) = %v, want %v", prices, chains, got, want)
			return
		}
		for _, i := range want {
			if !got[i] {
				t.Errorf("outliers(%v, %v) = %v, want %v", prices, chains, got, want)
			}
		}
	}
	check([]float64{6.5, 65}, []string{"a", "b"})                   // nobody to say which is wrong
	check([]float64{6.5, 6.9, 65}, []string{"a", "b", "c"}, 2)      // two chains overrule one
	check([]float64{6.5, 6.9, 65}, []string{"a", "a", "a"}, 2)      // a chain's branches overrule one
	check([]float64{65, 65, 65, 6.5}, []string{"a", "a", "a", "b"}) // branches are one vote
	check([]float64{6.5, nan, 6.9, 0.6}, []string{"a", "b", "b", "c"}, 3)
}

func TestPromoOnChainItem(t *testing.T) {
	products := [][]any{{"a:123", "bread", "bakery", 0, []any{1000}}}
	st := []StoreData{{Store: Store{ID: "a:1"}, Promos: &PromoFile{Notes: []PromoNote{{ID: "n", Codes: []string{"123"}}}}}}
	out := BuildNotes(st, products)
	if len(out[0]) != 1 || out[0][0].Codes[0] != "a:123" {
		t.Fatalf("note on a chain's own item = %+v", out[0])
	}
}
