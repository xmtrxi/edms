package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/surrealdb/surrealdb.go"
	"golang.org/x/oauth2"

	"github.com/xmtrxi/edms/internal/database"
	"github.com/xmtrxi/edms/internal/storage/gdrive"
)

var ErrGoogleState = errors.New("the Google sign-in link expired; start again")

type googleState struct {
	OrgID    string `json:"o"`
	UserID   string `json:"u"`
	Name     string `json:"n"`
	EngineID string `json:"e,omitempty"`
	Verifier string `json:"v"`
	Expires  int64  `json:"x"`
}

// GoogleAuthURL starts connecting a Google Drive engine. Only the drive.file
// scope is requested, so the app sees just the files it stores. Passing an
// engine ID reconnects that engine instead of adding a new one.
func (s *StorageEngineService) GoogleAuthURL(orgID, userID, name, engineID string) (string, error) {
	if !s.cfg.StorageEngines.GoogleEnabled() {
		return "", ErrGoogleNotConfigured
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Google Drive"
	}
	verifier := oauth2.GenerateVerifier()
	state, err := s.signState(googleState{
		OrgID: orgID, UserID: userID, Name: name, EngineID: engineID,
		Verifier: verifier, Expires: time.Now().Add(15 * time.Minute).Unix(),
	})
	if err != nil {
		return "", err
	}
	return s.googleOAuth().AuthCodeURL(state,
		oauth2.AccessTypeOffline,
		oauth2.SetAuthURLParam("prompt", "consent"),
		oauth2.SetAuthURLParam("include_granted_scopes", "false"),
		oauth2.S256ChallengeOption(verifier),
	), nil
}

// GoogleCallback finishes the sign-in: it creates the Drive folder that will
// hold the files and saves the engine. It returns the engine's organization.
func (s *StorageEngineService) GoogleCallback(ctx context.Context, code, rawState string) (string, error) {
	state, err := s.readState(rawState)
	if err != nil {
		return "", err
	}
	conf := s.googleOAuth()
	token, err := conf.Exchange(ctx, code, oauth2.VerifierOption(state.Verifier))
	if err != nil {
		return state.OrgID, fmt.Errorf("Google sign-in failed: %w", err) //nolint:staticcheck // starts with a product name
	}
	if token.RefreshToken == "" {
		return state.OrgID, errors.New("Google did not grant offline access; remove the app from your Google account and try again") //nolint:staticcheck // starts with a product name
	}
	if granted, _ := token.Extra("scope").(string); granted != "" && !strings.Contains(granted, gdrive.ScopeFile) {
		return state.OrgID, errors.New("allow access to the files this app creates in Google Drive to continue")
	}
	client := conf.Client(ctx, token)
	account, _ := gdrive.AccountEmail(ctx, client)
	secrets := map[string]string{"refresh_token": token.RefreshToken}
	sealed, err := s.sealSecrets(secrets)
	if err != nil {
		return state.OrgID, err
	}
	now := time.Now().UTC()

	if state.EngineID != "" {
		row, err := s.Get(ctx, state.OrgID, state.EngineID)
		if err != nil {
			return state.OrgID, err
		}
		settings := row.Settings
		settings["account"] = account
		_, err = surrealdb.Merge[database.StorageConnection](ctx, s.db, mustRecordID(string(row.ID)), map[string]any{
			"settings": settings, "secrets": sealed, "status": database.StorageStatusConnected, "last_error": nil, "updated_at": now,
		})
		return state.OrgID, err
	}

	folderName := fmt.Sprintf("%s – %s", s.cfg.App.Name, state.Name)
	folderID, err := gdrive.CreateFolder(ctx, client, folderName)
	if err != nil {
		return state.OrgID, fmt.Errorf("could not create the storage folder in Google Drive: %w", err)
	}
	row, err := surrealdb.Create[database.StorageConnection](ctx, s.db, "storage_connections", &database.StorageConnection{
		OrgID: state.OrgID, Name: state.Name, Kind: database.StorageKindGoogleDrive,
		Settings: map[string]string{"folder_id": folderID, "folder_name": folderName, "account": account},
		Secrets:  sealed, Status: database.StorageStatusConnected, CreatedBy: state.UserID, CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		return state.OrgID, err
	}
	if s.count(ctx, state.OrgID) == 1 {
		_ = s.SetDefault(ctx, state.OrgID, string(row.ID))
	}
	return state.OrgID, nil
}

func (s *StorageEngineService) signState(state googleState) (string, error) {
	payload, err := json.Marshal(state)
	if err != nil {
		return "", err
	}
	body := base64.RawURLEncoding.EncodeToString(payload)
	return body + "." + s.stateMAC(body), nil
}

func (s *StorageEngineService) readState(raw string) (*googleState, error) {
	body, mac, ok := strings.Cut(raw, ".")
	if !ok || !hmac.Equal([]byte(mac), []byte(s.stateMAC(body))) {
		return nil, ErrGoogleState
	}
	payload, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return nil, ErrGoogleState
	}
	var state googleState
	if err := json.Unmarshal(payload, &state); err != nil || time.Now().Unix() > state.Expires {
		return nil, ErrGoogleState
	}
	return &state, nil
}

func (s *StorageEngineService) stateMAC(body string) string {
	mac := hmac.New(sha256.New, append([]byte("google-storage-state:"), secretKey(s.cfg)...))
	mac.Write([]byte(body))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
