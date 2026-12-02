package cli

import (
	"encoding/json"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
	f "github.com/tradebird-ai/tradebird-cli/internal/generated/foundation"
	"os"
)

func (app *App) sharingCommand() *cobra.Command {
	root := &cobra.Command{Use: "sharing", Short: "Prepare, inspect and explicitly decide knowledge disclosures"}
	{
		var file, key string
		command := &cobra.Command{Use: "prepare", Args: cobra.ExactArgs(0), RunE: func(cmd *cobra.Command, args []string) error {
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.CreateShareKnowledgeApprovalRequest
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			session, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.ApprovalRequest](session.foundation.PrepareKnowledgeSharing(cmd.Context(), &f.PrepareKnowledgeSharingParams{IdempotencyKey: key}, body))
			if e != nil {
				return e
			}
			return app.result(v, "Sharing request updated.")
		}}
		command.Flags().StringVar(&file, "file", "", "JSON configuration or decision")
		_ = command.MarkFlagRequired("file")
		command.Flags().StringVar(&key, "request-key", "", "Stable mutation key")
		_ = command.MarkFlagRequired("request-key")
		root.AddCommand(command)
	}
	{
		command := &cobra.Command{Use: "get ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			session, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.ApprovalRequest](session.foundation.GetKnowledgeSharing(cmd.Context(), id, &f.GetKnowledgeSharingParams{}))
			if e != nil {
				return e
			}
			return app.result(v, "Sharing request updated.")
		}}
		root.AddCommand(command)
	}
	{
		var file, key string
		command := &cobra.Command{Use: "decide ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.KnowledgeSharingDecision
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			session, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.ApprovalRequest](session.foundation.DecideKnowledgeSharing(cmd.Context(), id, &f.DecideKnowledgeSharingParams{IdempotencyKey: key}, body))
			if e != nil {
				return e
			}
			return app.result(v, "Sharing request updated.")
		}}
		command.Flags().StringVar(&file, "file", "", "JSON configuration or decision")
		_ = command.MarkFlagRequired("file")
		command.Flags().StringVar(&key, "request-key", "", "Stable mutation key")
		_ = command.MarkFlagRequired("request-key")
		root.AddCommand(command)
	}
	return root
}
