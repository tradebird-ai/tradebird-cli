package cli

import (
	"slices"
	"strings"

	"github.com/spf13/cobra"
)

func (app *App) assistantConversationsCommand() *cobra.Command {
	group := &cobra.Command{Use: "assistant-conversations", Short: "Ask Tradebird and read your saved conversations"}
	actions := map[string]string{
		"ask-tradebird":                        "ask",
		"list-assistant-conversations":         "list",
		"get-assistant-conversation":           "get",
		"list-assistant-conversation-messages": "messages",
		"create-assistant-conversation":        "create",
		"update-assistant-conversation":        "update",
		"archive-assistant-conversation":       "archive",
		"restore-assistant-conversation":       "restore",
		"delete-assistant-conversation":        "delete",
	}
	source := app.accessOperationsCommand()
	for _, command := range slices.Clone(source.Commands()) {
		name := command.Name()
		action, ok := actions[name]
		if !ok {
			continue
		}
		source.RemoveCommand(command)
		command.Use = action + strings.TrimPrefix(command.Use, name)
		command.Example = strings.ReplaceAll(command.Example, "operations access "+name, "assistant-conversations "+action)
		group.AddCommand(command)
	}
	return group
}
