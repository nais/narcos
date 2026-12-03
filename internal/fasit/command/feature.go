package command

import (
	"context"

	"github.com/nais/naistrix"
	"github.com/nais/narcos/internal/fasit/command/flag"
)

func featureCmd(flags *flag.Fasit) *naistrix.Command {
	return &naistrix.Command{
		Name:    "feature",
		Aliases: []string{"features"},
		Title:   "Inspect Fasit features.",
		SubCommands: []*naistrix.Command{
			featureList(flags),
			featureGet(flags),
			featureVersions(flags),
			featureAssignments(flags),
			featureEnvironments(flags),
		},
	}
}

type featureRow struct {
	Name              string `heading:"Name"`
	LatestVersion     string `heading:"Latest version"`
	ActiveAssignments int32  `heading:"Assignments"`
	Description       string `heading:"Description"`
	Source            string `heading:"Source" hidden:"true"`
}

func featureList(flags *flag.Fasit) *naistrix.Command {
	return &naistrix.Command{
		Name:  "list",
		Title: "List Fasit features.",
		RunFunc: func(ctx context.Context, _ *naistrix.Arguments, out *naistrix.OutputWriter) error {
			client, err := newClient(flags)
			if err != nil {
				return err
			}
			features, err := client.ListFeatures(ctx)
			if err != nil {
				return err
			}
			rows := make([]featureRow, 0, len(features))
			for _, f := range features {
				rows = append(rows, featureRow{
					Name:              f.Name,
					LatestVersion:     derefString(f.LatestVersion),
					ActiveAssignments: f.ActiveAssignments,
					Description:       f.Description,
					Source:            f.Source,
				})
			}
			return renderResult(flags, out, features, rows)
		},
	}
}

func featureGet(flags *flag.Fasit) *naistrix.Command {
	return &naistrix.Command{
		Name:             "get",
		Title:            "Get a single Fasit feature.",
		Args:             []naistrix.Argument{{Name: "feature"}},
		AutoCompleteFunc: completeFeature(flags),
		RunFunc: func(ctx context.Context, args *naistrix.Arguments, out *naistrix.OutputWriter) error {
			client, err := newClient(flags)
			if err != nil {
				return err
			}
			f, err := client.GetFeature(ctx, args.Get("feature"))
			if err != nil {
				return err
			}
			row := featureRow{
				Name:              f.Name,
				LatestVersion:     derefString(f.LatestVersion),
				ActiveAssignments: f.ActiveAssignments,
				Description:       f.Description,
				Source:            f.Source,
			}
			return renderResult(flags, out, f, []featureRow{row})
		},
	}
}

type featureVersionRow struct {
	Version      string `heading:"Version"`
	LastAssigned string `heading:"Last assigned"`
	Chart        string `heading:"Chart"`
	Description  string `heading:"Description" hidden:"true"`
	Source       string `heading:"Source" hidden:"true"`
}

func featureVersions(flags *flag.Fasit) *naistrix.Command {
	return &naistrix.Command{
		Name:             "versions",
		Title:            "List available versions for a Fasit feature.",
		Args:             []naistrix.Argument{{Name: "feature"}},
		AutoCompleteFunc: completeFeature(flags),
		RunFunc: func(ctx context.Context, args *naistrix.Arguments, out *naistrix.OutputWriter) error {
			client, err := newClient(flags)
			if err != nil {
				return err
			}
			versions, err := client.ListFeatureVersions(ctx, args.Get("feature"))
			if err != nil {
				return err
			}
			rows := make([]featureVersionRow, 0, len(versions))
			for _, v := range versions {
				var lastAssigned string
				if v.LastAssigned != nil {
					lastAssigned = formatTime(*v.LastAssigned)
				}
				rows = append(rows, featureVersionRow{
					Version:      v.Version,
					LastAssigned: lastAssigned,
					Chart:        v.Chart,
					Description:  v.Description,
					Source:       v.Source,
				})
			}
			return renderResult(flags, out, versions, rows)
		},
	}
}

func featureAssignments(flags *flag.Fasit) *naistrix.Command {
	return &naistrix.Command{
		Name:             "assignments",
		Title:            "List active assignments for a Fasit feature.",
		Args:             []naistrix.Argument{{Name: "feature"}},
		AutoCompleteFunc: completeFeature(flags),
		RunFunc: func(ctx context.Context, args *naistrix.Arguments, out *naistrix.OutputWriter) error {
			client, err := newClient(flags)
			if err != nil {
				return err
			}
			assignments, err := client.ListFeatureAssignments(ctx, args.Get("feature"))
			if err != nil {
				return err
			}
			return renderResult(flags, out, assignments, assignmentRows(assignments))
		},
	}
}

type featureEnvironmentRow struct {
	Tenant       string `heading:"Tenant"`
	Environment  string `heading:"Environment"`
	Version      string `heading:"Version"`
	Rollout      string `heading:"Rollout"`
	Decision     string `heading:"Decision"`
	Message      string `heading:"Message" hidden:"true"`
	AssignmentID string `heading:"Assignment ID" hidden:"true"`
}

func featureEnvironments(parentFlags *flag.Fasit) *naistrix.Command {
	flags := &flag.FeatureEnvironments{Fasit: parentFlags}
	return &naistrix.Command{
		Name:             "environments",
		Aliases:          []string{"envs"},
		Title:            "List assigned environments and rollout/decision status for a feature.",
		Flags:            flags,
		Args:             []naistrix.Argument{{Name: "feature"}},
		AutoCompleteFunc: completeFeature(parentFlags),
		RunFunc: func(ctx context.Context, args *naistrix.Arguments, out *naistrix.OutputWriter) error {
			if err := validateLabels(flags.Labels); err != nil {
				return err
			}
			client, err := newClient(parentFlags)
			if err != nil {
				return err
			}
			statuses, err := client.ListFeatureEnvironments(ctx, args.Get("feature"), flags.Labels)
			if err != nil {
				return err
			}
			rows := make([]featureEnvironmentRow, 0, len(statuses))
			for _, s := range statuses {
				row := featureEnvironmentRow{
					Tenant:       s.Environment.Tenant,
					Environment:  s.Environment.Name,
					Version:      s.Version,
					AssignmentID: s.AssignmentID,
				}
				if s.Rollout != nil {
					row.Rollout = s.Rollout.Status
				}
				if s.Decision != nil {
					row.Decision = s.Decision.Action
					row.Message = s.Decision.Message
				}
				rows = append(rows, row)
			}
			return renderResult(parentFlags, out, statuses, rows)
		},
	}
}
