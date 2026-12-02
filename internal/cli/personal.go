package cli

import (
	"encoding/json"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
	f "github.com/tradebird-ai/tradebird-cli/internal/generated/foundation"
	"os"
)

func (app *App) personalCommand() *cobra.Command {
	root := &cobra.Command{Use: "personal", Short: "Manage your preferences and private task scratchpads"}

	{
		command := &cobra.Command{Use: "get", Args: cobra.ExactArgs(0), RunE: func(cmd *cobra.Command, args []string) error {
			session, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.PersonalPreferences](session.foundation.GetPersonalPreferences(cmd.Context(), &f.GetPersonalPreferencesParams{}))
			if e != nil {
				return e
			}
			return app.result(v, "Private state received.")
		}}
		root.AddCommand(command)
	}

	{
		var file string
		var key string
		command := &cobra.Command{Use: "save", Args: cobra.ExactArgs(0), RunE: func(cmd *cobra.Command, args []string) error {
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.PersonalPreferences
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			session, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.PersonalPreferences](session.foundation.SavePersonalPreferences(cmd.Context(), &f.SavePersonalPreferencesParams{IdempotencyKey: key}, body))
			if e != nil {
				return e
			}
			return app.result(v, "Private state received.")
		}}
		command.Flags().StringVar(&file, "file", "", "JSON configuration file")
		_ = command.MarkFlagRequired("file")
		command.Flags().StringVar(&key, "request-key", "", "Stable request key; reuse after connection failures")
		_ = command.MarkFlagRequired("request-key")
		root.AddCommand(command)
	}

	{
		command := &cobra.Command{Use: "scratchpad ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			session, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.WorkScratchpad](session.foundation.GetWorkScratchpad(cmd.Context(), id, &f.GetWorkScratchpadParams{}))
			if e != nil {
				return e
			}
			return app.result(v, "Private state received.")
		}}
		root.AddCommand(command)
	}

	{
		var file string
		var key string
		command := &cobra.Command{Use: "update-scratchpad ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.WorkScratchpadUpdate
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			session, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.WorkScratchpad](session.foundation.UpdateWorkScratchpad(cmd.Context(), id, &f.UpdateWorkScratchpadParams{IdempotencyKey: key}, body))
			if e != nil {
				return e
			}
			return app.result(v, "Private state received.")
		}}
		command.Flags().StringVar(&file, "file", "", "JSON configuration file")
		_ = command.MarkFlagRequired("file")
		command.Flags().StringVar(&key, "request-key", "", "Stable request key; reuse after connection failures")
		_ = command.MarkFlagRequired("request-key")
		root.AddCommand(command)
	}
	return root
}
