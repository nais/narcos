package flag

import (
	"context"
	"fmt"

	"github.com/nais/naistrix"
	"github.com/nais/narcos/internal/fasit"
)

type Output string

const (
	OutputTable Output = "table"
	OutputJSON  Output = "json"
)

var _ naistrix.FlagAutoCompleter = (*Output)(nil)

func (o *Output) AutoComplete(context.Context, *naistrix.Arguments, string, any) ([]string, string) {
	return []string{string(OutputTable), string(OutputJSON)}, "Choose output format."
}

func (o Output) Validate() error {
	switch o {
	case OutputTable, OutputJSON:
		return nil
	default:
		return fmt.Errorf("invalid output format %q: must be %q or %q", o, OutputTable, OutputJSON)
	}
}

type Fasit struct {
	*naistrix.GlobalFlags
	Output Output `name:"output" short:"o" usage:"Output |format| (table or json)."`
	APIURL string `name:"api-url" usage:"Fasit API base |URL|."`
}

type FeatureName string

var _ naistrix.FlagAutoCompleter = (*FeatureName)(nil)

func (f *FeatureName) AutoComplete(ctx context.Context, _ *naistrix.Arguments, _ string, flags any) ([]string, string) {
	apiURL := fasit.DefaultAPIURL
	if fl, ok := flags.(*AssignmentList); ok && fl.APIURL != "" {
		apiURL = fl.APIURL
	}
	names, err := fasit.ListFeatureNames(ctx, apiURL)
	if err != nil {
		return nil, "Unable to list features (run 'narc fasit auth login' first)."
	}
	return names, "Choose a feature."
}

type EnvironmentList struct {
	*Fasit
	Labels []string `name:"label" short:"l" usage:"Filter by |key=value| label. Can be repeated."`
}

type FeatureEnvironments struct {
	*Fasit
	Labels []string `name:"label" short:"l" usage:"Filter by |key=value| label. Can be repeated."`
}

type AssignmentList struct {
	*Fasit
	Feature FeatureName `name:"feature" short:"f" usage:"Filter assignments by |feature| name."`
}
