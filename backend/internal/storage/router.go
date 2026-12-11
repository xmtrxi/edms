package storage

import (
	"context"
	"fmt"
	"io"
	"strings"
)

// enginePrefix marks a path stored on an organization's own storage engine:
// "sc/<engine id>/<path on that engine>". Paths without it use the default.
const enginePrefix = "sc/"

// EnginePath returns the path under which p is stored on the given engine.
// An empty engine ID means the installation's default storage.
func EnginePath(engineID, p string) string {
	p = strings.TrimPrefix(p, "/")
	if engineID == "" {
		return p
	}
	return enginePrefix + engineKey(engineID) + "/" + p
}

// EngineOf returns the engine ID a stored path belongs to, or "" for the default.
func EngineOf(p string) string {
	id, _ := splitEngine(p)
	return id
}

// OnSameEngine places p on the same engine as an existing stored path.
func OnSameEngine(existing, p string) string {
	return EnginePath(EngineOf(existing), p)
}

func engineKey(id string) string {
	if _, key, ok := strings.Cut(id, ":"); ok {
		return key
	}
	return id
}

func splitEngine(p string) (string, string) {
	rest, ok := strings.CutPrefix(p, enginePrefix)
	if !ok {
		return "", p
	}
	id, inner, ok := strings.Cut(rest, "/")
	if !ok || id == "" {
		return "", p
	}
	return id, inner
}

// Resolver returns the provider for an organization storage engine.
type Resolver func(ctx context.Context, engineID string) (Provider, error)

// Router sends each call to the engine named by the path's prefix, so the
// rest of the application keeps working with plain paths.
type Router struct {
	fallback Provider
	resolve  Resolver
}

// NewRouter wraps the default provider with per-engine routing.
func NewRouter(fallback Provider, resolve Resolver) *Router {
	return &Router{fallback: fallback, resolve: resolve}
}

// Default returns the installation's default provider.
func (r *Router) Default() Provider { return r.fallback }

func (r *Router) route(ctx context.Context, p string) (Provider, string, error) {
	id, inner := splitEngine(p)
	if id == "" || r.resolve == nil {
		return r.fallback, p, nil
	}
	provider, err := r.resolve(ctx, id)
	if err != nil {
		return nil, "", fmt.Errorf("storage engine %s: %w", id, err)
	}
	return provider, inner, nil
}

func (r *Router) Name() string { return r.fallback.Name() }

func (r *Router) Upload(ctx context.Context, p string, file io.Reader) error {
	provider, inner, err := r.route(ctx, p)
	if err != nil {
		return err
	}
	return provider.Upload(ctx, inner, file)
}

func (r *Router) Download(ctx context.Context, p string) (io.ReadCloser, error) {
	provider, inner, err := r.route(ctx, p)
	if err != nil {
		return nil, err
	}
	return provider.Download(ctx, inner)
}

// Move renames within one engine, or copies across engines then deletes.
func (r *Router) Move(ctx context.Context, previousPath, newPath string) error {
	from, fromInner, err := r.route(ctx, previousPath)
	if err != nil {
		return err
	}
	to, toInner, err := r.route(ctx, newPath)
	if err != nil {
		return err
	}
	if EngineOf(previousPath) == EngineOf(newPath) {
		return from.Move(ctx, fromInner, toInner)
	}
	reader, err := from.Download(ctx, fromInner)
	if err != nil {
		return err
	}
	defer func() { _ = reader.Close() }()
	if err := to.Upload(ctx, toInner, reader); err != nil {
		return err
	}
	return from.Delete(ctx, fromInner)
}

func (r *Router) Delete(ctx context.Context, p string) error {
	provider, inner, err := r.route(ctx, p)
	if err != nil {
		return err
	}
	return provider.Delete(ctx, inner)
}

func (r *Router) HealthCheck(ctx context.Context) error { return r.fallback.HealthCheck(ctx) }

func (r *Router) Exists(ctx context.Context, p string) (bool, error) {
	provider, inner, err := r.route(ctx, p)
	if err != nil {
		return false, err
	}
	return provider.Exists(ctx, inner)
}

func (r *Router) GetUrl(ctx context.Context, p string) (string, error) {
	provider, inner, err := r.route(ctx, p)
	if err != nil {
		return "", err
	}
	return provider.GetUrl(ctx, inner)
}

// List lists the engine named by the prefix and returns paths in routed form.
func (r *Router) List(ctx context.Context, prefix string, cursor *string, limit int) ([]string, *string, error) {
	provider, inner, err := r.route(ctx, prefix)
	if err != nil {
		return nil, nil, err
	}
	items, next, err := provider.List(ctx, inner, cursor, limit)
	if err != nil {
		return nil, nil, err
	}
	if id := EngineOf(prefix); id != "" {
		for i := range items {
			items[i] = EnginePath(id, items[i])
		}
	}
	return items, next, nil
}
