package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/spf13/cobra"
	f "github.com/tradebird-ai/tradebird-cli/internal/generated/foundation"
	"github.com/tradebird-ai/tradebird-cli/internal/local"
	"github.com/tradebird-ai/tradebird-cli/internal/starter"
)

func (app *App) exportCommand() *cobra.Command {
	var output string
	var selected []string
	cmd := &cobra.Command{Use: "export", Short: "Export agent snapshots into a new company project", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		if output == "" {
			return failure("usage", "Specify a new directory with --output.", 2)
		}
		destination, err := filepath.Abs(output)
		if err != nil {
			return err
		}
		if _, err = os.Lstat(destination); !os.IsNotExist(err) {
			return failure("output_exists", "Export needs a new directory; existing files are never overwritten.", 2)
		}
		s, err := app.connect(cmd.Context())
		if err != nil {
			return err
		}
		var ids []uuid.UUID
		if len(selected) == 0 {
			list, e := decode[f.AgentIdentityList](s.foundation.ListAgentIdentities(cmd.Context(), &f.ListAgentIdentitiesParams{}))
			if e != nil {
				return e
			}
			for _, agent := range list.Data {
				if agent.CanManage != nil && *agent.CanManage {
					ids = append(ids, agent.Id)
				}
			}
		} else {
			for _, value := range selected {
				id, e := uuid.Parse(value)
				if e != nil {
					return failure("usage", "Export --agent expects an agent UUID from agents list.", 2)
				}
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
			return failure("no_agents", "No manageable agents to export. Create one in Tradebird or start from the starter template.", 2)
		}
		seen := map[uuid.UUID]bool{}
		exports := make([]f.AgentExport, 0, len(ids))
		for _, id := range ids {
			if seen[id] {
				continue
			}
			seen[id] = true
			item, e := decode[f.AgentExport](s.foundation.ExportAgentDefinition(cmd.Context(), id, &f.ExportAgentDefinitionParams{}))
			if e != nil {
				return e
			}
			exports = append(exports, item)
		}
		if err = os.MkdirAll(filepath.Dir(destination), 0755); err != nil {
			return err
		}
		temp, err := os.MkdirTemp(filepath.Dir(destination), ".tradebird-export-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(temp)
		if err = starter.Extract(temp); err != nil {
			return err
		}
		// These exact paths belong to the generated template in the fresh temporary directory.
		if err = os.RemoveAll(filepath.Join(temp, "src", "company_agents", "assistant")); err != nil {
			return err
		}
		if err = os.Remove(filepath.Join(temp, "tests", "test_assistant.py")); err != nil {
			return err
		}
		config := projectConfig{Version: 1, APIURL: s.api, TenantID: s.workspace.TenantId, Agents: map[string]projectAgent{}}
		entries := []string{}
		usedKeys := map[string]bool{}
		firstKey := ""
		missing := []string{}
		for _, item := range exports {
			key := exportKey(item.Name, item.AgentId, usedKeys)
			if firstKey == "" {
				firstKey = key
			}
			// Keys are bounded ASCII identifiers, never paths or executable source.
			base := filepath.Join(temp, "src", "company_agents", key)
			if err = os.MkdirAll(base, 0755); err != nil {
				return err
			}
			definition := item.Candidate.Definition
			raw, e := json.Marshal(definition)
			if e != nil {
				return e
			}
			var settings map[string]json.RawMessage
			if e = json.Unmarshal(raw, &settings); e != nil {
				return e
			}
			delete(settings, "code")
			delete(settings, "instructions")
			settings["instructions_file"] = json.RawMessage(`"instructions.md"`)
			if err = os.WriteFile(filepath.Join(base, "instructions.md"), []byte(definition.Instructions), 0644); err != nil {
				return err
			}
			if err = local.Write(filepath.Join(base, "agent.json"), settings); err != nil {
				return err
			}
			requiresSource := definition.Code.Kind == "custom" || len(definition.Operations) > 0 || (definition.Skills != nil && len(*definition.Skills) > 0)
			if requiresSource {
				missing = append(missing, key)
			}
			config.Agents[key] = projectAgent{ID: item.AgentId, Bindings: item.Candidate.Bindings, SourceRequired: requiresSource}
			entries = append(entries, fmt.Sprintf("        Agent(key=%q, definition_file=root / %q / \"agent.json\", loop=PydanticAILoop(skills_root=root / %q)),", key, key, key))
		}
		code := "from pathlib import Path\nfrom tradebird_agents import Agent, Project\nfrom tradebird_agents.integrations.pydantic_ai import PydanticAILoop\n\n\ndef build_project() -> Project:\n    root = Path(__file__).parent\n    return Project(packages={\"src/company_agents\": root}, agents=[\n" + strings.Join(entries, "\n") + "\n    ])\n"
		if err = os.WriteFile(filepath.Join(temp, "src", "company_agents", "project.py"), []byte(code), 0644); err != nil {
			return err
		}
		test := "from pathlib import Path\nfrom tradebird_agents import load_project\n\ndef test_project_definitions() -> None:\n    project = load_project(Path(__file__).resolve().parents[1])\n    project.check()\n"
		if err = os.WriteFile(filepath.Join(temp, "tests", "test_project.py"), []byte(test), 0644); err != nil {
			return err
		}
		if err = local.Write(filepath.Join(temp, "tradebird.json"), config); err != nil {
			return err
		}
		if err = local.Write(filepath.Join(temp, "export.json"), struct {
			Template string          `json:"template_version"`
			Agents   []f.AgentExport `json:"agents"`
		}{starter.Version, exports}); err != nil {
			return err
		}
		readmePath := filepath.Join(temp, "README.md")
		readme, e := os.ReadFile(readmePath)
		if e != nil {
			return e
		}
		readme = []byte(strings.ReplaceAll(string(readme), "src/company_agents/assistant/", "src/company_agents/"+firstKey+"/"))
		if err = os.WriteFile(readmePath, readme, 0644); err != nil {
			return err
		}
		if err = os.Rename(temp, destination); err != nil {
			return err
		}
		message := fmt.Sprintf("Exported %d agents to %s. Install project dependencies, then run tradebird check.", len(exports), destination)
		if len(missing) > 0 {
			message += "\nCustom source must be restored from its repository before publishing: " + strings.Join(missing, ", ")
		}
		return app.result(struct {
			Directory      string   `json:"directory"`
			Agents         int      `json:"agents"`
			SourceRequired []string `json:"source_required"`
		}{destination, len(exports), missing}, message)
	}}
	cmd.Flags().StringVar(&output, "output", "", "New project directory")
	cmd.Flags().StringArrayVar(&selected, "agent", nil, "Agent UUID to export (repeatable; defaults to manageable agents)")
	return cmd
}

var keySeparators = regexp.MustCompile(`[^a-z0-9]+`)

func exportKey(name string, id uuid.UUID, used map[string]bool) string {
	key := strings.Trim(keySeparators.ReplaceAllString(strings.ToLower(name), "_"), "_")
	if key == "" {
		key = "agent"
	}
	if key[0] < 'a' || key[0] > 'z' {
		key = "agent_" + key
	}
	if len(key) > 80 {
		key = key[:80]
	}
	if used[key] {
		key += "_" + strings.ReplaceAll(id.String(), "-", "")
	}
	used[key] = true
	return key
}
