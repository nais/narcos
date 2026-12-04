package fasit

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Tenant struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Environments []Environment `json:"environments"`
}

type Environment struct {
	ID           string            `json:"id"`
	Tenant       string            `json:"tenant"`
	Name         string            `json:"name"`
	Kind         string            `json:"kind"`
	Labels       map[string]string `json:"labels"`
	Reconcile    bool              `json:"reconcile"`
	GCPProjectID *string           `json:"gcp_project_id"`
}

type Feature struct {
	Name              string  `json:"name"`
	LatestVersion     *string `json:"latest_version"`
	Description       string  `json:"description"`
	Source            string  `json:"source"`
	ActiveAssignments int32   `json:"active_assignments"`
}

type FeatureVersion struct {
	Version      string     `json:"version"`
	Chart        string     `json:"chart"`
	Description  string     `json:"description"`
	Source       string     `json:"source"`
	LastAssigned *time.Time `json:"last_assigned,omitempty"`
}

type RolloutStatus struct {
	Status    string    `json:"status"`
	UpdatedAt time.Time `json:"updated_at"`
}

type DecisionStatus struct {
	Action    string    `json:"action"`
	Message   string    `json:"message"`
	DecidedAt time.Time `json:"decided_at"`
}

type FeatureEnvironmentStatus struct {
	Environment  Environment     `json:"environment"`
	AssignmentID string          `json:"assignment_id"`
	Version      string          `json:"version"`
	Rollout      *RolloutStatus  `json:"rollout"`
	Decision     *DecisionStatus `json:"decision"`
}

type Assignment struct {
	ID          string            `json:"id"`
	Feature     string            `json:"feature"`
	Version     string            `json:"version"`
	Target      map[string]string `json:"target"`
	Description *string           `json:"description,omitempty"`
	Created     time.Time         `json:"created"`
}

type AssignmentDetail struct {
	Assignment
	Active bool   `json:"active"`
	State  string `json:"state"`
}

type TokenProvider func(ctx context.Context, forceRefresh bool) (string, error)

type Client struct {
	baseURL    string
	httpClient *http.Client
	getToken   TokenProvider
}

const autocompleteTimeout = 3 * time.Second

func NewClient(baseURL string, getToken TokenProvider) *Client {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = DefaultAPIURL
	}
	return &Client{
		baseURL:    baseURL,
		httpClient: &http.Client{Timeout: 30 * time.Second},
		getToken:   getToken,
	}
}

// ListFeatureNames fetches feature names non-interactively with a short
// timeout suitable for shell completion.
func ListFeatureNames(ctx context.Context, apiURL string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, autocompleteTimeout)
	defer cancel()

	authenticator, err := NewAuthenticator()
	if err != nil {
		return nil, err
	}
	client := NewClient(apiURL, func(ctx context.Context, forceRefresh bool) (string, error) {
		return authenticator.AccessToken(ctx, false, forceRefresh, nil)
	})
	features, err := client.ListFeatures(ctx)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(features))
	for _, f := range features {
		names = append(names, f.Name)
	}
	return names, nil
}

// ListAssignmentIDs fetches active assignment IDs non-interactively with a
// short timeout suitable for shell completion.
func ListAssignmentIDs(ctx context.Context, apiURL string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, autocompleteTimeout)
	defer cancel()

	authenticator, err := NewAuthenticator()
	if err != nil {
		return nil, err
	}
	client := NewClient(apiURL, func(ctx context.Context, forceRefresh bool) (string, error) {
		return authenticator.AccessToken(ctx, false, forceRefresh, nil)
	})
	assignments, err := client.ListAssignments(ctx, "")
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(assignments))
	for _, a := range assignments {
		ids = append(ids, a.ID)
	}
	return ids, nil
}

func appendLabelQuery(path string, labels []string) string {
	if len(labels) == 0 {
		return path
	}
	q := url.Values{}
	for _, l := range labels {
		q.Add("label", l)
	}
	return path + "?" + q.Encode()
}

func (c *Client) ListTenants(ctx context.Context) ([]Tenant, error) {
	var out []Tenant
	if err := c.getJSON(ctx, "/api/v1/tenants", &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) ListEnvironments(ctx context.Context, labels []string) ([]Environment, error) {
	var out []Environment
	if err := c.getJSON(ctx, appendLabelQuery("/api/v1/environments", labels), &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) ListFeatures(ctx context.Context) ([]Feature, error) {
	var out []Feature
	if err := c.getJSON(ctx, "/api/v1/features", &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) GetFeature(ctx context.Context, feature string) (*Feature, error) {
	var out Feature
	if err := c.getJSON(ctx, "/api/v1/features/"+url.PathEscape(feature), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) ListFeatureVersions(ctx context.Context, feature string) ([]FeatureVersion, error) {
	var out []FeatureVersion
	if err := c.getJSON(ctx, "/api/v1/features/"+url.PathEscape(feature)+"/versions", &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) ListFeatureAssignments(ctx context.Context, feature string) ([]Assignment, error) {
	var out []Assignment
	if err := c.getJSON(ctx, "/api/v1/features/"+url.PathEscape(feature)+"/assignments", &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) ListFeatureEnvironments(ctx context.Context, feature string, labels []string) ([]FeatureEnvironmentStatus, error) {
	var out []FeatureEnvironmentStatus
	path := appendLabelQuery("/api/v1/features/"+url.PathEscape(feature)+"/environments", labels)
	if err := c.getJSON(ctx, path, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) ListAssignments(ctx context.Context, featureFilter string) ([]Assignment, error) {
	path := "/api/v1/assignments"
	if featureFilter != "" {
		path += "?feature=" + url.QueryEscape(featureFilter)
	}
	var out []Assignment
	if err := c.getJSON(ctx, path, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) GetAssignment(ctx context.Context, id string) (*AssignmentDetail, error) {
	var out AssignmentDetail
	if err := c.getJSON(ctx, "/api/v1/assignments/"+url.PathEscape(id), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) getJSON(ctx context.Context, path string, dest any) error {
	for attempt := range 2 {
		token, err := c.getToken(ctx, attempt > 0)
		if err != nil {
			return err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
		if err != nil {
			return fmt.Errorf("create request: %w", err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "application/json")

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return fmt.Errorf("request %s: %w", path, err)
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
		_ = resp.Body.Close()
		if readErr != nil {
			return fmt.Errorf("read response %s: %w", path, readErr)
		}

		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			continue
		}

		if resp.StatusCode != http.StatusOK {
			return parseAPIError(resp.StatusCode, body)
		}

		if err := json.Unmarshal(body, dest); err != nil {
			return fmt.Errorf("decode response %s: %w", path, err)
		}
		return nil
	}
	return fmt.Errorf("request %s: unauthorized", path)
}

func parseAPIError(status int, body []byte) error {
	var apiErr struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(body, &apiErr); err == nil && apiErr.Error != "" {
		return fmt.Errorf("fasit API error (HTTP %d): %s", status, apiErr.Error)
	}
	msg := strings.TrimSpace(string(body))
	if msg == "" {
		msg = http.StatusText(status)
	}
	return fmt.Errorf("fasit API error (HTTP %d): %s", status, msg)
}
