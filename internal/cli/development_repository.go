package cli

import (
	"github.com/google/uuid"
	"github.com/spf13/cobra"
	a "github.com/tradebird-ai/tradebird-cli/internal/generated/authoring"
	"io"
	"os"
)

const maxRepositoryBytes int64 = 5 << 30

func (app *App) addRepositoryCommands(root *cobra.Command) {
	var destination string
	export := &cobra.Command{Use: "export-repository PROJECT_ID", Short: "Download a complete Git bundle, preserving every recorded commit", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return failure("usage", "Use a valid project ID.", 2)
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		response, e := s.authoring.ExportAuthoringRepository(cmd.Context(), id)
		if e != nil {
			return failure("transport_uncertain", "Repository download was interrupted.", 5)
		}
		if response.StatusCode != 200 {
			_, e = decode[struct{}](response, nil)
			return e
		}
		defer response.Body.Close()
		file, e := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		complete := false
		defer func() {
			file.Close()
			if !complete {
				_ = os.Remove(destination)
			}
		}()
		n, e := io.Copy(file, io.LimitReader(response.Body, maxRepositoryBytes+1))
		if e != nil {
			return e
		}
		if n > maxRepositoryBytes {
			return failure("protocol_error", "Repository exceeds the 5 GiB download limit.", 1)
		}
		if e = file.Close(); e != nil {
			return e
		}
		complete = true
		return app.result(map[string]any{"file": destination, "bytes": n}, "Saved complete Git history to "+destination)
	}}
	export.Flags().StringVar(&destination, "output", "", "New destination file (existing files are never overwritten)")
	_ = export.MarkFlagRequired("output")
	var source, session, branch, key string
	var generation int64
	importCommand := &cobra.Command{Use: "import-repository PROJECT_ID", Short: "Import a complete Git bundle into an empty project", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return failure("usage", "Use a valid project ID.", 2)
		}
		sessionID, e := uuid.Parse(session)
		if e != nil || generation < 1 {
			return failure("usage", "Use the current editor session and generation.", 2)
		}
		file, e := os.Open(source)
		if e != nil {
			return e
		}
		defer file.Close()
		info, e := file.Stat()
		if e != nil {
			return e
		}
		if !info.Mode().IsRegular() || info.Size() > maxRepositoryBytes {
			return failure("usage", "Use a regular Git bundle no larger than 5 GiB.", 2)
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		result, e := decode[a.AuthoringVersion](s.authoring.ImportAuthoringRepositoryWithBody(cmd.Context(), id, &a.ImportAuthoringRepositoryParams{EditorSessionId: sessionID, EditorGeneration: generation, Branch: branch, IdempotencyKey: key}, "application/octet-stream", io.LimitReader(file, maxRepositoryBytes+1)))
		if e != nil {
			return e
		}
		return app.result(result, pretty(result))
	}}
	importCommand.Flags().StringVar(&source, "file", "", "Complete Git bundle created with git bundle create --all")
	importCommand.Flags().StringVar(&session, "editor-session", "", "Your current editor session ID")
	importCommand.Flags().Int64Var(&generation, "editor-generation", 0, "Current editor generation")
	importCommand.Flags().StringVar(&branch, "branch", "refs/heads/main", "Branch to open")
	importCommand.Flags().StringVar(&key, "request-key", "", "Stable key; reuse after an uncertain response")
	for _, flag := range []string{"file", "editor-session", "editor-generation", "request-key"} {
		_ = importCommand.MarkFlagRequired(flag)
	}
	root.AddCommand(export, importCommand)
}
