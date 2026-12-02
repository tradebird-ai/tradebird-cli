package cli

import (
	"github.com/google/uuid"
	"github.com/spf13/cobra"
	w "github.com/tradebird-ai/tradebird-cli/internal/generated/work"
)

func (app *App) inspectionCommands() []*cobra.Command {
	var filters w.ListWorkSummariesParams
	var agent, conversation, parent, status, purpose, cursor string
	limit := 25
	list := &cobra.Command{Use: "summaries", Short: "Find tasks without loading private transcripts or full histories", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		for _, pair := range []struct {
			value  string
			target **uuid.UUID
		}{{agent, &filters.AgentId}, {conversation, &filters.ConversationId}, {parent, &filters.ParentId}} {
			if pair.value != "" {
				id, e := uuid.Parse(pair.value)
				if e != nil {
					return e
				}
				*pair.target = &id
			}
		}
		if status != "" {
			v := w.WorkStatus(status)
			filters.Status = &v
		}
		if purpose != "" {
			v := w.ListWorkSummariesParamsPurpose(purpose)
			filters.Purpose = &v
		}
		if cursor != "" {
			filters.Cursor = &cursor
		}
		filters.Limit = &limit
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[w.WorkSummaryPage](s.work.ListWorkSummaries(cmd.Context(), &filters))
		if e != nil {
			return e
		}
		return app.result(v, pretty(v))
	}}
	list.Flags().StringVar(&agent, "agent", "", "Filter by agent ID")
	list.Flags().StringVar(&conversation, "conversation", "", "Filter by conversation ID")
	list.Flags().StringVar(&parent, "parent", "", "Inspect immediate child tasks")
	list.Flags().StringVar(&status, "status", "", "Filter by status")
	list.Flags().StringVar(&purpose, "purpose", "", "agent, teach or preview")
	list.Flags().StringVar(&cursor, "cursor", "", "Continue from the returned next_cursor")
	list.Flags().IntVar(&limit, "limit", 25, "Page size (1-100)")
	inspect := &cobra.Command{Use: "inspect ID", Short: "Inspect status, origin, available actions and reported usage", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[w.WorkInspection](s.work.InspectWork(cmd.Context(), id))
		if e != nil {
			return e
		}
		return app.result(v, pretty(v))
	}}
	activityParams := w.ListWorkActivityParams{}
	var activityCursor string
	var after int64
	activityLimit := 50
	activity := &cobra.Command{Use: "activity ID", Short: "Read durable task history", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		if cmd.Flags().Changed("after-sequence") {
			activityParams.AfterSequence = &after
		}
		if activityCursor != "" {
			activityParams.Cursor = &activityCursor
		}
		activityParams.Limit = &activityLimit
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[w.WorkActivityPage](s.work.ListWorkActivity(cmd.Context(), id, &activityParams))
		if e != nil {
			return e
		}
		return app.result(v, pretty(v))
	}}
	activity.Flags().StringVar(&activityCursor, "cursor", "", "Load older history")
	activity.Flags().Int64Var(&after, "after-sequence", 0, "Read facts after this sequence")
	activity.Flags().IntVar(&activityLimit, "limit", 50, "Page size (1-100)")
	var diagnosticCursor, diagnosticKind, attempt string
	diagnosticLimit := 50
	diagnostics := &cobra.Command{Use: "diagnostics ID", Short: "Read optional model/tool observations retained for 30 days", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		params := w.ListWorkDiagnosticsParams{Limit: &diagnosticLimit}
		if diagnosticCursor != "" {
			params.Cursor = &diagnosticCursor
		}
		if diagnosticKind != "" {
			v := w.ListWorkDiagnosticsParamsKind(diagnosticKind)
			params.Kind = &v
		}
		if attempt != "" {
			v, e := uuid.Parse(attempt)
			if e != nil {
				return e
			}
			params.AttemptId = &v
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[w.WorkDiagnosticPage](s.work.ListWorkDiagnostics(cmd.Context(), id, &params))
		if e != nil {
			return e
		}
		return app.result(v, pretty(v))
	}}
	diagnostics.Flags().StringVar(&diagnosticCursor, "cursor", "", "Continue retained observations")
	diagnostics.Flags().StringVar(&diagnosticKind, "kind", "", "model or tool")
	diagnostics.Flags().StringVar(&attempt, "attempt", "", "Filter by execution attempt ID")
	diagnostics.Flags().IntVar(&diagnosticLimit, "limit", 50, "Page size (1-100)")
	return []*cobra.Command{list, inspect, activity, diagnostics, app.inspectionMapCommand(false)}
}
func (app *App) inspectionMapCommand(agent bool) *cobra.Command {
	var cursor, relation, revision string
	cmd := &cobra.Command{Use: "map ID", Short: "Inspect declared relationships and available observed activity", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		var v w.AgentInspectionMap
		if agent {
			p := w.GetAgentInspectionMapParams{}
			if cursor != "" {
				p.Cursor = &cursor
			}
			if relation != "" {
				r := w.GetAgentInspectionMapParamsRelationKind(relation)
				p.RelationKind = &r
			}
			if revision != "" {
				r, e := uuid.Parse(revision)
				if e != nil {
					return e
				}
				p.RevisionId = &r
			}
			v, e = decode[w.AgentInspectionMap](s.work.GetAgentInspectionMap(cmd.Context(), id, &p))
		} else {
			p := w.GetWorkMapParams{}
			if cursor != "" {
				p.Cursor = &cursor
			}
			if relation != "" {
				r := w.GetWorkMapParamsRelationKind(relation)
				p.RelationKind = &r
			}
			v, e = decode[w.AgentInspectionMap](s.work.GetWorkMap(cmd.Context(), id, &p))
		}
		if e != nil {
			return e
		}
		return app.result(v, pretty(v))
	}}
	cmd.Flags().StringVar(&cursor, "cursor", "", "Continue the same revision's relationships")
	cmd.Flags().StringVar(&relation, "relation", "", "operations, sources, connections or children")
	if agent {
		cmd.Flags().StringVar(&revision, "revision", "", "Inspect an exact published revision")
	}
	return cmd
}
