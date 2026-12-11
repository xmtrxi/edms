package storage

import (
	"context"
	"io"
	"strings"
	"testing"
)

func TestEnginePath(t *testing.T) {
	if got := EnginePath("", "orgs/a/doc.pdf"); got != "orgs/a/doc.pdf" {
		t.Fatalf("default engine path = %q", got)
	}
	p := EnginePath("storage_connections:abc", "orgs/a/doc.pdf")
	if p != "sc/abc/orgs/a/doc.pdf" {
		t.Fatalf("engine path = %q", p)
	}
	if EngineOf(p) != "abc" || EngineOf("orgs/a/doc.pdf") != "" {
		t.Fatalf("EngineOf mismatch")
	}
	if got := OnSameEngine(p, "orgs/a/v2.pdf"); got != "sc/abc/orgs/a/v2.pdf" {
		t.Fatalf("OnSameEngine = %q", got)
	}
}

func TestRouterRoutesAndMovesAcrossEngines(t *testing.T) {
	ctx := context.Background()
	fallback := OpenLocal(t.TempDir())
	engine := OpenLocal(t.TempDir())
	router := NewRouter(fallback, func(_ context.Context, id string) (Provider, error) {
		if id != "abc" {
			t.Fatalf("resolved unexpected engine %q", id)
		}
		return engine, nil
	})

	onEngine := EnginePath("abc", "docs/a.txt")
	if err := router.Upload(ctx, onEngine, strings.NewReader("hello")); err != nil {
		t.Fatal(err)
	}
	if ok, _ := engine.Exists(ctx, "docs/a.txt"); !ok {
		t.Fatal("file not written to the engine")
	}
	if ok, _ := fallback.Exists(ctx, "docs/a.txt"); ok {
		t.Fatal("file leaked into default storage")
	}
	items, _, err := router.List(ctx, EnginePath("abc", "docs"), nil, 10)
	if err != nil || len(items) != 1 || items[0] != onEngine {
		t.Fatalf("list = %v, %v", items, err)
	}

	if err := router.Move(ctx, onEngine, "docs/b.txt"); err != nil {
		t.Fatal(err)
	}
	if ok, _ := engine.Exists(ctx, "docs/a.txt"); ok {
		t.Fatal("source not removed after cross-engine move")
	}
	reader, err := router.Download(ctx, "docs/b.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()
	if body, _ := io.ReadAll(reader); string(body) != "hello" {
		t.Fatalf("moved content = %q", body)
	}
}
