package database

import "time"

// StorageConnection is one of an organization's own storage engines. Secrets
// holds the sealed credentials and never leaves the server.
type StorageConnection struct {
	ID        RecordID          `json:"id,omitempty"`
	OrgID     string            `json:"org_id"`
	Name      string            `json:"name"`
	Kind      string            `json:"kind"`
	Settings  map[string]string `json:"settings"`
	Secrets   string            `json:"secrets,omitempty"`
	IsDefault bool              `json:"is_default"`
	Status    string            `json:"status"`
	LastError string            `json:"last_error,omitempty"`
	CreatedBy string            `json:"created_by"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
}

const (
	StorageKindLocal       = "local"
	StorageKindS3          = "s3"
	StorageKindSharePoint  = "sharepoint"
	StorageKindGoogleDrive = "gdrive"

	StorageStatusConnected = "connected"
	StorageStatusError     = "error"
)
