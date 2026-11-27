package sql80resources

import (
	_ "embed"
	"sync"
)

const OriginalBundleSHA256 = "AB7E51629523F5234B40EF0D606B5A07F831A3285FA9FA6060F0E221B107858E"

//go:embed assets/original-scalar-bundle.json
var originalBundleBytes []byte

var loadOriginalBundle = sync.OnceValues(func() (*Bundle, error) {
	return LoadBundle(originalBundleBytes, OriginalBundleSHA256)
})

// OriginalBundle loads the pinned saved resource without external files or
// environment variables. Selecting it for a query still requires independent
// caller and storage acceptance; this function does not enable any query.
func OriginalBundle() (*Bundle, error) {
	return loadOriginalBundle()
}
