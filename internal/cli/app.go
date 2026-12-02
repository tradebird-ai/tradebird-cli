package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/google/uuid"
	"github.com/spf13/cobra"
	"github.com/tradebird-ai/tradebird-cli/internal/auth"
	a "github.com/tradebird-ai/tradebird-cli/internal/generated/access"
	authoring "github.com/tradebird-ai/tradebird-cli/internal/generated/authoring"
	b "github.com/tradebird-ai/tradebird-cli/internal/generated/business"
	c "github.com/tradebird-ai/tradebird-cli/internal/generated/commerce"
	discovery "github.com/tradebird-ai/tradebird-cli/internal/generated/discovery"
	f "github.com/tradebird-ai/tradebird-cli/internal/generated/foundation"
	m "github.com/tradebird-ai/tradebird-cli/internal/generated/models"
	network "github.com/tradebird-ai/tradebird-cli/internal/generated/network"
	h "github.com/tradebird-ai/tradebird-cli/internal/generated/webhooks"
	w "github.com/tradebird-ai/tradebird-cli/internal/generated/work"
)

const productionAPIURL = "https://api.tradebird.ai"

type Failure struct {
	CurrentVersionID *uuid.UUID `json:"current_version_id,omitempty"`
	Code             string     `json:"code"`
	Message          string     `json:"message"`
	RequestID        string     `json:"request_id,omitempty"`
	Param            string     `json:"param,omitempty"`
	Exit             int        `json:"-"`
}

func (e *Failure) Error() string { return e.Message }
func failure(code, message string, exit int) error {
	return &Failure{Code: code, Message: message, Exit: exit}
}

type App struct {
	Out, Err                         io.Writer
	Auth                             *auth.Manager
	Profile, APIURL, Project, Python string
	JSON                             bool
	Version                          string
}
type session struct {
	network    *network.Client
	discovery  *discovery.Client
	authoring  *authoring.Client
	commerce   *c.Client
	business   *b.Client
	webhooks   *h.Client
	models     *m.Client
	foundation *f.Client
	access     *a.Client
	work       *w.Client
	workspace  a.WorkspaceAccess
	api        string
}

func New(out, errOut io.Writer, version string) (*App, error) {
	m, err := auth.New()
	if err != nil {
		return nil, err
	}
	return &App{Out: out, Err: errOut, Auth: m, Version: version}, nil
}
func (app *App) Root() *cobra.Command {
	root := &cobra.Command{Use: "tradebird", Short: "Manage your Tradebird workspace, integrations and agents", Version: app.Version, SilenceErrors: true, SilenceUsage: true}
	root.Example = "  tradebird login\n  tradebird workspace\n  tradebird agents list"
	root.PersistentPreRunE = func(cmd *cobra.Command, _ []string) error {
		if cmd.Flags().Changed("api-url") && app.APIURL == "" {
			return failure("usage", "Provide an API origin for --api-url or omit the flag.", 2)
		}
		return nil
	}
	root.SetOut(app.Out)
	root.SetErr(app.Err)
	root.PersistentFlags().StringVar(&app.Profile, "profile", "default", "Saved account or company login")
	root.PersistentFlags().StringVar(&app.APIURL, "api-url", os.Getenv("TRADEBIRD_API_URL"), "Tradebird API origin (overrides the environment and saved profile; falls back to production)")
	root.PersistentFlags().BoolVar(&app.JSON, "json", false, "Machine-readable JSON output")
	root.PersistentFlags().StringVar(&app.Project, "project", ".", "Company project directory")
	root.PersistentFlags().StringVar(&app.Python, "python", os.Getenv("TRADEBIRD_PYTHON"), "Project Python interpreter (defaults to .venv)")
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return failure("usage", err.Error(), 2) })
	root.AddCommand(app.companiesCommand(), app.supplierInquiriesCommand(), app.developmentCommand(), app.commerceCommand(), app.businessCommand(), app.webhooksCommand(), app.loginCommand(), app.logoutCommand(), app.workspaceCommand(), app.agentsCommand(), app.exportCommand(), app.checkCommand(), app.publishCommand(), app.runnerCommand(), app.runCommand(), app.agentRunsCommand(), app.connectionsCommand(), app.mailboxesCommand(), app.modelsCommand(), app.sandboxCommand(), app.sessionsCommand(), app.salesRoutingCommand(), app.channelsCommand(), app.mainAgentCommand(), app.approvalsCommand(), app.helpRequestsCommand(), app.knowledgeCommand(), app.buyingCommand(), app.discoveryCommand(), app.sharingCommand(), app.documentsCommand(), app.sessionContextCommand(), app.personalCommand())
	root.AddCommand(app.operationsCommand())
	root.AddCommand(app.assistantConversationsCommand())
	root.AddCommand(app.supplierFilesCommand())
	root.AddCommand(app.publicFilesCommand())
	return root
}
func (app *App) Execute(ctx context.Context, args []string) int {
	root := app.Root()
	root.SetArgs(args)
	err := root.ExecuteContext(ctx)
	if err == nil {
		return 0
	}
	var problem *Failure
	if !errors.As(err, &problem) {
		problem = &Failure{Code: "command_failed", Message: err.Error(), Exit: 1}
	}
	if app.JSON {
		_ = json.NewEncoder(app.Err).Encode(map[string]any{"error": problem})
	} else {
		fmt.Fprintln(app.Err, "Error:", problem.Message)
		if problem.RequestID != "" {
			fmt.Fprintln(app.Err, "Request:", problem.RequestID)
		}
	}
	return problem.Exit
}
func (app *App) result(value any, message string) error {
	if app.JSON {
		return json.NewEncoder(app.Out).Encode(value)
	}
	_, err := fmt.Fprintln(app.Out, message)
	return err
}

func decode[T any](res *http.Response, err error) (T, error) {
	return decodeBounded[T](res, err, 8<<20)
}

func decodeBounded[T any](res *http.Response, err error, limit int64) (T, error) {
	var value T
	if err != nil {
		return value, failure("transport_uncertain", "No definite service response. Retry with the same request key; the request may have succeeded.", 5)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return value, failure("transport_uncertain", "Response interrupted; retry with the same request key.", 5)
	}
	if int64(len(data)) > limit {
		return value, failure("protocol_error", "Service response exceeds the operation's size limit.", 1)
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {

		var body f.Error
		if json.Unmarshal(data, &body) != nil {
			return value, failure("protocol_error", "Service returned an invalid error response.", 1)
		}

		if body.Error.Code == "" {
			_ = json.Unmarshal(data, &body.Error)
		}
		if body.Error.Code == "" {
			body.Error.Code = "request_failed"
		}
		exit := 1
		if res.StatusCode == 401 {
			exit = 3
		}
		if res.StatusCode == 403 {
			exit = 4
		}
		return value, &Failure{Code: body.Error.Code, Message: fmt.Sprintf("Tradebird returned HTTP %d (%s).", res.StatusCode, body.Error.Code), Param: stringValue(body.Error.Param), RequestID: stringValue(body.Error.RequestId), CurrentVersionID: body.Error.CurrentVersionId, Exit: exit}
	}
	if res.StatusCode == http.StatusNoContent {
		return value, nil
	}
	if err = json.Unmarshal(data, &value); err != nil {
		return value, failure("protocol_error", "Service returned an invalid response.", 1)
	}
	return value, nil
}
func (app *App) clients(api, token string) (*session, error) {
	return app.clientsWithToken(api, func(context.Context) (string, error) { return token, nil })
}
func (app *App) clientsWithToken(api string, tokenSource func(context.Context) (string, error)) (*session, error) {
	api, err := auth.ValidateURL(api)
	if err != nil {
		return nil, err
	}
	editor := func(ctx context.Context, r *http.Request) error {
		if !strings.HasPrefix(r.URL.String(), api+"/") {
			return fmt.Errorf("refusing to send credentials to another API")
		}
		token, err := tokenSource(ctx)
		if err != nil {
			return err
		}
		if token == "" || strings.TrimSpace(token) != token || strings.ContainsAny(token, "\r\n") {
			return failure("authentication_required", "Provide a login or one explicit environment credential.", 3)
		}
		r.Header.Del("X-Tenant-Id")
		r.Header.Del("Cookie")
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("User-Agent", "tradebird-cli/"+app.Version)
		return nil
	}
	httpClient := auth.HTTPClient()
	fc, err := f.NewClient(api, f.WithHTTPClient(httpClient), f.WithRequestEditorFn(editor))
	if err != nil {
		return nil, err
	}
	ac, err := a.NewClient(api, a.WithHTTPClient(httpClient), a.WithRequestEditorFn(editor))
	if err != nil {
		return nil, err
	}
	wc, err := w.NewClient(api, w.WithHTTPClient(httpClient), w.WithRequestEditorFn(editor))
	if err != nil {
		return nil, err
	}
	mc, err := m.NewClient(api, m.WithHTTPClient(httpClient), m.WithRequestEditorFn(editor))
	if err != nil {
		return nil, err
	}
	bc, err := b.NewClient(api, b.WithHTTPClient(httpClient), b.WithRequestEditorFn(editor))
	if err != nil {
		return nil, err
	}
	hc, err := h.NewClient(api, h.WithHTTPClient(httpClient), h.WithRequestEditorFn(editor))
	if err != nil {
		return nil, err
	}
	cc, err := c.NewClient(api, c.WithHTTPClient(httpClient), c.WithRequestEditorFn(editor))
	if err != nil {
		return nil, err
	}
	authoringClient, e := authoring.NewClient(api, authoring.WithHTTPClient(httpClient), authoring.WithRequestEditorFn(editor))
	if e != nil {
		return nil, e
	}
	return &session{authoring: authoringClient, commerce: cc, business: bc, webhooks: hc, foundation: fc, access: ac, work: wc, models: mc, api: api}, nil
}
func (app *App) connect(ctx context.Context) (*session, error) { return app.connectMode(ctx, false) }
func (app *App) resolveTarget() (string, auth.Profile, error) {
	api := app.APIURL
	if api != "" {
		var err error
		api, err = auth.ValidateURL(api)
		if err != nil {
			return "", auth.Profile{}, failure("usage", fmt.Sprintf("Check --api-url or TRADEBIRD_API_URL. %s.", err), 2)
		}
	}
	p, loadErr := app.Auth.Load(app.Profile)
	var profileAPI string
	switch {
	case loadErr == nil:
		var err error
		profileAPI, err = auth.ValidateURL(p.APIURL)
		if err != nil {
			return "", auth.Profile{}, failure("invalid_profile", fmt.Sprintf("The saved login for profile %q has an invalid API origin. Choose another profile or repair the saved configuration.", app.Profile), 2)
		}
	case errors.Is(loadErr, os.ErrNotExist):
	default:
		if _, err := app.Auth.Path(app.Profile); err != nil {
			return "", auth.Profile{}, failure("usage", "Check --profile. "+err.Error()+".", 2)
		}
		return "", auth.Profile{}, failure("invalid_profile", fmt.Sprintf("Could not read the saved login for profile %q. Check its configuration and file permissions or choose another profile.", app.Profile), 2)
	}
	if api != "" {
		return api, p, nil
	}
	if profileAPI != "" {
		return profileAPI, p, nil
	}
	return productionAPIURL, p, nil
}

func (app *App) connectMode(ctx context.Context, account bool) (*session, error) {
	api, p, err := app.resolveTarget()
	if err != nil {
		return nil, err
	}
	token, key := os.Getenv("TRADEBIRD_ACCESS_TOKEN"), os.Getenv("TRADEBIRD_API_KEY")
	if token != "" && key != "" {
		return nil, failure("ambiguous_credentials", "Set only TRADEBIRD_ACCESS_TOKEN or TRADEBIRD_API_KEY.", 2)
	}
	if key != "" {
		token = key
	}
	stored := token == ""
	tokenSource := func(context.Context) (string, error) { return token, nil }
	if stored {
		if p.APIURL == "" {
			login := "tradebird login"
			if app.Profile != "default" {
				login += " --profile " + app.Profile
			}
			if app.APIURL != "" {
				login += " with the same API origin"
			}
			return nil, failure("authentication_required", "Run "+login+" to sign in, or supply an environment credential.", 3)
		}
		if api != strings.TrimSuffix(p.APIURL, "/") {
			return nil, failure("profile_mismatch", "The selected API origin differs from the saved login. Check --api-url and TRADEBIRD_API_URL, or choose the profile for that environment.", 2)
		}
		if p.TenantID == "" && !account {
			return nil, failure("authentication_required", "Finish tradebird login before using this profile.", 3)
		}
		tokenSource = app.Auth.TokenSource(app.Profile, p)
	}
	s, err := app.clientsWithToken(api, tokenSource)
	if err != nil {
		return nil, err
	}
	if account {
		return s, nil
	}
	s.workspace, err = decode[a.WorkspaceAccess](s.access.GetWorkspaceAccess(ctx))
	if err != nil {
		return nil, err
	}
	if stored && p.TenantID != "" && s.workspace.TenantId.String() != p.TenantID {
		return nil, failure("company_mismatch", "Login company changed. Run login explicitly before continuing.", 4)
	}
	return s, nil
}
func (app *App) workspaceCommand() *cobra.Command {
	return &cobra.Command{Use: "workspace", Short: "Show your current company and permissions", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		s, err := app.connect(cmd.Context())
		if err != nil {
			return err
		}
		return app.result(s.workspace, fmt.Sprintf("%s (%s)\nAPI: %s\nPermissions: %v", s.workspace.CompanyName, s.workspace.TenantId, s.api, s.workspace.Scopes))
	}}
}
func (app *App) loginCommand() *cobra.Command {
	var clientID string
	var noBrowser bool
	var scopes []string
	cmd := &cobra.Command{Use: "login", Short: "Sign in and choose account or company access", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		api, _, err := app.resolveTarget()
		if err != nil {
			return err
		}
		p, token, err := app.Auth.Login(cmd.Context(), app.Profile, api, clientID, scopes, func(address string) error {
			fmt.Fprintln(app.Err, "Open this URL to sign in:\n"+address)
			if !noBrowser {
				_ = auth.OpenBrowser(address)
			}
			return nil
		})
		if err != nil {
			return err
		}
		return app.finishLogin(cmd.Context(), p, token)
	}}
	cmd.Flags().StringVar(&clientID, "client-id", "", "Registered public OAuth client; otherwise register dynamically")
	cmd.Flags().StringArrayVar(&scopes, "scope", nil, "Preselect a permission for review (repeatable). Use agents:read to inspect/export or agents:write to develop/publish; unrelated permissions stay off")
	cmd.Flags().BoolVar(&noBrowser, "no-browser", false, "Print the sign-in URL without opening a browser")
	return cmd
}

func (app *App) finishLogin(ctx context.Context, p auth.Profile, token string) error {
	s, err := app.clients(p.APIURL, token)
	if err != nil {
		return err
	}
	access, workspaceErr := decode[a.WorkspaceAccess](s.access.GetWorkspaceAccess(ctx))
	if workspaceErr != nil {
		// Account consent deliberately has no workspace authority. Confirm that
		// independent lane with the server; never infer it from a token or denial.
		companies, err := decode[a.AccountCompanyList](s.access.ListAccountCompanies(ctx))
		if err != nil {
			return workspaceErr
		}
		p.TenantID, p.CompanyName = "", ""
		if err := app.Auth.Save(app.Profile, p); err != nil {
			return err
		}
		return app.result(companies, "Signed in to your Tradebird account (profile "+app.Profile+"). Reconnect and choose a company before using workspace commands.")
	}
	p.TenantID, p.CompanyName = access.TenantId.String(), access.CompanyName
	if err := app.Auth.Save(app.Profile, p); err != nil {
		return err
	}
	return app.result(access, "Signed in to "+p.CompanyName+" (profile "+app.Profile+").")
}

func (app *App) logoutCommand() *cobra.Command {
	return &cobra.Command{Use: "logout", Short: "Disconnect this app and remove the saved login", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		if os.Getenv("TRADEBIRD_ACCESS_TOKEN") != "" || os.Getenv("TRADEBIRD_API_KEY") != "" {
			return failure("environment_credentials", "Unset environment credentials before logging out a saved profile.", 2)
		}
		profile, err := app.Auth.Load(app.Profile)
		if err != nil {
			return err
		}
		account := profile.TenantID == ""
		s, err := app.connectMode(cmd.Context(), account)
		if err != nil {
			return err
		}
		if account {
			_, err = decode[a.AccountDisconnected](s.access.DisconnectAccountConnection(cmd.Context()))
		} else {
			_, err = decode[a.DisconnectResult](s.access.DisconnectCurrentApp(cmd.Context(), &a.DisconnectCurrentAppParams{IdempotencyKey: uuid.Must(uuid.NewV7()).String()}))
		}
		if err != nil {
			return err
		}
		if err = app.Auth.Forget(app.Profile); err != nil {
			return err
		}
		return app.result(map[string]bool{"disconnected": true}, "Disconnected and removed the saved login.")
	}}
}
func (app *App) agentsCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "agents", Short: "Manage agent identities"}
	cmd.AddCommand(app.unpublishAgentCommand())
	cmd.AddCommand(app.inspectionMapCommand(true))
	cmd.AddCommand(&cobra.Command{Use: "list", Short: "List agents you can access", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		s, err := app.connect(cmd.Context())
		if err != nil {
			return err
		}
		v, err := decode[f.AgentIdentityList](s.foundation.ListAgentIdentities(cmd.Context(), &f.ListAgentIdentitiesParams{}))
		if err != nil {
			return err
		}
		if app.JSON {
			return app.result(v, "")
		}
		for _, row := range v.Data {
			fmt.Fprintf(app.Out, "%s  %s\n", row.Id, row.Name)
		}
		return nil
	}})
	var requestKey string
	create := &cobra.Command{Use: "create NAME", Short: "Create an agent identity with a stable request key", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		s, err := app.connect(cmd.Context())
		if err != nil {
			return err
		}
		v, err := decode[f.AgentIdentity](s.foundation.CreateAgentIdentity(cmd.Context(), &f.CreateAgentIdentityParams{IdempotencyKey: requestKey}, f.CreateAgentIdentity{Name: args[0]}))
		if err != nil {
			return err
		}
		return app.result(v, v.Id.String()+"  "+v.Name)
	}}
	create.Flags().StringVar(&requestKey, "request-key", "", "Stable key for this creation, reused on retry")
	_ = create.MarkFlagRequired("request-key")
	cmd.AddCommand(create)
	return cmd
}
func (app *App) agentRunsCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "agent-runs", Short: "Start, inspect and stop agent runs"}
	cmd.AddCommand(app.invokeWorkCommand())
	cmd.AddCommand(app.inspectionCommands()...)
	cmd.AddCommand(&cobra.Command{Use: "list", Short: "List visible tasks", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[w.WorkList](s.work.ListAgentRuns(cmd.Context(), nil))
		if e != nil {
			return e
		}
		return app.result(v, pretty(v))
	}})
	cmd.AddCommand(&cobra.Command{Use: "get ID", Short: "Read task state and activity", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[w.Work](s.work.GetWorkspaceAgentRun(cmd.Context(), id))
		if e != nil {
			return e
		}
		return app.result(v, pretty(v))
	}})
	var key string
	stop := &cobra.Command{Use: "stop ID", Short: "Stop a task and its delegated work", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[w.Work](s.work.StopAgentRun(cmd.Context(), id, &w.StopAgentRunParams{IdempotencyKey: key}))
		if e != nil {
			return e
		}
		return app.result(v, pretty(v))
	}}
	stop.Flags().StringVar(&key, "request-key", "", "Stable request key")
	_ = stop.MarkFlagRequired("request-key")
	var reconcileKey string
	reconcile := &cobra.Command{Use: "reconcile WORK_ID OPERATION_ID", Short: "Look up an uncertain hosted operation without resubmitting", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
		work, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		operation, e := uuid.Parse(args[1])
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[w.Work](s.work.RequestHostedReconciliation(cmd.Context(), work, operation, &w.RequestHostedReconciliationParams{IdempotencyKey: reconcileKey}))
		if e != nil {
			return e
		}
		return app.result(v, pretty(v))
	}}
	reconcile.Flags().StringVar(&reconcileKey, "request-key", "", "Stable request key")
	_ = reconcile.MarkFlagRequired("request-key")
	cmd.AddCommand(stop, reconcile, app.workFilesCommand(), app.workCommandsCommand(), app.workResearchCommand(), app.workPolicyCommand())
	return cmd
}
func pretty(v any) string { b, _ := json.MarshalIndent(v, "", "  "); return string(b) }

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
