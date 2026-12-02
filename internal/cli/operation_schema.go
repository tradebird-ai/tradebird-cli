package cli

import (
	"encoding/json"
	"github.com/spf13/cobra"
)

// The generator embeds the authored request/parameter schemas and their referenced
// components. Inspection is offline, needs no credential and performs no mutation.
func (app *App) operationSchemaCommand(schema string) *cobra.Command {
	return &cobra.Command{Use: "schema", Short: "Show accepted JSON and parameter schemas without signing in", Args: cobra.NoArgs, RunE: func(*cobra.Command, []string) error {
		raw := json.RawMessage(schema)
		return app.result(raw, pretty(raw))
	}}
}
