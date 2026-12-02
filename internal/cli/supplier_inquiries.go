package cli

import (
	"fmt"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
	a "github.com/tradebird-ai/tradebird-cli/internal/generated/access"
)

func (app *App) companiesCommand() *cobra.Command {
	root := &cobra.Command{Use: "companies", Short: "List or create companies with an account-authorized connection"}
	root.AddCommand(&cobra.Command{Use: "list", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		s, e := app.connectMode(cmd.Context(), true)
		if e != nil {
			return e
		}
		v, e := decode[a.AccountCompanyList](s.access.ListAccountCompanies(cmd.Context()))
		if e != nil {
			return e
		}
		return app.result(v, fmt.Sprintf("%d companies. Use --json for company identifiers.", len(v.Data)))
	}})
	var key string
	create := &cobra.Command{Use: "create NAME", Short: "Create an ordinary company; does not send an inquiry", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		s, e := app.connectMode(cmd.Context(), true)
		if e != nil {
			return e
		}
		v, e := decode[a.AccountCompany](s.access.CreateAccountCompany(cmd.Context(), a.AccountCompanyCreate{Name: args[0], RequestKey: key}))
		if e != nil {
			return e
		}
		return app.result(v, "Company created. Connect with company-scoped permission to send inquiries.")
	}}
	create.Flags().StringVar(&key, "request-key", "", "Stable request key; reuse on retries")
	_ = create.MarkFlagRequired("request-key")
	root.AddCommand(create)
	root.AddCommand(&cobra.Command{Use: "disconnect", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		s, e := app.connectMode(cmd.Context(), true)
		if e != nil {
			return e
		}
		v, e := decode[a.AccountDisconnected](s.access.DisconnectAccountConnection(cmd.Context()))
		if e != nil {
			return e
		}
		return app.result(v, "Account connection disconnected.")
	}})
	return root
}
func (app *App) supplierInquiriesCommand() *cobra.Command {
	root := &cobra.Command{Use: "supplier-inquiries", Short: "Ask published supplier agents and continue saved inquiries"}
	var askKey, replyKey string
	ask := &cobra.Command{Use: "ask COMPANY_SLUG MESSAGE", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[a.SupplierInquiry](s.access.AskSupplier(cmd.Context(), a.SupplierInquiryInput{CompanySlug: args[0], Message: args[1], RequestKey: askKey}))
		if e != nil {
			return e
		}
		return app.result(v, fmt.Sprintf("Inquiry %s: %s. Use --json for answers and continuation.", v.Id, v.Progress))
	}}
	ask.Flags().StringVar(&askKey, "request-key", "", "Stable request key; reuse on retries")
	_ = ask.MarkFlagRequired("request-key")
	root.AddCommand(ask)
	root.AddCommand(&cobra.Command{Use: "get ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[a.SupplierInquiry](s.access.GetSupplierInquiry(cmd.Context(), id))
		if e != nil {
			return e
		}
		return app.result(v, fmt.Sprintf("Inquiry %s: %s. Use --json for messages.", v.Id, v.Progress))
	}})
	reply := &cobra.Command{Use: "reply ID MESSAGE", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
		id, e := uuid.Parse(args[0])
		if e != nil {
			return e
		}
		s, e := app.connect(cmd.Context())
		if e != nil {
			return e
		}
		v, e := decode[a.SupplierInquiry](s.access.ReplyToSupplierInquiry(cmd.Context(), id, a.SupplierInquiryReply{Message: args[1], RequestKey: replyKey}))
		if e != nil {
			return e
		}
		return app.result(v, "Reply saved in the same inquiry.")
	}}
	reply.Flags().StringVar(&replyKey, "request-key", "", "Stable request key; reuse on retries")
	_ = reply.MarkFlagRequired("request-key")
	root.AddCommand(reply)
	return root
}
