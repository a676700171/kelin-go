//go:build !windows || !amd64

package httpapp

import "kelin-go/internal/legacy"

// Linux and other hosts execute the actual Go codec/resizer/font path. No
// unavailable Windows library turns ordinary album functionality into pending.
func nativeAlbumPlatformThumbnail(NativeAlbumFiles, []byte, legacy.Text, int32, int32, string) ([]byte, bool, error) {
	return nil, false, nil
}
func nativeAlbumPlatformWatermark(NativeAlbumFiles, []byte, legacy.Text, string, legacy.Text, int64, legacy.Text) ([]byte, bool, bool, error) {
	return nil, false, false, nil
}
