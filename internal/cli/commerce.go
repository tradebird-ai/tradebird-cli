package cli

import (
	"encoding/json"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
	f "github.com/tradebird-ai/tradebird-cli/internal/generated/commerce"
	"os"
)

func (app *App) commerceCommand() *cobra.Command {
	root := &cobra.Command{Use: "commerce", Short: "Manage commerce through authorized Tradebird operations"}
	{
		var before string
		command := &cobra.Command{Use: "list-buying-workspaces ", Args: cobra.ExactArgs(0), RunE: func(cmd *cobra.Command, args []string) error {
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			params := &f.ListBuyingWorkspacesParams{}
			if before != "" {
				parsed, e := uuid.Parse(before)
				if e != nil {
					return e
				}
				params.Before = &parsed
			}
			v, e := decode[f.BuyingWorkspacePage](s.commerce.ListBuyingWorkspaces(cmd.Context(), params))
			if e != nil {
				return e
			}
			return app.result(v, "Request completed. Use --json for the complete result.")
		}}
		command.Flags().StringVar(&before, "before", "", "Optional pagination cursor")
		root.AddCommand(command)
	}
	{
		var file string
		command := &cobra.Command{Use: "update-buying-brief ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.BuyingSpaceBrief
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.BuyingSpaceWithSessions](s.commerce.UpdateBuyingBrief(cmd.Context(), id, body))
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
		command := &cobra.Command{Use: "remove-buying-supplier ID SUPPLIER_ID", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			supplier_id, e := uuid.Parse(args[1])
			if e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.OperationDone](s.commerce.RemoveBuyingSupplier(cmd.Context(), id, supplier_id))
			if e != nil {
				return e
			}
			return app.result(v, "Request completed. Use --json for the complete result.")
		}}
		root.AddCommand(command)
	}
	{
		var file string
		command := &cobra.Command{Use: "set-buying-outreach-state ID BATCH_ID", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			batch_id, e := uuid.Parse(args[1])
			if e != nil {
				return e
			}
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.OutreachState
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.BuyingSpaceOutreachBatch](s.commerce.SetBuyingOutreachState(cmd.Context(), id, batch_id, body))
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
		command := &cobra.Command{Use: "read-supplier-profile ", Args: cobra.ExactArgs(0), RunE: func(cmd *cobra.Command, args []string) error {
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.SellerProfileWorkspace](s.commerce.ReadSupplierProfile(cmd.Context()))
			if e != nil {
				return e
			}
			return app.result(v, "Request completed. Use --json for the complete result.")
		}}
		root.AddCommand(command)
	}
	{
		var file string
		command := &cobra.Command{Use: "edit-supplier-profile ", Args: cobra.ExactArgs(0), RunE: func(cmd *cobra.Command, args []string) error {
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.UpsertSellerProfileRequest
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.SellerProfile](s.commerce.EditSupplierProfile(cmd.Context(), body))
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
		command := &cobra.Command{Use: "preview-supplier-profile ", Args: cobra.ExactArgs(0), RunE: func(cmd *cobra.Command, args []string) error {
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.SellerProfilePreview](s.commerce.PreviewSupplierProfile(cmd.Context()))
			if e != nil {
				return e
			}
			return app.result(v, "Request completed. Use --json for the complete result.")
		}}
		root.AddCommand(command)
	}
	{
		var file string
		command := &cobra.Command{Use: "publish-supplier-profile ", Args: cobra.ExactArgs(0), RunE: func(cmd *cobra.Command, args []string) error {
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.PublishSellerProfileRequest
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.SellerProfileWorkspace](s.commerce.PublishSupplierProfile(cmd.Context(), body))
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
		command := &cobra.Command{Use: "create-supplier-claim ", Args: cobra.ExactArgs(0), RunE: func(cmd *cobra.Command, args []string) error {
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.MarketplaceCompanyClaimCreateForWorkspace
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.MarketplaceCompanyClaimResponse](s.commerce.CreateSupplierClaim(cmd.Context(), body))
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
		command := &cobra.Command{Use: "get-supplier-claim ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.MarketplaceCompanyClaimResponse](s.commerce.GetSupplierClaim(cmd.Context(), id))
			if e != nil {
				return e
			}
			return app.result(v, "Request completed. Use --json for the complete result.")
		}}
		root.AddCommand(command)
	}
	{
		command := &cobra.Command{Use: "cancel-supplier-claim ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.OperationDone](s.commerce.CancelSupplierClaim(cmd.Context(), id))
			if e != nil {
				return e
			}
			return app.result(v, "Request completed. Use --json for the complete result.")
		}}
		root.AddCommand(command)
	}
	{
		command := &cobra.Command{Use: "resend-supplier-claim ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.MarketplaceCompanyClaimResponse](s.commerce.ResendSupplierClaim(cmd.Context(), id))
			if e != nil {
				return e
			}
			return app.result(v, "Request completed. Use --json for the complete result.")
		}}
		root.AddCommand(command)
	}
	{
		var file string
		command := &cobra.Command{Use: "patch-supplier-profile", Args: cobra.ExactArgs(0), RunE: func(cmd *cobra.Command, args []string) error {
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.SupplierProfilePatch
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.SellerProfile](s.commerce.PatchSupplierProfile(cmd.Context(), body))
			if e != nil {
				return e
			}
			return app.result(v, pretty(v))
		}}
		command.Flags().StringVar(&file, "file", "", "JSON request file")
		_ = command.MarkFlagRequired("file")
		root.AddCommand(command)
	}
	{
		var file string
		command := &cobra.Command{Use: "start-supplier-research", Args: cobra.ExactArgs(0), RunE: func(cmd *cobra.Command, args []string) error {
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.StartSupplierResearch
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.SupplierResearch](s.commerce.StartSupplierResearch(cmd.Context(), body))
			if e != nil {
				return e
			}
			return app.result(v, pretty(v))
		}}
		command.Flags().StringVar(&file, "file", "", "JSON request file")
		_ = command.MarkFlagRequired("file")
		root.AddCommand(command)
	}
	{
		command := &cobra.Command{Use: "list-supplier-research", Args: cobra.ExactArgs(0), RunE: func(cmd *cobra.Command, args []string) error {
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.SupplierResearchList](s.commerce.ListSupplierResearch(cmd.Context()))
			if e != nil {
				return e
			}
			return app.result(v, pretty(v))
		}}
		root.AddCommand(command)
	}
	{
		command := &cobra.Command{Use: "get-supplier-research ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.SupplierResearch](s.commerce.GetSupplierResearch(cmd.Context(), id))
			if e != nil {
				return e
			}
			return app.result(v, pretty(v))
		}}
		root.AddCommand(command)
	}
	{
		var file string
		command := &cobra.Command{Use: "apply-supplier-research ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.ApplySupplierResearch
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.SellerProfileWorkspace](s.commerce.ApplySupplierResearch(cmd.Context(), id, body))
			if e != nil {
				return e
			}
			return app.result(v, pretty(v))
		}}
		command.Flags().StringVar(&file, "file", "", "JSON request file")
		_ = command.MarkFlagRequired("file")
		root.AddCommand(command)
	}
	{
		var file string
		command := &cobra.Command{Use: "prepare-supplier-agent", Args: cobra.ExactArgs(0), RunE: func(cmd *cobra.Command, args []string) error {
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.PrepareSupplierAgent
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.PreparedSupplierAgent](s.commerce.PrepareSupplierAgent(cmd.Context(), body))
			if e != nil {
				return e
			}
			return app.result(v, pretty(v))
		}}
		command.Flags().StringVar(&file, "file", "", "JSON request file")
		_ = command.MarkFlagRequired("file")
		root.AddCommand(command)
	}
	return root
}
