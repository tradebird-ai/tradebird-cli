package cli

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSupplierFileCommandsPreserveUploadAndNeverOverwriteDownloads(t *testing.T) {
	t.Setenv("TRADEBIRD_API_KEY", "supplier-key")
	t.Setenv("TRADEBIRD_ACCESS_TOKEN", "")
	t.Setenv("TRADEBIRD_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	image := []byte("\x89PNG\r\n\x1a\n" + strings.Repeat("image bytes", 50))
	upload := filepath.Join(dir, "image.png")
	if err := os.WriteFile(upload, image, 0600); err != nil {
		t.Fatal(err)
	}
	preview := filepath.Join(dir, "products.csv")
	csv := []byte("name,description\nWidget,Example\n")
	if err := os.WriteFile(preview, csv, 0600); err != nil {
		t.Fatal(err)
	}
	files := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer supplier-key" || r.Header.Get("X-Tenant-Id") != "" || r.Header.Get("Cookie") != "" {
			t.Error("credential boundary changed")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/workspace/access":
			_, _ = w.Write([]byte(`{"actor_id":"01900000-0000-7000-8000-000000000001","actor_kind":"company_key","tenant_id":"01900000-0000-7000-8000-000000000002","company_name":"Example","scopes":["supplier:write"],"can_manage_integrations":false}`))
		case "/api/v1/workspace/supplier/media/upload", "/api/v1/workspace/supplier/product-imports/preview":
			files++
			if r.Header.Get("Idempotency-Key") != "same-file" {
				t.Error("lost retry identity")
			}
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Error(err)
				w.WriteHeader(400)
				return
			}
			defer r.MultipartForm.RemoveAll()
			file, header, err := r.FormFile("file")
			if err != nil {
				t.Error(err)
				w.WriteHeader(400)
				return
			}
			defer file.Close()
			content, err := io.ReadAll(file)
			if err != nil {
				t.Error(err)
			}
			if strings.Contains(r.URL.Path, "media") {
				if !bytes.Equal(content, image) || header.Header.Get("Content-Type") != "image/png" || r.FormValue("media_kind") != "logo" || r.FormValue("alt_text") != "Logo" {
					t.Error("image upload changed")
				}
			} else if !bytes.Equal(content, csv) {
				t.Error("CSV changed")
			}
			w.WriteHeader(201)
			_, _ = w.Write([]byte(`{"id":"01900000-0000-7000-8000-000000000003"}`))
		case "/api/v1/workspace/supplier/media/01900000-0000-7000-8000-000000000003/file":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(image)
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	run := func(args ...string) int {
		t.Helper()
		var out, errOut bytes.Buffer
		app, err := New(&out, &errOut, "test")
		if err != nil {
			t.Fatal(err)
		}
		code := app.Execute(t.Context(), append(args, "--api-url", server.URL, "--json"))
		if code != 0 {
			t.Log(errOut.String())
		}
		return code
	}
	if code := run("supplier", "upload-media", "--file", upload, "--request-key", "same-file", "--kind", "logo", "--alt-text", "Logo"); code != 0 {
		t.Fatal(code)
	}
	if code := run("supplier", "preview-import", "--file", preview, "--request-key", "same-file"); code != 0 {
		t.Fatal(code)
	}
	destination := filepath.Join(dir, "download.png")
	if code := run("supplier", "download-media", "01900000-0000-7000-8000-000000000003", "--output", destination); code != 0 {
		t.Fatal(code)
	}
	if code := run("supplier", "download-media", "01900000-0000-7000-8000-000000000003", "--output", destination); code == 0 {
		t.Fatal("overwrote destination")
	}
	got, err := os.ReadFile(destination)
	if err != nil || !bytes.Equal(got, image) {
		t.Fatal("download changed", err)
	}
	if files != 2 {
		t.Fatal(files)
	}
}

func TestSupplierDownloadRemovesOnlyItsIncompleteFile(t *testing.T) {
	t.Setenv("TRADEBIRD_API_KEY", "supplier-key")
	t.Setenv("TRADEBIRD_ACCESS_TOKEN", "")
	t.Setenv("TRADEBIRD_CONFIG_DIR", t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/workspace/access" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"tenant_id":"01900000-0000-7000-8000-000000000002","scopes":[]}`))
			return
		}
		_, _ = io.Copy(w, strings.NewReader(strings.Repeat("x", (10<<20)+1)))
	}))
	defer server.Close()
	destination := filepath.Join(t.TempDir(), "too-large.png")
	var out, errOut bytes.Buffer
	app, err := New(&out, &errOut, "test")
	if err != nil {
		t.Fatal(err)
	}
	if code := app.Execute(t.Context(), []string{"supplier", "download-media", "01900000-0000-7000-8000-000000000003", "--output", destination, "--api-url", server.URL}); code == 0 {
		t.Fatal("accepted oversized download")
	}
	if _, err := os.Stat(destination); !os.IsNotExist(err) {
		t.Fatal("incomplete file retained", err)
	}
}

