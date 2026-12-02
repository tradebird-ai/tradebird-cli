package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/spf13/cobra"
	f "github.com/tradebird-ai/tradebird-cli/internal/generated/foundation"
	"github.com/tradebird-ai/tradebird-cli/internal/local"
)

type projectAgent struct {
	ID             uuid.UUID                  `json:"id"`
	Bindings       []f.AgentActivationBinding `json:"bindings"`
	SourceRequired bool                       `json:"source_required,omitempty"`
}
type projectConfig struct {
	Version  int                     `json:"version"`
	APIURL   string                  `json:"api_url"`
	TenantID uuid.UUID               `json:"tenant_id"`
	Agents   map[string]projectAgent `json:"agents"`
}
type inspectedAgent struct {
	Key        string            `json:"key"`
	Definition f.AgentDefinition `json:"definition"`
}
type inspection struct {
	Version  int                   `json:"version"`
	Manifest f.RegisterPrivateCode `json:"manifest"`
	Agents   []inspectedAgent      `json:"agents"`
}
type deployment struct {
	AgentID    uuid.UUID `json:"agent_id"`
	Entrypoint string    `json:"entrypoint"`
	ArtifactID uuid.UUID `json:"artifact_id"`
	Digest     string    `json:"digest"`
}
type deploymentFile struct {
	Version     int               `json:"version"`
	Deployments []deployment      `json:"deployments"`
	Accounts    map[string]string `json:"accounts"`
}

func (app *App) interpreter() (string, error) {
	if app.Python != "" {
		path, err := exec.LookPath(app.Python)
		if err != nil {
			return "", fmt.Errorf("cannot find --python interpreter")
		}
		return filepath.Abs(path)
	}
	path := filepath.Join(app.Project, ".venv", "bin", "python")
	if runtime.GOOS == "windows" {
		path = filepath.Join(app.Project, ".venv", "Scripts", "python.exe")
	}
	if _, err := os.Stat(path); err != nil {
		return "", failure("python_required", "Install the project's dependencies into .venv, or supply --python. Ordinary API commands need no Python.", 2)
	}
	return filepath.Abs(path)
}
func (app *App) inspect(ctx context.Context) (inspection, error) {
	var result inspection
	python, err := app.interpreter()
	if err != nil {
		return result, err
	}
	root, err := filepath.Abs(app.Project)
	if err != nil {
		return result, err
	}
	cmd := exec.CommandContext(ctx, python, "-m", "tradebird_agents", "inspect", "--project", root)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "PYTHONUTF8=1", "PYDANTIC_AI_NO_BANNER=1")
	var output boundedBuffer
	cmd.Stdout = &output
	cmd.Stderr = app.Err
	if err = cmd.Run(); err != nil {
		return result, failure("project_invalid", "Project inspection failed. Check the Python diagnostics and installed Tradebird Agents version.", 2)
	}
	if err = json.Unmarshal(output.Bytes(), &result); err != nil {
		return result, failure("project_protocol", "Project inspection returned invalid JSON.", 2)
	}
	if result.Version != 1 || len(result.Agents) == 0 || len(result.Agents) > 100 {
		return result, failure("project_protocol", "Unsupported or empty project inspection.", 2)
	}
	return result, nil
}

type boundedBuffer struct{ bytes.Buffer }

func (b *boundedBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 8<<20 {
		return 0, fmt.Errorf("project output exceeds 8 MiB")
	}
	return b.Buffer.Write(p)
}
func (app *App) config(s *session, in inspection) (projectConfig, error) {
	var c projectConfig
	err := local.Read(filepath.Join(app.Project, "tradebird.json"), &c)
	if errors.Is(err, os.ErrNotExist) {
		c = projectConfig{Version: 1, APIURL: s.api, TenantID: s.workspace.TenantId, Agents: map[string]projectAgent{}}
	} else if err != nil {
		return c, err
	}
	if c.Version != 1 || c.APIURL != s.api || c.TenantID != s.workspace.TenantId {
		return c, failure("project_target_mismatch", "Project company/API differs from this login. Select the correct profile; publication will not retarget existing identities.", 4)
	}
	if c.Agents == nil {
		c.Agents = map[string]projectAgent{}
	}
	for _, agent := range in.Agents {
		if _, ok := c.Agents[agent.Key]; !ok {
			c.Agents[agent.Key] = projectAgent{Bindings: []f.AgentActivationBinding{}}
		}
	}
	return c, nil
}
func selectAgents(in inspection, selected []string) ([]inspectedAgent, error) {
	wanted := map[string]bool{}
	for _, key := range selected {
		wanted[key] = true
	}
	var agents []inspectedAgent
	for _, agent := range in.Agents {
		if len(selected) == 0 || wanted[agent.Key] {
			agents = append(agents, agent)
			delete(wanted, agent.Key)
		}
	}
	if len(wanted) > 0 {
		return nil, failure("unknown_agent", "A selected agent is not defined in this project.", 2)
	}
	sort.Slice(agents, func(i, j int) bool { return agents[i].Key < agents[j].Key })
	return agents, nil
}
func (app *App) checkCommand() *cobra.Command {
	return &cobra.Command{Use: "check", Short: "Validate local agent definitions and code without publishing", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		in, err := app.inspect(cmd.Context())
		if err != nil {
			return err
		}
		var c projectConfig
		if err = local.Read(filepath.Join(app.Project, "tradebird.json"), &c); err == nil {
			for _, v := range c.Agents {
				if v.SourceRequired {
					return failure("source_required", "Restore custom source from its repository and clear source_required after checking the implementation.", 2)
				}
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return app.result(in, fmt.Sprintf("Checked %d agents. Code: %s", len(in.Agents), in.Manifest.Digest))
	}}
}
func (app *App) runCommand() *cobra.Command {
	var concurrency int
	cmd := &cobra.Command{Use: "run", Short: "Run this project's published code; never publish local edits", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		if app.JSON {
			return failure("usage", "run streams runtime diagnostics; use work get --json for structured status.", 2)
		}
		python, err := app.interpreter()
		if err != nil {
			return err
		}
		root, err := filepath.Abs(app.Project)
		if err != nil {
			return err
		}
		token := os.Getenv("TRADEBIRD_RUNNER_TOKEN")
		if token == "" {
			token, err = app.Auth.Store.Get(runnerKey(root))
			if err != nil {
				return failure("runner_required", "Run runner enroll or set TRADEBIRD_RUNNER_TOKEN.", 3)
			}
		}
		var config projectConfig
		if err = local.Read(filepath.Join(root, "tradebird.json"), &config); err != nil {
			return err
		}
		if app.APIURL != "" && strings.TrimRight(app.APIURL, "/") != config.APIURL {
			return failure("project_target_mismatch", "Runner API differs from the project target.", 4)
		}
		process := exec.CommandContext(cmd.Context(), python, "-m", "tradebird_agents", "run", "--project", root, "--deployment", filepath.Join(root, "deployment.json"), "--concurrency", fmt.Sprint(concurrency))
		process.Dir = root
		process.Env = append(os.Environ(), "TRADEBIRD_RUNNER_TOKEN="+token, "TRADEBIRD_API_URL="+config.APIURL, "PYTHONUTF8=1")
		process.Stdout = app.Out
		process.Stderr = app.Err
		process.Stdin = os.Stdin
		return process.Run()
	}}
	cmd.Flags().IntVar(&concurrency, "concurrency", 1, "Maximum concurrent work attempts")
	return cmd
}
