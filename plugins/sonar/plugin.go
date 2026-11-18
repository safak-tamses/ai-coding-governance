// Package sonar is the SonarQube Quality Gate connector (master plan §14.3).
// It calls the SonarQube web API (/api/qualitygates/project_status) with token
// auth and fails when the Quality Gate status is not OK. Real net/http client.
package sonar

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

const ID = "sonar"

// Client talks to a SonarQube server.
type Client struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

// NewClient builds a SonarQube client.
func NewClient(baseURL, token string) *Client {
	return &Client{BaseURL: baseURL, Token: token, HTTP: &http.Client{Timeout: 15 * time.Second}}
}

type projectStatus struct {
	ProjectStatus struct {
		Status     string `json:"status"`
		Conditions []struct {
			MetricKey      string `json:"metricKey"`
			Status         string `json:"status"`
			ActualValue    string `json:"actualValue"`
			ErrorThreshold string `json:"errorThreshold"`
		} `json:"conditions"`
	} `json:"projectStatus"`
}

// QualityGate returns the Quality Gate status for a project key.
func (c *Client) QualityGate(ctx context.Context, projectKey string) (string, []string, error) {
	u := fmt.Sprintf("%s/api/qualitygates/project_status?projectKey=%s", c.BaseURL, projectKey)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", nil, err
	}
	if c.Token != "" {
		req.SetBasicAuth(c.Token, "") // SonarQube: token as username, empty password
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", nil, fmt.Errorf("sonar: HTTP %d", resp.StatusCode)
	}
	var ps projectStatus
	if err := json.NewDecoder(resp.Body).Decode(&ps); err != nil {
		return "", nil, err
	}
	var failed []string
	for _, cond := range ps.ProjectStatus.Conditions {
		if cond.Status != "OK" {
			failed = append(failed, fmt.Sprintf("%s=%s (threshold %s)", cond.MetricKey, cond.ActualValue, cond.ErrorThreshold))
		}
	}
	return ps.ProjectStatus.Status, failed, nil
}
