package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type agentClient struct {
	base   string
	token  string
	client *http.Client
}

func newAgentClient(base, token string) *agentClient {
	return &agentClient{
		base:   trimSlash(base),
		token:  token,
		client: &http.Client{Timeout: 4 * time.Minute},
	}
}

func (c *agentClient) Health(ctx context.Context) (map[string]any, error) {
	if c.base == "" {
		return nil, fmt.Errorf("AGENT_URL is not configured")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/health", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("AI agent is not running: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	if resp.StatusCode >= 300 {
		return body, fmt.Errorf("AI agent health HTTP %d: %s", resp.StatusCode, agentErr(body, raw))
	}
	return body, nil
}

func (c *agentClient) Explain(ctx context.Context, payload map[string]any) (map[string]any, error) {
	return c.post(ctx, "/v1/explain", payload, 4*time.Minute)
}

func (c *agentClient) Chat(ctx context.Context, payload map[string]any) (map[string]any, error) {
	return c.post(ctx, "/v1/chat", payload, 4*time.Minute)
}

func (c *agentClient) Remediate(ctx context.Context, payload map[string]any) error {
	_, err := c.post(ctx, "/v1/remediate", payload, 20*time.Second)
	return err
}

func (c *agentClient) Cancel(ctx context.Context, jobID string) error {
	_, err := c.post(ctx, "/v1/jobs/"+jobID+"/cancel", map[string]any{}, 10*time.Second)
	return err
}

func (c *agentClient) post(ctx context.Context, path string, payload map[string]any, timeout time.Duration) (map[string]any, error) {
	if c.base == "" {
		return nil, fmt.Errorf("AGENT_URL is not configured")
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	client := c.client
	if timeout > 0 {
		clone := *c.client
		clone.Timeout = timeout
		client = &clone
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("AI agent request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	if resp.StatusCode >= 300 {
		return out, fmt.Errorf("%s", agentErr(out, raw))
	}
	if out == nil {
		out = map[string]any{}
	}
	return out, nil
}

func agentErr(body map[string]any, raw []byte) string {
	if body != nil {
		if msg, ok := body["error"].(string); ok && msg != "" {
			return msg
		}
	}
	s := string(bytes.TrimSpace(raw))
	if s == "" {
		return "AI agent error"
	}
	if len(s) > 240 {
		return s[:240]
	}
	return s
}

func trimSlash(s string) string {
	for len(s) > 0 && s[len(s)-1] == '/' {
		s = s[:len(s)-1]
	}
	return s
}
