package cli

import (
	"github.com/google/uuid"
	"github.com/spf13/cobra"
	f "github.com/tradebird-ai/tradebird-cli/internal/generated/foundation"
)

func (app *App) unpublishAgentCommand() *cobra.Command {
	var revision, key string
	cmd := &cobra.Command{Use: "unpublish ID", Short: "Stop new work; preserve existing work and agent history", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, err := uuid.Parse(args[0])
		if err != nil {
			return err
		}
		expected, err := uuid.Parse(revision)
		if err != nil {
			return err
		}
		s, err := app.connect(cmd.Context())
		if err != nil {
			return err
		}
		_, err = decode[struct{}](s.foundation.UnpublishAgent(cmd.Context(), id, &f.UnpublishAgentParams{IdempotencyKey: key}, f.UnpublishAgent{ExpectedRevisionId: expected}))
		if err != nil {
			return err
		}
		return app.result(map[string]bool{"completed": true}, "Unpublish request completed. Existing work and history are preserved.")
	}}
	cmd.Flags().StringVar(&revision, "revision", "", "Exact active revision to unpublish")
	cmd.Flags().StringVar(&key, "request-key", "", "Stable key; reuse when retrying the same request")
	_ = cmd.MarkFlagRequired("revision")
	_ = cmd.MarkFlagRequired("request-key")
	return cmd
}
