package ctrip

import (
	"context"

	"github.com/tamnd/any-cli/kit"
)

// domain.go exposes Ctrip as a kit Domain so a multi-domain host can
// blank-import it:
//
//	import _ "github.com/tamnd/ctrip-cli/ctrip"
//
// The same Domain also builds the standalone ctrip binary (cmd/ctrip).

const (
	// Host is the primary Ctrip domain.
	Host = "www.ctrip.com"
)

func init() { kit.Register(Domain{}) }

// Domain is the Ctrip driver.
type Domain struct{}

func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "ctrip",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "ctrip",
			Short:  "Search Ctrip (携程) hotels and destinations.",
			Long: `Search Ctrip (携程) hotels and destinations.

ctrip searches Ctrip via the public mobile JSON API at m.ctrip.com.
No API key is required. It returns clean JSON records that pipe into
jq, sqlite-utils, and your own scripts.`,
			Site: Host,
			Repo: "https://github.com/tamnd/ctrip-cli",
		},
	}
}

func (Domain) Register(app *kit.App) {
	app.SetClient(newKitClient)

	// search: keyword search for hotels and destinations.
	kit.Handle(app, kit.OpMeta{
		Name:    "search",
		Group:   "read",
		List:    true,
		URIType: "result",
		Summary: "Search Ctrip hotels and destinations by keyword",
		Args:    []kit.Arg{{Name: "keyword", Help: "search keyword (e.g. Paris, 上海)"}},
	}, searchHandler)
}

// newKitClient builds the Ctrip client from the kit host config.
func newKitClient(_ context.Context, cfg kit.Config) (any, error) {
	c := DefaultConfig()
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.Timeout = cfg.Timeout
	}
	return NewClient(c), nil
}

// --- inputs ---

type searchInput struct {
	Keyword string  `kit:"arg"          help:"search keyword (e.g. Paris, 上海)"`
	Limit   int     `kit:"flag,inherit" help:"max results"`
	Client  *Client `kit:"inject"`
}

// --- handlers ---

func searchHandler(ctx context.Context, in searchInput, emit func(*Result) error) error {
	limit := in.Limit
	if limit <= 0 {
		limit = 15
	}
	results, err := in.Client.Search(ctx, in.Keyword)
	if err != nil {
		return err
	}
	if len(results) > limit {
		results = results[:limit]
	}
	for i := range results {
		if err := emit(&results[i]); err != nil {
			return err
		}
	}
	return nil
}
