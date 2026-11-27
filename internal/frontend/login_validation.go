package frontend

import "io"

// The backend uses the same renderer validation before mutating login state.
// This checks presentation only and performs no authentication or writes.
func ValidateLoginView(view LoginView) error {
	return RenderLogin(io.Discard, view)
}
