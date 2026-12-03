package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// connectorClient talks to the chainlake-connector sidecar. The sidecar holds
// no credentials and no state: every call carries the full connection
// parameters, and auth is a shared internal token (health exempt).
type connectorClient struct {
	baseURL string
	token   string
	http    *http.Client
}

func newConnectorClient() *connectorClient {
	base := os.Getenv("CONNECTOR_ORIGIN")
	if base == "" {
		base = "http://connector:8000"
	}
	return &connectorClient{
		baseURL: base,
		token:   os.Getenv("CONNECTOR_INTERNAL_TOKEN"),
		http:    &http.Client{Timeout: 120 * time.Second},
	}
}

func (c *connectorClient) headers() map[string]string {
	h := map[string]string{"Content-Type": "application/json"}
	if c.token != "" {
		h["X-Internal-Token"] = c.token
	}
	return h
}

func (c *connectorClient) do(ctx context.Context, method, path string, query url.Values, body any) ([]byte, int, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return nil, 0, err
	}
	for k, v := range c.headers() {
		req.Header.Set(k, v)
	}
	if query != nil {
		req.URL.RawQuery = query.Encode()
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("connector unreachable: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, 0, err
	}
	return data, resp.StatusCode, nil
}

func (c *connectorClient) failFor(status int, data []byte, op string) error {
	msg := stringsTrim(string(data), 500)
	if msg == "" {
		msg = fmt.Sprintf("connector %s failed with status %d", op, status)
	}
	return &connectorUpstreamError{status: status, message: msg}
}

// connectorUpstreamError carries the sidecar HTTP status so the service can
// map 4xx to client errors and 5xx to 502s.
type connectorUpstreamError struct {
	status  int
	message string
}

func (e *connectorUpstreamError) Error() string { return e.message }

func stringsTrim(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		return s[:n]
	}
	return s
}
