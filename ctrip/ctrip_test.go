package ctrip

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const mockTopLevelSuggestions = `{
  "suggestions": [
    {
      "displayName": "Paris",
      "displayType": "City",
      "commentScore": 9.2,
      "price": 500
    },
    {
      "word": "London",
      "type": "Destination",
      "cStar": 5,
      "minPrice": 750
    },
    {
      "cityName": "Tokyo",
      "displayType": "City"
    }
  ]
}`

const mockDataSuggestions = `{
  "data": {
    "suggestions": [
      {
        "displayName": "Barcelona",
        "displayType": "City",
        "commentScore": 8.5,
        "price": 300
      }
    ]
  }
}`

const mockResultsFallback = `{
  "results": [
    {
      "displayName": "Rome",
      "displayType": "City",
      "commentScore": 9.0
    }
  ]
}`

const mockEmpty = `{"status": "ok"}`

func newTestClient(ts *httptest.Server) *Client {
	cfg := DefaultConfig()
	cfg.BaseURL = ts.URL
	cfg.Rate = 0
	return NewClient(cfg)
}

func TestSearchSendsPostWithJSON(t *testing.T) {
	var gotMethod, gotContentType string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotContentType = r.Header.Get("Content-Type")
		gotBody, _ = io.ReadAll(r.Body)
		_, _ = w.Write([]byte(mockTopLevelSuggestions))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	_, err := c.Search(context.Background(), "paris")
	if err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodPost {
		t.Errorf("method = %q, want POST", gotMethod)
	}
	if !strings.Contains(gotContentType, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", gotContentType)
	}
	var body map[string]any
	if err := json.Unmarshal(gotBody, &body); err != nil {
		t.Fatalf("body not JSON: %v", err)
	}
	if body["keyword"] != "paris" {
		t.Errorf("keyword = %v, want paris", body["keyword"])
	}
}

func TestSearchSendsUserAgent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request carried no User-Agent")
		}
		_, _ = w.Write([]byte(mockTopLevelSuggestions))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	_, err := c.Search(context.Background(), "paris")
	if err != nil {
		t.Fatal(err)
	}
}

func TestSearchTopLevelSuggestions(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(mockTopLevelSuggestions))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	results, err := c.Search(context.Background(), "paris")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 3 {
		t.Fatalf("got %d results, want 3", len(results))
	}

	r := results[0]
	if r.Rank != 1 {
		t.Errorf("rank = %d, want 1", r.Rank)
	}
	if r.Name != "Paris" {
		t.Errorf("name = %q, want Paris", r.Name)
	}
	if r.Type != "City" {
		t.Errorf("type = %q, want City", r.Type)
	}
	if r.Score != "9.2" {
		t.Errorf("score = %q, want 9.2", r.Score)
	}
	if r.Price != "¥500" {
		t.Errorf("price = %q, want ¥500", r.Price)
	}

	// Second: word fallback, type fallback, cStar score, minPrice
	r2 := results[1]
	if r2.Name != "London" {
		t.Errorf("name = %q, want London", r2.Name)
	}
	if r2.Score != "5" {
		t.Errorf("score = %q, want 5", r2.Score)
	}
	if r2.Price != "¥750" {
		t.Errorf("price = %q, want ¥750", r2.Price)
	}

	// Third: cityName fallback, no score, no price
	r3 := results[2]
	if r3.Name != "Tokyo" {
		t.Errorf("name = %q, want Tokyo", r3.Name)
	}
	if r3.Score != "" {
		t.Errorf("score = %q, want empty", r3.Score)
	}
}

func TestSearchDataSuggestions(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(mockDataSuggestions))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	results, err := c.Search(context.Background(), "barcelona")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	if results[0].Name != "Barcelona" {
		t.Errorf("name = %q, want Barcelona", results[0].Name)
	}
}

func TestSearchResultsFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(mockResultsFallback))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	results, err := c.Search(context.Background(), "rome")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	if results[0].Name != "Rome" {
		t.Errorf("name = %q, want Rome", results[0].Name)
	}
}

func TestSearchEmptyReturnsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(mockEmpty))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	_, err := c.Search(context.Background(), "xyz")
	if err == nil {
		t.Fatal("expected error for empty response, got nil")
	}
}

func TestSearchRetriesOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(mockTopLevelSuggestions))
	}))
	defer srv.Close()

	cfg := DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 5
	c := NewClient(cfg)

	start := time.Now()
	results, err := c.Search(context.Background(), "paris")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) == 0 {
		t.Fatal("got 0 results after retry")
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Error("retries did not back off")
	}
}

func TestSearchHitsCorrectPath(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(mockTopLevelSuggestions))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	_, err := c.Search(context.Background(), "paris")
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != searchPath {
		t.Errorf("path = %q, want %q", gotPath, searchPath)
	}
}
