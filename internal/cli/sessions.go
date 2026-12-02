package cli

import (
	"fmt"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
	a "github.com/tradebird-ai/tradebird-cli/internal/generated/access"
	"os"
)

func (app *App) sessionsCommand() *cobra.Command {
	root := &cobra.Command{Use: "sessions", Short: "Manage conversation participants"}
	root.AddCommand(&cobra.Command{Use: "recovery", Short: "List unassigned conversations for administrator recovery", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[a.SessionRecoveryList](s.access.ListSessionRecovery(cmd.Context()))
		if e != nil {
			return e
		}
		return app.result(v, fmt.Sprintf("%d unassigned conversations. Use --json for identifiers.", len(v.Data)))
	}})
	root.AddCommand(&cobra.Command{Use: "participants SESSION_ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[a.SessionRoster](s.access.ListSessionParticipants(cmd.Context(), id))
		if e != nil {
			return e
		}
		if app.JSON {
			return app.result(v, "")
		}
		for _, p := range v.Data {
			if _, e := fmt.Fprintf(app.Out, "%s  %s\n", p.UserId, p.Name); e != nil {
				return e
			}
		}
		return nil
	}})
	for _, action := range []a.ParticipantChangeAction{"add", "remove", "recover"} {
		root.AddCommand(&cobra.Command{Use: string(action) + " SESSION_ID USER_ID", Short: "Change same-company participation; adding shares existing history", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			user, e := uuid.Parse(args[1])
			if e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[a.SessionRoster](s.access.ChangeSessionParticipant(cmd.Context(), id, a.ParticipantChange{Action: action, UserId: user}))
			if e != nil {
				return e
			}
			return app.result(v, "Conversation participants updated.")
		}})
	}
	return root
}
func (app *App) salesRoutingCommand() *cobra.Command {
	root := &cobra.Command{Use: "sales-routing", Short: "Choose people responsible for new buyer inquiries"}
	root.AddCommand(&cobra.Command{Use: "get", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[a.SalesRouting](s.access.GetSalesRouting(cmd.Context()))
		if e != nil {
			return e
		}
		return app.result(v, fmt.Sprintf("People: %v", v.UserIds))
	}})
	root.AddCommand(&cobra.Command{Use: "set FILE", Args: cobra.ExactArgs(1), Short: "Replace inquiry people, published agent and optional team destination from JSON", RunE: func(cmd *cobra.Command, args []string) error {
		file, e := os.Open(args[0])
		if e != nil {
			return e
		}
		defer file.Close()
		body, e := readConnectionJSON[a.SalesRouting](file)
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[a.SalesRouting](s.access.SetSalesRouting(cmd.Context(), body))
		if e != nil {
			return e
		}
		return app.result(v, "New inquiry routing saved; existing participants are unchanged.")
	}})
	root.AddCommand(&cobra.Command{Use: "test REQUEST_KEY", Args: cobra.ExactArgs(1), Short: "Send a test notice to the saved sales destination", RunE: func(cmd *cobra.Command, args []string) error {
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		out, e := decode[a.ChannelActionResult](s.access.TestSalesRouting(cmd.Context(), a.ChannelTestRequest{RequestKey: args[0]}))
		if e != nil {
			return e
		}
		return app.result(out, "Test notice queued. Check channel delivery status for the outcome.")
	}})
	return root
}
