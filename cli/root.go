// Package cli assembles the ctrip command tree from the ctrip domain
// on top of the any-cli/kit framework.
package cli

import (
	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/ctrip-cli/ctrip"
)

// Build metadata, set via -ldflags at release time.
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

// NewApp assembles the kit application from the ctrip domain. The
// domain's Register installs the client factory and every operation, so the
// binary and a host that blank-imports the package share one source of truth.
// kit.Run turns the App into the CLI, plus the serve and mcp surfaces and
// the typed-error-to-exit-code mapping.
//
// To add a command, declare it in ctrip/domain.go with kit.Handle and it
// appears here automatically.
func NewApp() *kit.App {
	id := ctrip.Domain{}.Info().Identity
	id.Version = Version

	app := kit.New(id)
	(ctrip.Domain{}).Register(app)
	app.AddCommand(newVersionCmd())
	return app
}
