package command

import (
	"context"

	"github.com/nais/naistrix"
	"github.com/nais/narcos/internal/fasit"
	"github.com/nais/narcos/internal/fasit/command/flag"
)

func assignmentCmd(flags *flag.Fasit) *naistrix.Command {
	return &naistrix.Command{
		Name:    "assignment",
		Aliases: []string{"assignments"},
		Title:   "Inspect Fasit feature assignments.",
		SubCommands: []*naistrix.Command{
			assignmentList(flags),
			assignmentGet(flags),
		},
	}
}

type assignmentRow struct {
	ID          string `heading:"ID"`
	Feature     string `heading:"Feature"`
	Version     string `heading:"Version"`
	Target      string `heading:"Target"`
	Created     string `heading:"Created"`
	Description string `heading:"Description" hidden:"true"`
}

func assignmentRows(assignments []fasit.Assignment) []assignmentRow {
	rows := make([]assignmentRow, 0, len(assignments))
	for _, a := range assignments {
		rows = append(rows, assignmentRow{
			ID:          a.ID,
			Feature:     a.Feature,
			Version:     a.Version,
			Target:      formatLabels(a.Target),
			Created:     formatTime(a.Created),
			Description: derefString(a.Description),
		})
	}
	return rows
}

func assignmentList(parentFlags *flag.Fasit) *naistrix.Command {
	flags := &flag.AssignmentList{Fasit: parentFlags}
	return &naistrix.Command{
		Name:  "list",
		Title: "List active Fasit assignments.",
		Flags: flags,
		RunFunc: func(ctx context.Context, _ *naistrix.Arguments, out *naistrix.OutputWriter) error {
			client, err := newClient(parentFlags)
			if err != nil {
				return err
			}
			assignments, err := client.ListAssignments(ctx, string(flags.Feature))
			if err != nil {
				return err
			}
			return renderResult(parentFlags, out, assignments, assignmentRows(assignments))
		},
	}
}

type assignmentDetailRow struct {
	ID          string `heading:"ID"`
	Feature     string `heading:"Feature"`
	Version     string `heading:"Version"`
	Target      string `heading:"Target"`
	Active      bool   `heading:"Active"`
	State       string `heading:"State"`
	Created     string `heading:"Created"`
	Description string `heading:"Description" hidden:"true"`
}

func assignmentGet(flags *flag.Fasit) *naistrix.Command {
	return &naistrix.Command{
		Name:             "get",
		Title:            "Get a single Fasit assignment and its reconcile state.",
		Args:             []naistrix.Argument{{Name: "id"}},
		AutoCompleteFunc: completeAssignmentID(flags),
		RunFunc: func(ctx context.Context, args *naistrix.Arguments, out *naistrix.OutputWriter) error {
			client, err := newClient(flags)
			if err != nil {
				return err
			}
			detail, err := client.GetAssignment(ctx, args.Get("id"))
			if err != nil {
				return err
			}
			row := assignmentDetailRow{
				ID:          detail.ID,
				Feature:     detail.Feature,
				Version:     detail.Version,
				Target:      formatLabels(detail.Target),
				Active:      detail.Active,
				State:       detail.State,
				Created:     formatTime(detail.Created),
				Description: derefString(detail.Description),
			}
			return renderResult(flags, out, detail, []assignmentDetailRow{row})
		},
	}
}
