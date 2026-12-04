package command

import (
	"context"
	"strings"

	"github.com/nais/naistrix"
	"github.com/nais/narcos/internal/fasit/command/flag"
)

func tenantCmd(flags *flag.Fasit) *naistrix.Command {
	return &naistrix.Command{
		Name:    "tenant",
		Aliases: []string{"tenants"},
		Title:   "Inspect Fasit tenants.",
		SubCommands: []*naistrix.Command{
			tenantList(flags),
		},
	}
}

type tenantRow struct {
	Name         string `heading:"Name"`
	Environments string `heading:"Environments"`
	ID           string `heading:"ID" hidden:"true"`
}

func tenantList(flags *flag.Fasit) *naistrix.Command {
	return &naistrix.Command{
		Name:  "list",
		Title: "List Fasit tenants.",
		RunFunc: func(ctx context.Context, _ *naistrix.Arguments, out *naistrix.OutputWriter) error {
			client, err := newClient(flags)
			if err != nil {
				return err
			}
			tenants, err := client.ListTenants(ctx)
			if err != nil {
				return err
			}

			rows := make([]tenantRow, 0, len(tenants))
			for _, t := range tenants {
				envNames := make([]string, 0, len(t.Environments))
				for _, e := range t.Environments {
					envNames = append(envNames, e.Name)
				}
				rows = append(rows, tenantRow{
					Name:         t.Name,
					Environments: strings.Join(envNames, ", "),
					ID:           t.ID,
				})
			}
			return renderResult(flags, out, tenants, rows)
		},
	}
}
