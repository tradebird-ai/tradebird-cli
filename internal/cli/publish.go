package cli

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/google/uuid"
	"github.com/spf13/cobra"
	f "github.com/tradebird-ai/tradebird-cli/internal/generated/foundation"
	"github.com/tradebird-ai/tradebird-cli/internal/local"
)

type publication struct {
	Key        string    `json:"key"`
	AgentID    uuid.UUID `json:"agent_id"`
	ArtifactID uuid.UUID `json:"artifact_id"`
	RevisionID uuid.UUID `json:"revision_id"`
	Status     string    `json:"status"`
	Managed    bool      `json:"managed,omitempty"`
}
type journal struct {
	UploadID    uuid.UUID     `json:"upload_id,omitempty"`
	ImageDigest string        `json:"image_digest,omitempty"`
	Version     int           `json:"version"`
	RequestKey  string        `json:"request_key"`
	Fingerprint string        `json:"fingerprint"`
	Results     []publication `json:"results"`
	Complete    bool          `json:"complete"`
}

func digest(v any) string { b, _ := json.Marshal(v); return fmt.Sprintf("%x", sha256.Sum256(b)) }
func receipt(request, key, phase string) string {
	return "cli-" + digest([]string{request, key, phase})
}

func (app *App) publishCommand() *cobra.Command {
	var selected []string
	var requestKey, image string
	cmd := &cobra.Command{Use: "publish", Short: "Publish all project agents, or select agents with --agent", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		root, err := filepath.Abs(app.Project)
		if err != nil {
			return err
		}
		unlock, err := local.Lock(cmd.Context(), filepath.Join(root, ".tradebird", "publish.lock"))
		if err != nil {
			return err
		}
		defer unlock()
		in, err := app.inspect(cmd.Context())
		if err != nil {
			return err
		}
		agents, err := selectAgents(in, selected)
		if err != nil {
			return err
		}
		s, err := app.connect(cmd.Context())
		if err != nil {
			return err
		}
		config, err := app.config(s, in)
		if err != nil {
			return err
		}
		// Identity IDs allocated during this attempt do not change its content fingerprint.
		bindings := map[string][]f.AgentActivationBinding{}
		identities := map[uuid.UUID]bool{}
		for _, agent := range agents {
			mapping := config.Agents[agent.Key]
			if mapping.ID != uuid.Nil {
				if identities[mapping.ID] {
					return failure("duplicate_identity", "Two selected local agents map to the same Tradebird identity.", 2)
				}
				identities[mapping.ID] = true
			}
			if mapping.SourceRequired {
				return failure("source_required", "Restore custom implementation source before publishing "+agent.Key+".", 2)
			}
			if mapping.Bindings == nil {
				mapping.Bindings = []f.AgentActivationBinding{}
			}
			bindings[agent.Key] = mapping.Bindings
		}
		imageID := ""
		if image != "" {
			imageID, err = inspectDockerImage(cmd.Context(), image)
			if err != nil {
				return err
			}
		}
		fingerprint := digest(struct {
			Image    string
			API      string
			Tenant   uuid.UUID
			Manifest f.RegisterPrivateCode
			Agents   []inspectedAgent
			Bindings map[string][]f.AgentActivationBinding
		}{imageID, s.api, s.workspace.TenantId, in.Manifest, agents, bindings})
		path := filepath.Join(root, ".tradebird", "publish.json")
		if requestKey != "" {
			path = filepath.Join(root, ".tradebird", "publications", digest(requestKey)+".json")
		}
		var state journal
		err = local.Read(path, &state)
		if errors.Is(err, os.ErrNotExist) {
			key := requestKey
			if key == "" {
				key = uuid.Must(uuid.NewV7()).String()
			}
			state = journal{Version: 1, RequestKey: key, Fingerprint: fingerprint}
			for _, agent := range agents {
				state.Results = append(state.Results, publication{Key: agent.Key, AgentID: config.Agents[agent.Key].ID, Status: "pending"})
			}
			if err = local.Write(path, state); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		if state.Version != 1 || state.Fingerprint != fingerprint {
			return failure("publication_conflict", "An existing publication has different inputs. Restore its inputs to finish it, or review partial results in .tradebird before starting a new --request-key.", 2)
		}
		if len(state.Results) != len(agents) {
			return failure("publication_conflict", "Publication journal does not match selected agents.", 2)
		}
		defer func() {
			if app.JSON {
				_ = app.result(state, "")
				return
			}
			for _, result := range state.Results {
				fmt.Fprintf(app.Out, "%s  %s  %s\n", result.Key, result.Status, result.RevisionID)
			}
		}()
		if state.Complete {
			if requestKey == "" {
				return archivePublication(root, path, state)
			}
			return nil
		}
		for i, progress := range state.Results {
			if progress.Key != agents[i].Key {
				return failure("publication_conflict", "Publication order does not match its journal.", 2)
			}
			mapping := config.Agents[progress.Key]
			if mapping.ID != uuid.Nil && progress.AgentID != uuid.Nil && mapping.ID != progress.AgentID {
				return failure("publication_conflict", "Agent identity changed during publication.", 2)
			}
		}
		if !app.JSON {
			fmt.Fprintf(app.Err, "Publishing %d agents to %s (%s).\n", len(agents), s.workspace.CompanyName, s.workspace.TenantId)
		}
		// Allocate all selected identities before associating a shared image. These
		// identities remain inactive until every candidate has passed validation.
		if image != "" {
			for i, agent := range agents {
				progress := &state.Results[i]
				if progress.AgentID == uuid.Nil {
					identity, e := decode[f.AgentIdentity](s.foundation.CreateAgentIdentity(cmd.Context(), &f.CreateAgentIdentityParams{IdempotencyKey: receipt(state.RequestKey, agent.Key, "create")}, f.CreateAgentIdentity{Name: agent.Definition.Name}))
					if e != nil {
						return e
					}
					progress.AgentID = identity.Id
					if e = local.Write(path, state); e != nil {
						return e
					}
				}
			}
			if err = app.publishImage(cmd.Context(), s, in.Manifest, imageID, root, path, &state); err != nil {
				return err
			}
		}
		candidates := make([]f.AgentCandidate, len(agents))
		for i, agent := range agents {
			progress := &state.Results[i]
			if progress.Key != agent.Key {
				return failure("publication_conflict", "Publication order does not match its journal.", 2)
			}
			mapping := config.Agents[agent.Key]
			if mapping.ID != uuid.Nil && progress.AgentID != uuid.Nil && mapping.ID != progress.AgentID {
				return failure("publication_conflict", "Agent identity changed during publication.", 2)
			}
			if progress.AgentID == uuid.Nil {
				identity, e := decode[f.AgentIdentity](s.foundation.CreateAgentIdentity(cmd.Context(), &f.CreateAgentIdentityParams{IdempotencyKey: receipt(state.RequestKey, agent.Key, "create")}, f.CreateAgentIdentity{Name: agent.Definition.Name}))
				if e != nil {
					return e
				}
				progress.AgentID = identity.Id
				if e = local.Write(path, state); e != nil {
					return e
				}
			}
			mapping.ID = progress.AgentID
			mapping.Bindings = bindings[agent.Key]
			config.Agents[agent.Key] = mapping
			if err = local.Write(filepath.Join(root, "tradebird.json"), config); err != nil {
				return err
			}
			if progress.ArtifactID == uuid.Nil && identities[mapping.ID] && image == "" {
				artifact, e := currentManagedArtifact(cmd.Context(), s, mapping.ID)
				if e != nil {
					return e
				}
				if artifact != nil {
					if !manifestMatches(in.Manifest, *artifact) {
						return failure("image_required", "Code changed for "+agent.Key+". Build an image and publish with --image.", 2)
					}
					progress.ArtifactID = artifact.Id
					progress.Managed = true
					if e = local.Write(path, state); e != nil {
						return e
					}
				}
			}

			if progress.ArtifactID == uuid.Nil {
				artifact, e := decode[f.AgentCodeArtifact](s.foundation.RegisterPrivateCode(cmd.Context(), progress.AgentID, &f.RegisterPrivateCodeParams{IdempotencyKey: receipt(state.RequestKey, agent.Key, "code")}, in.Manifest))
				if e != nil {
					return e
				}
				progress.ArtifactID = artifact.Id
				if e = local.Write(path, state); e != nil {
					return e
				}
			}
			definition := agent.Definition
			definition.Code = f.AgentCodeReference{Kind: "custom", ArtifactId: &progress.ArtifactID, Entrypoint: &agent.Key}
			candidates[i] = f.AgentCandidate{Definition: definition, Bindings: mapping.Bindings}
		}
		// All remote validation precedes any new activation. Registration alone is inert.
		for i, candidate := range candidates {
			if state.Results[i].Status == "published" {
				continue
			}
			result, e := decode[f.AgentValidation](s.foundation.ValidateAgentCandidate(cmd.Context(), state.Results[i].AgentID, &f.ValidateAgentCandidateParams{}, candidate))
			if e != nil {
				return e
			}
			if !result.Valid {
				state.Results[i].Status = "invalid"
				_ = local.Write(path, state)
				fmt.Fprintln(app.Err, pretty(result))
				return failure("validation_failed", "No further agents were published. Correct the reported candidate errors.", 2)
			}
		}
		for i, candidate := range candidates {
			progress := &state.Results[i]
			if progress.Status == "published" {
				continue
			}
			progress.Status = "publishing"
			if err = local.Write(path, state); err != nil {
				return err
			}
			revision, e := decode[f.AgentRevision](s.foundation.PublishAgentRevision(cmd.Context(), progress.AgentID, &f.PublishAgentRevisionParams{IdempotencyKey: receipt(state.RequestKey, progress.Key, "publish")}, candidate))
			if e != nil {
				return e
			}
			progress.Status = "published"
			progress.RevisionID = revision.Id
			if err = local.Write(path, state); err != nil {
				return err
			}
		}
		var runtime deploymentFile
		err = local.Read(filepath.Join(root, "deployment.json"), &runtime)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		runtime.Version = 1
		if runtime.Accounts == nil {
			runtime.Accounts = map[string]string{}
		}
		for _, progress := range state.Results {
			if progress.Managed {
				kept := runtime.Deployments[:0]
				for _, old := range runtime.Deployments {
					if old.Entrypoint != progress.Key {
						kept = append(kept, old)
					}
				}
				runtime.Deployments = kept
				continue
			}
			item := deployment{progress.AgentID, progress.Key, progress.ArtifactID, in.Manifest.Digest}
			replaced := false
			for i, old := range runtime.Deployments {
				if old.Entrypoint == progress.Key {
					runtime.Deployments[i] = item
					replaced = true
				}
			}
			if !replaced {
				runtime.Deployments = append(runtime.Deployments, item)
			}
		}
		if err = local.Write(filepath.Join(root, "deployment.json"), runtime); err != nil {
			return err
		}
		state.Complete = true
		if err = local.Write(path, state); err != nil {
			return err
		}
		if requestKey == "" {
			return archivePublication(root, path, state)
		}
		return nil
	}}
	cmd.Flags().StringVar(&image, "image", "", "Upload a local Docker image for managed execution (linux/amd64)")
	cmd.Flags().StringArrayVar(&selected, "agent", nil, "Publish only this local agent key (repeatable)")
	cmd.Flags().StringVar(&requestKey, "request-key", "", "Stable publication identity for CI retries, not a content hash")
	return cmd
}

func archivePublication(root, path string, state journal) error {
	archive := filepath.Join(root, ".tradebird", "publications", digest(state.RequestKey)+".json")
	if err := local.Write(archive, state); err != nil {
		return err
	}
	return os.Remove(path)
}
