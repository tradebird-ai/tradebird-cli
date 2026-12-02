package cli

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/google/uuid"
	"github.com/spf13/cobra"
	"github.com/tradebird-ai/tradebird-cli/internal/auth"
	a "github.com/tradebird-ai/tradebird-cli/internal/generated/access"
	d "github.com/tradebird-ai/tradebird-cli/internal/generated/discovery"
	network "github.com/tradebird-ai/tradebird-cli/internal/generated/network"
)

// Public discovery sends no credential and needs no company selection.
func (app *App) connectPublic() (*session, error) {
	origin, _, err := app.resolveTarget()
	if err != nil {
		return nil, err
	}
	client, err := d.NewClient(origin, d.WithHTTPClient(auth.HTTPClient()))
	if err != nil {
		return nil, err
	}
	access, err := a.NewClient(origin, a.WithHTTPClient(auth.HTTPClient()))
	if err != nil {
		return nil, err
	}
	networkClient, err := network.NewClient(origin, network.WithHTTPClient(auth.HTTPClient()))
	if err != nil {
		return nil, err
	}
	return &session{network: networkClient, discovery: client, access: access, api: origin}, nil
}

func (app *App) publicFilesCommand() *cobra.Command {
	root := &cobra.Command{Use: "public-files", Short: "Download public marketplace media and sitemap XML without signing in"}
	add := func(use string, count int, fetch func(context.Context, *d.Client, []string) (*http.Response, error)) {
		var output string
		command := &cobra.Command{Use: use, Args: cobra.ExactArgs(count), RunE: func(cmd *cobra.Command, args []string) error {
			s, err := app.connectPublic()
			if err != nil {
				return err
			}
			response, err := fetch(cmd.Context(), s.discovery, args)
			if err != nil {
				return err
			}
			defer response.Body.Close()
			if response.StatusCode == http.StatusFound {
				location := response.Header.Get("Location")
				if location == "" {
					return failure("protocol_error", "Public media redirect has no Location header.", 1)
				}
				return app.result(struct {
					RedirectURL string `json:"redirect_url"`
				}{location}, "Public media location: "+location)
			}
			if response.StatusCode != http.StatusOK {
				_, err := decode[struct{}](response, nil)
				return err
			}
			file, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if err != nil {
				return err
			}
			n, copyErr := io.Copy(file, io.LimitReader(response.Body, (32<<20)+1))
			closeErr := file.Close()
			if copyErr != nil || closeErr != nil || n > 32<<20 {
				_ = os.Remove(output) // This command exclusively created this exact file.
				if copyErr != nil {
					return copyErr
				}
				if closeErr != nil {
					return closeErr
				}
				return fmt.Errorf("public download exceeds the 32 MiB limit")
			}
			return app.result(struct {
				Path string `json:"path"`
			}{output}, "Public file downloaded.")
		}}
		command.Flags().StringVar(&output, "output", "", "New destination file (never overwrites); redirects return their URL without downloading it")
		_ = command.MarkFlagRequired("output")
		root.AddCommand(command)
	}
	add("media ID", 1, func(ctx context.Context, client *d.Client, args []string) (*http.Response, error) {
		id, err := uuid.Parse(args[0])
		if err != nil {
			return nil, err
		}
		return client.GetMarketplaceMedia(ctx, id)
	})
	add("sitemap-index", 0, func(ctx context.Context, client *d.Client, _ []string) (*http.Response, error) {
		return client.GetMarketplaceSitemapIndex(ctx)
	})
	add("sitemap-file NAME", 1, func(ctx context.Context, client *d.Client, args []string) (*http.Response, error) {
		return client.GetMarketplaceSitemapFile(ctx, args[0])
	})
	return root
}
