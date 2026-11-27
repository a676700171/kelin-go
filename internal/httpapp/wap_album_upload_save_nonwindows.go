//go:build !windows

package httpapp

import "os"

func albumUploadSavePathProfile(string, string) error {
	return albumUploadSavePending("Windows filesystem profile is unqualified on this platform")
}

func openAlbumUploadSaveTarget(string) (*os.File, error) {
	return nil, albumUploadSavePending("Windows FileStream create/share profile")
}
