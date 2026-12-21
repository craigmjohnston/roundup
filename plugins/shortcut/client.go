package shortcut

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

var errUnauthorized = errors.New("shortcut rejected the token")

type story struct {
	ID              int64      `json:"id"`
	Name            string     `json:"name"`
	AppURL          string     `json:"app_url"`
	StoryType       string     `json:"story_type"`
	WorkflowStateID int64      `json:"workflow_state_id"`
	ProjectID       *int64     `json:"project_id"`
	Deadline        *time.Time `json:"deadline"`
	MovedAt         *time.Time `json:"moved_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type workflow struct {
	States []workflowState `json:"states"`
}

type workflowState struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Position int    `json:"position"`
}

type project struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Abbreviation string `json:"abbreviation"`
	Color        string `json:"color"`
}

type api struct {
	baseURL string
	client  *http.Client
}

func (a *api) memberID(ctx context.Context, token string) (string, error) {
	var member struct {
		ID string `json:"id"`
	}
	if err := a.call(ctx, token, http.MethodGet, "/api/v3/member", nil, &member); err != nil {
		return "", err
	}
	return member.ID, nil
}

func (a *api) workflows(ctx context.Context, token string) ([]workflow, error) {
	var out []workflow
	err := a.call(ctx, token, http.MethodGet, "/api/v3/workflows", nil, &out)
	return out, err
}

func (a *api) projects(ctx context.Context, token string) ([]project, error) {
	var out []project
	err := a.call(ctx, token, http.MethodGet, "/api/v3/projects", nil, &out)
	return out, err
}

// search returns the open stories the member owns; the endpoint answers with one unpaged array.
func (a *api) search(ctx context.Context, token, memberID string) ([]story, error) {
	query := map[string]any{
		"owner_ids":            []string{memberID},
		"workflow_state_types": []string{"unstarted", "started"},
		"archived":             false,
	}
	var out []story
	err := a.call(ctx, token, http.MethodPost, "/api/v3/stories/search", query, &out)
	return out, err
}

func (a *api) call(ctx context.Context, token, method, path string, body, out any) error {
	var payload bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&payload).Encode(body); err != nil {
			return fmt.Errorf("encoding request: %w", err)
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, a.baseURL+path, &payload)
	if err != nil {
		return fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("Shortcut-Token", token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return fmt.Errorf("calling shortcut: %w", err)
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return errUnauthorized
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return fmt.Errorf("shortcut answered %s", resp.Status)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decoding response: %w", err)
	}
	return nil
}
