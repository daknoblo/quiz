// Package buildinfo carries the version the binary was built from. The release
// workflow sets the values with -ldflags "-X …"; a plain `go build` reports a local build.
package buildinfo

import "runtime/debug"

var (
	// Version is the release (1.0.0), or stable-/dev-<timestamp> for branch builds.
	Version = "dev"
	// Channel is stable (main and tags), dev (develop) or local.
	Channel = "local"
	// Commit is the full source revision.
	Commit = ""
	// Date is the build time in UTC (RFC 3339).
	Date = ""
)

// Revision returns the commit, falling back to the VCS stamp of `go build` in a checkout.
func Revision() string {
	if Commit != "" {
		return Commit
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" {
				return s.Value
			}
		}
	}
	return ""
}

// Short is the first twelve characters of the commit.
func Short() string {
	if c := Revision(); len(c) > 12 {
		return c[:12]
	}
	return Revision()
}
