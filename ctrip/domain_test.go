package ctrip

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tamnd/any-cli/kit"
)

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "ctrip" {
		t.Errorf("Scheme = %q, want ctrip", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "ctrip" {
		t.Errorf("Identity.Binary = %q, want ctrip", info.Identity.Binary)
	}
}

func TestDomainRegisterSearch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"suggestions":[{"displayName":"Shanghai","displayType":"City","commentScore":9.1,"price":200}]}`))
	}))
	defer srv.Close()

	cfg := DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	client := NewClient(cfg)

	in := searchInput{
		Keyword: "shanghai",
		Limit:   5,
		Client:  client,
	}

	var got []*Result
	err := searchHandler(context.Background(), in, func(r *Result) error {
		got = append(got, r)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d results, want 1", len(got))
	}
	if got[0].Name != "Shanghai" {
		t.Errorf("Name = %q, want Shanghai", got[0].Name)
	}
	if got[0].Type != "City" {
		t.Errorf("Type = %q, want City", got[0].Type)
	}
	if got[0].Score != "9.1" {
		t.Errorf("Score = %q, want 9.1", got[0].Score)
	}
	if got[0].Price != "¥200" {
		t.Errorf("Price = %q, want ¥200", got[0].Price)
	}
}

func TestDomainLimitApplied(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"suggestions":[
			{"displayName":"A","displayType":"City"},
			{"displayName":"B","displayType":"City"},
			{"displayName":"C","displayType":"City"}
		]}`))
	}))
	defer srv.Close()

	cfg := DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	client := NewClient(cfg)

	in := searchInput{
		Keyword: "test",
		Limit:   2,
		Client:  client,
	}

	var got []*Result
	err := searchHandler(context.Background(), in, func(r *Result) error {
		got = append(got, r)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Errorf("got %d results, want 2 (limit applied)", len(got))
	}
}

func TestDomainDefaultLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"suggestions":[{"displayName":"X","displayType":"City"}]}`))
	}))
	defer srv.Close()

	cfg := DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	client := NewClient(cfg)

	// Limit=0 should apply default (15).
	in := searchInput{Keyword: "test", Limit: 0, Client: client}
	var got []*Result
	err := searchHandler(context.Background(), in, func(r *Result) error {
		got = append(got, r)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Errorf("got %d results, want 1", len(got))
	}
}

func TestHostWiring(t *testing.T) {
	h, err := kit.Open()
	if err != nil {
		t.Fatal(err)
	}
	// Ctrip only exposes a list (search) op, so no single record type is minted.
	// Verify the ctrip scheme is mounted instead.
	domains := h.Domains()
	found := false
	for _, d := range domains {
		if d == "ctrip" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("host domains = %v, want ctrip among them", domains)
	}
}
