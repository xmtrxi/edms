package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/surrealdb/surrealdb.go"
	"golang.org/x/oauth2"

	"github.com/xmtrxi/edms/internal/config"
	"github.com/xmtrxi/edms/internal/database"
	"github.com/xmtrxi/edms/internal/storage"
	"github.com/xmtrxi/edms/internal/storage/gdrive"
)

var (
	ErrStorageEngineNotFound = errors.New("storage engine not found")
	ErrStorageEngineInUse    = errors.New("this storage engine still holds files or is used by folders")
	ErrStorageKind           = errors.New("unsupported storage type")
	ErrLocalStorageDisabled  = errors.New("local storage is not available on this installation")
	ErrLocalStoragePath      = errors.New("this folder is outside the directories the administrator allows")
	ErrGoogleNotConfigured   = errors.New("Google Drive is not set up on this installation") //nolint:staticcheck // starts with a product name
)

// StorageEngineInput is what an admin sends to add or update an engine.
// Secret fields left empty on update keep their saved values.
type StorageEngineInput struct {
	Name      string            `json:"name"`
	Kind      string            `json:"kind"`
	Settings  map[string]string `json:"settings"`
	Secrets   map[string]string `json:"secrets"`
	IsDefault bool              `json:"is_default"`
}

// StorageEngineView is an engine as the client sees it: no secrets.
type StorageEngineView struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Kind         string            `json:"kind"`
	Settings     map[string]string `json:"settings"`
	SecretFields []string          `json:"secret_fields"`
	IsDefault    bool              `json:"is_default"`
	Status       string            `json:"status"`
	LastError    string            `json:"last_error,omitempty"`
	Folders      int               `json:"folders"`
	AutoSync     bool              `json:"auto_sync"`
	SyncFolderID string            `json:"sync_folder_id,omitempty"`
	LastSyncAt   string            `json:"last_sync_at,omitempty"`
	LastSync     string            `json:"last_sync,omitempty"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
}

// StorageEngineService manages organizations' own storage engines and
// resolves an engine ID to a live provider for the storage router.
type StorageEngineService struct {
	db    *surrealdb.DB
	cfg   config.Config
	cache sync.Map
}

type cachedEngine struct {
	updatedAt time.Time
	provider  storage.Provider
}

var settingFields = map[string][]string{
	database.StorageKindLocal:       {"path"},
	database.StorageKindS3:          {"bucket", "region", "endpoint", "access_key_id"},
	database.StorageKindSharePoint:  {"tenant_id", "client_id", "site_id"},
	database.StorageKindGoogleDrive: {"folder_id", "folder_name", "account"},
}

var secretFields = map[string][]string{
	database.StorageKindS3:          {"secret_access_key"},
	database.StorageKindSharePoint:  {"client_secret"},
	database.StorageKindGoogleDrive: {"refresh_token"},
}

var requiredFields = map[string][]string{
	database.StorageKindLocal:      {"path"},
	database.StorageKindS3:         {"bucket", "region", "access_key_id", "secret_access_key"},
	database.StorageKindSharePoint: {"tenant_id", "client_id", "site_id", "client_secret"},
}

// NewStorageEngineService returns the engine service.
func NewStorageEngineService(db *surrealdb.DB, cfg config.Config) *StorageEngineService {
	return &StorageEngineService{db: db, cfg: cfg}
}

// Kinds lists the engine types this installation can offer.
func (s *StorageEngineService) Kinds() []string {
	kinds := []string{database.StorageKindS3, database.StorageKindSharePoint}
	if s.localAllowed() {
		kinds = append([]string{database.StorageKindLocal}, kinds...)
	}
	if s.cfg.StorageEngines.GoogleEnabled() {
		kinds = append(kinds, database.StorageKindGoogleDrive)
	}
	return kinds
}

func (s *StorageEngineService) localAllowed() bool {
	return s.cfg.Deployment.Mode != config.ModeSaaS && len(s.cfg.StorageEngines.LocalRoots) > 0
}

// List returns the organization's engines with how many folders use each.
func (s *StorageEngineService) List(ctx context.Context, orgID string) ([]StorageEngineView, error) {
	rows, err := queryRows[database.StorageConnection](ctx, s.db, "SELECT * FROM storage_connections WHERE org_id = $org ORDER BY created_at", map[string]any{"org": orgID})
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	type folderCount struct {
		ID    string `json:"storage_connection_id"`
		Count int    `json:"count"`
	}
	usage, err := queryRows[folderCount](ctx, s.db, "SELECT storage_connection_id, count() AS count FROM folders WHERE org_id = $org AND storage_connection_id != NONE GROUP BY storage_connection_id", map[string]any{"org": orgID})
	if err != nil {
		return nil, err
	}
	for _, row := range usage {
		counts[row.ID] = row.Count
	}
	views := make([]StorageEngineView, 0, len(rows))
	for i := range rows {
		views = append(views, s.view(&rows[i], counts[string(rows[i].ID)]))
	}
	return views, nil
}

func (s *StorageEngineService) view(row *database.StorageConnection, folders int) StorageEngineView {
	settings := map[string]string{}
	for _, key := range settingFields[row.Kind] {
		if value := row.Settings[key]; value != "" {
			settings[key] = value
		}
	}
	return StorageEngineView{
		ID: string(row.ID), Name: row.Name, Kind: row.Kind, Settings: settings,
		SecretFields: secretFields[row.Kind], IsDefault: row.IsDefault, Status: row.Status,
		LastError: row.LastError, Folders: folders, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		AutoSync: row.Settings["auto_sync"] == "true", SyncFolderID: row.Settings["sync_folder_id"],
		LastSyncAt: row.Settings["last_sync_at"], LastSync: row.Settings["last_sync"],
	}
}

// Get returns one of the organization's engines.
func (s *StorageEngineService) Get(ctx context.Context, orgID, id string) (*database.StorageConnection, error) {
	rid, err := database.ParseRecordID(id)
	if err != nil {
		return nil, ErrStorageEngineNotFound
	}
	row, err := surrealdb.Select[database.StorageConnection](ctx, s.db, rid)
	if err != nil || row == nil || row.ID == "" || (orgID != "" && row.OrgID != orgID) {
		return nil, ErrStorageEngineNotFound
	}
	return row, nil
}

// Create checks the engine can be reached, then saves it.
func (s *StorageEngineService) Create(ctx context.Context, orgID, userID string, in StorageEngineInput) (*StorageEngineView, error) {
	if in.Kind == database.StorageKindGoogleDrive {
		return nil, errors.New("connect Google Drive by signing in with Google")
	}
	return s.save(ctx, orgID, userID, nil, in)
}

// Update changes an engine's name, settings or credentials.
func (s *StorageEngineService) Update(ctx context.Context, orgID, userID, id string, in StorageEngineInput) (*StorageEngineView, error) {
	row, err := s.Get(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	in.Kind = row.Kind
	return s.save(ctx, orgID, userID, row, in)
}

func (s *StorageEngineService) save(ctx context.Context, orgID, userID string, existing *database.StorageConnection, in StorageEngineInput) (*StorageEngineView, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, errors.New("give the storage a name")
	}
	if _, ok := settingFields[in.Kind]; !ok {
		return nil, ErrStorageKind
	}
	settings := map[string]string{}
	secrets := map[string]string{}
	if existing != nil {
		for key, value := range existing.Settings {
			settings[key] = value
		}
		saved, err := s.openSecrets(existing)
		if err != nil {
			return nil, err
		}
		secrets = saved
	}
	for _, key := range settingFields[in.Kind] {
		if value, ok := in.Settings[key]; ok {
			settings[key] = strings.TrimSpace(value)
		}
	}
	for _, key := range secretFields[in.Kind] {
		if value := strings.TrimSpace(in.Secrets[key]); value != "" {
			secrets[key] = value
		}
	}
	for _, key := range requiredFields[in.Kind] {
		if settings[key] == "" && secrets[key] == "" {
			return nil, fmt.Errorf("%s is required", strings.ReplaceAll(key, "_", " "))
		}
	}
	if in.Kind == database.StorageKindLocal {
		clean, err := s.checkLocalPath(settings["path"])
		if err != nil {
			return nil, err
		}
		settings["path"] = clean
	}
	provider, err := s.open(ctx, in.Kind, settings, secrets)
	if err != nil {
		return nil, err
	}
	if err := provider.HealthCheck(ctx); err != nil {
		return nil, fmt.Errorf("could not reach this storage: %w", err)
	}
	sealed, err := s.sealSecrets(secrets)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	var row *database.StorageConnection
	if existing == nil {
		row, err = surrealdb.Create[database.StorageConnection](ctx, s.db, "storage_connections", &database.StorageConnection{
			OrgID: orgID, Name: in.Name, Kind: in.Kind, Settings: settings, Secrets: sealed,
			Status: database.StorageStatusConnected, CreatedBy: userID, CreatedAt: now, UpdatedAt: now,
		})
	} else {
		row, err = surrealdb.Merge[database.StorageConnection](ctx, s.db, mustRecordID(string(existing.ID)), map[string]any{
			"name": in.Name, "settings": settings, "secrets": sealed,
			"status": database.StorageStatusConnected, "last_error": nil, "updated_at": now,
		})
	}
	if err != nil {
		return nil, err
	}
	if in.IsDefault || (existing == nil && s.count(ctx, orgID) == 1) {
		if err := s.SetDefault(ctx, orgID, string(row.ID)); err != nil {
			return nil, err
		}
		row.IsDefault = true
	}
	view := s.view(row, 0)
	return &view, nil
}

func (s *StorageEngineService) count(ctx context.Context, orgID string) int {
	type total struct {
		Count int `json:"count"`
	}
	rows, err := queryRows[total](ctx, s.db, "SELECT count() AS count FROM storage_connections WHERE org_id = $org GROUP ALL", map[string]any{"org": orgID})
	if err != nil || len(rows) == 0 {
		return 0
	}
	return rows[0].Count
}

func (s *StorageEngineService) checkLocalPath(raw string) (string, error) {
	if !s.localAllowed() {
		return "", ErrLocalStorageDisabled
	}
	clean := filepath.Clean(raw)
	if !filepath.IsAbs(clean) {
		return "", errors.New("use an absolute folder path")
	}
	for _, root := range s.cfg.StorageEngines.LocalRoots {
		root = filepath.Clean(root)
		if rel, err := filepath.Rel(root, clean); err == nil && rel != ".." && !strings.HasPrefix(rel, "../") {
			return clean, nil
		}
	}
	return "", ErrLocalStoragePath
}

// SetDefault makes one engine where new folders store files by default; an
// empty id returns the organization to the built-in storage.
func (s *StorageEngineService) SetDefault(ctx context.Context, orgID, id string) error {
	if id == "" {
		_, err := surrealdb.Query[any](ctx, s.db, "UPDATE storage_connections SET is_default = false WHERE org_id = $org", map[string]any{"org": orgID})
		return err
	}
	if _, err := s.Get(ctx, orgID, id); err != nil {
		return err
	}
	_, err := surrealdb.Query[any](ctx, s.db, "UPDATE storage_connections SET is_default = (id = $id) WHERE org_id = $org", map[string]any{"org": orgID, "id": mustRecordID(id)})
	return err
}

// Default returns the organization's default engine ID, or "" for the built-in storage.
func (s *StorageEngineService) Default(ctx context.Context, orgID string) string {
	if orgID == "" {
		return ""
	}
	type row struct {
		ID database.RecordID `json:"id"`
	}
	rows, err := queryRows[row](ctx, s.db, "SELECT id FROM storage_connections WHERE org_id = $org AND is_default = true LIMIT 1", map[string]any{"org": orgID})
	if err != nil || len(rows) == 0 {
		return ""
	}
	return string(rows[0].ID)
}

// Delete removes an engine that no folder or file uses any more.
func (s *StorageEngineService) Delete(ctx context.Context, orgID, id string) error {
	row, err := s.Get(ctx, orgID, id)
	if err != nil {
		return err
	}
	type total struct {
		Count int `json:"count"`
	}
	prefix := storage.EnginePath(id, "")
	vars := map[string]any{"org": orgID, "id": id, "prefix": prefix}
	folders, err := queryRows[total](ctx, s.db, "SELECT count() AS count FROM folders WHERE org_id = $org AND storage_connection_id = $id GROUP ALL", vars)
	if err != nil {
		return err
	}
	docs, err := queryRows[total](ctx, s.db, "SELECT count() AS count FROM documents WHERE org_id = $org AND string::starts_with(storage_path, $prefix) GROUP ALL", vars)
	if err != nil {
		return err
	}
	if (len(folders) > 0 && folders[0].Count > 0) || (len(docs) > 0 && docs[0].Count > 0) {
		return ErrStorageEngineInUse
	}
	if _, err := surrealdb.Delete[database.StorageConnection](ctx, s.db, mustRecordID(string(row.ID))); err != nil {
		return err
	}
	s.cache.Delete(string(row.ID))
	return nil
}

// Test checks an engine and records whether it is reachable.
func (s *StorageEngineService) Test(ctx context.Context, orgID, id string) (*StorageEngineView, error) {
	row, err := s.Get(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	status, lastError := database.StorageStatusConnected, ""
	provider, err := s.providerFor(ctx, row)
	if err == nil {
		err = provider.HealthCheck(ctx)
	}
	if err != nil {
		status, lastError = database.StorageStatusError, err.Error()
	}
	updated, mergeErr := surrealdb.Merge[database.StorageConnection](ctx, s.db, mustRecordID(string(row.ID)), map[string]any{"status": status, "last_error": lastError})
	if mergeErr != nil {
		return nil, mergeErr
	}
	view := s.view(updated, 0)
	return &view, nil
}

// Provider resolves an engine for the storage router. id may be a bare key.
func (s *StorageEngineService) Provider(ctx context.Context, id string) (storage.Provider, error) {
	if !strings.Contains(id, ":") {
		id = "storage_connections:" + id
	}
	row, err := s.Get(ctx, "", id)
	if err != nil {
		return nil, err
	}
	return s.providerFor(ctx, row)
}

func (s *StorageEngineService) providerFor(ctx context.Context, row *database.StorageConnection) (storage.Provider, error) {
	if cached, ok := s.cache.Load(string(row.ID)); ok && cached.(cachedEngine).updatedAt.Equal(row.UpdatedAt) {
		return cached.(cachedEngine).provider, nil
	}
	secrets, err := s.openSecrets(row)
	if err != nil {
		return nil, err
	}
	provider, err := s.open(context.WithoutCancel(ctx), row.Kind, row.Settings, secrets)
	if err != nil {
		return nil, err
	}
	s.cache.Store(string(row.ID), cachedEngine{updatedAt: row.UpdatedAt, provider: provider})
	return provider, nil
}

func (s *StorageEngineService) open(ctx context.Context, kind string, settings, secrets map[string]string) (storage.Provider, error) {
	switch kind {
	case database.StorageKindLocal:
		if _, err := s.checkLocalPath(settings["path"]); err != nil {
			return nil, err
		}
		return storage.OpenLocal(settings["path"]), nil
	case database.StorageKindS3:
		return storage.OpenS3(config.S3Config{
			Bucket: settings["bucket"], Region: settings["region"], Endpoint: settings["endpoint"],
			AccessKeyID: settings["access_key_id"], SecretAccessKey: secrets["secret_access_key"],
		}), nil
	case database.StorageKindSharePoint:
		return storage.OpenSharePoint(config.SharePointConfig{
			TenantID: settings["tenant_id"], ClientID: settings["client_id"], SiteID: settings["site_id"],
			ClientSecret: secrets["client_secret"],
		})
	case database.StorageKindGoogleDrive:
		if !s.cfg.StorageEngines.GoogleEnabled() {
			return nil, ErrGoogleNotConfigured
		}
		token := &oauth2.Token{RefreshToken: secrets["refresh_token"]}
		return gdrive.New(ctx, s.googleOAuth(), token, settings["folder_id"]), nil
	}
	return nil, ErrStorageKind
}

func (s *StorageEngineService) googleOAuth() *oauth2.Config {
	c := s.cfg.StorageEngines
	return gdrive.OAuthConfig(c.GoogleClientID, c.GoogleClientSecret, c.GoogleRedirectURL)
}

func (s *StorageEngineService) sealSecrets(secrets map[string]string) (string, error) {
	if len(secrets) == 0 {
		return "", nil
	}
	raw, err := json.Marshal(secrets)
	if err != nil {
		return "", err
	}
	return sealSecret(secretKey(s.cfg), string(raw))
}

func (s *StorageEngineService) openSecrets(row *database.StorageConnection) (map[string]string, error) {
	secrets := map[string]string{}
	if row.Secrets == "" {
		return secrets, nil
	}
	plain, err := openSecret(secretKey(s.cfg), row.Secrets)
	if err != nil {
		return nil, errors.New("saved credentials could not be read; enter them again")
	}
	if err := json.Unmarshal([]byte(plain), &secrets); err != nil {
		return nil, err
	}
	return secrets, nil
}

// EngineForFolder returns the engine new files in a folder are stored on:
// the folder's own, else its nearest ancestor's, else the organization default.
func (s *StorageEngineService) EngineForFolder(ctx context.Context, orgID, folderID string) string {
	if folderID != "" {
		if rid, err := database.ParseRecordID(folderID); err == nil {
			if folder, err := surrealdb.Select[database.Folder](ctx, s.db, rid); err == nil && folder != nil {
				if folder.StorageConnectionID != "" {
					return folder.StorageConnectionID
				}
				for i := len(folder.AncestorIDs) - 1; i >= 0; i-- {
					if id := s.folderEngine(ctx, folder.AncestorIDs[i]); id != "" {
						return id
					}
				}
			}
		}
	}
	return s.Default(ctx, orgID)
}

func (s *StorageEngineService) folderEngine(ctx context.Context, folderID string) string {
	rid, err := database.ParseRecordID(folderID)
	if err != nil {
		return ""
	}
	folder, err := surrealdb.Select[database.Folder](ctx, s.db, rid)
	if err != nil || folder == nil {
		return ""
	}
	return folder.StorageConnectionID
}
