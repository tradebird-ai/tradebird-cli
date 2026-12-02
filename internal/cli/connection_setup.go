package cli

import (
	"fmt"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
	f "github.com/tradebird-ai/tradebird-cli/internal/generated/foundation"
	"strings"
)

func (app *App) connectionSetupCommands(root *cobra.Command) {
	var query, after string
	apps := &cobra.Command{Use: "apps", Short: "Find apps available for managed account setup", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		s, err := app.connect(cmd.Context())
		if err != nil {
			return err
		}
		params := f.ListIntegrationAppsParams{Q: &query}
		if after != "" {
			params.After = &after
		}
		v, err := decode[f.IntegrationAppList](s.foundation.ListIntegrationApps(cmd.Context(), &params))
		if err != nil {
			return err
		}
		var summary strings.Builder
		if !v.Enabled {
			summary.WriteString("Managed connections are not configured.\n")
		}
		for _, item := range v.Data {
			fmt.Fprintf(&summary, "%s\t%s\t%s\n", item.Id, item.Name, item.AuthType)
		}
		if v.NextCursor != nil {
			fmt.Fprintf(&summary, "Next page: --after %s\n", *v.NextCursor)
		}
		return app.result(v, strings.TrimSpace(summary.String()))
	}}
	apps.Flags().StringVar(&query, "query", "", "Search by app name")
	apps.Flags().StringVar(&after, "after", "", "Next-page cursor")
	var connector, owner, key, reconnect string
	start := &cobra.Command{Use: "setup", Short: "Prepare managed connection setup; a person completes provider consent", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		if owner != "company" && owner != "personal" {
			return failure("invalid_input", "Owner must be company or personal.", 2)
		}
		body := f.SetupRequest{Connector: connector, Owner: f.ConnectionOwner(owner), CredentialLocation: f.Managed, Capabilities: []string{"account:read"}}
		if reconnect != "" {
			id, err := uuid.Parse(reconnect)
			if err != nil {
				return err
			}
			body.ReconnectId = &id
		}
		s, err := app.connect(cmd.Context())
		if err != nil {
			return err
		}
		v, err := decode[f.Setup](s.foundation.StartIntegrationSetup(cmd.Context(), &f.StartIntegrationSetupParams{IdempotencyKey: key}, body))
		if err != nil {
			return err
		}
		return app.result(v, fmt.Sprintf("Setup %s: use setup-authorize to obtain the human consent link.", v.Id))
	}}
	start.Flags().StringVar(&connector, "app", "", "App ID returned by connections apps")
	start.Flags().StringVar(&owner, "owner", "personal", "Account owner: personal or company")
	start.Flags().StringVar(&key, "request-key", "", "Stable key for retries")
	start.Flags().StringVar(&reconnect, "reconnect", "", "Existing connection to reconnect")
	_ = start.MarkFlagRequired("app")
	_ = start.MarkFlagRequired("request-key")
	status := &cobra.Command{Use: "setup-status ID", Short: "Read verified setup status", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, err := uuid.Parse(args[0])
		if err != nil {
			return err
		}
		s, err := app.connect(cmd.Context())
		if err != nil {
			return err
		}
		v, err := decode[f.Setup](s.foundation.GetIntegrationSetup(cmd.Context(), id, &f.GetIntegrationSetupParams{}))
		if err != nil {
			return err
		}
		return app.result(v, string(v.Status))
	}}
	authorize := &cobra.Command{Use: "setup-authorize ID", Short: "Return a short-lived link for human consent; never log or persist it", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, err := uuid.Parse(args[0])
		if err != nil {
			return err
		}
		s, err := app.connect(cmd.Context())
		if err != nil {
			return err
		}
		v, err := decode[f.SetupAuthorization](s.foundation.AuthorizeIntegrationSetup(cmd.Context(), id, &f.AuthorizeIntegrationSetupParams{}))
		if err != nil {
			return err
		}
		return app.result(v, v.AuthorizationUrl)
	}}
	accounts := &cobra.Command{Use: "setup-accounts ID", Short: "List verified account candidates after consent", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, err := uuid.Parse(args[0])
		if err != nil {
			return err
		}
		s, err := app.connect(cmd.Context())
		if err != nil {
			return err
		}
		v, err := decode[f.IntegrationSetupAccountList](s.foundation.ListIntegrationSetupAccounts(cmd.Context(), id, &f.ListIntegrationSetupAccountsParams{}))
		if err != nil {
			return err
		}
		var summary strings.Builder
		for _, item := range v.Data {
			fmt.Fprintf(&summary, "%s\t%s\thealthy=%t\n", item.Id, item.Name, item.Healthy)
		}
		if len(v.Data) == 0 {
			summary.WriteString("No accounts found. Complete consent, then check again.")
		}
		return app.result(v, strings.TrimSpace(summary.String()))
	}}
	confirm := &cobra.Command{Use: "setup-confirm ID ACCOUNT", Short: "Verify and connect the selected account", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
		id, err := uuid.Parse(args[0])
		if err != nil {
			return err
		}
		s, err := app.connect(cmd.Context())
		if err != nil {
			return err
		}
		v, err := decode[f.Setup](s.foundation.ConfirmIntegrationSetup(cmd.Context(), id, &f.ConfirmIntegrationSetupParams{}, f.ConfirmIntegrationSetup{AccountId: args[1]}))
		if err != nil {
			return err
		}
		return app.result(v, string(v.Status))
	}}
	cancel := &cobra.Command{Use: "setup-cancel ID", Short: "Cancel pending account setup", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, err := uuid.Parse(args[0])
		if err != nil {
			return err
		}
		s, err := app.connect(cmd.Context())
		if err != nil {
			return err
		}
		_, err = decode[struct{}](s.foundation.CancelIntegrationSetup(cmd.Context(), id, &f.CancelIntegrationSetupParams{}))
		if err != nil {
			return err
		}
		return app.result(struct{}{}, "Setup cancelled")
	}}
	root.AddCommand(apps, start, status, authorize, accounts, confirm, cancel)
}
