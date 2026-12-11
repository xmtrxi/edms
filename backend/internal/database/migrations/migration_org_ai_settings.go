package migrations

import (
	"context"

	surrealgoorm "github.com/kemboi22/surreal-go-orm"
)

type addOrgAISettings struct{}

func (m addOrgAISettings) Name() string { return "040_add_org_ai_settings" }

// Up lets an organization store its own AI provider under settings.ai, and
// lets AI jobs keep their inputs, which the non-flexible field refused.
func (m addOrgAISettings) Up(ctx context.Context, schema surrealgoorm.Schema) error {
	return execDDL(ctx, schema.Db, `
DEFINE FIELD OVERWRITE settings.ai ON organizations TYPE option<object> FLEXIBLE;
DEFINE FIELD OVERWRITE input ON ai_jobs TYPE object FLEXIBLE;
`)
}

func (m addOrgAISettings) Down(ctx context.Context, schema surrealgoorm.Schema) error {
	return nil
}
