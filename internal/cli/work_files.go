package cli

import (
	"fmt"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
	w "github.com/tradebird-ai/tradebird-cli/internal/generated/work"
	"io"
	"os"
)

func (app *App) workCommandsCommand() *cobra.Command {
	return &cobra.Command{Use: "commands WORK_ID", Short: "Inspect analysis commands, status and bounded output", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		session, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		out, e := decode[w.WorkCommandList](session.work.ListWorkspaceCommands(cmd.Context(), id))
		if e != nil {
			return e
		}
		return app.result(out, pretty(out))
	}}
}

func (app *App) workFilesCommand() *cobra.Command {
	root := &cobra.Command{Use: "files", Short: "Inspect and download authorized task files"}
	root.AddCommand(&cobra.Command{Use: "list WORK_ID", Short: "List task files and saved progress", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		out, e := decode[w.WorkFileList](s.work.ListWorkspaceWorkFiles(cmd.Context(), id))
		if e != nil {
			return e
		}
		return app.result(out, pretty(out))
	}})
	var destination string
	download := &cobra.Command{Use: "download WORK_ID FILE_ID", Short: "Download a task file without executing or previewing it", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		fileID, e := uuid.Parse(args[1])
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		response, e := s.work.DownloadWorkspaceWorkFile(cmd.Context(), id, fileID)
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
		n, copyError := io.Copy(file, io.LimitReader(response.Body, (64<<20)+1))
		closeError := file.Close()
		if copyError != nil || closeError != nil || n > 64<<20 {
			_ = os.Remove(destination) // This command created this exact file exclusively.
			if copyError != nil {
				return copyError
			}
			if closeError != nil {
				return closeError
			}
			return fmt.Errorf("task file exceeds download limit")
		}
		return app.result(struct {
			Path string `json:"path"`
		}{destination}, "File downloaded.")
	}}
	download.Flags().StringVar(&destination, "output", "", "New private destination file (never overwrites)")
	_ = download.MarkFlagRequired("output")
	root.AddCommand(download)
	root.AddCommand(&cobra.Command{Use: "remove WORK_ID FILE_ID", Short: "Remove a retained task result", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		file, e := uuid.Parse(args[1])
		if e != nil {
			return e
		}
		session, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		response, e := session.work.DeleteWorkDelivery(cmd.Context(), id, file)
		if e != nil {
			return e
		}
		defer response.Body.Close()
		if response.StatusCode != 204 {
			return fmt.Errorf("remove result failed: HTTP %d", response.StatusCode)
		}
		return app.result(map[string]bool{"removed": true}, "Result removed.")
	}})
	return root
}
