package cli

import (
	"fmt"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
	f "github.com/tradebird-ai/tradebird-cli/internal/generated/foundation"
	"os"
)

func (app *App) mailboxesCommand() *cobra.Command {
	root := &cobra.Command{Use: "mailboxes", Short: "Prepare native reply drafts; people review and send"}
	root.AddCommand(&cobra.Command{Use: "list", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[f.MailboxActivationList](s.foundation.ListMailboxActivations(cmd.Context(), &f.ListMailboxActivationsParams{}))
		if e != nil {
			return e
		}
		return app.result(v, fmt.Sprintf("%d mailboxes. Use --json for details.", len(v.Data)))
	}})
	for _, kind := range []string{"get", "inquiries", "target"} {
		var target string
		cmd := &cobra.Command{Use: kind + " ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			switch kind {
			case "get":
				v, e := decode[f.MailboxActivation](s.foundation.GetMailboxActivation(cmd.Context(), id, &f.GetMailboxActivationParams{}))
				if e != nil {
					return e
				}
				return app.result(v, v.Target+" · "+string(v.State))
			case "target":
				v, e := decode[f.MailboxTarget](s.foundation.GetMailboxTarget(cmd.Context(), id, &f.GetMailboxTargetParams{Target: &target}))
				if e != nil {
					return e
				}
				return app.result(v, v.Address)
			default:
				v, e := decode[f.MailboxInquiryList](s.foundation.ListMailboxInquiries(cmd.Context(), id, &f.ListMailboxInquiriesParams{}))
				if e != nil {
					return e
				}
				return app.result(v, fmt.Sprintf("%d inquiries. Use --json for details.", len(v.Data)))
			}
		}}
		if kind == "target" {
			cmd.Short = "Verify a connection's actual mailbox, including an authorized Outlook shared mailbox"
			cmd.Flags().StringVar(&target, "address", "", "Optional exact mailbox address")
		}
		root.AddCommand(cmd)
	}
	for _, kind := range []string{"activate", "change", "change-inquiry"} {
		var file, key string
		cmd := &cobra.Command{Use: kind + " ID", Args: cobra.ExactArgs(1), Short: "Apply reviewed JSON configuration using a stable request key", RunE: func(cmd *cobra.Command, args []string) error {
			id := uuid.Nil
			if kind != "activate" {
				var e error
				id, e = uuid.Parse(args[0])
				if e != nil {
					return e
				}
			}
			input, e := os.Open(file)
			if e != nil {
				return e
			}
			defer input.Close()
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			switch kind {
			case "activate":
				body, e := readConnectionJSON[f.MailboxActivationInput](input)
				if e != nil {
					return e
				}
				v, e := decode[f.MailboxActivation](s.foundation.ActivateMailbox(cmd.Context(), &f.ActivateMailboxParams{IdempotencyKey: key}, body))
				if e != nil {
					return e
				}
				return app.result(v, "Draft preparation activated. Sending remains manual.")
			case "change":
				body, e := readConnectionJSON[f.MailboxActivationChange](input)
				if e != nil {
					return e
				}
				v, e := decode[f.MailboxActivation](s.foundation.ChangeMailboxActivation(cmd.Context(), id, &f.ChangeMailboxActivationParams{IdempotencyKey: key}, body))
				if e != nil {
					return e
				}
				return app.result(v, "Mailbox settings updated.")
			default:
				body, e := readConnectionJSON[f.MailboxInquiryChange](input)
				if e != nil {
					return e
				}
				v, e := decode[f.MailboxInquiryList](s.foundation.ChangeMailboxInquiry(cmd.Context(), id, &f.ChangeMailboxInquiryParams{IdempotencyKey: key}, body))
				if e != nil {
					return e
				}
				return app.result(v, "Inquiry updated.")
			}
		}}
		if kind == "activate" {
			cmd.Use = "activate"
			cmd.Args = cobra.NoArgs
		}
		cmd.Flags().StringVar(&file, "file", "", "Configuration JSON file")
		cmd.Flags().StringVar(&key, "request-key", "", "Stable request key for retries")
		_ = cmd.MarkFlagRequired("file")
		_ = cmd.MarkFlagRequired("request-key")
		root.AddCommand(cmd)
	}
	return root
}
