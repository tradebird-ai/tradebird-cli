package cli

import (
	"encoding/json"
	"io"
	"os"
	"strings"

	"github.com/google/uuid"
	"github.com/spf13/cobra"
	w "github.com/tradebird-ai/tradebird-cli/internal/generated/work"
)

func (app *App) invokeWorkCommand() *cobra.Command {
	var file, key string
	cmd := &cobra.Command{Use: "create", Short: "Run a published agent", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		input, err := os.Open(file)
		if err != nil {
			return err
		}
		defer input.Close()
		data, err := io.ReadAll(io.LimitReader(input, 32769))
		if err != nil {
			return err
		}
		if len(data) > 32768 {
			return failure("invalid_input", "Work input must be no larger than 32 KiB.", 2)
		}
		var body w.CreateAgentRunInput
		decoder := json.NewDecoder(strings.NewReader(string(data)))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&body); err != nil || body.AgentId == uuid.Nil || len(body.Arguments) == 0 || string(body.Arguments) == "null" {
			return failure("invalid_input", "Supply a valid agent_id and arguments in the agent run JSON file.", 2)
		}
		var extra any
		if err := decoder.Decode(&extra); err != io.EOF || strings.TrimSpace(key) == "" {
			return failure("invalid_input", "Supply one JSON object and a nonempty request key.", 2)
		}
		s, err := app.connect(cmd.Context())
		if err != nil {
			return err
		}
		value, err := decode[w.Work](s.work.CreateAgentRun(cmd.Context(), &w.CreateAgentRunParams{IdempotencyKey: key}, body))
		if err != nil {
			return err
		}
		return app.result(value, pretty(value))
	}}
	cmd.Flags().StringVar(&file, "file", "", "Work JSON: agent_id, arguments and optional operation_key/conversation_id")
	cmd.Flags().StringVar(&key, "request-key", "", "Stable request key; reuse when retrying the same run")
	_ = cmd.MarkFlagRequired("file")
	_ = cmd.MarkFlagRequired("request-key")
	return cmd
}
