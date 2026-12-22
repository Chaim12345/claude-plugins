package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResolveImage(t *testing.T) {
	down := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/chain/1111111"):
			w.Header().Set("Content-Type", "image/jpeg")
		case strings.HasPrefix(r.URL.Path, "/chain/"):
			w.WriteHeader(403)
		case down:
			w.WriteHeader(503)
		case strings.HasPrefix(r.URL.Path, "/off/2222222"):
			w.Write([]byte(`{"product":{"image_front_small_url":"https://off/2.jpg"}}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	oldChain, oldOff := chainPhoto, offProduct
	chainPhoto, offProduct = srv.URL+"/chain/{code}", srv.URL+"/off/%s"
	defer func() { chainPhoto, offProduct = oldChain, oldOff }()

	dir, ctx := t.TempDir(), context.Background()
	look := func(code string) string {
		u, _ := ResolveImage(ctx, srv.Client(), dir, code)
		return u
	}
	if u := look("1111111"); u != srv.URL+"/chain/1111111" {
		t.Fatalf("chain photo: %q", u)
	}
	// a busy server is not "no photo"
	if u := look("2222222"); u != "" {
		t.Fatalf("while down: %q", u)
	}
	if _, known := CachedImage(dir, "2222222"); known {
		t.Fatal("a failed lookup was cached")
	}
	down = false
	if u := look("2222222"); u != "https://off/2.jpg" {
		t.Fatalf("Open Food Facts: %q", u)
	}
	if u := look("3333333"); u != "" {
		t.Fatalf("unknown product: %q", u)
	}
	if u, known := CachedImage(dir, "3333333"); !known || u != "" {
		t.Fatalf("a real miss is remembered: %q %v", u, known)
	}
}
