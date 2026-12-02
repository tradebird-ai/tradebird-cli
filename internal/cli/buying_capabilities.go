package cli

import (
	"encoding/json"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
	f "github.com/tradebird-ai/tradebird-cli/internal/generated/foundation"
	"os"
)

func (app *App) addBuyingCapabilityCommands(root *cobra.Command) {
	{
		var file, key string
		_ = file
		_ = key
		command := &cobra.Command{Use: "create ", Args: cobra.ExactArgs(0), Short: "Create", RunE: func(cmd *cobra.Command, args []string) error {
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.CreateBuyingSpaceRequest
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.BuyingSpaceWithSessions](s.foundation.CreateBuyingWorkspace(cmd.Context(), &f.CreateBuyingWorkspaceParams{IdempotencyKey: key}, body))
			if e != nil {
				return e
			}
			return app.result(v, "Buying result received.")
		}}
		command.Flags().StringVar(&file, "file", "", "Typed JSON input")
		_ = command.MarkFlagRequired("file")
		command.Flags().StringVar(&key, "request-key", "", "Stable effect identity; reuse after connection failures")
		_ = command.MarkFlagRequired("request-key")
		root.AddCommand(command)
	}
	{
		var file, key string
		_ = file
		_ = key
		command := &cobra.Command{Use: "workspace ID", Args: cobra.ExactArgs(1), Short: "Workspace", RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.BuyingSpaceWorkspace](s.foundation.ReadBuyingWorkspace(cmd.Context(), id, &f.ReadBuyingWorkspaceParams{}))
			if e != nil {
				return e
			}
			return app.result(v, "Buying result received.")
		}}
		root.AddCommand(command)
	}
	{
		var file, key string
		_ = file
		_ = key
		command := &cobra.Command{Use: "shortlist ID", Args: cobra.ExactArgs(1), Short: "Shortlist", RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.AddBuyingSpaceSellerRequest
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.BuyingSpaceSeller](s.foundation.ShortlistBuyingSupplier(cmd.Context(), id, &f.ShortlistBuyingSupplierParams{IdempotencyKey: key}, body))
			if e != nil {
				return e
			}
			return app.result(v, "Buying result received.")
		}}
		command.Flags().StringVar(&file, "file", "", "Typed JSON input")
		_ = command.MarkFlagRequired("file")
		command.Flags().StringVar(&key, "request-key", "", "Stable effect identity; reuse after connection failures")
		_ = command.MarkFlagRequired("request-key")
		root.AddCommand(command)
	}
	{
		var file, key string
		_ = file
		_ = key
		command := &cobra.Command{Use: "draft-outreach ID", Args: cobra.ExactArgs(1), Short: "Draft Outreach", RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.DraftBuyingSpaceSellerAgentOutreachRequest
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.BuyingSpaceOutreachBatch](s.foundation.DraftBuyingOutreach(cmd.Context(), id, &f.DraftBuyingOutreachParams{IdempotencyKey: key}, body))
			if e != nil {
				return e
			}
			return app.result(v, "Buying result received.")
		}}
		command.Flags().StringVar(&file, "file", "", "Typed JSON input")
		_ = command.MarkFlagRequired("file")
		command.Flags().StringVar(&key, "request-key", "", "Stable effect identity; reuse after connection failures")
		_ = command.MarkFlagRequired("request-key")
		root.AddCommand(command)
	}
	{
		var file, key string
		_ = file
		_ = key
		command := &cobra.Command{Use: "outreach ID", Args: cobra.ExactArgs(1), Short: "Outreach", RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.BuyingOutreachList](s.foundation.ListBuyingOutreach(cmd.Context(), id, &f.ListBuyingOutreachParams{}))
			if e != nil {
				return e
			}
			return app.result(v, "Buying result received.")
		}}
		root.AddCommand(command)
	}
	{
		var file, key string
		_ = file
		_ = key
		command := &cobra.Command{Use: "outreach-batch ID BATCH", Args: cobra.ExactArgs(2), Short: "Outreach Batch", RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			batch, e := uuid.Parse(args[1])
			if e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.BuyingSpaceOutreachBatch](s.foundation.GetBuyingOutreach(cmd.Context(), id, batch, &f.GetBuyingOutreachParams{}))
			if e != nil {
				return e
			}
			return app.result(v, "Buying result received.")
		}}
		root.AddCommand(command)
	}
	{
		var file, key string
		_ = file
		_ = key
		command := &cobra.Command{Use: "approve-outreach ID", Args: cobra.ExactArgs(1), Short: "Approve the reviewed exact supplier messages and recipients", RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.ApproveBuyingSpaceSellerAgentOutreachRequest
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.BuyingSpaceOutreachBatch](s.foundation.ApproveBuyingOutreach(cmd.Context(), id, &f.ApproveBuyingOutreachParams{}, body))
			if e != nil {
				return e
			}
			return app.result(v, "Buying result received.")
		}}
		command.Flags().StringVar(&file, "file", "", "Typed JSON input")
		_ = command.MarkFlagRequired("file")
		root.AddCommand(command)
	}
	{
		var file, key string
		_ = file
		_ = key
		command := &cobra.Command{Use: "open-session ID SELLER", Args: cobra.ExactArgs(2), Short: "Open Session", RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			seller, e := uuid.Parse(args[1])
			if e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.BuyingSpaceSeller](s.foundation.OpenBuyingSupplierSession(cmd.Context(), id, seller, &f.OpenBuyingSupplierSessionParams{IdempotencyKey: key}))
			if e != nil {
				return e
			}
			return app.result(v, "Buying result received.")
		}}
		command.Flags().StringVar(&key, "request-key", "", "Stable effect identity; reuse after connection failures")
		_ = command.MarkFlagRequired("request-key")
		root.AddCommand(command)
	}
}
