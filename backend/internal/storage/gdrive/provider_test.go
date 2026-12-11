package gdrive

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
)

type fakeFile struct {
	meta    driveFile
	content []byte
}

// fakeDrive implements the slice of the Drive v3 API the provider uses.
func fakeDrive(t *testing.T) *httptest.Server {
	var mu sync.Mutex
	files := map[string]*fakeFile{"root-folder": {meta: driveFile{ID: "root-folder"}}}
	next := 0
	hashQuery := regexp.MustCompile(`value='([0-9a-f]+)'`)
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		path := r.URL.Path
		switch {
		case r.Method == http.MethodGet && path == "/drive/v3/files":
			q := r.URL.Query().Get("q")
			out := []driveFile{}
			for id, f := range files {
				if id == "root-folder" {
					continue
				}
				if m := hashQuery.FindStringSubmatch(q); m != nil && f.meta.AppProps[pathKey] != m[1] {
					continue
				}
				out = append(out, f.meta)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"files": out})
		case r.Method == http.MethodPost && path == "/upload/drive/v3/files", r.Method == http.MethodPatch && strings.HasPrefix(path, "/upload/drive/v3/files/"):
			var meta driveFile
			_ = json.NewDecoder(r.Body).Decode(&meta)
			id := strings.TrimPrefix(path, "/upload/drive/v3/files/")
			if r.Method == http.MethodPost {
				next++
				id = fmt.Sprintf("f%d", next)
				meta.ID = id
				files[id] = &fakeFile{meta: meta}
			} else {
				meta.ID = id
				files[id].meta = meta
			}
			w.Header().Set("Location", server.URL+"/session/"+id)
		case r.Method == http.MethodPut && strings.HasPrefix(path, "/session/"):
			body, _ := io.ReadAll(r.Body)
			if r.ContentLength != int64(len(body)) {
				t.Errorf("upload sent Content-Length %d for %d bytes", r.ContentLength, len(body))
			}
			files[strings.TrimPrefix(path, "/session/")].content = body
		case strings.HasPrefix(path, "/drive/v3/files/"):
			id := strings.TrimPrefix(path, "/drive/v3/files/")
			f, ok := files[id]
			if !ok {
				http.NotFound(w, r)
				return
			}
			switch r.Method {
			case http.MethodGet:
				if r.URL.Query().Get("alt") == "media" {
					_, _ = w.Write(f.content)
					return
				}
				_ = json.NewEncoder(w).Encode(f.meta)
			case http.MethodPatch:
				var meta driveFile
				_ = json.NewDecoder(r.Body).Decode(&meta)
				meta.ID = id
				f.meta = meta
			case http.MethodDelete:
				delete(files, id)
			}
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
	}))
	return server
}

func TestProviderStoresFindsMovesAndDeletes(t *testing.T) {
	server := fakeDrive(t)
	defer server.Close()
	apiBase, uploadAPI = server.URL+"/drive/v3", server.URL+"/upload/drive/v3"
	ctx := context.Background()
	p := &Provider{client: server.Client(), folderID: "root-folder"}

	if err := p.HealthCheck(ctx); err != nil {
		t.Fatal(err)
	}
	if err := p.Upload(ctx, "orgs/a/documents/doc_1/original.pdf", strings.NewReader("v1")); err != nil {
		t.Fatal(err)
	}
	if err := p.Upload(ctx, "orgs/a/documents/doc_1/original.pdf", strings.NewReader("v1-replaced")); err != nil {
		t.Fatal(err)
	}
	items, _, err := p.List(ctx, "orgs/a", nil, 10)
	if err != nil || len(items) != 1 {
		t.Fatalf("re-upload should replace, not duplicate: %v %v", items, err)
	}
	reader, err := p.Download(ctx, "orgs/a/documents/doc_1/original.pdf")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(reader)
	_ = reader.Close()
	if string(body) != "v1-replaced" {
		t.Fatalf("downloaded %q", body)
	}

	if err := p.Move(ctx, "orgs/a/documents/doc_1/original.pdf", "orgs/a/documents/doc_1/renamed.pdf"); err != nil {
		t.Fatal(err)
	}
	if ok, _ := p.Exists(ctx, "orgs/a/documents/doc_1/original.pdf"); ok {
		t.Fatal("old path still resolves after move")
	}
	if ok, _ := p.Exists(ctx, "orgs/a/documents/doc_1/renamed.pdf"); !ok {
		t.Fatal("new path does not resolve after move")
	}
	if err := p.Delete(ctx, "orgs/a/documents/doc_1/renamed.pdf"); err != nil {
		t.Fatal(err)
	}
	if err := p.Delete(ctx, "orgs/a/documents/doc_1/renamed.pdf"); err != nil {
		t.Fatalf("deleting a missing file should succeed: %v", err)
	}
}
