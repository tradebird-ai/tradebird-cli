package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/spf13/cobra"
	f "github.com/tradebird-ai/tradebird-cli/internal/generated/commerce"
)

func boundedSupplierFile(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, failure("invalid_file", "Use a regular file within the documented upload limit.", 2)
	}
	content, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if len(content) == 0 || int64(len(content)) > limit {
		return nil, failure("invalid_file", "Use a nonempty file within the documented upload limit.", 2)
	}
	return content, nil
}

func supplierMultipart(filename, mimeType string, content []byte, fields map[string]string) (*bytes.Buffer, string, error) {
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)
	header := textproto.MIMEHeader{}
	header.Set("Content-Disposition", `form-data; name="file"; filename="`+strings.NewReplacer("\\", "_", "\"", "_", "\r", "_", "\n", "_").Replace(filepath.Base(filename))+`"`)
	header.Set("Content-Type", mimeType)
	part, err := writer.CreatePart(header)
	if err != nil {
		return nil, "", err
	}
	if _, err = part.Write(content); err != nil {
		return nil, "", err
	}
	for key, value := range fields {
		if err = writer.WriteField(key, value); err != nil {
			return nil, "", err
		}
	}
	if err = writer.Close(); err != nil {
		return nil, "", err
	}
	return &buffer, writer.FormDataContentType(), nil
}

func (app *App) supplierFilesCommand() *cobra.Command {
	root := &cobra.Command{Use: "supplier", Short: "Bounded supplier catalogue file transfers; use operations commerce for catalogue actions"}
	{
		var file, key string
		command := &cobra.Command{Use: "preview-import", Short: "Preview a product CSV up to 32 MiB without applying or publishing it", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
			if key == "" || strings.TrimSpace(key) != key || len(key) > 200 {
				return failure("request_key_required", "Supply a stable --request-key up to 200 characters.", 2)
			}
			content, err := boundedSupplierFile(file, 32<<20)
			if err != nil {
				return err
			}
			body, contentType, err := supplierMultipart(file, "text/csv", content, nil)
			if err != nil {
				return err
			}
			session, err := app.connect(cmd.Context())
			if err != nil {
				return err
			}
			out, err := decode[json.RawMessage](session.commerce.PreviewSupplierProductImportWithBody(cmd.Context(), &f.PreviewSupplierProductImportParams{IdempotencyKey: key}, contentType, body))
			if err != nil {
				return err
			}
			return app.result(out, "Preview created. Inspect the row diagnostics before applying it. Use --json for the full result.")
		}}
		command.Flags().StringVar(&file, "file", "", "CSV file to preview")
		command.Flags().StringVar(&key, "request-key", "", "Stable request key; reuse with identical bytes after an uncertain result")
		_ = command.MarkFlagRequired("file")
		_ = command.MarkFlagRequired("request-key")
		root.AddCommand(command)
	}
	{
		var file, key, kind, alt, caption string
		command := &cobra.Command{Use: "upload-media", Short: "Upload a JPEG, PNG, WebP or GIF up to 10 MiB", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
			if key == "" || strings.TrimSpace(key) != key || len(key) > 200 {
				return failure("request_key_required", "Supply a stable --request-key up to 200 characters.", 2)
			}
			if kind != "image" && kind != "logo" {
				return failure("invalid_input", "Choose --kind image or logo.", 2)
			}
			content, err := boundedSupplierFile(file, 10<<20)
			if err != nil {
				return err
			}
			mimeType := http.DetectContentType(content)
			if mimeType != "image/jpeg" && mimeType != "image/png" && mimeType != "image/webp" && mimeType != "image/gif" {
				return failure("invalid_file", "Use a JPEG, PNG, WebP or GIF image.", 2)
			}
			body, contentType, err := supplierMultipart(file, mimeType, content, map[string]string{"media_kind": kind, "alt_text": alt, "caption": caption})
			if err != nil {
				return err
			}
			session, err := app.connect(cmd.Context())
			if err != nil {
				return err
			}
			out, err := decode[json.RawMessage](session.commerce.UploadSupplierMediaAssetWithBody(cmd.Context(), &f.UploadSupplierMediaAssetParams{IdempotencyKey: key}, contentType, body))
			if err != nil {
				return err
			}
			return app.result(out, "Media uploaded to the private catalogue. Use --json for its ID and metadata.")
		}}
		command.Flags().StringVar(&file, "file", "", "Image file")
		command.Flags().StringVar(&key, "request-key", "", "Stable request key; reuse with identical bytes after an uncertain result")
		command.Flags().StringVar(&kind, "kind", "image", "Media kind: image or logo")
		command.Flags().StringVar(&alt, "alt-text", "", "Accessible description")
		command.Flags().StringVar(&caption, "caption", "", "Image caption")
		_ = command.MarkFlagRequired("file")
		_ = command.MarkFlagRequired("request-key")
		root.AddCommand(command)
	}
	{
		var destination string
		command := &cobra.Command{Use: "download-media ID", Short: "Download an authorized uploaded image without overwriting a file", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, err := uuid.Parse(args[0])
			if err != nil {
				return err
			}
			session, err := app.connect(cmd.Context())
			if err != nil {
				return err
			}
			response, err := session.commerce.GetSupplierMediaFile(cmd.Context(), id)
			if err != nil {
				return err
			}
			defer response.Body.Close()
			if response.StatusCode != 200 {
				_, err = decode[json.RawMessage](response, nil)
				return err
			}
			file, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if err != nil {
				return err
			}
			completed := false
			defer func() {
				file.Close()
				if !completed {
					_ = os.Remove(destination)
				}
			}()
			count, err := io.Copy(file, io.LimitReader(response.Body, (10<<20)+1))
			if err != nil {
				return err
			}
			if count > 10<<20 {
				return failure("invalid_response", "Supplier image exceeds the 10 MiB download limit.", 4)
			}
			if err = file.Close(); err != nil {
				return err
			}
			completed = true
			return app.result(struct {
				Path  string `json:"path"`
				Bytes int64  `json:"bytes"`
			}{destination, count}, "File downloaded.")
		}}
		command.Flags().StringVar(&destination, "output", "", "New destination file (never overwrites)")
		_ = command.MarkFlagRequired("output")
		root.AddCommand(command)
	}
	return root
}
