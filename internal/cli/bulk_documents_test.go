package cli

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	f "github.com/tradebird-ai/tradebird-cli/internal/generated/foundation"
)

func TestBulkUploadRetainsManifestAndStreamsZIPInOrder(t *testing.T) {
	t.Setenv("TRADEBIRD_API_KEY", "bulk-key")
	t.Setenv("TRADEBIRD_ACCESS_TOKEN", "")
	t.Setenv("TRADEBIRD_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	archive := filepath.Join(dir, "sources.zip")
	manifestPath := filepath.Join(dir, "manifest.json")
	file, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	zipWriter := zip.NewWriter(file)
	for _, name := range []string{"nested/first.txt", "nested/second.txt"} {
		part, err := zipWriter.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(part, name); err != nil {
			t.Fatal(err)
		}
	}
	if err := zipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	writes := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer bulk-key" || r.Header.Get("X-Tenant-Id") != "" || r.Header.Get("Cookie") != "" {
			t.Error("credential boundary changed")
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/workspace/access" {
			_, _ = io.WriteString(w, `{"actor_id":"01900000-0000-7000-8000-000000000001","actor_kind":"company_key","tenant_id":"01900000-0000-7000-8000-000000000002","company_name":"Example","scopes":["knowledge:write"],"can_manage_integrations":false}`)
			return
		}
		if r.URL.Path != "/api/v1/workspace/document-uploads/bulk" {
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(404)
			return
		}
		writes++
		if r.Header.Get("Idempotency-Key") != "original-bulk" {
			t.Error("request identity changed")
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		defer r.MultipartForm.RemoveAll()
		var manifest f.DocumentBulkUploadManifest
		if err := json.Unmarshal([]byte(r.FormValue("metadata")), &manifest); err != nil {
			t.Error(err)
			return
		}
		if len(manifest.Files) != 2 || len(r.MultipartForm.File["files"]) != 2 {
			t.Error("lost files")
			return
		}
		for i, header := range r.MultipartForm.File["files"] {
			file, err := header.Open()
			if err != nil {
				t.Error(err)
				return
			}
			data, err := io.ReadAll(file)
			_ = file.Close()
			if err != nil {
				t.Error(err)
				return
			}
			if string(data) != manifest.Files[i].RelativePath || header.Filename != manifest.Files[i].Filename {
				t.Error("file order or folder path changed")
			}
		}
		retained, err := os.ReadFile(manifestPath)
		if err != nil {
			t.Error("manifest was not retained before network I/O")
			return
		}
		if !bytes.Equal(retained, []byte(r.FormValue("metadata"))) {
			t.Error("retained manifest differs from upload")
		}
		_, _ = io.WriteString(w, `{"batch_id":"01900000-0000-7000-8000-000000000003","total_files":2,"jobs":[],"skipped_files":[]}`)
	}))
	defer server.Close()
	for range 2 {
		var out, errOut bytes.Buffer
		app, err := New(&out, &errOut, "test")
		if err != nil {
			t.Fatal(err)
		}
		if code := app.Execute(t.Context(), []string{"documents", "upload-bulk", "--zip", archive, "--manifest-output", manifestPath, "--request-key", "original-bulk", "--api-url", server.URL, "--json"}); code != 0 {
			t.Fatalf("upload failed: %s", errOut.String())
		}
	}
	if writes != 2 {
		t.Fatalf("expected two retry requests, got %d", writes)
	}
	retained, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := retainBulkManifest(manifestPath, []byte(`{"files":[]}`)); err == nil {
		t.Fatal("different transfer overwrote its recovery manifest")
	}
	after, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(retained, after) {
		t.Fatal("existing recovery manifest changed")
	}
}

func TestBulkZIPRejectsTraversalBeforeNetworkIO(t *testing.T) {
	archive := filepath.Join(t.TempDir(), "unsafe.zip")
	file, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	part, err := writer.Create("../secret.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(part, "private")
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	_, cleanup, err := bulkDocumentInputs(nil, "", archive)
	defer cleanup()
	if err == nil {
		t.Fatal("ZIP traversal was accepted")
	}
}
