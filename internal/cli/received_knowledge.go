package cli

import (
	"encoding/json"
	"io"
	"os"

	"github.com/google/uuid"
	"github.com/spf13/cobra"
	f "github.com/tradebird-ai/tradebird-cli/internal/generated/foundation"
)

func (app *App) addReceivedKnowledgeCommands(root *cobra.Command) {
	var destination string
	download := &cobra.Command{Use: "download-received SHARE_ID FILE_ID", Short: "Download a currently authorized disclosed version file", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
		id, err := uuid.Parse(args[0])
		if err != nil {
			return err
		}
		fileID, err := uuid.Parse(args[1])
		if err != nil {
			return err
		}
		session, err := app.connect(cmd.Context())
		if err != nil {
			return err
		}
		response, err := session.foundation.DownloadReceivedKnowledgeFile(cmd.Context(), id, fileID, &f.DownloadReceivedKnowledgeFileParams{})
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
		count, err := io.Copy(file, io.LimitReader(response.Body, (100<<20)+1))
		if err != nil {
			return err
		}
		if count > 100<<20 {
			return failure("invalid_response", "Received file exceeds the 100 MiB download limit.", 4)
		}
		if err := file.Close(); err != nil {
			return err
		}
		completed = true
		return app.result(struct {
			Path  string `json:"path"`
			Bytes int64  `json:"bytes"`
		}{destination, count}, "File downloaded.")
	}}
	download.Flags().StringVar(&destination, "output", "", "New destination file (never overwrites)")
	_ = download.MarkFlagRequired("output")
	root.AddCommand(download)
}
