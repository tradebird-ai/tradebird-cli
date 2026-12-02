package cli

import (
	"github.com/google/uuid"
	"github.com/spf13/cobra"
	w "github.com/tradebird-ai/tradebird-cli/internal/generated/work"
)

func (app *App) workResearchCommand() *cobra.Command {
	root := &cobra.Command{Use: "research", Short: "Review exact inputs and start restricted public research"}
	var brief, prepareKey string
	var urls []string
	var fileIDs []string
	prepare := &cobra.Command{Use: "prepare WORK_ID", Short: "Propose the exact brief and URLs for sharing approval", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		session, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		if urls == nil {
			urls = []string{}
		}
		files := make([]uuid.UUID, 0, len(fileIDs))
		for _, raw := range fileIDs {
			file, e := uuid.Parse(raw)
			if e != nil {
				return e
			}
			files = append(files, file)
		}
		out, e := decode[w.Work](session.work.PrepareWorkResearch(cmd.Context(), id, &w.PrepareWorkResearchParams{IdempotencyKey: prepareKey}, w.ResearchInput{Brief: brief, Urls: urls, FileIds: &files}))
		if e != nil {
			return e
		}
		return app.result(out, pretty(out))
	}}
	prepare.Flags().StringVar(&brief, "brief", "", "Exact research instructions to review")
	prepare.Flags().StringSliceVar(&urls, "url", nil, "Public HTTPS URL (repeatable)")
	prepare.Flags().StringSliceVar(&fileIDs, "file-id", nil, "Saved parent-task file proposed for public disclosure (repeatable)")
	prepare.Flags().StringVar(&prepareKey, "request-key", "", "Stable request key")
	_ = prepare.MarkFlagRequired("brief")
	_ = prepare.MarkFlagRequired("request-key")
	var startKey string
	start := &cobra.Command{Use: "start WORK_ID OPERATION_ID", Short: "Start research after its inputs have been approved", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		operation, e := uuid.Parse(args[1])
		if e != nil {
			return e
		}
		session, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		out, e := decode[w.Work](session.work.StartWorkResearch(cmd.Context(), id, operation, &w.StartWorkResearchParams{IdempotencyKey: startKey}))
		if e != nil {
			return e
		}
		return app.result(out, pretty(out))
	}}
	start.Flags().StringVar(&startKey, "request-key", "", "Stable request key")
	_ = start.MarkFlagRequired("request-key")
	var submitBrief, submitKey string
	var submitURLs, submitFiles []string
	submit := &cobra.Command{Use: "submit WORK_ID", Short: "Explicitly release exact inputs for public research and start a child task", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		files := make([]uuid.UUID, 0, len(submitFiles))
		for _, raw := range submitFiles {
			file, e := uuid.Parse(raw)
			if e != nil {
				return e
			}
			files = append(files, file)
		}
		if submitURLs == nil {
			submitURLs = []string{}
		}
		session, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		out, e := decode[w.Work](session.work.SubmitWorkResearch(cmd.Context(), id, &w.SubmitWorkResearchParams{IdempotencyKey: submitKey}, w.ResearchInput{Brief: submitBrief, Urls: submitURLs, FileIds: &files}))
		if e != nil {
			return e
		}
		return app.result(out, pretty(out))
	}}
	submit.Flags().StringVar(&submitBrief, "brief", "", "Exact instructions authorized for public use")
	submit.Flags().StringSliceVar(&submitURLs, "url", nil, "Authorized public HTTPS URL (repeatable)")
	submit.Flags().StringSliceVar(&submitFiles, "file-id", nil, "Exact saved file explicitly authorized for public disclosure")
	submit.Flags().StringVar(&submitKey, "request-key", "", "Stable request key")
	_ = submit.MarkFlagRequired("brief")
	_ = submit.MarkFlagRequired("request-key")
	root.AddCommand(prepare, start, submit)
	return root
}
