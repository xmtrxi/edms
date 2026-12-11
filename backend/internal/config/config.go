package config

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type AppConfig struct {
	Env  string
	Port string
	// Name is the product name shown in the interface, page titles and email.
	Name string
	// Version is set by the binary at startup.
	Version string
}

// DeploymentConfig decides how organizations are provisioned. A self-hosted
// install runs exactly one organization; SaaS lets anyone sign up.
type DeploymentConfig struct {
	Mode               string
	Signup             string
	OrgName            string
	AdminEmail         string
	PersonalWorkspaces bool
	MultiOrg           bool
	// RequireVerifiedEmail refuses sign-in until a new account confirms its
	// address. It only applies when SMTP is configured.
	RequireVerifiedEmail bool
}

// UploadConfig controls resumable uploads. Chunks are staged in Dir, which
// must be shared by all API instances behind a load balancer.
// EditorConfig connects ONLYOFFICE Docs for editing in the browser.
type EditorConfig struct {
	// URL is where browsers load ONLYOFFICE from, e.g. https://office.example.com.
	URL string
	// InternalURL is where this API reaches ONLYOFFICE, when different.
	InternalURL string
	// APIURL is where ONLYOFFICE reaches this API to fetch files and save
	// changes, including the /api prefix, e.g. http://edms-api:8080/api.
	APIURL    string
	JWTSecret string
}

// Enabled reports whether browser editing is configured.
func (c EditorConfig) Enabled() bool { return c.URL != "" && c.APIURL != "" && c.JWTSecret != "" }

type UploadConfig struct {
	Dir      string
	MaxBytes int64
}

type DatabaseConfig struct {
	URL       string
	Namespace string
	Database  string
	User      string
	Password  string
}

type S3Config struct {
	Region          string
	AccessKeyID     string
	SecretAccessKey string
	Endpoint        string
	Bucket          string
}
type LocalStorageConfig struct {
	Path string
}
type SharePointConfig struct {
	SiteURL      string
	SiteID       string
	TenantID     string
	ClientID     string
	ClientSecret string
	DriveID      string
	Folder       string
}
type SigningConfig struct {
	Enabled                bool
	Provider               string
	DocumensoBaseURL       string
	DocumensoAPIKey        string
	DocumensoWebhookSecret string
	// Built-in signing seals completed documents with this certificate. When
	// unset, a self-signed one is created and kept in storage.
	SealCertFile string
	SealKeyFile  string
	SealName     string
	TSAURL       string
}
type CacheConfig struct {
	URL string
}
type QueueConfig struct {
	RedisURL    string
	Concurrency int
}
type DoclingConfig struct {
	BaseURL string
	APIKey  string
	Timeout time.Duration
}
type OCRConfig struct {
	Provider  string
	Docling   DoclingConfig
	Gotenberg string
}
type JWTConfig struct {
	Secret string
	// SessionTTL is how long a sign-in lasts before the person signs in again.
	SessionTTL time.Duration
	// EncryptionKey protects secrets stored in the database, such as
	// two-step sign-in keys. It defaults to Secret; changing it later makes
	// existing two-step sign-in setups unreadable.
	EncryptionKey string
}

// SSOConfig signs people in through an OpenID Connect provider such as
// Microsoft Entra ID, Google Workspace, Okta or Keycloak.
type SSOConfig struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	// RedirectURL is this API's callback as registered with the provider,
	// e.g. https://edms.example.com/api/auth/sso/callback.
	RedirectURL string
	Scopes      []string
	Label       string
	// EmailClaim names the claim holding the address; Entra ID sometimes
	// only sends preferred_username.
	EmailClaim string
	// AllowedDomains limits sign-in to these email domains when set.
	AllowedDomains []string
	// AutoProvision creates accounts for new people on first sign-in.
	AutoProvision bool
	// Enforce turns off password sign-in for everyone.
	Enforce bool
}

// Enabled reports whether single sign-on is configured.
func (c SSOConfig) Enabled() bool {
	return c.Issuer != "" && c.ClientID != "" && c.RedirectURL != ""
}

// PDFToolsConfig connects a Stirling-PDF server for merge, compress and
// similar tools.
type PDFToolsConfig struct {
	URL     string
	APIKey  string
	Timeout time.Duration
}

// ScanConfig checks uploads for malware with a ClamAV daemon.
type ScanConfig struct {
	// ClamAVAddress is clamd's TCP address, e.g. clamav:3310. Empty turns
	// scanning off.
	ClamAVAddress string
	// Required refuses uploads while the scanner is unreachable instead of
	// storing them unscanned.
	Required bool
	Timeout  time.Duration
}

// SecurityConfig hardens the HTTP server.
type SecurityConfig struct {
	// CORSOrigins are the browser origins allowed to call the API.
	CORSOrigins []string
	// BodyLimit caps request bodies, except uploads and WebDAV writes, which
	// are limited by Uploads.MaxBytes.
	BodyLimit int64
	// MonitoringUser and MonitoringPassword protect the task dashboard with
	// HTTP basic auth. The dashboard is off unless both are set.
	MonitoringUser     string
	MonitoringPassword string
	// LoginAttempts is how many failed sign-ins an address or IP may make
	// within LoginWindow before further attempts are refused.
	LoginAttempts int
	LoginWindow   time.Duration
	// TrustProxy reads the client IP from X-Forwarded-For, for deployments
	// behind a reverse proxy.
	TrustProxy bool
}
type SMTPConfig struct{ Host, Port, Username, Password, From, AppURL, AppName string }

// Product is the name mail uses for the application.
func (c SMTPConfig) Product() string {
	if c.AppName != "" {
		return c.AppName
	}
	return defaultAppName
}

// EmailEventsConfig verifies delivery callbacks from the mail provider.
// Provider is mailgun, postmark, sendgrid or generic; it also decides which
// tracking headers outgoing mail carries.
type EmailEventsConfig struct {
	Provider string
	// Secret is the Mailgun webhook signing key, the generic HMAC secret,
	// or the Postmark basic-auth password.
	Secret string
	// User is the Postmark basic-auth user name.
	User string
	// PublicKey is SendGrid's base64 ECDSA verification key.
	PublicKey string
}
type SearchConfig struct {
	URL    string
	APIKey string
	Index  string
}
type AIConfig struct {
	Enabled        bool
	BaseURL        string
	APIKey         string
	ChatModel      string
	EmbeddingModel string
	// EmbeddingDimensions enables hybrid search when set to the model's
	// vector size (for example 1536). Zero keeps keyword search only.
	EmbeddingDimensions int
}
type Config struct {
	App             AppConfig
	Deployment      DeploymentConfig
	Uploads         UploadConfig
	Database        DatabaseConfig
	StorageProvider string
	S3              S3Config
	LocalStorage    LocalStorageConfig
	SharePoint      SharePointConfig
	Signing         SigningConfig
	Cache           CacheConfig
	Queue           QueueConfig
	OCR             OCRConfig
	JWT             JWTConfig
	SMTP            SMTPConfig
	Search          SearchConfig
	AI              AIConfig
	Editor          EditorConfig
	Security        SecurityConfig
	SSO             SSOConfig
	Scan            ScanConfig
	PDFTools        PDFToolsConfig
	EmailEvents     EmailEventsConfig
	StorageEngines  StorageEnginesConfig
}

// StorageEnginesConfig controls the storage engines organizations can add.
type StorageEnginesConfig struct {
	// LocalRoots are the server directories a local engine may use. Local
	// engines are refused when it is empty or in SaaS mode.
	LocalRoots []string
	// Google OAuth client for Google Drive engines. RedirectURL is this API's
	// callback, e.g. https://edms.example.com/api/storage/google/callback.
	GoogleClientID     string
	GoogleClientSecret string
	GoogleRedirectURL  string
	// AppURL is where the browser returns after connecting an account.
	AppURL string
}

// GoogleEnabled reports whether Google Drive engines can be connected.
func (c StorageEnginesConfig) GoogleEnabled() bool {
	return c.GoogleClientID != "" && c.GoogleClientSecret != "" && c.GoogleRedirectURL != ""
}

const defaultAppName = "Lumen DMS"

func appName() string {
	return strings.TrimSpace(getEnvDefault("APP_NAME", defaultAppName))
}

func Load(env string) Config {
	loadDotEnv(env)
	return Config{
		App: AppConfig{
			Env:  getEnvDefault("APP_ENV", "development"),
			Port: getEnvDefault("APP_PORT", "8080"),
			Name: appName(),
		},
		Deployment: loadDeployment(),
		Editor: EditorConfig{
			URL:         strings.TrimRight(getEnv("ONLYOFFICE_URL"), "/"),
			InternalURL: strings.TrimRight(getEnv("ONLYOFFICE_INTERNAL_URL"), "/"),
			APIURL:      strings.TrimRight(getEnv("ONLYOFFICE_API_URL"), "/"),
			JWTSecret:   getEnv("ONLYOFFICE_JWT_SECRET"),
		},
		Uploads: UploadConfig{
			Dir:      getEnvDefault("UPLOAD_TMP_DIR", filepath.Join(os.TempDir(), "edms-uploads")),
			MaxBytes: int64(getEnvInt("UPLOAD_MAX_MB", 10240)) * 1024 * 1024,
		},
		Database: DatabaseConfig{
			URL:       getEnv("SURREALDB_URL"),
			Namespace: getEnvDefault("SURREALDB_NAMESPACE", "edms"),
			Database:  getEnvDefault("SURREALDB_DATABASE", "edms"),
			User:      getEnv("SURREALDB_USER"),
			Password:  getEnv("SURREALDB_PASS"),
		},
		StorageProvider: getEnv("STORAGE_PROVIDER"),
		S3: S3Config{
			Region:          getEnv("S3_REGION"),
			AccessKeyID:     getEnv("S3_ACCESS_KEY_ID"),
			SecretAccessKey: getEnv("S3_SECRET_ACCESS_KEY"),
			Endpoint:        getEnv("S3_ENDPOINT"),
			Bucket:          getEnv("S3_BUCKET"),
		},
		SharePoint: SharePointConfig{
			SiteURL:      getEnv("SHAREPOINT_SITE_URL"),
			SiteID:       getEnv("SHAREPOINT_SITE_ID"),
			TenantID:     getEnv("SHAREPOINT_TENANT_ID"),
			ClientID:     getEnv("SHAREPOINT_CLIENT_ID"),
			ClientSecret: getEnv("SHAREPOINT_CLIENT_SECRET"),
			DriveID:      getEnv("SHAREPOINT_DRIVE_ID"),
			Folder:       getEnv("SHAREPOINT_FOLDER"),
		},
		LocalStorage: LocalStorageConfig{
			Path: getEnv("LOCAL_STORAGE_PATH"),
		},
		Signing: SigningConfig{
			Enabled:                getEnvBool("SIGNING_ENABLED", false),
			Provider:               getEnvDefault("SIGNING_PROVIDER", "documenso"),
			DocumensoBaseURL:       getEnv("DOCUMENSO_BASE_URL"),
			DocumensoAPIKey:        getEnv("DOCUMENSO_API_KEY"),
			DocumensoWebhookSecret: getEnv("DOCUMENSO_WEBHOOK_SECRET"),
			SealCertFile:           getEnv("ESIGN_SEAL_CERT_FILE"),
			SealKeyFile:            getEnv("ESIGN_SEAL_KEY_FILE"),
			SealName:               getEnvDefault("ESIGN_SEAL_NAME", appName()),
			TSAURL:                 getEnv("ESIGN_TSA_URL"),
		},
		Cache: CacheConfig{
			URL: getEnv("VALKEY_URL"),
		},
		Queue: QueueConfig{
			RedisURL:    getEnv("REDIS_URL"),
			Concurrency: getEnvInt("QUEUE_CONCURRENCY", 10),
		},
		OCR: OCRConfig{
			Provider: getEnvDefault("OCR_PROVIDER", "docling"),
			Docling: DoclingConfig{
				BaseURL: getEnv("DOCLING_BASE_URL"),
				APIKey:  getEnv("DOCLING_API_KEY"),
				Timeout: getEnvDuration("DOCLING_TIMEOUT", 10*time.Minute),
			},
			Gotenberg: getEnv("GOTENBERG_BASE_URL"),
		},
		JWT: JWTConfig{
			Secret:        getEnv("JWT_SECRET"),
			SessionTTL:    getEnvDuration("SESSION_TTL", 72*time.Hour),
			EncryptionKey: getEnv("ENCRYPTION_KEY"),
		},
		SSO: SSOConfig{
			Issuer:         strings.TrimRight(getEnv("OIDC_ISSUER"), "/"),
			ClientID:       getEnv("OIDC_CLIENT_ID"),
			ClientSecret:   getEnv("OIDC_CLIENT_SECRET"),
			RedirectURL:    getEnv("OIDC_REDIRECT_URL"),
			Scopes:         splitList(getEnvDefault("OIDC_SCOPES", "openid,email,profile")),
			Label:          getEnvDefault("OIDC_LABEL", "Single sign-on"),
			EmailClaim:     getEnvDefault("OIDC_EMAIL_CLAIM", "email"),
			AllowedDomains: splitList(strings.ToLower(getEnv("OIDC_ALLOWED_DOMAINS"))),
			AutoProvision:  getEnvBool("OIDC_AUTO_PROVISION", true),
			Enforce:        getEnvBool("OIDC_ENFORCE", false),
		},
		EmailEvents: EmailEventsConfig{
			Provider:  strings.ToLower(getEnv("EMAIL_EVENTS_PROVIDER")),
			Secret:    getEnv("EMAIL_EVENTS_SECRET"),
			User:      getEnv("EMAIL_EVENTS_USER"),
			PublicKey: getEnv("EMAIL_EVENTS_PUBLIC_KEY"),
		},
		PDFTools: PDFToolsConfig{
			URL:     strings.TrimRight(getEnv("STIRLING_PDF_URL"), "/"),
			APIKey:  getEnv("STIRLING_PDF_API_KEY"),
			Timeout: getEnvDuration("STIRLING_PDF_TIMEOUT", 5*time.Minute),
		},
		Scan: ScanConfig{
			ClamAVAddress: getEnv("CLAMAV_ADDRESS"),
			Required:      getEnvBool("CLAMAV_REQUIRED", false),
			Timeout:       getEnvDuration("CLAMAV_TIMEOUT", 2*time.Minute),
		},
		Security: SecurityConfig{
			CORSOrigins:        loadCORSOrigins(),
			BodyLimit:          int64(getEnvInt("BODY_LIMIT_MB", 25)) * 1024 * 1024,
			MonitoringUser:     getEnv("MONITORING_USER"),
			MonitoringPassword: getEnv("MONITORING_PASSWORD"),
			LoginAttempts:      getEnvInt("LOGIN_MAX_ATTEMPTS", 10),
			LoginWindow:        getEnvDuration("LOGIN_WINDOW", 15*time.Minute),
			TrustProxy:         getEnvBool("TRUST_PROXY", false),
		},
		StorageEngines: StorageEnginesConfig{
			LocalRoots:         splitList(getEnv("STORAGE_LOCAL_ROOTS")),
			GoogleClientID:     getEnv("GOOGLE_CLIENT_ID"),
			GoogleClientSecret: getEnv("GOOGLE_CLIENT_SECRET"),
			GoogleRedirectURL:  getEnv("GOOGLE_REDIRECT_URL"),
			AppURL:             strings.TrimRight(getEnvDefault("APP_URL", "http://localhost:3000"), "/"),
		},
		SMTP: SMTPConfig{Host: getEnv("SMTP_HOST"), Port: getEnvDefault("SMTP_PORT", "587"), Username: getEnv("SMTP_USERNAME"), Password: getEnv("SMTP_PASSWORD"), From: getEnv("SMTP_FROM"), AppURL: getEnvDefault("APP_URL", "http://localhost:3000"), AppName: appName()},
		Search: SearchConfig{
			URL:    getEnv("MEILI_URL"),
			APIKey: getEnv("MEILI_MASTER_KEY"),
			Index:  getEnvDefault("MEILI_INDEX", "documents"),
		},
		AI: AIConfig{
			Enabled:             getEnvBool("AI_ENABLED", false),
			BaseURL:             getEnv("AI_BASE_URL"),
			APIKey:              getEnv("AI_API_KEY"),
			ChatModel:           getEnv("AI_CHAT_MODEL"),
			EmbeddingModel:      getEnv("AI_EMBEDDING_MODEL"),
			EmbeddingDimensions: getEnvInt("AI_EMBEDDING_DIMENSIONS", 0),
		},
	}
}

const (
	ModeSaaS       = "saas"
	ModeSelfHosted = "selfhosted"

	SignupOpen   = "open"
	SignupInvite = "invite"
)

func splitList(value string) []string {
	var items []string
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}

// loadCORSOrigins reads CORS_ORIGIN as a comma-separated list. Without it,
// the frontend at APP_URL and the local dev servers are allowed.
func loadCORSOrigins() []string {
	var origins []string
	for _, origin := range strings.Split(getEnv("CORS_ORIGIN"), ",") {
		if origin = strings.TrimRight(strings.TrimSpace(origin), "/"); origin != "" {
			origins = append(origins, origin)
		}
	}
	if len(origins) > 0 {
		return origins
	}
	origins = []string{"http://localhost:3000", "http://127.0.0.1:3000", "http://localhost:3001"}
	if appURL := strings.TrimRight(getEnv("APP_URL"), "/"); appURL != "" && appURL != origins[0] {
		origins = append(origins, appURL)
	}
	return origins
}

func loadDeployment() DeploymentConfig {
	mode := strings.ToLower(getEnvDefault("EDMS_MODE", ModeSelfHosted))
	if mode != ModeSaaS {
		mode = ModeSelfHosted
	}
	signupDefault, personalDefault := SignupInvite, false
	if mode == ModeSaaS {
		signupDefault, personalDefault = SignupOpen, true
	}
	signup := strings.ToLower(getEnvDefault("EDMS_SIGNUP", signupDefault))
	if signup != SignupOpen {
		signup = SignupInvite
	}
	return DeploymentConfig{
		Mode:               mode,
		Signup:             signup,
		OrgName:            getEnv("EDMS_ORG_NAME"),
		AdminEmail:         getEnv("EDMS_ADMIN_EMAIL"),
		PersonalWorkspaces: getEnvBool("EDMS_PERSONAL_WORKSPACES", personalDefault),
		MultiOrg:           getEnvBool("EDMS_MULTI_ORG", mode == ModeSaaS),

		RequireVerifiedEmail: getEnvBool("EDMS_REQUIRE_VERIFIED_EMAIL", mode == ModeSaaS),
	}
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func loadDotEnv(filename string) {
	file, err := os.Open(filename)
	if err != nil {
		return // silently ignore if missing
	}
	defer func() { _ = file.Close() }()

	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		// ignore comments & empty lines
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}

		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])

		_ = os.Setenv(key, value)
	}
}
func getEnv(key string) string {
	return os.Getenv(key)
}

func getEnvDefault(key string, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}

	return value
}

func getEnvInt(key string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}

	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}

	return parsed
}

func getEnvBool(key string, fallback bool) bool {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}

	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}

	return parsed
}
