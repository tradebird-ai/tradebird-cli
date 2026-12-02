package cli

import (
	"encoding/json"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
	f "github.com/tradebird-ai/tradebird-cli/internal/generated/foundation"
	"os"
)

func (app *App) sessionContextCommand() *cobra.Command {
	root := &cobra.Command{Use: "session-context", Short: "Read authorized session workspaces and messages"}

	{
		var file string
		command := &cobra.Command{Use: "browse-context", Short: "Discover only sessions you participate in. Filter by buying_space_id for related supplier sessions.", Args: cobra.ExactArgs(0), RunE: func(cmd *cobra.Command, args []string) error {
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.SessionContextQuery
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			session, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.SessionContextCatalogue](session.foundation.BrowseSessionContext(cmd.Context(), &f.BrowseSessionContextParams{}, body))
			if e != nil {
				return e
			}
			return app.result(v, "Session context received.")
		}}
		command.Flags().StringVar(&file, "file", "", "JSON query file")
		_ = command.MarkFlagRequired("file")
		root.AddCommand(command)
	}

	{
		command := &cobra.Command{Use: "context ID", Short: "Read the role-aware session workspace and permitted parent buying context. Private chats belong only to you.", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			session, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.TradeSessionWorkspace](session.foundation.GetSessionContext(cmd.Context(), id, &f.GetSessionContextParams{}))
			if e != nil {
				return e
			}
			return app.result(v, "Session context received.")
		}}
		root.AddCommand(command)
	}

	{
		var file string
		command := &cobra.Command{Use: "messages ID", Short: "Read permitted session messages and attachments. Shared is the default; private includes only your own advisor history.", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.SessionMessageQuery
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			session, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.SessionMessageCatalogue](session.foundation.ReadSessionContextMessages(cmd.Context(), id, &f.ReadSessionContextMessagesParams{}, body))
			if e != nil {
				return e
			}
			return app.result(v, "Session context received.")
		}}
		command.Flags().StringVar(&file, "file", "", "JSON query file")
		_ = command.MarkFlagRequired("file")
		root.AddCommand(command)
	}
	return root
}
