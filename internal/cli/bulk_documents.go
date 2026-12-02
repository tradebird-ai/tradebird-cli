package cli

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/textproto"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	f "github.com/tradebird-ai/tradebird-cli/internal/generated/foundation"
)

type bulkDocumentInput struct {
	filename, relative string
	size               int64
	open               func() (io.ReadCloser, error)
}

func (app *App) bulkDocumentsCommand() *cobra.Command {
	var files []string
	var archive, base, metadata, batchName, key, manifestPath string
	command := &cobra.Command{Use: "upload-bulk", Short: "Atomically upload files or a ZIP with a retained recovery manifest", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		inputs, cleanup, err := bulkDocumentInputs(files, base, archive)
		if err != nil {
			return err
		}
		defer cleanup()
		manifest := f.DocumentBulkUploadManifest{Files: []f.DocumentBulkUploadFile{}}
		if metadata != "" {
			raw, err := os.ReadFile(metadata)
			if err != nil {
				return err
			}
			if err := json.Unmarshal(raw, &manifest.Options); err != nil {
				return err
			}
		}
		if batchName != "" {
			manifest.BatchName = &batchName
		}
		body, err := os.CreateTemp("", "tradebird-bulk-*")
		if err != nil {
			return err
		}
		defer func() { body.Close(); _ = os.Remove(body.Name()) }()
		writer := multipart.NewWriter(body)
		var total int64
		for i := range inputs {
			input := &inputs[i]
			total += input.size
			if input.size <= 0 || input.size > 100<<20 || total > 1<<30 {
				return fmt.Errorf("bulk files must fit 100 MiB each and 1 GiB total: %s", input.relative)
			}
			header := textproto.MIMEHeader{}
			header.Set("Content-Disposition", fmt.Sprintf("form-data; name=\"files\"; filename=%q", input.filename))
			header.Set("Content-Type", "application/octet-stream")
			part, err := writer.CreatePart(header)
			if err != nil {
				return err
			}
			content, err := input.open()
			if err != nil {
				return err
			}
			hash := sha256.New()
			n, copyErr := io.Copy(io.MultiWriter(part, hash), io.LimitReader(content, input.size+1))
			closeErr := content.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
			if n != input.size {
				return fmt.Errorf("file changed or exceeded its declared size: %s", input.relative)
			}
			manifest.Files = append(manifest.Files, f.DocumentBulkUploadFile{Filename: input.filename, RelativePath: input.relative, MimeType: "application/octet-stream", SizeBytes: n, Sha256: hex.EncodeToString(hash.Sum(nil))})
		}
		raw, err := json.Marshal(manifest)
		if err != nil {
			return err
		}
		if err := writer.WriteField("metadata", string(raw)); err != nil {
			return err
		}
		if err := writer.Close(); err != nil {
			return err
		}
		if err := retainBulkManifest(manifestPath, raw); err != nil {
			return err
		}
		if _, err := body.Seek(0, io.SeekStart); err != nil {
			return err
		}
		session, err := app.connect(cmd.Context())
		if err != nil {
			return err
		}
		value, err := decode[f.DocumentBulkUploadResponse](session.foundation.UploadWorkspaceDocumentsBulkWithBody(cmd.Context(), &f.UploadWorkspaceDocumentsBulkParams{IdempotencyKey: key}, writer.FormDataContentType(), body))
		if err != nil {
			return fmt.Errorf("bulk upload: %w; inspect the retained manifest at %s with the same request key", err, manifestPath)
		}
		return app.result(value, "Every file was admitted; inspect processing for extraction progress.")
	}}
	command.Flags().StringArrayVar(&files, "file", nil, "Local file; repeat in the desired manifest order")
	command.Flags().StringVar(&archive, "zip", "", "ZIP archive; preserves relative folders and rejects unsafe paths")
	command.Flags().StringVar(&base, "base-dir", "", "Optional root for relative paths when using --file")
	command.Flags().StringVar(&metadata, "metadata", "", "DocumentUploadOptions JSON; company keys require a managed folder")
	command.Flags().StringVar(&batchName, "batch-name", "", "Optional child folder for this batch")
	command.Flags().StringVar(&manifestPath, "manifest-output", "", "Retain the exact JSON manifest for status, retry or cancellation")
	command.Flags().StringVar(&key, "request-key", "", "Stable key; reuse with identical files and options after uncertainty")
	_ = command.MarkFlagRequired("manifest-output")
	_ = command.MarkFlagRequired("request-key")
	return command
}

func bulkDocumentInputs(files []string, base, archive string) ([]bulkDocumentInput, func(), error) {
	noop := func() {}
	if archive != "" {
		if len(files) > 0 || base != "" {
			return nil, noop, fmt.Errorf("choose --zip or --file, with --base-dir only for files")
		}
		reader, err := zip.OpenReader(archive)
		if err != nil {
			return nil, noop, err
		}
		cleanup := func() { _ = reader.Close() }
		var out []bulkDocumentInput
		for _, entry := range reader.File {
			if entry.FileInfo().IsDir() {
				continue
			}
			name := entry.Name
			if strings.HasPrefix(name, "__MACOSX/") || strings.HasPrefix(path.Base(name), ".") {
				continue
			}
			if entry.Mode()&os.ModeSymlink != 0 || !safeBulkRelativePath(name) || entry.UncompressedSize64 > 100<<20 {
				cleanup()
				return nil, noop, fmt.Errorf("unsafe or oversized ZIP entry: %s", name)
			}
			out = append(out, bulkDocumentInput{filename: path.Base(name), relative: name, size: int64(entry.UncompressedSize64), open: entry.Open})
			if len(out) > 500 {
				cleanup()
				return nil, noop, fmt.Errorf("a bulk upload supports at most 500 files")
			}
		}
		if len(out) == 0 {
			cleanup()
			return nil, noop, fmt.Errorf("no files in ZIP archive")
		}
		return out, cleanup, nil
	}
	if len(files) == 0 || len(files) > 500 {
		return nil, noop, fmt.Errorf("provide 1 to 500 --file values or one --zip")
	}
	out := make([]bulkDocumentInput, 0, len(files))
	for _, filename := range files {
		info, err := os.Stat(filename)
		if err != nil {
			return nil, noop, err
		}
		if !info.Mode().IsRegular() {
			return nil, noop, fmt.Errorf("not a regular file: %s", filename)
		}
		relative := filepath.Base(filename)
		if base != "" {
			relative, err = filepath.Rel(base, filename)
			if err != nil {
				return nil, noop, err
			}
			relative = filepath.ToSlash(relative)
		}
		if !safeBulkRelativePath(relative) {
			return nil, noop, fmt.Errorf("file is outside the chosen root or has an unsafe name: %s", filename)
		}
		out = append(out, bulkDocumentInput{filename: filepath.Base(filename), relative: relative, size: info.Size(), open: func() (io.ReadCloser, error) { return os.Open(filename) }})
	}
	return out, noop, nil
}

func safeBulkRelativePath(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.HasPrefix(name, "/") && !strings.HasPrefix(name, "../") && path.Clean(name) == name && !strings.ContainsAny(name, "\\\r\n\x00") && !(len(name) > 1 && name[1] == ':')
}

func retainBulkManifest(name string, raw []byte) error {
	file, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if os.IsExist(err) {
		existing, readErr := os.ReadFile(name)
		if readErr != nil {
			return readErr
		}
		var manifest f.DocumentBulkUploadManifest
		decoder := json.NewDecoder(bytes.NewReader(existing))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&manifest); err != nil {
			return err
		}
		var trailing json.RawMessage
		if err := decoder.Decode(&trailing); err != io.EOF {
			return fmt.Errorf("manifest output contains trailing data: %s", name)
		}
		normalized, err := json.Marshal(manifest)
		if err != nil {
			return err
		}
		if !bytes.Equal(normalized, raw) {
			return fmt.Errorf("manifest output already contains a different upload: %s", name)
		}
		return nil
	}
	if err != nil {
		return err
	}
	_, writeErr := file.Write(raw)
	closeErr := file.Close()
	if writeErr != nil {
		_ = os.Remove(name)
		return writeErr
	}
	return closeErr
}
