package cli

import (
	"fmt"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
	a "github.com/tradebird-ai/tradebird-cli/internal/generated/access"
)

func (app *App) channelsCommand() *cobra.Command {
	root := &cobra.Command{Use: "channels", Short: "Connect Slack or Teams and choose personal notifications"}
	root.AddCommand(&cobra.Command{Use: "list", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		out, e := decode[a.ChannelSettings](s.access.GetChannels(cmd.Context()))
		if e != nil {
			return e
		}
		return app.result(out, fmt.Sprintf("%d company installations, %d personal links. Use --json for details.", len(out.Installations), len(out.Links)))
	}})
	root.AddCommand(&cobra.Command{Use: "prefer LINK_ID|email", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		var body a.ChannelPreference
		if args[0] != "email" {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			body.LinkId = &id
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		out, e := decode[a.ChannelActionResult](s.access.SetChannelPreference(cmd.Context(), body))
		if e != nil {
			return e
		}
		return app.result(out, "Notification preference updated.")
	}})
	for _, kind := range []string{"person", "installation"} {
		root.AddCommand(&cobra.Command{Use: "disconnect-" + kind + " ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			var out a.ChannelActionResult
			if kind == "person" {
				out, e = decode[a.ChannelActionResult](s.access.DisconnectChannelPerson(cmd.Context(), id))
			} else {
				out, e = decode[a.ChannelActionResult](s.access.DisconnectChannelInstallation(cmd.Context(), id))
			}
			if e != nil {
				return e
			}
			return app.result(out, "Disconnected.")
		}})
	}
	for _, provider := range []string{"slack", "teams"} {
		root.AddCommand(&cobra.Command{Use: "connect-" + provider, Short: "Start administrator setup; complete the returned browser/provider step", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			var out a.ChannelInstallStart
			if provider == "slack" {
				out, e = decode[a.ChannelInstallStart](s.access.StartSlackInstallation(cmd.Context()))
			} else {
				out, e = decode[a.ChannelInstallStart](s.access.StartTeamsInstallation(cmd.Context()))
			}
			if e != nil {
				return e
			}
			if app.JSON {
				return app.result(out, "")
			}
			_, e = fmt.Fprintln(app.Out, out.Url)
			if e != nil {
				return e
			}
			if out.State != nil {
				_, e = fmt.Fprintf(app.Out, "After sending the prepared Teams message, run: tradebird channels finish-teams %s\n", *out.State)
			}
			return e
		}})
	}
	root.AddCommand(&cobra.Command{Use: "finish-teams STATE", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		out, e := decode[a.ChannelActionResult](s.access.FinishTeamsInstallation(cmd.Context(), a.ChannelInstallFinish{State: args[0]}))
		if e != nil {
			return e
		}
		return app.result(out, "Teams connected. Message Tradebird privately to link your account.")
	}})
	root.AddCommand(&cobra.Command{Use: "refresh-destinations", Args: cobra.NoArgs, Short: "Discover joined Slack channels and observed Teams destinations", RunE: func(cmd *cobra.Command, _ []string) error {
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		out, e := decode[a.ChannelSettings](s.access.RefreshChannelDestinations(cmd.Context()))
		if e != nil {
			return e
		}
		return app.result(out, "Channel destinations refreshed.")
	}})
	return root
}
func (app *App) mainAgentCommand() *cobra.Command {
	root := &cobra.Command{Use: "main-agent", Short: "Read or select the company's published main agent"}
	root.AddCommand(&cobra.Command{Use: "init", Short: "Set up the published default; preserve an existing company selection", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		out, e := decode[a.MainAgentSelection](s.access.InitializeMainAgent(cmd.Context()))
		if e != nil {
			return e
		}
		return app.result(out, out.AgentId.String())
	}})
	root.AddCommand(&cobra.Command{Use: "get", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		out, e := decode[a.MainAgentSelection](s.access.GetMainAgent(cmd.Context()))
		if e != nil {
			return e
		}
		return app.result(out, out.AgentId.String())
	}})
	root.AddCommand(&cobra.Command{Use: "set AGENT_ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		out, e := decode[a.MainAgentSelection](s.access.SetMainAgent(cmd.Context(), a.MainAgentSelection{AgentId: id}))
		if e != nil {
			return e
		}
		return app.result(out, "Main agent selected.")
	}})
	return root
}
func (app *App) approvalsCommand() *cobra.Command {
	root := &cobra.Command{Use: "approvals", Short: "Inspect or decide an exact action assigned to you"}
	var after string
	list := &cobra.Command{Use: "list", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		params := &a.ListWorkApprovalsParams{}
		if after != "" {
			id, e := uuid.Parse(after)
			if e != nil {
				return e
			}
			params.After = &id
		}
		out, e := decode[a.WorkApprovalList](s.access.ListWorkApprovals(cmd.Context(), params))
		if e != nil {
			return e
		}
		return app.result(out, fmt.Sprintf("%d assigned requests. Use --json for details and next_cursor.", len(out.Data)))
	}}
	list.Flags().StringVar(&after, "after", "", "Continue from next_cursor")
	root.AddCommand(list)
	root.AddCommand(&cobra.Command{Use: "get WORK_ID REQUEST_ID", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
		run, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		request, e := uuid.Parse(args[1])
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		out, e := decode[a.WorkApproval](s.access.GetWorkApproval(cmd.Context(), run, request))
		if e != nil {
			return e
		}
		return app.result(out, fmt.Sprintf("%s at %s (%s). Use --json to inspect the exact arguments before deciding.", out.Key, out.Destination, out.Status))
	}})
	for _, decision := range []string{"approve", "reject"} {
		var key string
		cmd := &cobra.Command{Use: decision + " WORK_ID REQUEST_ID", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
			run, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			request, e := uuid.Parse(args[1])
			if e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			out, e := decode[a.WorkApproval](s.access.DecideWorkApproval(cmd.Context(), run, request, a.WorkApprovalDecision{Approved: decision == "approve", RequestKey: key}))
			if e != nil {
				return e
			}
			return app.result(out, "Decision recorded.")
		}}
		cmd.Flags().StringVar(&key, "request-key", "", "Stable key for this decision and retries")
		_ = cmd.MarkFlagRequired("request-key")
		root.AddCommand(cmd)
	}
	return root
}
