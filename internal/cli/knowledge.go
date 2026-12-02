package cli

import (
	"fmt"
	"os"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	f "github.com/tradebird-ai/tradebird-cli/internal/generated/foundation"
)

func (app *App) knowledgeCommand() *cobra.Command {
	root := &cobra.Command{Use: "knowledge", Short: "Read, compare and edit saved knowledge"}
	app.addKnowledgeCatalogueCommands(root)
	app.addReceivedKnowledgeCommands(root)
	var version string
	var offset, limit int
	read := &cobra.Command{Use: "read ID", Args: cobra.ExactArgs(1), Short: "Read bounded content and its saved version ID", RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		params := &f.ReadKnowledgeContentParams{Offset: &offset, Limit: &limit}
		if version != "" {
			v, e := uuid.Parse(version)
			if e != nil {
				return e
			}
			params.VersionId = &v
		}
		v, e := decode[f.KnowledgeContent](s.foundation.ReadKnowledgeContent(cmd.Context(), id, params))
		if e != nil {
			return e
		}
		return app.result(v, fmt.Sprintf("Version: %s (characters %d-%d of %d)\n%s", v.VersionId, v.Offset, v.Offset+len([]rune(v.Text)), v.TotalCharacters, v.Text))
	}}
	read.Flags().StringVar(&version, "version", "", "Saved version (default: latest saved)")
	read.Flags().IntVar(&offset, "offset", 0, "Unicode character offset")
	read.Flags().IntVar(&limit, "limit", 32000, "Maximum characters (1-32000)")
	root.AddCommand(read)
	var beforeVersion int
	history := &cobra.Command{Use: "history ID", Args: cobra.ExactArgs(1), Short: "List saved versions", RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		params := &f.ListKnowledgeHistoryParams{}
		if cmd.Flags().Changed("before-version") {
			params.BeforeVersion = &beforeVersion
		}
		v, e := decode[f.KnowledgeHistory](s.foundation.ListKnowledgeHistory(cmd.Context(), id, params))
		if e != nil {
			return e
		}
		if app.JSON {
			return app.result(v, "")
		}
		for _, version := range v.Versions {
			if _, e = fmt.Fprintf(app.Out, "%d  %s  %s\n", version.VersionNumber, version.VersionId, version.ChangeSummary); e != nil {
				return e
			}
		}
		if v.NextBeforeVersion != nil {
			_, e = fmt.Fprintf(app.Out, "More versions: --before-version %d\n", *v.NextBeforeVersion)
		}
		return e
	}}
	history.Flags().IntVar(&beforeVersion, "before-version", 0, "Continue from next_before_version")
	root.AddCommand(history)
	root.AddCommand(&cobra.Command{Use: "compare ID FROM_VERSION TO_VERSION", Args: cobra.ExactArgs(3), Short: "Show a bounded diff between saved versions", RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		from, e := uuid.Parse(args[1])
		if e != nil {
			return e
		}
		to, e := uuid.Parse(args[2])
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[f.KnowledgeChange](s.foundation.CompareKnowledgeContent(cmd.Context(), id, &f.CompareKnowledgeContentParams{}, f.CompareKnowledgeContent{FromVersionId: from, ToVersionId: to}))
		if e != nil {
			return e
		}
		return app.result(v, v.Diff)
	}})
	var file, key string
	var preview bool
	edit := &cobra.Command{Use: "edit ID", Args: cobra.ExactArgs(1), Short: "Apply exact replacements from JSON; --preview inspects without saving", RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		if !preview && key == "" {
			return failure("usage", "--request-key is required for a save; reuse it when retrying", 2)
		}
		input, e := os.Open(file)
		if e != nil {
			return e
		}
		defer input.Close()
		body, e := readConnectionJSON[f.EditKnowledgeContent](input)
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		var v f.KnowledgeChange
		if preview {
			v, e = decode[f.KnowledgeChange](s.foundation.PreviewKnowledgeEdit(cmd.Context(), id, &f.PreviewKnowledgeEditParams{}, body))
		} else {
			v, e = decode[f.KnowledgeChange](s.foundation.EditKnowledgeContent(cmd.Context(), id, &f.EditKnowledgeContentParams{IdempotencyKey: key}, body))
		}
		if e != nil {
			return e
		}
		return app.result(v, fmt.Sprintf("%s\nVersion: %s; saved: %t\n%s", v.Summary, v.VersionId, v.Saved, v.Diff))
	}}
	edit.Flags().StringVar(&file, "file", "", "JSON with base_version_id and ordered replacements")
	_ = edit.MarkFlagRequired("file")
	edit.Flags().StringVar(&key, "request-key", "", "Stable save identity")
	edit.Flags().BoolVar(&preview, "preview", false, "Validate and inspect without saving")
	root.AddCommand(edit)
	var base, restoreKey string
	restore := &cobra.Command{Use: "restore ID VERSION", Args: cobra.ExactArgs(2), Short: "Restore earlier content as a new version, preserving current access", RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		target, e := uuid.Parse(args[1])
		if e != nil {
			return e
		}
		current, e := uuid.Parse(base)
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[f.KnowledgeChange](s.foundation.RestoreKnowledgeContent(cmd.Context(), id, &f.RestoreKnowledgeContentParams{IdempotencyKey: restoreKey}, f.RestoreKnowledgeContent{BaseVersionId: current, VersionId: target}))
		if e != nil {
			return e
		}
		return app.result(v, fmt.Sprintf("%s\nVersion: %s\n%s", v.Summary, v.VersionId, v.Diff))
	}}
	restore.Flags().StringVar(&base, "base-version", "", "Expected current saved version")
	_ = restore.MarkFlagRequired("base-version")
	restore.Flags().StringVar(&restoreKey, "request-key", "", "Stable restore identity")
	_ = restore.MarkFlagRequired("request-key")
	root.AddCommand(restore)
	return root
}
