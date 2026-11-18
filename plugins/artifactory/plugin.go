// Package artifactory is the Artifactory approved-dependency connector (master
// plan §14.4). It checks whether an artifact exists in an approved repository
// via the Artifactory REST API. Real net/http client.
package artifactory

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

const ID = "artifactory"

// Client talks to an Artifactory instance.
type Client struct {
	BaseURL string
	APIKey  string
	HTTP    *http.Client
}

// NewClient builds an Artifactory client.
func NewClient(baseURL, apiKey string) *Client {
	return &Client{BaseURL: baseURL, APIKey: apiKey, HTTP: &http.Client{Timeout: 15 * time.Second}}
}

// Approved reports whether repo/path exists in Artifactory (i.e. is approved).
func (c *Client) Approved(ctx context.Context, repo, path string) (bool, error) {
	u := fmt.Sprintf("%s/api/storage/%s/%s", c.BaseURL, repo, path)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return false, err
	}
	if c.APIKey != "" {
		req.Header.Set("X-JFrog-Art-Api", c.APIKey)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 200:
		return true, nil
	case 404:
		return false, nil
	default:
		return false, fmt.Errorf("artifactory: HTTP %d", resp.StatusCode)
	}
}
