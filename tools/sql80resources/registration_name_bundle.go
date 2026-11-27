package sql80resources

import (
	_ "embed"
	"sync"
)

const RegistrationNameBundleSHA256 = "FFC5E25E3062AE9019086641E4166CD46D04B5BA3A85CA38BEACC3FAC111BB46"

//go:embed assets/registration-name-scalar-bundle.json
var registrationNameBundleBytes []byte

var loadRegistrationNameBundle = sync.OnceValues(func() (*Bundle, error) {
	return LoadBundle(registrationNameBundleBytes, RegistrationNameBundleSHA256)
})

// RegistrationNameBundle adds three bounded FILE expansion entries to the
// saved scalar. It neither replaces OriginalBundle nor proves live .data
// initialization or the unobserved remainder of the expansion table.
func RegistrationNameBundle() (*Bundle, error) {
	return loadRegistrationNameBundle()
}
