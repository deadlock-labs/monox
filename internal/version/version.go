// Package version provides version information for monox.
package version

import (
	"fmt"
	"runtime"
)

// Build information, populated at build time via ldflags.
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
	BuiltBy = "unknown"
)

// Info returns formatted version information.
func Info() string {
	return fmt.Sprintf(
		"monox %s\n  commit: %s\n  built: %s\n  by: %s\n  go: %s\n  platform: %s/%s",
		Version, Commit, Date, BuiltBy, runtime.Version(), runtime.GOOS, runtime.GOARCH,
	)
}

// Short returns the short version string.
func Short() string {
	return Version
}
