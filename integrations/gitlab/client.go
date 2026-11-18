// Package gitlab is the GitLab merge-request policy-validation connector (master
// plan §14.1, §14.5). It lists files changed in an MR via the REST API so the
// policy gate can validate the MR's changes. Real net/http client.
package gitlab

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

const ID = "gitlab"

// Client talks to a GitLab instance API.
type Client struct {
	BaseURL string // e.g. https://gitlab.com/api/v4
	Token   string
	HTTP    *http.Client
}

// NewClient builds a GitLab client.
func NewClient(baseURL, token string) *Client {
	if baseURL == "" {
		baseURL = "https://gitlab.com/api/v4"
	}
	return &Client{BaseURL: baseURL, Token: token, HTTP: &http.Client{Timeout: 20 * time.Second}}
}

type mrChanges struct {
	Changes []struct {
		NewPath     string `json:"new_path"`
		DeletedFile bool   `json:"deleted_file"`
	} `json:"changes"`
}

// ParseChanges extracts changed (non-deleted) paths from an MR changes response.
func ParseChanges(data []byte) ([]string, error) {
	var c mrChanges
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, err
	}
	var out []string
	for _, ch := range c.Changes {
		if !ch.DeletedFile {
			out = append(out, ch.NewPath)
		}
	}
	return out, nil
}

// ListMergeRequestFiles returns files changed in an MR (projectID url-encoded path or numeric id).
func (c *Client) ListMergeRequestFiles(ctx context.Context, projectID string, mrIID int) ([]string, error) {
	u := fmt.Sprintf("%s/projects/%s/merge_requests/%d/changes", c.BaseURL, url.PathEscape(projectID), mrIID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	if c.Token != "" {
		req.Header.Set("PRIVATE-TOKEN", c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("gitlab: HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	return ParseChanges(data)
}
