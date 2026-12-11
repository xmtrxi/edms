package migrations

import (
	"context"

	surrealgoorm "github.com/kemboi22/surreal-go-orm"
)

type addStorageConnections struct{}

func (m addStorageConnections) Name() string { return "039_add_storage_connections" }

// Up adds per-organization storage engines and lets a folder choose one.
func (m addStorageConnections) Up(ctx context.Context, schema surrealgoorm.Schema) error {
	return execDDL(ctx, schema.Db, `
DEFINE TABLE storage_connections SCHEMAFULL;
DEFINE FIELD org_id ON storage_connections TYPE string;
DEFINE FIELD name ON storage_connections TYPE string;
DEFINE FIELD kind ON storage_connections TYPE string;
DEFINE FIELD settings ON storage_connections TYPE object FLEXIBLE;
DEFINE FIELD secrets ON storage_connections TYPE option<string>;
DEFINE FIELD is_default ON storage_connections TYPE bool;
DEFINE FIELD status ON storage_connections TYPE string;
DEFINE FIELD last_error ON storage_connections TYPE option<string>;
DEFINE FIELD created_by ON storage_connections TYPE string;
DEFINE FIELD created_at ON storage_connections TYPE datetime;
DEFINE FIELD updated_at ON storage_connections TYPE datetime;
DEFINE INDEX storage_connections_org ON storage_connections FIELDS org_id;
DEFINE FIELD storage_connection_id ON folders TYPE option<string>;
`)
}

func (m addStorageConnections) Down(ctx context.Context, schema surrealgoorm.Schema) error {
	return removeTable(ctx, schema, "storage_connections")
}
