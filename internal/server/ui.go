package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
)

// uiAssets serves the embedded web UI. index.html links every asset as /ui/v-<content hash>/<name>,
// so the CDN in front of the app (which caches /ui/* by path) fetches new files after each deploy.
type uiAssets struct {
	fsys     fs.FS
	index    []byte
	versions map[string]string // asset name → content hash
}

func newUIAssets(fsys fs.FS) (*uiAssets, error) {
	index, err := fs.ReadFile(fsys, "index.html")
	if err != nil {
		return nil, fmt.Errorf("read index.html: %w", err)
	}
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read ui dir: %w", err)
	}
	versions := make(map[string]string, len(entries))
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || name == "index.html" || strings.HasSuffix(name, ".go") {
			continue
		}
		b, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
		sum := sha256.Sum256(b)
		v := hex.EncodeToString(sum[:])[:12]
		versions[name] = v
		index = bytes.ReplaceAll(index,
			[]byte(`"/ui/`+name+`"`),
			[]byte(`"/ui/v-`+v+`/`+name+`"`))
	}
	return &uiAssets{fsys: fsys, index: index, versions: versions}, nil
}

func (u *uiAssets) serveIndex(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store, must-revalidate")
	_, _ = w.Write(u.index)
}

// serveAsset handles /ui/v-<hash>/<name> (cached for a year when the hash is current) and plain /ui/<name>.
func (u *uiAssets) serveAsset(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/ui/")
	requested := ""
	if strings.HasPrefix(rest, "v-") {
		if i := strings.IndexByte(rest, '/'); i > 0 {
			requested, rest = rest[2:i], rest[i+1:]
		}
	}
	v, ok := u.versions[rest]
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("ETag", `"`+v+`"`)
	if requested == v {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	http.ServeFileFS(w, r, u.fsys, rest)
}
