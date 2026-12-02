package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
	m "github.com/tradebird-ai/tradebird-cli/internal/generated/models"
	"os"
)

func (app *App) modelsCommand() *cobra.Command {
	root := &cobra.Command{Use: "models", Short: "Manage company models and usage"}
	root.AddCommand(&cobra.Command{Use: "list", Args: cobra.NoArgs, Short: "List available model profiles", RunE: func(cmd *cobra.Command, _ []string) error {
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[struct {
			Data []m.ManagedModel `json:"data"`
		}](s.models.ListManagedModels(cmd.Context()))
		if e != nil {
			return e
		}
		if app.JSON {
			return app.result(v, "")
		}
		for _, model := range v.Data {
			if _, e = fmt.Fprintf(app.Out, "%s  allowed=%t\n", model.Id, model.Allowed); e != nil {
				return e
			}
		}
		return nil
	}})
	root.AddCommand(&cobra.Command{Use: "usage", Args: cobra.NoArgs, Short: "Show company or sandbox usage and reservations", RunE: func(cmd *cobra.Command, _ []string) error {
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[m.ModelUsage](s.models.GetCompanyModelUsage(cmd.Context()))
		if e != nil {
			return e
		}
		return app.result(v, fmt.Sprintf("%s: used %.6f USD, reserved %.6f USD", v.Environment, float64(v.UsedUsdMicros)/1e6, float64(v.ReservedUsdMicros)/1e6))
	}})
	policy := &cobra.Command{Use: "policy", Short: "Read or configure company model policy"}
	policy.AddCommand(&cobra.Command{Use: "get", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[m.ModelPolicy](s.models.GetCompanyModelPolicy(cmd.Context()))
		if e != nil {
			return e
		}
		return app.result(v, fmt.Sprintf("Allowed models: %v", v.AllowedModels))
	}})
	var file string
	set := &cobra.Command{Use: "set", Args: cobra.NoArgs, Short: "Replace policy from JSON; never adds funds or resumes work", RunE: func(cmd *cobra.Command, _ []string) error {
		input, e := os.Open(file)
		if e != nil {
			return e
		}
		defer input.Close()
		body, e := readConnectionJSON[m.ModelPolicy](input)
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[m.ModelPolicy](s.models.SetCompanyModelPolicy(cmd.Context(), body))
		if e != nil {
			return e
		}
		return app.result(v, "Company model policy saved.")
	}}
	set.Flags().StringVar(&file, "file", "", "Policy JSON file")
	_ = set.MarkFlagRequired("file")
	policy.AddCommand(set)
	root.AddCommand(policy)
	return root
}
func (app *App) sandboxCommand() *cobra.Command {
	root := &cobra.Command{Use: "sandbox", Short: "Manage the company's linked test sandbox"}
	root.AddCommand(&cobra.Command{Use: "get", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[m.SandboxStatus](s.models.GetCompanySandbox(cmd.Context()))
		if e != nil {
			return e
		}
		return app.result(v, fmt.Sprintf("Sandbox: %s", v.Status))
	}})
	var ownerID string
	enable := &cobra.Command{Use: "enable", Args: cobra.NoArgs, Short: "Enable a testing sandbox with an explicit human owner", RunE: func(cmd *cobra.Command, _ []string) error {
		body := m.SandboxEnable{}
		if ownerID != "" {
			id, err := uuid.Parse(ownerID)
			if err != nil {
				return failure("invalid_input", "Use a valid --owner-user-id.", 2)
			}
			body.OwnerUserId = &id
		}
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		s, err := app.connect(cmd.Context())
		if err != nil {
			return err
		}
		v, err := decode[m.SandboxStatus](s.models.EnableCompanySandboxWithBody(cmd.Context(), "application/json", bytes.NewReader(data)))
		if err != nil {
			return err
		}
		return app.result(v, "Sandbox enabled. Sign in with a separate profile to select it.")
	}}
	enable.Flags().StringVar(&ownerID, "owner-user-id", "", "Current Live administrator to own the new sandbox; required for company service keys")
	root.AddCommand(enable)

	var accessFile string
	access := &cobra.Command{Use: "access", Short: "Set explicit Sandbox membership from JSON", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		input, e := os.Open(accessFile)
		if e != nil {
			return e
		}
		defer input.Close()
		body, e := readConnectionJSON[m.SandboxMemberAccess](input)
		if e != nil {
			return e
		}
		session, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[m.SandboxStatus](session.models.SetSandboxMemberAccess(cmd.Context(), body))
		if e != nil {
			return e
		}
		return app.result(v, "Sandbox access updated.")
	}}
	access.Flags().StringVar(&accessFile, "file", "", "JSON with sandbox_id, email and role (member, admin, none)")
	_ = access.MarkFlagRequired("file")
	root.AddCommand(access)
	var confirm bool
	remove := &cobra.Command{Use: "delete ID", Args: cobra.ExactArgs(1), Short: "Close this sandbox and cancel its work; accounting is retained", RunE: func(cmd *cobra.Command, args []string) error {
		if !confirm {
			return failure("confirmation_required", "Use --confirm to close this specific sandbox.", 2)
		}
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[m.SandboxStatus](s.models.DeleteCompanySandbox(cmd.Context(), &m.DeleteCompanySandboxParams{SandboxId: id}))
		if e != nil {
			return e
		}
		return app.result(v, "Sandbox closed. Spending is retained against the company allowance.")
	}}
	remove.Flags().BoolVar(&confirm, "confirm", false, "Confirm sandbox closure and cancellation")
	root.AddCommand(remove)
	return root
}
