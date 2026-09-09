// Package version contains build metadata for the jinna executable.
package version

var (
	// Version is overridden by release builds with -ldflags.
	Version = "0.1.0"
	// Commit is the source revision, when provided by a release build.
	Commit = ""
	// BuildDate is the UTC build timestamp, when provided by a release build.
	BuildDate = ""
)
