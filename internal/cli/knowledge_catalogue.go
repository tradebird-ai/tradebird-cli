package cli

import (
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
	f "github.com/tradebird-ai/tradebird-cli/internal/generated/foundation"
	"os"
)

func (app *App) addKnowledgeCatalogueCommands(root *cobra.Command) {
	root.AddCommand(&cobra.Command{Use: "get ID", Args: cobra.ExactArgs(1), Short: "Read knowledge metadata", RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[f.Knowledge](s.foundation.GetKnowledgeItem(cmd.Context(), id, &f.GetKnowledgeItemParams{}))
		if e != nil {
			return e
		}
		return app.result(v, fmt.Sprint(v.Title))
	}})
	{
		var file, key string
		_ = key
		command := &cobra.Command{Use: "browse", Args: cobra.ExactArgs(0), Short: "Browse knowledge using typed JSON", RunE: func(cmd *cobra.Command, args []string) error {
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.KnowledgeQuery
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.KnowledgeCatalogue](s.foundation.BrowseKnowledge(cmd.Context(), &f.BrowseKnowledgeParams{}, body))
			if e != nil {
				return e
			}
			return app.result(v, "Knowledge result received.")
		}}
		command.Flags().StringVar(&file, "file", "", "JSON input file")
		_ = command.MarkFlagRequired("file")
		root.AddCommand(command)
	}
	{
		var file, key string
		_ = key
		command := &cobra.Command{Use: "create", Args: cobra.ExactArgs(0), Short: "Create knowledge using typed JSON", RunE: func(cmd *cobra.Command, args []string) error {
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.CreateKnowledgeRequest
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.Knowledge](s.foundation.CreateKnowledgeItem(cmd.Context(), &f.CreateKnowledgeItemParams{IdempotencyKey: key}, body))
			if e != nil {
				return e
			}
			return app.result(v, "Knowledge result received.")
		}}
		command.Flags().StringVar(&file, "file", "", "JSON input file")
		_ = command.MarkFlagRequired("file")
		command.Flags().StringVar(&key, "request-key", "", "Stable effect identity; reuse after connection failures")
		_ = command.MarkFlagRequired("request-key")
		root.AddCommand(command)
	}
	{
		var file, key string
		_ = key
		command := &cobra.Command{Use: "update ID", Args: cobra.ExactArgs(1), Short: "Update knowledge using typed JSON", RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.UpdateKnowledgeRequest
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.Knowledge](s.foundation.UpdateKnowledgeItem(cmd.Context(), id, &f.UpdateKnowledgeItemParams{IdempotencyKey: key}, body))
			if e != nil {
				return e
			}
			return app.result(v, "Knowledge result received.")
		}}
		command.Flags().StringVar(&file, "file", "", "JSON input file")
		_ = command.MarkFlagRequired("file")
		command.Flags().StringVar(&key, "request-key", "", "Stable effect identity; reuse after connection failures")
		_ = command.MarkFlagRequired("request-key")
		root.AddCommand(command)
	}
	{
		var file, key string
		_ = key
		command := &cobra.Command{Use: "replace ID", Args: cobra.ExactArgs(1), Short: "Replace knowledge using typed JSON", RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.ReplaceKnowledgeContent
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.KnowledgeChange](s.foundation.ReplaceKnowledgeContent(cmd.Context(), id, &f.ReplaceKnowledgeContentParams{IdempotencyKey: key}, body))
			if e != nil {
				return e
			}
			return app.result(v, "Knowledge result received.")
		}}
		command.Flags().StringVar(&file, "file", "", "JSON input file")
		_ = command.MarkFlagRequired("file")
		command.Flags().StringVar(&key, "request-key", "", "Stable effect identity; reuse after connection failures")
		_ = command.MarkFlagRequired("request-key")
		root.AddCommand(command)
	}
}
