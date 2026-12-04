package command

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/nais/naistrix"
	"github.com/nais/naistrix/output"
	"github.com/nais/narcos/internal/fasit"
	"github.com/nais/narcos/internal/fasit/command/flag"
)

func Fasit(globalFlags *naistrix.GlobalFlags) *naistrix.Command {
	fasitFlags := &flag.Fasit{
		GlobalFlags: globalFlags,
		Output:      flag.OutputTable,
		APIURL:      fasit.DefaultAPIURL,
	}
	return &naistrix.Command{
		Name:        "fasit",
		Title:       "Inspect Fasit tenants, environments, features, and assignments.",
		StickyFlags: fasitFlags,
		ValidateFlagsFunc: func(_ context.Context) error {
			return fasitFlags.Output.Validate()
		},
		SubCommands: []*naistrix.Command{
			authCmd(fasitFlags),
			tenantCmd(fasitFlags),
			environmentCmd(fasitFlags),
			featureCmd(fasitFlags),
			assignmentCmd(fasitFlags),
		},
	}
}

func newClient(flags *flag.Fasit) (*fasit.Client, error) {
	authenticator, err := fasit.NewAuthenticator()
	if err != nil {
		return nil, err
	}
	interactive := !flags.NonInteractive
	return fasit.NewClient(flags.APIURL, func(ctx context.Context, forceRefresh bool) (string, error) {
		return authenticator.AccessToken(ctx, interactive, forceRefresh, os.Stderr)
	}), nil
}

func completeFeature(flags *flag.Fasit) naistrix.AutoCompleteFunc {
	return func(ctx context.Context, args *naistrix.Arguments, _ string) ([]string, string) {
		if args.Len() >= 1 {
			return nil, ""
		}
		names, err := fasit.ListFeatureNames(ctx, flags.APIURL)
		if err != nil {
			return nil, "Unable to list features (run 'narc fasit auth login' first)."
		}
		return names, "Choose a feature."
	}
}

func completeAssignmentID(flags *flag.Fasit) naistrix.AutoCompleteFunc {
	return func(ctx context.Context, args *naistrix.Arguments, _ string) ([]string, string) {
		if args.Len() >= 1 {
			return nil, ""
		}
		ids, err := fasit.ListAssignmentIDs(ctx, flags.APIURL)
		if err != nil {
			return nil, "Unable to list assignments (run 'narc fasit auth login' first)."
		}
		return ids, "Choose an assignment ID."
	}
}

func renderResult(flags *flag.Fasit, out *naistrix.OutputWriter, jsonData any, tableData any) error {
	if flags.Output == flag.OutputJSON {
		return out.JSON(output.JSONWithPrettyOutput()).Render(jsonData)
	}
	opts := make([]output.TableOptionFunc, 0)
	if flags.IsVerbose() {
		opts = append(opts, output.TableWithShowHiddenColumns())
	}
	return out.Table(opts...).Render(tableData)
}

func validateLabels(raw []string) error {
	for _, entry := range raw {
		k, _, ok := strings.Cut(entry, "=")
		if !ok || k == "" {
			return naistrix.Errorf("Invalid label %q: expected key=value.", entry)
		}
	}
	return nil
}

func formatLabels(labels map[string]string) string {
	if len(labels) == 0 {
		return "{}"
	}
	keys := make([]string, 0, len(labels))
	for k := range labels {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%s", k, labels[k]))
	}
	return strings.Join(parts, ", ")
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
