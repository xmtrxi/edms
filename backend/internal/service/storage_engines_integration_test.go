package service

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xmtrxi/edms/internal/config"
	"github.com/xmtrxi/edms/internal/database"
	"github.com/xmtrxi/edms/internal/storage"
)

func TestFolderStorageEngineReceivesUploads(t *testing.T) {
	auth := newTestAuth(t, nil)
	ctx := context.Background()
	ada, _ := auth.Register(ctx, RegisterInput{Email: "ada@example.com", Password: "correct horse"})
	actorCtx := WithActor(ctx, Actor{UserID: string(ada.ID), OrgID: ada.LastOrgID, OrgRole: database.MembershipRoleOwner})

	root := t.TempDir()
	engineDir := filepath.Join(root, "finance")
	cfg := config.Config{StorageProvider: "local", StorageEngines: config.StorageEnginesConfig{LocalRoots: []string{root}}}
	engines := NewStorageEngineService(auth.DB, cfg)

	if _, err := engines.Create(actorCtx, ada.LastOrgID, string(ada.ID), StorageEngineInput{Name: "Outside", Kind: "local", Settings: map[string]string{"path": "/etc"}}); !errors.Is(err, ErrLocalStoragePath) {
		t.Fatalf("a path outside the allowed roots must be refused, got %v", err)
	}
	if err := os.MkdirAll(engineDir, 0o755); err != nil {
		t.Fatal(err)
	}
	engine, err := engines.Create(actorCtx, ada.LastOrgID, string(ada.ID), StorageEngineInput{Name: "Finance", Kind: "local", Settings: map[string]string{"path": engineDir}})
	if err != nil {
		t.Fatal(err)
	}
	if !engine.IsDefault {
		t.Fatal("the first engine should become the default")
	}
	if err := engines.SetDefault(actorCtx, ada.LastOrgID, ""); err != nil {
		t.Fatal(err)
	}

	folders := NewFolderService(auth.DB)
	folder, err := folders.Create(actorCtx, string(ada.ID), FolderInput{Name: "Invoices", InheritPermissions: true, StorageConnectionID: &engine.ID})
	if err != nil {
		t.Fatal(err)
	}
	if folder.StorageConnectionID != engine.ID {
		t.Fatalf("folder engine = %q, want %q", folder.StorageConnectionID, engine.ID)
	}

	builtin := storage.OpenLocal(filepath.Join(root, "builtin"))
	router := storage.NewRouter(builtin, engines.Provider)
	docs := NewDocumentService(cfg, auth.DB, router, nil, nil, nil)
	doc, _, err := docs.Upload(actorCtx, UploadInput{OrgID: ada.LastOrgID, OwnerID: string(ada.ID), FolderID: folder.ID, Name: "Q1.txt", MimeType: "text/plain", File: strings.NewReader("invoice")})
	if err != nil {
		t.Fatal(err)
	}
	if storage.EngineOf(doc.StoragePath) == "" || doc.StorageProvider != "local" {
		t.Fatalf("document stored at %q (%s), want it on the folder's engine", doc.StoragePath, doc.StorageProvider)
	}
	if ok, _ := storage.OpenLocal(engineDir).Exists(ctx, strings.SplitN(doc.StoragePath, "/", 3)[2]); !ok {
		t.Fatal("file not written to the engine's directory")
	}
	reader, err := router.Download(ctx, doc.StoragePath)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(reader)
	_ = reader.Close()
	if string(body) != "invoice" {
		t.Fatalf("read back %q", body)
	}

	if err := engines.Delete(actorCtx, ada.LastOrgID, engine.ID); !errors.Is(err, ErrStorageEngineInUse) {
		t.Fatalf("an engine in use must not be removed, got %v", err)
	}

	loose, _, err := docs.Upload(actorCtx, UploadInput{OrgID: ada.LastOrgID, OwnerID: string(ada.ID), Name: "Loose.txt", MimeType: "text/plain", File: strings.NewReader("loose")})
	if err != nil {
		t.Fatal(err)
	}
	if storage.EngineOf(loose.StoragePath) != "" {
		t.Fatalf("a file outside engine folders should use built-in storage, got %q", loose.StoragePath)
	}

	direct := storage.OpenLocal(engineDir)
	_ = direct.Upload(ctx, "Contracts/2024/Acme.txt", strings.NewReader("acme contract"))
	_ = direct.Upload(ctx, "Readme.txt", strings.NewReader("hello"))
	dry, err := engines.SyncEngine(actorCtx, docs, ada.LastOrgID, string(ada.ID), engine.ID, true)
	if err != nil || dry.WouldImport != 2 || dry.Imported != 0 {
		t.Fatalf("dry run = %+v, %v", dry, err)
	}
	result, err := engines.SyncEngine(actorCtx, docs, ada.LastOrgID, string(ada.ID), engine.ID, false)
	if err != nil || result.Imported != 2 || result.Failed != 0 {
		t.Fatalf("sync = %+v, %v", result, err)
	}
	again, err := engines.SyncEngine(actorCtx, docs, ada.LastOrgID, string(ada.ID), engine.ID, false)
	if err != nil || again.Imported != 0 {
		t.Fatalf("second sync should import nothing new, got %+v, %v", again, err)
	}
	all, err := folders.List(actorCtx, string(ada.ID))
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]string{}
	for _, f := range all {
		byName[f.Name] = f.ParentID
	}
	if _, ok := byName["Finance"]; !ok {
		t.Fatalf("expected a folder named after the engine, got %v", byName)
	}
	if byName["2024"] == "" || byName["Contracts"] == "" {
		t.Fatalf("expected Contracts/2024 subfolders, got %v", byName)
	}
}

