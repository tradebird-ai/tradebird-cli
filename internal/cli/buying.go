package cli

import (
	"fmt"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
	f "github.com/tradebird-ai/tradebird-cli/internal/generated/foundation"
)

func (app *App) buyingCommand() *cobra.Command {
	root := &cobra.Command{Use: "buying", Short: "Inspect and recover buying workspace work"}
	app.addBuyingCapabilityCommands(root)
	root.AddCommand(&cobra.Command{Use: "overviews WORKSPACE_ID", Args: cobra.ExactArgs(1), Short: "List comparison work and its shared sources", RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[f.BuyingOverviewList](s.foundation.ListBuyingOverviews(cmd.Context(), id, &f.ListBuyingOverviewsParams{}))
		if e != nil {
			return e
		}
		return app.result(v, fmt.Sprintf("%d overview attempts; %d session sources", len(v.Data), len(v.Sources)))
	}})
	var retryKey string
	retry := &cobra.Command{Use: "retry-overview WORKSPACE_ID OVERVIEW_ID", Args: cobra.ExactArgs(2), Short: "Retry a blocked or superseded comparison using current sources", RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		overview, e := uuid.Parse(args[1])
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[f.BuyingOverview](s.foundation.RetryBuyingOverview(cmd.Context(), id, overview, &f.RetryBuyingOverviewParams{IdempotencyKey: retryKey}))
		if e != nil {
			return e
		}
		return app.result(v, "Overview: "+v.Id.String())
	}}
	retry.Flags().StringVar(&retryKey, "request-key", "", "Stable retry identity")
	_ = retry.MarkFlagRequired("request-key")
	root.AddCommand(retry)
	var key string
	var enabled bool
	source := &cobra.Command{Use: "overview-source WORKSPACE_ID SELLER_ID", Args: cobra.ExactArgs(2), Short: "Choose whether shared session messages can inform comparisons", RunE: func(cmd *cobra.Command, args []string) error {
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
		v, e := decode[f.BuyingOverviewList](s.foundation.SetBuyingOverviewSource(cmd.Context(), id, seller, &f.SetBuyingOverviewSourceParams{IdempotencyKey: key}, f.BuyingOverviewSourceSetting{Enabled: &enabled}))
		if e != nil {
			return e
		}
		return app.result(v, "Overview source updated.")
	}}
	source.Flags().StringVar(&key, "request-key", "", "Stable update identity")
	_ = source.MarkFlagRequired("request-key")
	source.Flags().BoolVar(&enabled, "enabled", false, "Allow shared session evidence")
	_ = source.MarkFlagRequired("enabled")
	root.AddCommand(source)
	return root
}
