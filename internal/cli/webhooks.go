package cli

import (
	"encoding/json"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
	f "github.com/tradebird-ai/tradebird-cli/internal/generated/webhooks"
	"os"
)

func (app *App) webhooksCommand() *cobra.Command {
	root := &cobra.Command{Use: "webhooks", Short: "Manage webhooks through authorized Tradebird operations"}
	{
		command := &cobra.Command{Use: "catalogue ", Args: cobra.ExactArgs(0), RunE: func(cmd *cobra.Command, args []string) error {
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.WebhookCatalogue](s.webhooks.GetWebhookCatalogue(cmd.Context()))
			if e != nil {
				return e
			}
			return app.result(v, "Request completed. Use --json for the complete result.")
		}}
		root.AddCommand(command)
	}
	{
		command := &cobra.Command{Use: "list ", Args: cobra.ExactArgs(0), RunE: func(cmd *cobra.Command, args []string) error {
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.WebhookSubscriptionList](s.webhooks.ListWebhooks(cmd.Context()))
			if e != nil {
				return e
			}
			return app.result(v, "Request completed. Use --json for the complete result.")
		}}
		root.AddCommand(command)
	}
	{
		var file, requestKey string
		command := &cobra.Command{Use: "create ", Args: cobra.ExactArgs(0), RunE: func(cmd *cobra.Command, args []string) error {
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.WebhookConfiguration
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.WebhookCreated](s.webhooks.CreateWebhook(cmd.Context(), &f.CreateWebhookParams{IdempotencyKey: requestKey}, body))
			if e != nil {
				return e
			}
			return app.result(v, "Request completed. Use --json for the complete result.")
		}}
		command.Flags().StringVar(&file, "file", "", "JSON request file")
		_ = command.MarkFlagRequired("file")
		command.Flags().StringVar(&requestKey, "request-key", "", "Stable key; reuse with the same input after an uncertain response")
		_ = command.MarkFlagRequired("request-key")
		root.AddCommand(command)
	}
	{
		command := &cobra.Command{Use: "get ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.WebhookSubscription](s.webhooks.GetWebhook(cmd.Context(), id))
			if e != nil {
				return e
			}
			return app.result(v, "Request completed. Use --json for the complete result.")
		}}
		root.AddCommand(command)
	}
	{
		var file string
		command := &cobra.Command{Use: "update ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.WebhookConfiguration
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.WebhookSubscription](s.webhooks.UpdateWebhook(cmd.Context(), id, body))
			if e != nil {
				return e
			}
			return app.result(v, "Request completed. Use --json for the complete result.")
		}}
		command.Flags().StringVar(&file, "file", "", "JSON request file")
		_ = command.MarkFlagRequired("file")
		root.AddCommand(command)
	}
	{
		var file string
		command := &cobra.Command{Use: "set-status ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.WebhookStatusChange
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.WebhookSubscription](s.webhooks.SetWebhookStatus(cmd.Context(), id, body))
			if e != nil {
				return e
			}
			return app.result(v, "Request completed. Use --json for the complete result.")
		}}
		command.Flags().StringVar(&file, "file", "", "JSON request file")
		_ = command.MarkFlagRequired("file")
		root.AddCommand(command)
	}
	{
		var before string
		command := &cobra.Command{Use: "grants ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			params := &f.ListWebhookGrantsParams{}
			if before != "" {
				v, err := uuid.Parse(before)
				if err != nil {
					return err
				}
				params.Before = &v
			}
			v, e := decode[f.WebhookGrantList](s.webhooks.ListWebhookGrants(cmd.Context(), id, params))
			if e != nil {
				return e
			}
			return app.result(v, "Request completed. Use --json for the complete result.")
		}}
		command.Flags().StringVar(&before, "before", "", "Previous page next_before value")
		root.AddCommand(command)
	}
	{
		var file string
		command := &cobra.Command{Use: "attach ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.WebhookGrantInput
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.WebhookGrant](s.webhooks.AttachWebhookResource(cmd.Context(), id, body))
			if e != nil {
				return e
			}
			return app.result(v, "Request completed. Use --json for the complete result.")
		}}
		command.Flags().StringVar(&file, "file", "", "JSON request file")
		_ = command.MarkFlagRequired("file")
		root.AddCommand(command)
	}
	{
		command := &cobra.Command{Use: "detach ID GRANT_ID", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			grant_id, e := uuid.Parse(args[1])
			if e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.WebhookResult](s.webhooks.DetachWebhookResource(cmd.Context(), id, grant_id))
			if e != nil {
				return e
			}
			return app.result(v, "Request completed. Use --json for the complete result.")
		}}
		root.AddCommand(command)
	}
	{
		var file, requestKey string
		command := &cobra.Command{Use: "rotate ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.WebhookRotation
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.WebhookSecretHandoff](s.webhooks.RotateWebhookSecret(cmd.Context(), id, &f.RotateWebhookSecretParams{IdempotencyKey: requestKey}, body))
			if e != nil {
				return e
			}
			return app.result(v, "Request completed. Use --json for the complete result.")
		}}
		command.Flags().StringVar(&file, "file", "", "JSON request file")
		_ = command.MarkFlagRequired("file")
		command.Flags().StringVar(&requestKey, "request-key", "", "Stable key; reuse with the same input after an uncertain response")
		_ = command.MarkFlagRequired("request-key")
		root.AddCommand(command)
	}
	{
		var file string
		command := &cobra.Command{Use: "test ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.WebhookReplay
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.WebhookDelivery](s.webhooks.SendWebhookTestEvent(cmd.Context(), id, body))
			if e != nil {
				return e
			}
			return app.result(v, "Request completed. Use --json for the complete result.")
		}}
		command.Flags().StringVar(&file, "file", "", "JSON request file")
		_ = command.MarkFlagRequired("file")
		root.AddCommand(command)
	}
	{
		var cursor string
		command := &cobra.Command{Use: "events ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			params := &f.ListWebhookEventsParams{}
			if cursor != "" {
				params.Cursor = &cursor
			}
			v, e := decode[f.WebhookEventPage](s.webhooks.ListWebhookEvents(cmd.Context(), id, params))
			if e != nil {
				return e
			}
			return app.result(v, "Request completed. Use --json for the complete result.")
		}}
		command.Flags().StringVar(&cursor, "cursor", "", "Optional pagination cursor")
		root.AddCommand(command)
	}
	{
		var before string
		command := &cobra.Command{Use: "deliveries ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			params := &f.ListWebhookDeliveriesParams{}
			if before != "" {
				parsed, e := uuid.Parse(before)
				if e != nil {
					return e
				}
				params.Before = &parsed
			}
			v, e := decode[f.WebhookDeliveryList](s.webhooks.ListWebhookDeliveries(cmd.Context(), id, params))
			if e != nil {
				return e
			}
			return app.result(v, "Request completed. Use --json for the complete result.")
		}}
		command.Flags().StringVar(&before, "before", "", "Optional pagination cursor")
		root.AddCommand(command)
	}
	{
		command := &cobra.Command{Use: "attempts ID DELIVERY_ID", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			delivery_id, e := uuid.Parse(args[1])
			if e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.WebhookAttemptList](s.webhooks.ListWebhookAttempts(cmd.Context(), id, delivery_id))
			if e != nil {
				return e
			}
			return app.result(v, "Request completed. Use --json for the complete result.")
		}}
		root.AddCommand(command)
	}
	{
		var file string
		command := &cobra.Command{Use: "redeliver ID DELIVERY_ID", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			delivery_id, e := uuid.Parse(args[1])
			if e != nil {
				return e
			}
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.WebhookReplay
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.WebhookDelivery](s.webhooks.RedeliverWebhook(cmd.Context(), id, delivery_id, body))
			if e != nil {
				return e
			}
			return app.result(v, "Request completed. Use --json for the complete result.")
		}}
		command.Flags().StringVar(&file, "file", "", "JSON request file")
		_ = command.MarkFlagRequired("file")
		root.AddCommand(command)
	}
	return root
}
