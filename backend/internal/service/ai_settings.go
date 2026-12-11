package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/surrealdb/surrealdb.go"

	applicationai "github.com/xmtrxi/edms/internal/ai"
	"github.com/xmtrxi/edms/internal/config"
	"github.com/xmtrxi/edms/internal/database"
)

const aiSettingsCacheTTL = 30 * time.Second

var ErrAIBaseURL = errors.New("enter the provider's base URL, e.g. https://api.openai.com/v1")

// AISettingsInput is what an org admin submits. An empty APIKey keeps the
// stored key unless ClearAPIKey is set.
type AISettingsInput struct {
	Preset         string `json:"preset"`
	BaseURL        string `json:"base_url"`
	APIKey         string `json:"api_key"`
	ClearAPIKey    bool   `json:"clear_api_key"`
	ChatModel      string `json:"chat_model"`
	EmbeddingModel string `json:"embedding_model"`
}

// AISettingsView is an organization's AI configuration without its secret.
type AISettingsView struct {
	Source         string     `json:"source"`
	Preset         string     `json:"preset,omitempty"`
	BaseURL        string     `json:"base_url,omitempty"`
	ChatModel      string     `json:"chat_model,omitempty"`
	EmbeddingModel string     `json:"embedding_model,omitempty"`
	HasAPIKey      bool       `json:"has_api_key"`
	APIKeyHint     string     `json:"api_key_hint,omitempty"`
	UpdatedAt      *time.Time `json:"updated_at,omitempty"`
}

// AIStatus tells any member whether AI features work in their organization.
type AIStatus struct {
	Enabled bool   `json:"enabled"`
	Source  string `json:"source"`
}

type orgAIRecord struct {
	Preset         string    `json:"preset"`
	BaseURL        string    `json:"base_url"`
	APIKeySealed   string    `json:"api_key_sealed,omitempty"`
	APIKeyHint     string    `json:"api_key_hint,omitempty"`
	ChatModel      string    `json:"chat_model"`
	EmbeddingModel string    `json:"embedding_model,omitempty"`
	UpdatedBy      string    `json:"updated_by,omitempty"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (r *orgAIRecord) fields() map[string]any {
	return map[string]any{
		"preset": r.Preset, "base_url": r.BaseURL, "api_key_sealed": r.APIKeySealed, "api_key_hint": r.APIKeyHint,
		"chat_model": r.ChatModel, "embedding_model": r.EmbeddingModel, "updated_by": r.UpdatedBy, "updated_at": r.UpdatedAt,
	}
}

func recordFromFields(raw map[string]any) *orgAIRecord {
	text := func(key string) string {
		value, _ := raw[key].(string)
		return value
	}
	record := &orgAIRecord{
		Preset: text("preset"), BaseURL: text("base_url"), APIKeySealed: text("api_key_sealed"),
		APIKeyHint: text("api_key_hint"), ChatModel: text("chat_model"), EmbeddingModel: text("embedding_model"),
		UpdatedBy: text("updated_by"),
	}
	if record.BaseURL == "" {
		return nil
	}
	switch at := raw["updated_at"].(type) {
	case time.Time:
		record.UpdatedAt = at
	case string:
		record.UpdatedAt, _ = time.Parse(time.RFC3339Nano, at)
	default:
		if encoded, err := json.Marshal(at); err == nil {
			_ = json.Unmarshal(encoded, &record.UpdatedAt)
		}
	}
	return record
}

type cachedAI struct {
	record  *orgAIRecord
	expires time.Time
}

// AISettingsService stores each organization's own AI provider and resolves
// which provider a call should use.
type AISettingsService struct {
	db    *surrealdb.DB
	cfg   config.Config
	cache sync.Map
}

var (
	aiSettingsMu       sync.Mutex
	aiSettingsBySource = map[*surrealdb.DB]*AISettingsService{}
)

// NewAISettingsService returns the settings service for db, shared so that
// a save invalidates the cache every resolver reads from.
func NewAISettingsService(db *surrealdb.DB, cfg config.Config) *AISettingsService {
	aiSettingsMu.Lock()
	defer aiSettingsMu.Unlock()
	if existing, ok := aiSettingsBySource[db]; ok {
		return existing
	}
	s := &AISettingsService{db: db, cfg: cfg}
	aiSettingsBySource[db] = s
	return s
}

// Get returns the organization's AI settings, or the installation default.
func (s *AISettingsService) Get(ctx context.Context, orgID string) (*AISettingsView, error) {
	record, err := s.load(ctx, orgID)
	if err != nil {
		return nil, err
	}
	if record == nil {
		return &AISettingsView{Source: s.fallbackSource()}, nil
	}
	updated := record.UpdatedAt
	return &AISettingsView{
		Source: "organization", Preset: record.Preset, BaseURL: record.BaseURL, ChatModel: record.ChatModel,
		EmbeddingModel: record.EmbeddingModel, HasAPIKey: record.APIKeySealed != "", APIKeyHint: record.APIKeyHint,
		UpdatedAt: &updated,
	}, nil
}

// Status reports whether AI is available to the organization.
func (s *AISettingsService) Status(ctx context.Context, orgID string) AIStatus {
	if record, err := s.load(ctx, orgID); err == nil && record != nil {
		return AIStatus{Enabled: true, Source: "organization"}
	}
	source := s.fallbackSource()
	return AIStatus{Enabled: source == "installation", Source: source}
}

// Save validates and stores the organization's AI provider.
func (s *AISettingsService) Save(ctx context.Context, orgID, userID string, in AISettingsInput) (*AISettingsView, error) {
	current, err := s.load(ctx, orgID)
	if err != nil {
		return nil, err
	}
	record, err := s.recordFrom(current, in)
	if err != nil {
		return nil, err
	}
	record.UpdatedBy, record.UpdatedAt = userID, time.Now().UTC()
	rid, err := database.ParseRecordID(orgID)
	if err != nil {
		return nil, ErrNoOrganization
	}
	if _, err := surrealdb.Query[any](ctx, s.db, "UPDATE $id SET settings.ai = $ai", map[string]any{"id": rid, "ai": record.fields()}); err != nil {
		return nil, err
	}
	s.cache.Delete(orgID)
	return s.Get(ctx, orgID)
}

// Delete removes the organization's provider so it falls back to the
// installation default.
func (s *AISettingsService) Delete(ctx context.Context, orgID string) error {
	rid, err := database.ParseRecordID(orgID)
	if err != nil {
		return ErrNoOrganization
	}
	if _, err := surrealdb.Query[any](ctx, s.db, "UPDATE $id SET settings.ai = NONE", map[string]any{"id": rid}); err != nil {
		return err
	}
	s.cache.Delete(orgID)
	return nil
}

// Test sends a tiny prompt with the submitted settings, using the stored key
// when none is submitted, and returns the model's reply.
func (s *AISettingsService) Test(ctx context.Context, orgID string, in AISettingsInput) (string, error) {
	current, err := s.load(ctx, orgID)
	if err != nil {
		return "", err
	}
	record, err := s.recordFrom(current, in)
	if err != nil {
		return "", err
	}
	provider, err := s.providerFor(record)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	reply, err := provider.Complete(ctx, "Reply with the single word OK.")
	if err != nil {
		return "", err
	}
	if len(reply) > 200 {
		reply = reply[:200]
	}
	return reply, nil
}

// Provider returns an AI provider that uses the organization of each call
// (see WithAIOrg) and falls back to the installation's provider.
func (s *AISettingsService) Provider() applicationai.Provider {
	return &orgAIProvider{settings: s, fallback: NewAIProvider(s.cfg.AI)}
}

func (s *AISettingsService) recordFrom(current *orgAIRecord, in AISettingsInput) (*orgAIRecord, error) {
	base := strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
	parsed, err := url.Parse(base)
	if base == "" || err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, ErrAIBaseURL
	}
	if s.saas() && parsed.Scheme != "https" {
		return nil, fmt.Errorf("the base URL must use https")
	}
	chat := strings.TrimSpace(in.ChatModel)
	if chat == "" {
		return nil, fmt.Errorf("enter the chat model, e.g. gpt-4o-mini")
	}
	record := &orgAIRecord{
		Preset: strings.TrimSpace(in.Preset), BaseURL: base, ChatModel: chat,
		EmbeddingModel: strings.TrimSpace(in.EmbeddingModel),
	}
	key := strings.TrimSpace(in.APIKey)
	switch {
	case key != "":
		sealed, err := sealSecret(secretKey(s.cfg), key)
		if err != nil {
			return nil, err
		}
		record.APIKeySealed, record.APIKeyHint = sealed, keyHint(key)
	case !in.ClearAPIKey && current != nil:
		record.APIKeySealed, record.APIKeyHint = current.APIKeySealed, current.APIKeyHint
	}
	return record, nil
}

func (s *AISettingsService) load(ctx context.Context, orgID string) (*orgAIRecord, error) {
	if orgID == "" {
		return nil, nil
	}
	if cached, ok := s.cache.Load(orgID); ok {
		if entry := cached.(cachedAI); time.Now().Before(entry.expires) {
			return entry.record, nil
		}
	}
	rid, err := database.ParseRecordID(orgID)
	if err != nil {
		return nil, ErrNoOrganization
	}
	org, err := surrealdb.Select[database.Organization](ctx, s.db, rid)
	if err != nil {
		return nil, err
	}
	var record *orgAIRecord
	if org != nil {
		if raw, ok := org.Settings["ai"].(map[string]any); ok {
			record = recordFromFields(raw)
		}
	}
	s.cache.Store(orgID, cachedAI{record: record, expires: time.Now().Add(aiSettingsCacheTTL)})
	return record, nil
}

func (s *AISettingsService) providerFor(record *orgAIRecord) (applicationai.Provider, error) {
	key := ""
	if record.APIKeySealed != "" {
		opened, err := openSecret(secretKey(s.cfg), record.APIKeySealed)
		if err != nil {
			return nil, fmt.Errorf("the stored API key can no longer be read; enter it again")
		}
		key = opened
	}
	client := &http.Client{Timeout: 2 * time.Minute}
	if s.saas() {
		client = publicOnlyClient()
	}
	return applicationai.NewHTTPCompatibleProvider(record.BaseURL, key, record.ChatModel, record.EmbeddingModel, client), nil
}

func (s *AISettingsService) fallbackSource() string {
	if s.cfg.AI.Enabled && s.cfg.AI.BaseURL != "" {
		return "installation"
	}
	return "none"
}

func (s *AISettingsService) saas() bool {
	return s.cfg.Deployment.Mode == config.ModeSaaS
}

func keyHint(key string) string {
	if len(key) <= 8 {
		return "…"
	}
	return "…" + key[len(key)-4:]
}

// publicOnlyClient refuses connections to loopback, private and link-local
// addresses, so an organization's base URL cannot reach internal services.
func publicOnlyClient() *http.Client {
	dialer := &net.Dialer{
		Timeout: 10 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip := net.ParseIP(host)
			if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
				ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
				return fmt.Errorf("the AI provider address %s is not reachable from this service", host)
			}
			return nil
		},
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = dialer.DialContext
	transport.Proxy = nil
	return &http.Client{Timeout: 2 * time.Minute, Transport: transport}
}

type aiOrgKey struct{}

// WithAIOrg makes AI calls on ctx use orgID's provider, for work that runs
// outside a request such as background labelling.
func WithAIOrg(ctx context.Context, orgID string) context.Context {
	return context.WithValue(ctx, aiOrgKey{}, orgID)
}

func aiOrgOf(ctx context.Context) string {
	if orgID, ok := ctx.Value(aiOrgKey{}).(string); ok && orgID != "" {
		return orgID
	}
	return orgOf(ctx)
}

type orgAIProvider struct {
	settings *AISettingsService
	fallback applicationai.Provider
}

func (p *orgAIProvider) pick(ctx context.Context) (applicationai.Provider, error) {
	record, err := p.settings.load(ctx, aiOrgOf(ctx))
	if err != nil || record == nil {
		return p.fallback, nil
	}
	return p.settings.providerFor(record)
}

func (p *orgAIProvider) Classify(ctx context.Context, document applicationai.DocumentContext) (applicationai.Classification, error) {
	provider, err := p.pick(ctx)
	if err != nil {
		return applicationai.Classification{}, err
	}
	return provider.Classify(ctx, document)
}

func (p *orgAIProvider) Ask(ctx context.Context, question string, documents []applicationai.DocumentContext) (applicationai.Answer, error) {
	provider, err := p.pick(ctx)
	if err != nil {
		return applicationai.Answer{}, err
	}
	return provider.Ask(ctx, question, documents)
}

// Embed always uses the installation's model: the search index is shared and
// its vectors must all come from one model with one dimension.
func (p *orgAIProvider) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	return p.fallback.Embed(ctx, texts)
}

func (p *orgAIProvider) Complete(ctx context.Context, prompt string) (string, error) {
	provider, err := p.pick(ctx)
	if err != nil {
		return "", err
	}
	return provider.Complete(ctx, prompt)
}
