// Package ctrip is the library behind the ctrip command: the HTTP client,
// request shaping, and the typed data models for Ctrip (携程).
//
// The client POSTs to the Ctrip mobile hotel search JSON API at
// m.ctrip.com. No authentication is required. It sets a real User-Agent,
// paces requests, and retries transient 429/5xx errors with exponential backoff.
package ctrip

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// DefaultUserAgent identifies the client to Ctrip.
const DefaultUserAgent = "ctrip/dev (+https://github.com/tamnd/ctrip-cli)"

// Config holds constructor parameters.
type Config struct {
	BaseURL   string
	UserAgent string
	Rate      time.Duration
	Timeout   time.Duration
	Retries   int
}

// DefaultConfig returns sensible defaults.
func DefaultConfig() Config {
	return Config{
		BaseURL:   "https://m.ctrip.com",
		UserAgent: DefaultUserAgent,
		Rate:      300 * time.Millisecond,
		Timeout:   30 * time.Second,
		Retries:   3,
	}
}

// Client talks to the Ctrip mobile JSON API.
type Client struct {
	cfg        Config
	httpClient *http.Client
	mu         sync.Mutex
	last       time.Time
}

// NewClient returns a Client with the given config.
func NewClient(cfg Config) *Client {
	return &Client{
		cfg:        cfg,
		httpClient: &http.Client{Timeout: cfg.Timeout},
	}
}

// searchPath is the hotel search engine endpoint path.
const searchPath = "/restapi/soa2/21881/json/gaHotelSearchEngine"

// Search searches Ctrip for hotels and destinations matching keyword.
func (c *Client) Search(ctx context.Context, keyword string) ([]Result, error) {
	payload := map[string]any{
		"keyword":    keyword,
		"searchType": "D",
		"platform":   "online",
		"pageID":     "102001",
		"head": map[string]any{
			"Locale":           "zh-CN",
			"LocaleController": "zh_cn",
			"Currency":         "CNY",
			"PageId":           "102001",
			"clientID":         "opencli-ctrip-search",
			"group":            "ctrip",
			"Frontend": map[string]any{
				"sessionID": 1,
				"pvid":      1,
			},
			"HotelExtension": map[string]any{
				"group":       "CTRIP",
				"WebpSupport": false,
			},
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	raw, err := c.doPost(ctx, c.cfg.BaseURL+searchPath, body)
	if err != nil {
		return nil, err
	}

	var resp map[string]any
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	suggestions := extractSuggestions(resp)
	if len(suggestions) == 0 {
		keys := make([]string, 0, len(resp))
		for k := range resp {
			keys = append(keys, k)
		}
		return nil, fmt.Errorf("no results for %q (response keys: %v)", keyword, keys)
	}

	results := make([]Result, 0, len(suggestions))
	for i, s := range suggestions {
		item, ok := s.(map[string]any)
		if !ok {
			continue
		}
		results = append(results, parseResult(item, i+1))
	}
	return results, nil
}

func extractSuggestions(resp map[string]any) []any {
	if s, ok := resp["suggestions"].([]any); ok && len(s) > 0 {
		return s
	}
	if data, ok := resp["data"].(map[string]any); ok {
		if s, ok := data["suggestions"].([]any); ok && len(s) > 0 {
			return s
		}
	}
	if s, ok := resp["results"].([]any); ok && len(s) > 0 {
		return s
	}
	return nil
}

func parseResult(item map[string]any, rank int) Result {
	name := firstStr(item["displayName"], item["word"], item["cityName"])
	typ := firstStr(item["displayType"], item["type"])

	score := ""
	if s, ok := item["commentScore"].(float64); ok {
		score = fmt.Sprintf("%.1f", s)
	} else if s, ok := item["cStar"].(float64); ok {
		score = fmt.Sprintf("%.0f", s)
	}

	price := ""
	if p, ok := item["price"].(float64); ok {
		price = fmt.Sprintf("¥%.0f", p)
	} else if p, ok := item["minPrice"].(float64); ok {
		price = fmt.Sprintf("¥%.0f", p)
	}

	return Result{
		Rank:  rank,
		Name:  name,
		Type:  typ,
		Score: score,
		Price: price,
	}
}

func firstStr(vals ...any) string {
	for _, v := range vals {
		if s, ok := v.(string); ok && s != "" {
			return s
		}
	}
	return ""
}

func (c *Client) doPost(ctx context.Context, url string, body []byte) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		b, retry, err := c.send(ctx, url, body)
		if err == nil {
			return b, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("post %s: %w", url, lastErr)
}

func (c *Client) send(ctx context.Context, url string, body []byte) ([]byte, bool, error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

func (c *Client) pace() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cfg.Rate <= 0 {
		return
	}
	if wait := c.cfg.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}
