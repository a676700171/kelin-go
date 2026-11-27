//go:build !windows

package httpapp

import "kelin-go/internal/legacy"

func albumUploadNativeFullPath(legacy.Text) (legacy.Text, error) {
	return nil, albumUploadPathPending("native Windows UTF-16 normalization")
}
