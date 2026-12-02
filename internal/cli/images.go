package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/tradebird-ai/tradebird-cli/internal/auth"
	f "github.com/tradebird-ai/tradebird-cli/internal/generated/foundation"
	"github.com/tradebird-ai/tradebird-cli/internal/local"
)

var dockerDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func dockerOutput(ctx context.Context, args ...string) ([]byte, error) {
	command := exec.CommandContext(ctx, "docker", args...)
	var out boundedBuffer
	command.Stdout = &out
	if e := command.Run(); e != nil {
		return nil, failure("docker_failed", "Docker command failed. Check that Docker is running and the image exists.", 1)
	}
	return out.Bytes(), nil
}
func inspectDockerImage(ctx context.Context, image string) (string, error) {
	if strings.HasPrefix(image, "-") || image == "" {
		return "", failure("invalid_image", "Supply a local Docker image name or ID.", 2)
	}
	data, e := dockerOutput(ctx, "image", "inspect", image, "--format", "{{json .}}")
	if e != nil {
		return "", e
	}
	var info struct {
		ID           string `json:"Id"`
		OS           string `json:"Os"`
		Architecture string `json:"Architecture"`
	}
	if json.Unmarshal(data, &info) != nil || !dockerDigest.MatchString(info.ID) || info.OS != "linux" || info.Architecture != "amd64" {
		return "", failure("invalid_image", "Build a Linux/amd64 image before publishing.", 2)
	}
	return info.ID, nil
}
func manifestMatches(in f.RegisterPrivateCode, a f.AgentCodeArtifact) bool {
	// Normalize raw schema JSON before comparing generated model representations.
	var left, right any
	x, _ := json.Marshal(in)
	y, _ := json.Marshal(f.RegisterPrivateCode{Digest: a.Digest, Entries: a.Entries})
	_ = json.Unmarshal(x, &left)
	_ = json.Unmarshal(y, &right)
	return digest(left) == digest(right)
}
func (app *App) publishImage(ctx context.Context, s *session, manifest f.RegisterPrivateCode, imageID, root, path string, state *journal) error {
	if state.UploadID == uuid.Nil {
		agents := []f.ImageUploadAgent{}
		for _, r := range state.Results {
			agents = append(agents, f.ImageUploadAgent{AgentId: r.AgentID, Entrypoint: r.Key})
		}
		upload, e := decode[f.ImageUpload](s.foundation.CreateImageUpload(ctx, &f.CreateImageUploadParams{IdempotencyKey: receipt(state.RequestKey, "image", "upload")}, f.CreateImageUpload{Manifest: manifest, Agents: agents, LocalImageId: imageID}))
		if e != nil {
			return e
		}
		state.UploadID = upload.Id
		if e = local.Write(path, state); e != nil {
			return e
		}
	}
	upload, e := decode[f.ImageUpload](s.foundation.GetImageUpload(ctx, state.UploadID))
	if e != nil {
		return e
	}
	if upload.State == f.ImageUploadUploading {
		if state.ImageDigest == "" {
			credentials, e := issueImageCredentials(ctx, s, state.UploadID)
			if e != nil {
				return e
			}
			fmt.Fprintln(app.Err, "Uploading image to Tradebird?")
			pushed, e := pushDockerImage(ctx, imageID, upload.Repository, credentials)
			if e != nil {
				return e
			}
			state.ImageDigest = pushed
			if e = local.Write(path, state); e != nil {
				return e
			}
		}
		upload, e = decode[f.ImageUpload](s.foundation.CompleteImageUpload(ctx, state.UploadID, f.CompleteImageUpload{Digest: state.ImageDigest}))
		if e != nil {
			return e
		}
	}
	deadline := time.NewTimer(25 * time.Minute)
	defer deadline.Stop()
	previous := f.ImageUploadState("")
	for {
		if upload.State != previous {
			fmt.Fprintf(app.Err, "Image: %s\n", upload.State)
			previous = upload.State
		}
		switch upload.State {
		case f.ImageUploadReady:
			if upload.Artifact == nil || upload.Artifact.Execution != f.AgentCodeArtifactExecutionManaged || !manifestMatches(manifest, *upload.Artifact) {
				return failure("image_mismatch", "Prepared image does not match this project.", 1)
			}
			for i := range state.Results {
				state.Results[i].ArtifactID = upload.Artifact.Id
				state.Results[i].Managed = true
			}
			return local.Write(path, state)
		case f.ImageUploadFailed:
			code := "image_preparation_failed"
			if upload.FailureCode != nil {
				code = *upload.FailureCode
			}
			return failure(code, "Image preparation failed. Review the image and start a new --request-key; active revisions are unchanged.", 1)
		case f.ImageUploadQueued, f.ImageUploadPreparing:
		default:
			return failure("image_state", "Unexpected image preparation state.", 1)
		}
		timer := time.NewTimer(2 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-deadline.C:
			timer.Stop()
			return failure("image_pending", "Image is still preparing. Run the same publish command to continue.", 1)
		case <-timer.C:
		}
		upload, e = decode[f.ImageUpload](s.foundation.GetImageUpload(ctx, state.UploadID))
		if e != nil {
			return e
		}
	}
}
func pushDockerImage(ctx context.Context, imageID, repository string, credentials f.ImageUploadCredentials) (string, error) {
	// Values come from the authenticated service, but must never become Docker flags
	// or arbitrary registry origins through a malformed response.
	if !regexp.MustCompile(`^[a-z0-9]{5,50}\.azurecr\.io$`).MatchString(credentials.Registry) || !regexp.MustCompile(`^uploads/[0-9a-f-]{36}$`).MatchString(repository) || credentials.Password == "" {
		return "", failure("invalid_upload", "Invalid image upload destination.", 1)
	}
	directory, e := os.MkdirTemp("", "tradebird-docker-")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(directory)
	if e = os.Chmod(directory, 0700); e != nil {
		return "", e
	}
	tag := credentials.Registry + "/" + repository + ":upload"
	login := exec.CommandContext(ctx, "docker", "--config", directory, "login", credentials.Registry, "--username", credentials.Username, "--password-stdin")
	login.Stdin = strings.NewReader(credentials.Password)
	credentials.Password = ""
	if e = login.Run(); e != nil {
		return "", failure("docker_login_failed", "Docker could not authenticate the upload. Retry to request fresh credentials.", 1)
	}
	if _, e = dockerOutput(ctx, "image", "tag", imageID, tag); e != nil {
		return "", e
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		_ = exec.CommandContext(cleanup, "docker", "image", "rm", tag).Run()
	}()
	// Do not relay Docker output: failures can echo registry authentication data.
	if _, e = dockerOutput(ctx, "--config", directory, "push", tag); e != nil {
		return "", failure("image_upload_failed", "Docker upload failed. Check connectivity and rerun the same publish command.", 1)
	}
	data, e := dockerOutput(ctx, "image", "inspect", tag, "--format", "{{json .RepoDigests}}")
	if e != nil {
		return "", e
	}
	var digests []string
	if e = json.Unmarshal(bytes.TrimSpace(data), &digests); e != nil {
		return "", e
	}
	prefix := credentials.Registry + "/" + repository + "@"
	for _, d := range digests {
		if strings.HasPrefix(d, prefix) && dockerDigest.MatchString(strings.TrimPrefix(d, prefix)) {
			return strings.TrimPrefix(d, prefix), nil
		}
	}
	return "", failure("image_digest_missing", "Docker did not report the uploaded digest. Retry the same publication.", 1)
}

func currentManagedArtifact(ctx context.Context, s *session, id uuid.UUID) (*f.AgentCodeArtifact, error) {
	exported, e := decode[f.AgentExport](s.foundation.ExportAgentDefinition(ctx, id, &f.ExportAgentDefinitionParams{}))
	if e != nil {
		var failure *Failure
		if errors.As(e, &failure) && failure.Code == "not_found" {
			return nil, nil
		}
		return nil, e
	}
	code := exported.Candidate.Definition.Code
	if exported.ActiveRevisionId != nil {
		revision, e := decode[f.AgentRevision](s.foundation.GetAgentRevision(ctx, id, *exported.ActiveRevisionId, &f.GetAgentRevisionParams{}))
		if e != nil {
			return nil, e
		}
		code = revision.Candidate.Definition.Code
	}
	if code.ArtifactId == nil {
		return nil, nil
	}
	a, e := decode[f.AgentCodeArtifact](s.foundation.GetAgentCodeArtifact(ctx, id, *code.ArtifactId))
	if e != nil {
		return nil, e
	}
	if a.Execution != f.AgentCodeArtifactExecutionManaged {
		return nil, nil
	}
	return &a, nil
}

func issueImageCredentials(ctx context.Context, s *session, id uuid.UUID) (f.ImageUploadCredentials, error) {
	// First-time ARM credential provisioning can exceed ordinary API timeouts.
	client := *s.foundation
	httpClient := auth.HTTPClient()
	httpClient.Timeout = 2 * time.Minute
	client.Client = httpClient
	return decode[f.ImageUploadCredentials](client.IssueImageUploadCredentials(ctx, id))
}
