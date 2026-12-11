package service

import (
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/xmtrxi/edms/internal/config"
)

func googleTestService() *StorageEngineService {
	return NewStorageEngineService(nil, config.Config{
		JWT: config.JWTConfig{Secret: "test-secret"},
		StorageEngines: config.StorageEnginesConfig{
			GoogleClientID: "client", GoogleClientSecret: "secret", GoogleRedirectURL: "https://api.example.com/api/storage/google/callback",
		},
	})
}

func TestGoogleAuthURLRequestsOnlyDriveFile(t *testing.T) {
	link, err := googleTestService().GoogleAuthURL("organizations:a", "users:b", "Team drive", "")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(link)
	scopes := strings.Fields(u.Query().Get("scope"))
	for _, scope := range scopes {
		if strings.Contains(scope, "googleapis.com/auth/drive") && !strings.HasSuffix(scope, "/drive.file") {
			t.Fatalf("restricted Drive scope requested: %s", scope)
		}
	}
	if u.Query().Get("access_type") != "offline" || u.Query().Get("code_challenge") == "" {
		t.Fatalf("expected offline access with PKCE, got %s", u.RawQuery)
	}
}

func TestGoogleStateRejectsTamperingAndExpiry(t *testing.T) {
	s := googleTestService()
	raw, err := s.signState(googleState{OrgID: "organizations:a", Expires: time.Now().Add(time.Minute).Unix()})
	if err != nil {
		t.Fatal(err)
	}
	if state, err := s.readState(raw); err != nil || state.OrgID != "organizations:a" {
		t.Fatalf("valid state refused: %v", err)
	}
	body, mac, _ := strings.Cut(raw, ".")
	if _, err := s.readState(body + "x." + mac); !errors.Is(err, ErrGoogleState) {
		t.Fatal("tampered state accepted")
	}
	expired, _ := s.signState(googleState{OrgID: "organizations:a", Expires: time.Now().Add(-time.Minute).Unix()})
	if _, err := s.readState(expired); !errors.Is(err, ErrGoogleState) {
		t.Fatal("expired state accepted")
	}
}
