package cli

import (
	"encoding/json"
"fmt"
"io"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
	f "github.com/tradebird-ai/tradebird-cli/internal/generated/business"
	"os"
)

func (app *App) businessCommand() *cobra.Command {
	root := &cobra.Command{Use: "replies", Short: "Manage replies through authorized Tradebird operations"}
	{
		var file string
		command := &cobra.Command{Use: "prepare ", Args: cobra.ExactArgs(0), RunE: func(cmd *cobra.Command, args []string) error {
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.PrepareReply
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.ReplyProposal](s.business.PrepareReply(cmd.Context(), body))
			if e != nil {
				return e
			}
			return app.result(v, "Request completed. Use --json for the complete result.")
		}}
		command.Flags().StringVar(&file, "file", "", "JSON request file")
		_ = command.MarkFlagRequired("file")
		root.AddCommand(command)
	}
	{
		command := &cobra.Command{Use: "get ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.ReplyProposal](s.business.GetReply(cmd.Context(), id))
			if e != nil {
				return e
			}
			return app.result(v, "Request completed. Use --json for the complete result.")
		}}
		root.AddCommand(command)
	}
	{
		var file string
		command := &cobra.Command{Use: "decide ID", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			id, e := uuid.Parse(args[0])
			if e != nil {
				return e
			}
			raw, e := os.ReadFile(file)
			if e != nil {
				return e
			}
			var body f.ReplyDecision
			if e = json.Unmarshal(raw, &body); e != nil {
				return e
			}
			s, e := app.connect(cmd.Context())
			if e != nil {
				return e
			}
			v, e := decode[f.ReplyProposal](s.business.DecideReply(cmd.Context(), id, body))
			if e != nil {
				return e
			}
			return app.result(v, "Request completed. Use --json for the complete result.")
		}}
		command.Flags().StringVar(&file, "file", "", "JSON request file")
		_ = command.MarkFlagRequired("file")
		root.AddCommand(command)
	}

 {
 var output string
 command:= &cobra.Command{Use:"download-attachment SESSION_ID ATTACHMENT_ID",Short:"Download a shared attachment to a new file",Args:cobra.ExactArgs(2),RunE:func(cmd *cobra.Command,args []string)error{
 id,e:=uuid.Parse(args[0]);if e!=nil{return e};attachment,e:=uuid.Parse(args[1]);if e!=nil{return e}
 s,e:=app.connect(cmd.Context());if e!=nil{return e}
 response,e:=s.business.DownloadSharedAttachment(cmd.Context(),id,attachment);if e!=nil{return e};defer response.Body.Close()
 if response.StatusCode!=200{return fmt.Errorf("download failed: HTTP %d",response.StatusCode)}
 file,e:=os.OpenFile(output,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600);if e!=nil{return e}
 _,copyError:=io.Copy(file,response.Body);closeError:=file.Close();if copyError!=nil{return copyError};if closeError!=nil{return closeError}
 return app.result(struct{Path string `json:"path"`}{output},"File downloaded.")
 }}
 command.Flags().StringVar(&output,"output","","New file (never overwrites)");_ = command.MarkFlagRequired("output");root.AddCommand(command)
 }
 return root
}
