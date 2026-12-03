package command

import (
	"context"
	"os"

	"github.com/nais/naistrix"
	"github.com/nais/narcos/internal/fasit"
	"github.com/nais/narcos/internal/fasit/command/flag"
)

func authCmd(flags *flag.Fasit) *naistrix.Command {
	return &naistrix.Command{
		Name:  "auth",
		Title: "Manage Zitadel authentication for the Fasit API.",
		SubCommands: []*naistrix.Command{
			authLogin(flags),
			authLogout(),
			authStatus(flags),
			authPrintAccessToken(flags),
		},
	}
}

func authLogin(flags *flag.Fasit) *naistrix.Command {
	return &naistrix.Command{
		Name:  "login",
		Title: "Authenticate with Zitadel for Fasit API access.",
		RunFunc: func(ctx context.Context, _ *naistrix.Arguments, out *naistrix.OutputWriter) error {
			if flags.NonInteractive {
				return naistrix.Errorf("Cannot run interactive browser login with --non-interactive.")
			}
			authenticator, err := fasit.NewAuthenticator()
			if err != nil {
				return err
			}
			out.Infoln("Opening browser for Fasit Zitadel login...")
			tok, err := authenticator.Login(ctx)
			if err != nil {
				return err
			}
			out.Successf("Authenticated with Fasit (expires %s).\n", formatTime(tok.ExpiresAt))
			return nil
		},
	}
}

func authLogout() *naistrix.Command {
	return &naistrix.Command{
		Name:  "logout",
		Title: "Remove stored Fasit credentials.",
		RunFunc: func(_ context.Context, _ *naistrix.Arguments, out *naistrix.OutputWriter) error {
			authenticator, err := fasit.NewAuthenticator()
			if err != nil {
				return err
			}
			if err := authenticator.Logout(); err != nil {
				return err
			}
			out.Successln("Logged out of Fasit.")
			return nil
		},
	}
}

type authStatusRow struct {
	Authenticated   bool   `heading:"Authenticated" json:"authenticated"`
	Issuer          string `heading:"Issuer" json:"issuer"`
	Actor           string `heading:"Actor" json:"actor,omitempty"`
	ExpiresAt       string `heading:"Expires" json:"expires_at,omitempty"`
	Expired         bool   `heading:"Expired" json:"expired"`
	HasRefreshToken bool   `heading:"Refresh token" json:"has_refresh_token"`
}

func authStatus(flags *flag.Fasit) *naistrix.Command {
	return &naistrix.Command{
		Name:  "status",
		Title: "Show current Fasit authentication state.",
		RunFunc: func(_ context.Context, _ *naistrix.Arguments, out *naistrix.OutputWriter) error {
			authenticator, err := fasit.NewAuthenticator()
			if err != nil {
				return err
			}
			st, err := authenticator.Status()
			if err != nil {
				return err
			}
			row := authStatusRow{
				Authenticated:   st.Authenticated,
				Issuer:          st.Issuer,
				Actor:           st.Actor,
				ExpiresAt:       formatTime(st.ExpiresAt),
				Expired:         st.Expired,
				HasRefreshToken: st.HasRefreshToken,
			}
			return renderResult(flags, out, row, []authStatusRow{row})
		},
	}
}

func authPrintAccessToken(flags *flag.Fasit) *naistrix.Command {
	return &naistrix.Command{
		Name:  "print-access-token",
		Title: "Print the current Zitadel access token for Fasit.",
		RunFunc: func(ctx context.Context, _ *naistrix.Arguments, out *naistrix.OutputWriter) error {
			authenticator, err := fasit.NewAuthenticator()
			if err != nil {
				return err
			}
			token, err := authenticator.AccessToken(ctx, !flags.NonInteractive, false, os.Stderr)
			if err != nil {
				return err
			}
			out.Println(token)
			return nil
		},
	}
}
