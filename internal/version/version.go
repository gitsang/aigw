package version

// Version is the build version of the running binary. It is overridden via
// -ldflags -X at build time and is the raw `git describe --tags --always
// --dirty` output, so it can be a tag (v1.2.3), a tag with commit distance and
// hash (v1.2.3-10-gcc39438), a dirty tag (v1.2.3-dirty) or the "dev" fallback.
//
// When no ldflag is injected (go run, tests, a plain go build) it stays "dev".
var Version = "dev"
