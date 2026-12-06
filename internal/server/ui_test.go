package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestUIAssetsVersionedLinks(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html": {Data: []byte(`<link href="/ui/style.css"><script src="/ui/app.js"></script>`)},
		"app.js":     {Data: []byte("console.log(1)")},
		"style.css":  {Data: []byte("body{}")},
		"embed.go":   {Data: []byte("package web")},
	}
	ui, err := newUIAssets(fsys)
	if err != nil {
		t.Fatal(err)
	}
	v := ui.versions["app.js"]
	if v == "" || ui.versions["embed.go"] != "" {
		t.Fatalf("versions %+v", ui.versions)
	}

	rec := httptest.NewRecorder()
	ui.serveIndex(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	body := rec.Body.String()
	if !strings.Contains(body, `"/ui/v-`+v+`/app.js"`) || strings.Contains(body, `"/ui/app.js"`) {
		t.Fatalf("index links not versioned: %s", body)
	}
	if rec.Header().Get("Cache-Control") == "" {
		t.Fatal("index must not be cached")
	}

	rec = httptest.NewRecorder()
	ui.serveAsset(rec, httptest.NewRequest(http.MethodGet, "/ui/v-"+v+"/app.js", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "console.log(1)" ||
		!strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("versioned asset: %d %q %q", rec.Code, rec.Body.String(), rec.Header().Get("Cache-Control"))
	}

	rec = httptest.NewRecorder()
	ui.serveAsset(rec, httptest.NewRequest(http.MethodGet, "/ui/v-oldhash/app.js", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("stale version must still serve, uncached: %d %q", rec.Code, rec.Header().Get("Cache-Control"))
	}

	rec = httptest.NewRecorder()
	ui.serveAsset(rec, httptest.NewRequest(http.MethodGet, "/ui/embed.go", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown asset should 404, got %d", rec.Code)
	}
}
