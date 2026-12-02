package cli

import (
	"encoding/json"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
	f "github.com/tradebird-ai/tradebird-cli/internal/generated/foundation"
	"os"
)

func (app *App) discoveryCommand() *cobra.Command {
	root := &cobra.Command{Use: "discovery", Short: "Search workspace content, products and supplier contacts"}
	{
		var file string
		command := &cobra.Command{Use: "search", Args: cobra.ExactArgs(0), RunE: func(cmd *cobra.Command, args []string) error {
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.SearchRequest
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			session, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.SearchCatalogue](session.foundation.SearchWorkspaceEntities(cmd.Context(), &f.SearchWorkspaceEntitiesParams{}, body))
			if e != nil {
				return e
			}
			return app.result(v, "Discovery result received.")
		}}
		command.Flags().StringVar(&file, "file", "", "JSON query or contact evidence")
		_ = command.MarkFlagRequired("file")
		root.AddCommand(command)
	}
	{
		var file string
		command := &cobra.Command{Use: "products", Args: cobra.ExactArgs(0), RunE: func(cmd *cobra.Command, args []string) error {
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.ProductSearchRequest
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			session, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.ProductSearchResponse](session.foundation.SearchWorkspaceProducts(cmd.Context(), &f.SearchWorkspaceProductsParams{}, body))
			if e != nil {
				return e
			}
			return app.result(v, "Discovery result received.")
		}}
		command.Flags().StringVar(&file, "file", "", "JSON query or contact evidence")
		_ = command.MarkFlagRequired("file")
		root.AddCommand(command)
	}
	{
		var file string
		command := &cobra.Command{Use: "offers", Args: cobra.ExactArgs(0), RunE: func(cmd *cobra.Command, args []string) error {
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.ProductSearchOffersRequest
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			session, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.ProductSearchOffersResponse](session.foundation.GetWorkspaceProductOffers(cmd.Context(), &f.GetWorkspaceProductOffersParams{}, body))
			if e != nil {
				return e
			}
			return app.result(v, "Discovery result received.")
		}}
		command.Flags().StringVar(&file, "file", "", "JSON query or contact evidence")
		_ = command.MarkFlagRequired("file")
		root.AddCommand(command)
	}
	{
		var file string
		var key string
		command := &cobra.Command{Use: "record-contact COMPANY-ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.RecordMarketplaceBusinessEmailCandidateRequest
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			session, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.MarketplaceBusinessEmailCandidate](session.foundation.RecordWorkspaceBusinessEmailCandidate(cmd.Context(), id, &f.RecordWorkspaceBusinessEmailCandidateParams{IdempotencyKey: key}, body))
			if e != nil {
				return e
			}
			return app.result(v, "Discovery result received.")
		}}
		command.Flags().StringVar(&file, "file", "", "JSON query or contact evidence")
		_ = command.MarkFlagRequired("file")
		command.Flags().StringVar(&key, "request-key", "", "Stable mutation key")
		_ = command.MarkFlagRequired("request-key")
		root.AddCommand(command)
	}
	return root
}
