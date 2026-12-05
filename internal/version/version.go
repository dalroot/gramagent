// Package version holds the GramAgent release version.
package version

// Version is the current GramAgent version.
// Overridden at build time with -ldflags "-X github.com/dalroot/gramagent/internal/version.Version=x.y.z".
var Version = "0.1.0-dev"
