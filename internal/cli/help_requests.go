package cli

import (
	"fmt"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
	a "github.com/tradebird-ai/tradebird-cli/internal/generated/access"
)

func (app *App) helpRequestsCommand() *cobra.Command {
	root := &cobra.Command{Use: "help-requests", Short: "Ask colleagues and answer bounded work questions"}
	var after string
	list := &cobra.Command{Use: "list", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		p := &a.ListWorkHelpRequestsParams{}
		if after != "" {
			id, e := uuid.Parse(after)
			if e != nil {
				return e
			}
			p.After = &id
		}
		out, e := decode[a.WorkHelpRequestList](s.access.ListWorkHelpRequests(cmd.Context(), p))
		if e != nil {
			return e
		}
		return app.result(out, fmt.Sprintf("%d questions. Use --json for details and next_cursor.", len(out.Data)))
	}}
	list.Flags().StringVar(&after, "after", "", "Continue from next_cursor")
	root.AddCommand(list)
	root.AddCommand(&cobra.Command{Use: "get ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		out, e := decode[a.WorkHelpRequest](s.access.GetWorkHelpRequest(cmd.Context(), id))
		if e != nil {
			return e
		}
		return app.result(out, out.Prompt+" ("+string(out.Status)+")")
	}})
	var answer, key string
	respond := &cobra.Command{Use: "answer ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		out, e := decode[a.WorkHelpRequest](s.access.AnswerWorkHelpRequest(cmd.Context(), id, a.WorkHelpAnswer{Answer: answer, RequestKey: key}))
		if e != nil {
			return e
		}
		return app.result(out, "Answer recorded.")
	}}
	respond.Flags().StringVar(&answer, "answer", "", "Answer returned to the requesting colleague")
	respond.Flags().StringVar(&key, "request-key", "", "Stable key for this answer and retries")
	_ = respond.MarkFlagRequired("answer")
	_ = respond.MarkFlagRequired("request-key")
	root.AddCommand(respond)
	var prompt, requestKey string
	ask := &cobra.Command{Use: "ask AGENT_RUN_ID QUESTION_ID PERSON_ID", Args: cobra.ExactArgs(3), RunE: func(cmd *cobra.Command, args []string) error {
		run, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		question, e := uuid.Parse(args[1])
		if e != nil {
			return e
		}
		person, e := uuid.Parse(args[2])
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		out, e := decode[a.WorkHelpRequest](s.access.CreateWorkHelpRequest(cmd.Context(), a.WorkHelpRequestInput{AgentRunId: run, RequestId: question, RecipientUserId: person, Prompt: prompt, RequestKey: requestKey}))
		if e != nil {
			return e
		}
		return app.result(out, "Help requested.")
	}}
	ask.Flags().StringVar(&prompt, "question", "", "The question and context authorized for this colleague")
	ask.Flags().StringVar(&requestKey, "request-key", "", "Stable key for this request and retries")
	_ = ask.MarkFlagRequired("question")
	_ = ask.MarkFlagRequired("request-key")
	root.AddCommand(ask)
	var forwardKey string
	forward := &cobra.Command{Use: "forward ID PERSON_ID", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		person, e := uuid.Parse(args[1])
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		out, e := decode[a.WorkHelpRequest](s.access.ForwardWorkHelpRequest(cmd.Context(), id, a.WorkHelpForward{RecipientUserId: person, RequestKey: forwardKey}))
		if e != nil {
			return e
		}
		return app.result(out, "Question forwarded.")
	}}
	forward.Flags().StringVar(&forwardKey, "request-key", "", "Stable key for this forward and retries")
	_ = forward.MarkFlagRequired("request-key")
	root.AddCommand(forward)
	return root
}
