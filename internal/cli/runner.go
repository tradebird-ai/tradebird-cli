package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"github.com/spf13/cobra"
	f "github.com/tradebird-ai/tradebird-cli/internal/generated/foundation"
	"github.com/tradebird-ai/tradebird-cli/internal/local"
)

func runnerKey(root string) string { return "runner:" + digest(root) }
func (app *App) runnerCommand() *cobra.Command {
	root := &cobra.Command{Use: "runner", Short: "Enroll or revoke customer-hosted runners"}
	var name, secretFile string
	var lifetime time.Duration
	enroll := &cobra.Command{Use: "enroll", Short: "Create a scoped runner credential for published project agents", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		path, err := filepath.Abs(app.Project)
		if err != nil {
			return err
		}
		unlock, err := local.Lock(cmd.Context(), filepath.Join(path, ".tradebird", "runner.lock"))
		if err != nil {
			return err
		}
		defer unlock()
		s, err := app.connect(cmd.Context())
		if err != nil {
			return err
		}
		var config projectConfig
		if err = local.Read(filepath.Join(path, "tradebird.json"), &config); err != nil {
			return err
		}
		if config.APIURL != s.api || config.TenantID != s.workspace.TenantId {
			return failure("project_target_mismatch", "Runner company differs from the project.", 4)
		}
		var settings deploymentFile
		if err = local.Read(filepath.Join(path, "deployment.json"), &settings); err != nil {
			return failure("publication_required", "Publish the project before enrolling its runner.", 2)
		}
		ids := []uuid.UUID{}
		for _, item := range settings.Deployments {
			ids = append(ids, item.AgentID)
		}
		if len(ids) == 0 {
			return failure("publication_required", "No published agents are configured.", 2)
		}
		if lifetime <= 0 || lifetime > 30*24*time.Hour {
			return failure("usage", "Runner lifetime must be between zero and 720h.", 2)
		}
		if _, e := os.Stat(filepath.Join(path, ".tradebird", "runner.json")); e == nil {
			return failure("runner_exists", "This project already has an enrolled runner. Revoke it before enrolling a replacement.", 2)
		}
		var target *os.File
		if secretFile != "" {
			target, err = os.OpenFile(secretFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if err != nil {
				return fmt.Errorf("secret output must be a new writable file: %w", err)
			}
			defer target.Close()
		} else {
			// Test secure storage before creating a one-time credential.
			if err = app.Auth.Store.Set(runnerKey(path), "enrollment-pending"); err != nil {
				return failure("credential_store", "OS credential store unavailable; use --secret-file with a private destination.", 2)
			}
		}
		credential, err := decode[f.RunnerCredential](s.foundation.EnrollRunner(cmd.Context(), &f.EnrollRunnerParams{}, f.RunnerEnrollment{AgentIds: ids, Name: name, ExpiresAt: time.Now().UTC().Add(lifetime)}))
		if err != nil {
			return err
		} // Enrollment is deliberately never automatically retried.
		metadata := struct {
			ID        uuid.UUID `json:"id"`
			ExpiresAt time.Time `json:"expires_at"`
			OSStore   bool      `json:"os_store"`
		}{credential.Id, credential.ExpiresAt, secretFile == ""}
		if err = local.Write(filepath.Join(path, ".tradebird", "runner.json"), metadata); err != nil {
			fmt.Fprintln(app.Err, "Runner created:", credential.Id, "; revoke it if credential storage failed.")
			return err
		}
		if target != nil {
			_, err = fmt.Fprintln(target, credential.Token)
			if err == nil {
				err = target.Sync()
			}
		} else {
			err = app.Auth.Store.Set(runnerKey(path), credential.Token)
		}
		if err != nil {
			return fmt.Errorf("runner %s was created but credential storage failed; revoke it before retrying", credential.Id)
		}
		return app.result(metadata, "Runner enrolled. Credential saved securely; it is never printed. Set your model provider credentials and run tradebird run.")
	}}
	enroll.Flags().StringVar(&name, "name", "Development runner", "Runner name")
	enroll.Flags().DurationVar(&lifetime, "expires-in", 7*24*time.Hour, "Credential lifetime")
	enroll.Flags().StringVar(&secretFile, "secret-file", "", "Write the one-time token to a new private file instead of the OS store")
	revoke := &cobra.Command{Use: "revoke ID", Short: "Revoke a runner credential", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, err := uuid.Parse(args[0])
		if err != nil {
			return err
		}
		s, err := app.connect(cmd.Context())
		if err != nil {
			return err
		}
		_, err = decode[struct{}](s.foundation.RevokeRunner(cmd.Context(), id, &f.RevokeRunnerParams{}))
		if err != nil {
			return err
		}
		path, e := filepath.Abs(app.Project)
		if e == nil {
			var metadata struct {
				ID        uuid.UUID `json:"id"`
				ExpiresAt time.Time `json:"expires_at"`
				OSStore   bool      `json:"os_store"`
			}
			name := filepath.Join(path, ".tradebird", "runner.json")
			if local.Read(name, &metadata) == nil && metadata.ID == id {
				if metadata.OSStore {
					_ = app.Auth.Store.Delete(runnerKey(path))
				}
				_ = os.Remove(name)
			}
		}
		return app.result(map[string]bool{"revoked": true}, "Runner revoked.")
	}}
	root.AddCommand(enroll, revoke)
	return root
}
