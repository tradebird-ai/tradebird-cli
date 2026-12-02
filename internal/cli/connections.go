package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	f "github.com/tradebird-ai/tradebird-cli/internal/generated/foundation"
	"github.com/tradebird-ai/tradebird-cli/internal/local"
)

func readConnectionJSON[T any](reader io.Reader) (T, error) {
	var value T
	data, e := io.ReadAll(io.LimitReader(reader, 32769))
	if e != nil || len(data) > 32768 {
		return value, failure("invalid_input", "Input must be valid JSON smaller than 32 KiB.", 2)
	}
	if e = json.Unmarshal(data, &value); e != nil {
		return value, failure("invalid_input", "Input must be valid connection JSON.", 2)
	}
	return value, nil
}

func (app *App) connectionsCommand() *cobra.Command {
	root := &cobra.Command{Use: "connections", Short: "Manage integration accounts and agent access"}
	app.connectionSetupCommands(root)
	list := &cobra.Command{Use: "list", Args: cobra.NoArgs, Short: "List accessible account metadata", RunE: func(cmd *cobra.Command, _ []string) error {
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[f.ConnectionList](s.foundation.ListIntegrationConnections(cmd.Context(), &f.ListIntegrationConnectionsParams{}))
		if e != nil {
			return e
		}
		if app.JSON {
			return app.result(v, "")
		}
		for _, c := range v.Data {
			if _, e = fmt.Fprintf(app.Out, "%s  %s\n", c.Id, c.AccountName); e != nil {
				return e
			}
		}
		return nil
	}}
	get := &cobra.Command{Use: "get ID", Args: cobra.ExactArgs(1), Short: "Inspect an account without reading credentials", RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[f.Connection](s.foundation.GetIntegrationConnection(cmd.Context(), id, &f.GetIntegrationConnectionParams{}))
		if e != nil {
			return e
		}
		return app.result(v, fmt.Sprintf("%s (%s)", v.AccountName, v.Id))
	}}
	var file, createKey string
	create := &cobra.Command{Use: "create", Args: cobra.NoArgs, Short: "Create a company connection from nonsecret JSON metadata", RunE: func(cmd *cobra.Command, _ []string) error {
		input, e := os.Open(file)
		if e != nil {
			return failure("invalid_input", "Cannot open the metadata file.", 2)
		}
		defer input.Close()
		body, e := readConnectionJSON[f.DirectConnectionConfiguration](input)
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[f.Connection](s.foundation.CreateDirectConnection(cmd.Context(), &f.CreateDirectConnectionParams{IdempotencyKey: createKey}, body))
		if e != nil {
			return e
		}
		return app.result(v, fmt.Sprintf("Connection created: %s. Add credentials through secure input before granting access.", v.Id))
	}}
	create.Flags().StringVar(&file, "file", "", "Nonsecret connection metadata JSON file")
	create.Flags().StringVar(&createKey, "request-key", "", "Stable request key for retries")
	_ = create.MarkFlagRequired("file")
	_ = create.MarkFlagRequired("request-key")
	var stdin bool
	var replaceKey string
	replace := &cobra.Command{Use: "replace-credentials ID", Args: cobra.ExactArgs(1), Short: "Replace credentials from protected standard input", Long: "Read a JSON object of secret field names and values from stdin. Supply it from a protected local source; never put values in command arguments, shell history or chat. Retry with the same request key and input after an uncertain response.", RunE: func(cmd *cobra.Command, args []string) error {
		if !stdin {
			return failure("protected_input_required", "Use --stdin with a protected local source. Credentials are never accepted as flags.", 2)
		}
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		c, e := decode[f.Connection](s.foundation.GetIntegrationConnection(cmd.Context(), id, &f.GetIntegrationConnectionParams{}))
		if e != nil {
			return e
		}
		if c.Direct == nil || c.Revoked {
			return failure("connection_unavailable", "An active direct connection is required.", 2)
		}
		projectRoot, e := filepath.Abs(app.Project)
		if e != nil {
			return e
		}
		journalPath := filepath.Join(projectRoot, ".tradebird", "credential-writes", digest(s.api+s.workspace.TenantId.String()+id.String()+replaceKey)+".json")
		unlock, e := local.Lock(cmd.Context(), journalPath+".lock")
		if e != nil {
			return e
		}
		defer unlock()
		var journal struct {
			Configuration uuid.UUID  `json:"configuration_version"`
			Previous      *uuid.UUID `json:"previous_version,omitempty"`
		}
		if e = local.Read(journalPath, &journal); errors.Is(e, os.ErrNotExist) {
			journal.Configuration = c.Direct.ConfigurationVersion
			journal.Previous = c.Direct.CredentialVersion
			if e = local.Write(journalPath, journal); e != nil {
				return e
			}
		} else if e != nil {
			return e
		}
		values, e := readConnectionJSON[map[string]string](cmd.InOrStdin())
		if e != nil {
			return e
		}
		body := f.ReplaceIntegrationCredentials{ConfigurationVersion: journal.Configuration, PreviousVersion: journal.Previous, Values: &values}
		v, e := decode[f.Connection](s.foundation.ReplaceIntegrationCredentials(cmd.Context(), id, &f.ReplaceIntegrationCredentialsParams{IdempotencyKey: replaceKey}, body))
		if e != nil {
			return e
		}
		return app.result(v, "Credentials saved. Values are never returned.")
	}}
	replace.Flags().BoolVar(&stdin, "stdin", false, "Read secret field values as JSON from stdin")
	replace.Flags().StringVar(&replaceKey, "request-key", "", "Stable request key for retries")
	_ = replace.MarkFlagRequired("request-key")
	var grantAgent, grantKey string
	var capabilities []string
	grant := &cobra.Command{Use: "grant ID", Args: cobra.ExactArgs(1), Short: "Set an agent's permitted account capabilities", RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		agent, e := uuid.Parse(grantAgent)
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		if capabilities == nil {
			capabilities = []string{}
		}
		_, e = decode[struct{}](s.foundation.SetIntegrationGrant(cmd.Context(), id, &f.SetIntegrationGrantParams{IdempotencyKey: grantKey}, f.ConnectionGrant{AgentId: agent, Capabilities: capabilities}))
		if e != nil {
			return e
		}
		return app.result(struct{}{}, "Connection access updated.")
	}}
	grant.Flags().StringVar(&grantAgent, "agent", "", "Agent ID")
	grant.Flags().StringVar(&grantKey, "request-key", "", "Stable request key")
	grant.Flags().StringArrayVar(&capabilities, "capability", nil, "Allowed capability; repeat for several, omit all to remove access")
	_ = grant.MarkFlagRequired("agent")
	_ = grant.MarkFlagRequired("request-key")
	var bindAgent, bindAccount, requirement, bindKey string
	bind := &cobra.Command{Use: "bind", Args: cobra.NoArgs, Short: "Connect an agent requirement to an approved account", RunE: func(cmd *cobra.Command, _ []string) error {
		agent, e := uuid.Parse(bindAgent)
		if e != nil {
			return e
		}
		account, e := uuid.Parse(bindAccount)
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		_, e = decode[struct{}](s.foundation.SetIntegrationBinding(cmd.Context(), &f.SetIntegrationBindingParams{IdempotencyKey: bindKey}, f.ConnectionBinding{AgentId: agent, ConnectionId: account, Requirement: requirement}))
		if e != nil {
			return e
		}
		return app.result(struct{}{}, "Connection bound to the agent requirement.")
	}}
	bind.Flags().StringVar(&bindAgent, "agent", "", "Agent ID")
	bind.Flags().StringVar(&bindAccount, "connection", "", "Connection ID")
	bind.Flags().StringVar(&requirement, "requirement", "", "Requirement key")
	bind.Flags().StringVar(&bindKey, "request-key", "", "Stable request key")
	for _, flag := range []string{"agent", "connection", "requirement", "request-key"} {
		_ = bind.MarkFlagRequired(flag)
	}
	var revokeKey string
	revoke := &cobra.Command{Use: "revoke ID", Args: cobra.ExactArgs(1), Short: "Disconnect an account", RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		_, e = decode[struct{}](s.foundation.RevokeIntegrationConnection(cmd.Context(), id, &f.RevokeIntegrationConnectionParams{IdempotencyKey: revokeKey}))
		if e != nil {
			return e
		}
		return app.result(struct{}{}, "Connection disconnected.")
	}}
	revoke.Flags().StringVar(&revokeKey, "request-key", "", "Stable request key")
	_ = revoke.MarkFlagRequired("request-key")
	grants := &cobra.Command{Use: "grants ID", Args: cobra.ExactArgs(1), Short: "List agents permitted to use an account", RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[f.ConnectionGrantList](s.foundation.ListIntegrationGrants(cmd.Context(), id, &f.ListIntegrationGrantsParams{}))
		if e != nil {
			return e
		}
		return app.result(v, pretty(v))
	}}
	var configureFile, configureKey string
	configure := &cobra.Command{Use: "configure ID", Args: cobra.ExactArgs(1), Short: "Update nonsecret settings using a configuration version", RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		input, e := os.Open(configureFile)
		if e != nil {
			return failure("invalid_input", "Cannot open the metadata file.", 2)
		}
		defer input.Close()
		body, e := readConnectionJSON[f.ConfigureDirectConnection](input)
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[f.Connection](s.foundation.ConfigureIntegrationConnection(cmd.Context(), id, &f.ConfigureIntegrationConnectionParams{IdempotencyKey: configureKey}, body))
		if e != nil {
			return e
		}
		return app.result(v, "Connection settings saved.")
	}}
	configure.Flags().StringVar(&configureFile, "file", "", "JSON containing configuration_version and configuration; never secrets")
	configure.Flags().StringVar(&configureKey, "request-key", "", "Stable request key for retries")
	_ = configure.MarkFlagRequired("file")
	_ = configure.MarkFlagRequired("request-key")
	root.AddCommand(list, get, create, configure, replace, grants, grant, bind, revoke)
	return root
}
