// Package github is the GitHub PR policy-validation connector (master plan
// §14.1, §14.5). It lists the files changed in a pull request via the REST API
// so the policy gate (aigw-execution.RunGate) can validate exactly the PR's
// changes. Real net/http client; token via GITHUB_TOKEN.
package github

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const ID = "github"

// Client talks to the GitHub REST API.
type Client struct {
	BaseURL string // default https://api.github.com
	Token   string
	HTTP    *http.Client
}

// NewClient builds a client (BaseURL defaults to the public API).
func NewClient(token string) *Client {
	return &Client{BaseURL: "https://api.github.com", Token: token, HTTP: &http.Client{Timeout: 20 * time.Second}}
}

type prFile struct {
	Filename string `json:"filename"`
	Status   string `json:"status"`
}

// ParseFiles extracts changed (non-removed) filenames from a PR-files response.
func ParseFiles(data []byte) ([]string, error) {
	var files []prFile
	if err := json.Unmarshal(data, &files); err != nil {
		return nil, err
	}
	var out []string
	for _, f := range files {
		if f.Status != "removed" {
			out = append(out, f.Filename)
		}
	}
	return out, nil
}

// ListPullRequestFiles returns the files changed in a PR.
func (c *Client) ListPullRequestFiles(ctx context.Context, owner, repo string, number int) ([]string, error) {
	u := fmt.Sprintf("%s/repos/%s/%s/pulls/%d/files?per_page=100", c.BaseURL, owner, repo, number)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("github: HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	return ParseFiles(data)
}
