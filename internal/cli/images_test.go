package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	f "github.com/tradebird-ai/tradebird-cli/internal/generated/foundation"
	"github.com/tradebird-ai/tradebird-cli/internal/local"
)

func TestImagePublicationResumesWithoutUploading(t *testing.T) {
	manifest := f.RegisterPrivateCode{Digest: "sha256:" + strings.Repeat("a", 64), Entries: []f.CodeEntry{{Key: "assistant", Operations: []f.CodeOperation{}}}}
	id, artifact := uuid.New(), uuid.New()
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != "GET" || r.URL.Path != "/api/v1/workspace/image-uploads/"+id.String() {
			t.Errorf("unexpected upload request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(500)
			return
		}
		_ = json.NewEncoder(w).Encode(f.ImageUpload{Id: id, State: f.ImageUploadReady, Repository: "uploads/" + id.String(), Artifact: &f.AgentCodeArtifact{Id: artifact, Digest: manifest.Digest, Entries: manifest.Entries, Execution: f.AgentCodeArtifactExecutionManaged}})
	}))
	defer server.Close()
	client, e := f.NewClient(server.URL)
	if e != nil {
		t.Fatal(e)
	}
	var out bytes.Buffer
	app := &App{Out: &out, Err: &out}
	root := t.TempDir()
	path := filepath.Join(root, "publish.json")
	state := journal{Version: 1, UploadID: id, Results: []publication{{Key: "assistant", AgentID: uuid.New()}}}
	if e = app.publishImage(t.Context(), &session{foundation: client}, manifest, "unused", root, path, &state); e != nil {
		t.Fatal(e)
	}
	if calls != 1 || !state.Results[0].Managed || state.Results[0].ArtifactID != artifact {
		t.Fatal("did not resume verified image")
	}
	var saved journal
	if e = local.Read(path, &saved); e != nil {
		t.Fatal(e)
	}
	if saved.Results[0].ArtifactID != artifact {
		t.Fatal("artifact was not journaled")
	}
}
func TestImagePollingCancellationKeepsJournal(t *testing.T) {
	id := uuid.New()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(f.ImageUpload{Id: id, State: f.ImageUploadPreparing})
	}))
	defer server.Close()
	client, e := f.NewClient(server.URL)
	if e != nil {
		t.Fatal(e)
	}
	var out bytes.Buffer
	app := &App{Out: &out, Err: &out}
	state := journal{Version: 1, UploadID: id}
	root := t.TempDir()
	path := filepath.Join(root, "publish.json")
	if e = local.Write(path, state); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if e = app.publishImage(ctx, &session{foundation: client}, f.RegisterPrivateCode{}, "unused", root, path, &state); e == nil {
		t.Fatal("expected cancellation")
	}
	var saved journal
	if e = local.Read(path, &saved); e != nil {
		t.Fatal(e)
	}
	if saved.UploadID != id {
		t.Fatal("lost retry identity")
	}
}
func TestImageManifestComparisonIncludesSchemas(t *testing.T) {
	in := f.RegisterPrivateCode{Digest: "same", Entries: []f.CodeEntry{{Key: "one", Operations: []f.CodeOperation{{Key: "op", InputSchema: json.RawMessage(`{"type":"object","properties":{}}`)}}}}}
	other := f.AgentCodeArtifact{Digest: "same", Entries: []f.CodeEntry{{Key: "one", Operations: []f.CodeOperation{{Key: "op", InputSchema: json.RawMessage(`{ "properties": {}, "type": "object" }`)}}}}}
	if !manifestMatches(in, other) {
		t.Fatal("schema whitespace changed identity")
	}
	other.Entries[0].Operations[0].InputSchema = json.RawMessage(`{"type":"object","properties":{"extra":{"type":"string"}}}`)
	if manifestMatches(in, other) {
		t.Fatal("schema change ignored")
	}
}
