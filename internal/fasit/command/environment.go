package command

import (
	"context"

	"github.com/nais/naistrix"
	"github.com/nais/narcos/internal/fasit/command/flag"
)

func environmentCmd(flags *flag.Fasit) *naistrix.Command {
	return &naistrix.Command{
		Name:    "environment",
		Aliases: []string{"environments", "env", "envs"},
		Title:   "Inspect Fasit environments.",
		SubCommands: []*naistrix.Command{
			environmentList(flags),
		},
	}
}

type environmentRow struct {
	Tenant       string `heading:"Tenant"`
	Name         string `heading:"Name"`
	Kind         string `heading:"Kind"`
	Reconcile    bool   `heading:"Reconcile"`
	GCPProjectID string `heading:"GCP project"`
	ID           string `heading:"ID" hidden:"true"`
	Labels       string `heading:"Labels" hidden:"true"`
}

func environmentList(parentFlags *flag.Fasit) *naistrix.Command {
	flags := &flag.EnvironmentList{Fasit: parentFlags}
	return &naistrix.Command{
		Name:  "list",
		Title: "List Fasit environments.",
		Flags: flags,
		RunFunc: func(ctx context.Context, _ *naistrix.Arguments, out *naistrix.OutputWriter) error {
			if err := validateLabels(flags.Labels); err != nil {
				return err
			}
			client, err := newClient(parentFlags)
			if err != nil {
				return err
			}
			envs, err := client.ListEnvironments(ctx, flags.Labels)
			if err != nil {
				return err
			}

			rows := make([]environmentRow, 0, len(envs))
			for _, e := range envs {
				rows = append(rows, environmentRow{
					Tenant:       e.Tenant,
					Name:         e.Name,
					Kind:         e.Kind,
					Reconcile:    e.Reconcile,
					GCPProjectID: derefString(e.GCPProjectID),
					ID:           e.ID,
					Labels:       formatLabels(e.Labels),
				})
			}
			return renderResult(parentFlags, out, envs, rows)
		},
	}
}
