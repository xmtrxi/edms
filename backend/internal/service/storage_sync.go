package service

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/surrealdb/surrealdb.go"

	"github.com/xmtrxi/edms/internal/database"
	"github.com/xmtrxi/edms/internal/storage"
)

var ErrSyncRunning = errors.New("this storage is already being synced")

var engineSyncs sync.Map

// SyncEngine pulls the files already in an engine into the app. Each file
// lands in a folder named after the engine, with subfolders mirroring the
// storage's directories; files the app already tracks are skipped.
func (s *StorageEngineService) SyncEngine(ctx context.Context, docs *DocumentService, orgID, userID, id string, dryRun bool) (*SyncResult, error) {
	engine, err := s.Get(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	if _, busy := engineSyncs.LoadOrStore(string(engine.ID), true); busy {
		return nil, ErrSyncRunning
	}
	defer engineSyncs.Delete(string(engine.ID))

	ctx = WithActor(ctx, Actor{UserID: userID, OrgID: orgID, OrgRole: database.MembershipRoleAdmin})
	paths, err := docs.listPrefix(ctx, storage.EnginePath(string(engine.ID), ""))
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", engine.Name, err)
	}
	folders := &syncFolders{svc: NewFolderService(s.db), userID: userID, engine: engine, cache: map[string]string{}}
	target := syncTarget{provider: engine.Kind, engineID: string(engine.ID), folderFor: folders.folderFor}

	result := &SyncResult{DryRun: dryRun, Scanned: len(paths)}
	for _, p := range paths {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		imported, importErr := docs.importStorageFile(ctx, userID, p, target, dryRun)
		switch {
		case importErr != nil:
			result.Failed++
			if len(result.Errors) < 20 {
				result.Errors = append(result.Errors, fmt.Sprintf("%s: %v", strings.TrimPrefix(p, storage.EnginePath(string(engine.ID), "")), importErr))
			}
		case imported && dryRun:
			result.WouldImport++
		case imported:
			result.Imported++
		default:
			result.Skipped++
		}
	}
	if !dryRun {
		s.recordSync(ctx, engine, folders.rootID, result)
	}
	return result, nil
}

func (s *StorageEngineService) recordSync(ctx context.Context, engine *database.StorageConnection, rootID string, result *SyncResult) {
	settings := engine.Settings
	if settings == nil {
		settings = map[string]string{}
	}
	if rootID != "" {
		settings["sync_folder_id"] = rootID
	}
	settings["last_sync_at"] = time.Now().UTC().Format(time.RFC3339)
	settings["last_sync"] = fmt.Sprintf("%d imported, %d already known, %d failed", result.Imported, result.Skipped, result.Failed)
	_, _ = surrealdb.Merge[database.StorageConnection](ctx, s.db, mustRecordID(string(engine.ID)), map[string]any{"settings": settings})
}

// SetAutoSync turns hourly syncing of an engine on or off.
func (s *StorageEngineService) SetAutoSync(ctx context.Context, orgID, id string, on bool) error {
	engine, err := s.Get(ctx, orgID, id)
	if err != nil {
		return err
	}
	settings := engine.Settings
	if settings == nil {
		settings = map[string]string{}
	}
	settings["auto_sync"] = strconv.FormatBool(on)
	_, err = surrealdb.Merge[database.StorageConnection](ctx, s.db, mustRecordID(string(engine.ID)), map[string]any{"settings": settings})
	return err
}

// AutoSync syncs every engine that asked to be kept up to date. It is run by
// the maintenance loop as the person who connected each engine.
func (s *StorageEngineService) AutoSync(docs *DocumentService) func(context.Context) error {
	return func(ctx context.Context) error {
		rows, err := queryRows[database.StorageConnection](ctx, s.db, "SELECT * FROM storage_connections WHERE settings.auto_sync = 'true' AND status = 'connected'", nil)
		if err != nil {
			return err
		}
		var errs []error
		for i := range rows {
			engine := &rows[i]
			if _, err := s.SyncEngine(ctx, docs, engine.OrgID, engine.CreatedBy, string(engine.ID), false); err != nil && !errors.Is(err, ErrSyncRunning) {
				errs = append(errs, fmt.Errorf("%s: %w", engine.Name, err))
			}
		}
		return errors.Join(errs...)
	}
}

func (s *DocumentService) listPrefix(ctx context.Context, prefix string) ([]string, error) {
	var paths []string
	var cursor *string
	for {
		batch, next, err := s.storage.List(ctx, prefix, cursor, 500)
		if err != nil {
			return nil, err
		}
		paths = append(paths, batch...)
		if next == nil || *next == "" {
			return paths, nil
		}
		cursor = next
	}
}

type syncFolders struct {
	mu     sync.Mutex
	svc    *FolderService
	userID string
	engine *database.StorageConnection
	rootID string
	cache  map[string]string
}

// folderFor returns the folder a synced file belongs in, creating the
// engine's folder and any subfolders on first use.
func (f *syncFolders) folderFor(ctx context.Context, storagePath string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.rootID == "" {
		root, err := f.root(ctx)
		if err != nil {
			return "", err
		}
		f.rootID = root
	}
	inner := strings.TrimPrefix(storagePath, storage.EnginePath(string(f.engine.ID), ""))
	dir := path.Dir(inner)
	if dir == "." || dir == "/" {
		return f.rootID, nil
	}
	parent := f.rootID
	built := ""
	for _, name := range strings.Split(dir, "/") {
		if name == "" {
			continue
		}
		built = path.Join(built, name)
		if id, ok := f.cache[built]; ok {
			parent = id
			continue
		}
		id, err := f.findOrCreate(ctx, parent, name, nil)
		if err != nil {
			return "", err
		}
		f.cache[built] = id
		parent = id
	}
	return parent, nil
}

func (f *syncFolders) root(ctx context.Context) (string, error) {
	if id := f.engine.Settings["sync_folder_id"]; id != "" {
		if rid, err := database.ParseRecordID(id); err == nil {
			if folder, err := surrealdb.Select[database.Folder](ctx, f.svc.DB, rid); err == nil && folder != nil && folder.ID != "" {
				return id, nil
			}
		}
	}
	engineID := string(f.engine.ID)
	return f.findOrCreate(ctx, "", f.engine.Name, &engineID)
}

func (f *syncFolders) findOrCreate(ctx context.Context, parentID, name string, engineID *string) (string, error) {
	type row struct {
		ID database.RecordID `json:"id"`
	}
	query := "SELECT id FROM folders WHERE org_id = $org AND normalized_name = $name AND "
	if parentID == "" {
		query += "(parent_id = NONE OR parent_id = '')"
	} else {
		query += "parent_id = $parent"
	}
	rows, err := queryRows[row](ctx, f.svc.DB, query+" LIMIT 1", map[string]any{"org": f.engine.OrgID, "name": strings.ToLower(name), "parent": parentID})
	if err != nil {
		return "", err
	}
	if len(rows) > 0 {
		return string(rows[0].ID), nil
	}
	created, err := f.svc.Create(ctx, f.userID, FolderInput{Name: name, ParentID: parentID, InheritPermissions: true, StorageConnectionID: engineID})
	if err != nil {
		return "", err
	}
	return created.ID, nil
}
