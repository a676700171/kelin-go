//go:build !windows

package httpapp

import "kelin-go/internal/legacy"

func nativeMessageNLSConvert(source legacy.Text, traditional bool) (legacy.Text, error) {
	return nil, &NativeMemberMessageContentCapabilityError{Stage: "original Windows NLS Chinese conversion", Token: "non-Windows"}
}
