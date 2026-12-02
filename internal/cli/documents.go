package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
	f "github.com/tradebird-ai/tradebird-cli/internal/generated/foundation"
	"io"
	"mime/multipart"
	"net/textproto"
	"os"
	"path/filepath"
)

func (app *App) documentsCommand() *cobra.Command {
	root := &cobra.Command{Use: "documents", Short: "Read and manage permitted documents"}
	root.AddCommand(app.bulkDocumentsCommand())

	{
		var file string
		command := &cobra.Command{Use: "browse", Short: "List permitted documents and processing states.", Args: cobra.ExactArgs(0), RunE: func(cmd *cobra.Command, args []string) error {
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.DocumentQuery
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			session, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.DocumentCatalogue](session.foundation.BrowseDocuments(cmd.Context(), &f.BrowseDocumentsParams{}, body))
			if e != nil {
				return e
			}
			return app.result(v, "Document result received.")
		}}
		command.Flags().StringVar(&file, "file", "", "JSON configuration file")
		_ = command.MarkFlagRequired("file")
		root.AddCommand(command)
	}

	{
		command := &cobra.Command{Use: "get ID", Short: "Read permitted document metadata.", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			session, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.Document](session.foundation.GetDocumentRecord(cmd.Context(), id, &f.GetDocumentRecordParams{}))
			if e != nil {
				return e
			}
			return app.result(v, "Document result received.")
		}}
		root.AddCommand(command)
	}

	{
		var file string
		command := &cobra.Command{Use: "content ID", Short: "Read extracted document text in bounded pages. Inspect truncation and processing status.", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.DocumentContentQuery
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			session, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.DocumentExcerpt](session.foundation.ReadDocumentContent(cmd.Context(), id, &f.ReadDocumentContentParams{}, body))
			if e != nil {
				return e
			}
			return app.result(v, "Document result received.")
		}}
		command.Flags().StringVar(&file, "file", "", "JSON configuration file")
		_ = command.MarkFlagRequired("file")
		root.AddCommand(command)
	}

	{
		var file string
		var key string
		command := &cobra.Command{Use: "create", Short: "Create a record for an already uploaded file you own. Upload new bytes first; arbitrary URLs are not accepted.", Args: cobra.ExactArgs(0), RunE: func(cmd *cobra.Command, args []string) error {
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.CreateDocumentRequest
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			session, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.Document](session.foundation.CreateDocumentRecord(cmd.Context(), &f.CreateDocumentRecordParams{IdempotencyKey: key}, body))
			if e != nil {
				return e
			}
			return app.result(v, "Document result received.")
		}}
		command.Flags().StringVar(&file, "file", "", "JSON configuration file")
		_ = command.MarkFlagRequired("file")
		command.Flags().StringVar(&key, "request-key", "", "Stable request key; reuse after connection failures")
		_ = command.MarkFlagRequired("request-key")
		root.AddCommand(command)
	}

	{
		var file string
		var key string
		command := &cobra.Command{Use: "update ID", Short: "Update document metadata. Processing status is managed by workers.", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.UpdateDocumentRequest
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			session, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.Document](session.foundation.UpdateDocumentRecord(cmd.Context(), id, &f.UpdateDocumentRecordParams{IdempotencyKey: key}, body))
			if e != nil {
				return e
			}
			return app.result(v, "Document result received.")
		}}
		command.Flags().StringVar(&file, "file", "", "JSON configuration file")
		_ = command.MarkFlagRequired("file")
		command.Flags().StringVar(&key, "request-key", "", "Stable request key; reuse after connection failures")
		_ = command.MarkFlagRequired("request-key")
		root.AddCommand(command)
	}

	{
		var key string
		command := &cobra.Command{Use: "delete ID", Short: "Delete an authorized document record; dependent knowledge must be removed first.", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			session, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.DocumentDeletion](session.foundation.DeleteDocumentRecord(cmd.Context(), id, &f.DeleteDocumentRecordParams{IdempotencyKey: key}))
			if e != nil {
				return e
			}
			return app.result(v, "Document result received.")
		}}
		command.Flags().StringVar(&key, "request-key", "", "Stable request key; reuse after connection failures")
		_ = command.MarkFlagRequired("request-key")
		root.AddCommand(command)
	}

	{
		var file, metadata, mime, key string
		command := &cobra.Command{Use: "upload", Short: "Upload a file and queue processing", Args: cobra.ExactArgs(0), RunE: func(cmd *cobra.Command, args []string) error {
			content, e := os.Open(file)
			if e != nil {
				return e
			}
			defer content.Close()
			info, e := content.Stat()
			if e != nil {
				return e
			}
			if info.Size() > 100<<20 {
				return fmt.Errorf("file exceeds 100 MiB")
			}
			options := f.DocumentUploadOptions{}
			if metadata != "" {
				raw, e := os.ReadFile(metadata)
				if e != nil {
					return e
				}
				if e = json.Unmarshal(raw, &options); e != nil {
					return e
				}
			}
			raw, e := json.Marshal(options)
			if e != nil {
				return e
			}
			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			header := textproto.MIMEHeader{}
			header.Set("Content-Disposition", fmt.Sprintf("form-data; name=\"file\"; filename=%q", filepath.Base(file)))
			header.Set("Content-Type", mime)
			part, e := writer.CreatePart(header)
			if e != nil {
				return e
			}
			if _, e = io.Copy(part, content); e != nil {
				return e
			}
			if e = writer.WriteField("metadata", string(raw)); e != nil {
				return e
			}
			if e = writer.Close(); e != nil {
				return e
			}
			session, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.DocumentUploadResponse](session.foundation.UploadWorkspaceDocumentWithBody(cmd.Context(), &f.UploadWorkspaceDocumentParams{IdempotencyKey: key}, writer.FormDataContentType(), &body))
			if e != nil {
				return e
			}
			return app.result(v, "File accepted; inspect processing for progress.")
		}}
		command.Flags().StringVar(&file, "file", "", "Local file")
		_ = command.MarkFlagRequired("file")
		command.Flags().StringVar(&metadata, "metadata", "", "Optional DocumentUploadOptions JSON file")
		command.Flags().StringVar(&mime, "mime-type", "application/octet-stream", "File MIME type")
		command.Flags().StringVar(&key, "request-key", "", "Stable upload key; reuse with identical bytes")
		_ = command.MarkFlagRequired("request-key")
		root.AddCommand(command)
	}
	{
		command := &cobra.Command{Use: "processing ID", Short: "Inspect extraction progress or failure", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			session, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.IngestionJob](session.foundation.GetDocumentProcessing(cmd.Context(), id, &f.GetDocumentProcessingParams{}))
			if e != nil {
				return e
			}
			return app.result(v, "Processing status received.")
		}}
		root.AddCommand(command)
	}
	{
		var key string
		command := &cobra.Command{Use: "retry-processing ID", Short: "Retry failed extraction", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			session, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.IngestionJob](session.foundation.RetryDocumentProcessing(cmd.Context(), id, &f.RetryDocumentProcessingParams{IdempotencyKey: key}))
			if e != nil {
				return e
			}
			return app.result(v, "Extraction queued.")
		}}
		command.Flags().StringVar(&key, "request-key", "", "Stable retry key")
		_ = command.MarkFlagRequired("request-key")
		root.AddCommand(command)
	}
	{
		var destination string
		command := &cobra.Command{Use: "download ID", Short: "Download an authorized original file", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			session, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			response, e := session.foundation.DownloadWorkspaceDocument(cmd.Context(), id, &f.DownloadWorkspaceDocumentParams{})
			if e != nil {
				return e
			}
			defer response.Body.Close()
			if response.StatusCode != 200 {
				return fmt.Errorf("download failed: HTTP %d", response.StatusCode)
			}
			file, e := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if e != nil {
				return e
			}
			_, copyError := io.Copy(file, response.Body)
			closeError := file.Close()
			if copyError != nil {
				return copyError
			}
			if closeError != nil {
				return closeError
			}
			return app.result(struct {
				Path string `json:"path"`
			}{destination}, "File downloaded.")
		}}
		command.Flags().StringVar(&destination, "output", "", "New destination file (never overwrites)")
		_ = command.MarkFlagRequired("output")
		root.AddCommand(command)
	}
	var question string
	analysis := &cobra.Command{Use: "analysis-material ID", Short: "Read permitted file material for analysis in your own agent", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		session, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[f.DocumentAnalysisMaterial](session.foundation.PrepareDocumentAnalysis(cmd.Context(), id, &f.PrepareDocumentAnalysisParams{}, f.DocumentAnalysisRequest{Question: question}))
		if e != nil {
			return e
		}
		return app.result(v, "Analysis material received.")
	}}
	analysis.Flags().StringVar(&question, "question", "", "Question to analyze")
	_ = analysis.MarkFlagRequired("question")
	root.AddCommand(analysis)
	return root
}
