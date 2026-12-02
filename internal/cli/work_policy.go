package cli

import (
	"github.com/spf13/cobra"
	w "github.com/tradebird-ai/tradebird-cli/internal/generated/work"
	"os"
)

func (app *App) workPolicyCommand() *cobra.Command {
	root := &cobra.Command{Use: "policy", Short: "Manage company execution and file-storage policy"}
	root.AddCommand(&cobra.Command{Use: "get", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[w.WorkspacePolicy](s.work.GetWorkspacePolicy(cmd.Context()))
		if e != nil {
			return e
		}
		return app.result(v, pretty(v))
	}})
	var file string
	set := &cobra.Command{Use: "set", Short: "Replace administrator policy from JSON; does not provision compute", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		input, e := os.Open(file)
		if e != nil {
			return e
		}
		defer input.Close()
		body, e := readConnectionJSON[w.WorkspacePolicy](input)
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[w.WorkspacePolicy](s.work.SetWorkspacePolicy(cmd.Context(), body))
		if e != nil {
			return e
		}
		return app.result(v, "Company execution policy saved.")
	}}
	set.Flags().StringVar(&file, "file", "", "Policy JSON file")
	_ = set.MarkFlagRequired("file")
	root.AddCommand(set)
	return root
}
