// Package gdrive stores files in a Google Drive folder using only the
// drive.file scope: the app sees the files it created and nothing else, which
// keeps it clear of Google's restricted-scope verification.
package gdrive

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"

	"golang.org/x/oauth2"
)

const (
	// ScopeFile limits access to files this app creates or the user opens with it.
	ScopeFile  = "https://www.googleapis.com/auth/drive.file"
	pathKey    = "edms_path"
	folderMIME = "application/vnd.google-apps.folder"
)

var (
	apiBase   = "https://www.googleapis.com/drive/v3"
	uploadAPI = "https://www.googleapis.com/upload/drive/v3"
)

// ErrNotFound is returned when no file is stored at a path.
var ErrNotFound = errors.New("file not found in Google Drive")

// Endpoint is Google's OAuth 2.0 endpoint.
var Endpoint = oauth2.Endpoint{
	AuthURL:  "https://accounts.google.com/o/oauth2/v2/auth",
	TokenURL: "https://oauth2.googleapis.com/token",
}

// OAuthConfig returns the OAuth client used to connect Drive accounts.
func OAuthConfig(clientID, clientSecret, redirectURL string) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		RedirectURL:  redirectURL,
		Endpoint:     Endpoint,
		Scopes:       []string{ScopeFile, "openid", "email"},
	}
}

// Provider keeps every file flat in one Drive folder, finding each by a hash
// of its storage path kept in the file's app properties.
type Provider struct {
	client   *http.Client
	folderID string
}

// New returns a provider that stores files in folderID.
func New(ctx context.Context, conf *oauth2.Config, token *oauth2.Token, folderID string) *Provider {
	return &Provider{client: conf.Client(ctx, token), folderID: folderID}
}

func (p *Provider) Name() string { return "gdrive" }

type driveFile struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	WebViewLink string            `json:"webViewLink"`
	Trashed     bool              `json:"trashed"`
	AppProps    map[string]string `json:"appProperties,omitempty"`
}

func pathHash(p string) string {
	sum := sha256.Sum256([]byte(strings.TrimPrefix(p, "/")))
	return hex.EncodeToString(sum[:20])
}

func displayName(p string) string {
	p = strings.TrimPrefix(p, "/")
	if dir := path.Base(path.Dir(p)); dir != "." && dir != "/" {
		return dir + "-" + path.Base(p)
	}
	return path.Base(p)
}

func (p *Provider) do(req *http.Request, out any) error {
	res, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
		return fmt.Errorf("google drive: %s: %s", res.Status, strings.TrimSpace(string(body)))
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}

func (p *Provider) find(ctx context.Context, filePath string) (*driveFile, error) {
	q := fmt.Sprintf("'%s' in parents and trashed = false and appProperties has { key='%s' and value='%s' }", p.folderID, pathKey, pathHash(filePath))
	u := apiBase + "/files?" + url.Values{"q": {q}, "fields": {"files(id,name,description,webViewLink)"}, "pageSize": {"1"}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	var out struct {
		Files []driveFile `json:"files"`
	}
	if err := p.do(req, &out); err != nil {
		return nil, err
	}
	if len(out.Files) == 0 {
		return nil, ErrNotFound
	}
	return &out.Files[0], nil
}

func (p *Provider) metadata(filePath string, withParent bool) map[string]any {
	meta := map[string]any{
		"name":          displayName(filePath),
		"description":   strings.TrimPrefix(filePath, "/"),
		"appProperties": map[string]string{pathKey: pathHash(filePath)},
	}
	if withParent {
		meta["parents"] = []string{p.folderID}
	}
	return meta
}

// Upload creates or replaces the file at filePath.
func (p *Provider) Upload(ctx context.Context, filePath string, file io.Reader) error {
	spool, size, err := spoolToDisk(file)
	if err != nil {
		return err
	}
	defer func() { _ = spool.Close(); _ = os.Remove(spool.Name()) }()

	existing, err := p.find(ctx, filePath)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	method, target := http.MethodPost, uploadAPI+"/files?uploadType=resumable"
	meta := p.metadata(filePath, true)
	if existing != nil {
		method, target = http.MethodPatch, uploadAPI+"/files/"+existing.ID+"?uploadType=resumable"
		meta = p.metadata(filePath, false)
	}
	body, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	req.Header.Set("X-Upload-Content-Length", fmt.Sprint(size))
	res, err := p.client.Do(req)
	if err != nil {
		return err
	}
	_ = res.Body.Close()
	location := res.Header.Get("Location")
	if res.StatusCode != http.StatusOK || location == "" {
		return fmt.Errorf("google drive: could not start upload: %s", res.Status)
	}
	put, err := http.NewRequestWithContext(ctx, http.MethodPut, location, spool)
	if err != nil {
		return err
	}
	put.ContentLength = size
	return p.do(put, nil)
}

func spoolToDisk(file io.Reader) (*os.File, int64, error) {
	spool, err := os.CreateTemp("", "gdrive-upload-*")
	if err != nil {
		return nil, 0, err
	}
	size, err := io.Copy(spool, file)
	if err == nil {
		_, err = spool.Seek(0, io.SeekStart)
	}
	if err != nil {
		_ = spool.Close()
		_ = os.Remove(spool.Name())
		return nil, 0, err
	}
	return spool, size, nil
}

// Download streams the file stored at filePath.
func (p *Provider) Download(ctx context.Context, filePath string) (io.ReadCloser, error) {
	file, err := p.find(ctx, filePath)
	if err != nil {
		return nil, err
	}
	return p.DownloadByID(ctx, file.ID)
}

// DownloadByID streams a Drive file by its Drive ID.
func (p *Provider) DownloadByID(ctx context.Context, id string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiBase+"/files/"+url.PathEscape(id)+"?alt=media", nil)
	if err != nil {
		return nil, err
	}
	res, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		_ = res.Body.Close()
		if res.StatusCode == http.StatusNotFound {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("google drive: download failed: %s", res.Status)
	}
	return res.Body, nil
}

// Move re-labels the file under its new path; the Drive file keeps its ID.
func (p *Provider) Move(ctx context.Context, previousPath, newPath string) error {
	file, err := p.find(ctx, previousPath)
	if err != nil {
		return err
	}
	body, err := json.Marshal(p.metadata(newPath, false))
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPatch, apiBase+"/files/"+file.ID, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	return p.do(req, nil)
}

// Delete removes the file at filePath; a missing file is not an error.
func (p *Provider) Delete(ctx context.Context, filePath string) error {
	file, err := p.find(ctx, filePath)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, apiBase+"/files/"+file.ID, nil)
	if err != nil {
		return err
	}
	return p.do(req, nil)
}

// HealthCheck confirms the account is still connected and the folder exists.
func (p *Provider) HealthCheck(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiBase+"/files/"+url.PathEscape(p.folderID)+"?fields=id,trashed", nil)
	if err != nil {
		return err
	}
	var folder driveFile
	if err := p.do(req, &folder); err != nil {
		return err
	}
	if folder.Trashed {
		return errors.New("google drive: the storage folder is in the trash")
	}
	return nil
}

func (p *Provider) Exists(ctx context.Context, filePath string) (bool, error) {
	_, err := p.find(ctx, filePath)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// GetUrl returns the file's Google Drive web link.
func (p *Provider) GetUrl(ctx context.Context, filePath string) (string, error) {
	file, err := p.find(ctx, filePath)
	if err != nil {
		return "", err
	}
	return file.WebViewLink, nil
}

// List returns stored paths under prefix, one Drive page at a time.
func (p *Provider) List(ctx context.Context, prefix string, cursor *string, limit int) ([]string, *string, error) {
	if limit <= 0 || limit > 1000 {
		limit = 1000
	}
	values := url.Values{
		"q":        {fmt.Sprintf("'%s' in parents and trashed = false", p.folderID)},
		"fields":   {"nextPageToken,files(description)"},
		"pageSize": {fmt.Sprint(limit)},
	}
	if cursor != nil && *cursor != "" {
		values.Set("pageToken", *cursor)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiBase+"/files?"+values.Encode(), nil)
	if err != nil {
		return nil, nil, err
	}
	var out struct {
		NextPageToken string      `json:"nextPageToken"`
		Files         []driveFile `json:"files"`
	}
	if err := p.do(req, &out); err != nil {
		return nil, nil, err
	}
	prefix = strings.TrimPrefix(prefix, "/")
	items := make([]string, 0, len(out.Files))
	for _, file := range out.Files {
		if file.Description != "" && strings.HasPrefix(file.Description, prefix) {
			items = append(items, file.Description)
		}
	}
	if out.NextPageToken == "" {
		return items, nil, nil
	}
	return items, &out.NextPageToken, nil
}

// CreateFolder makes the folder that will hold an engine's files.
func CreateFolder(ctx context.Context, client *http.Client, name string) (string, error) {
	body, err := json.Marshal(map[string]any{"name": name, "mimeType": folderMIME})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiBase+"/files?fields=id", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	var folder driveFile
	if err := (&Provider{client: client}).do(req, &folder); err != nil {
		return "", err
	}
	return folder.ID, nil
}

// AccountEmail returns the email of the signed-in Google account.
func AccountEmail(ctx context.Context, client *http.Client) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://openidconnect.googleapis.com/v1/userinfo", nil)
	if err != nil {
		return "", err
	}
	var info struct {
		Email string `json:"email"`
	}
	if err := (&Provider{client: client}).do(req, &info); err != nil {
		return "", err
	}
	return info.Email, nil
}
