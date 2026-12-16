package version

// Build metadata stamped at build time:
//
//	-ldflags "-X github.com/gitsang/aigw/internal/version.Version=v1.2.3"
//
// Version is the raw `git describe --tags --always --match "v*" --dirty`
// output, so it can be a tag (v1.2.3), a tag with commit distance and hash
// (v1.2.3-10-gcc39438), a dirty tag (v1.2.3-10-gcc39438-dirty), a bare commit
// hash or the "dev" fallback. When no ldflag is injected (go run, tests, a
// plain go build) the defaults below apply.
var (
	Version   = "dev"
	BuildDate = "1970-01-01T00:00:00Z"
	GoVersion = ""
	GOOS      = ""
	GOARCH    = ""
	GitCommit = ""
)
