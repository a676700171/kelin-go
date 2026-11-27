package httpapp

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func albumUploadSavePathProfile(root, target string) error {
	for current := target; current != "." && current != ""; current = filepath.Dir(current) {
		pointer, err := syscall.UTF16PtrFromString(current)
		if err != nil {
			return err
		}
		attributes, err := syscall.GetFileAttributes(pointer)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%w: %w", albumUploadSavePending("ancestor metadata unavailable"), err)
		}
		if err == nil && attributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			return albumUploadSavePending("reparse ancestor or target")
		}
		if strings.EqualFold(current, root) && (err != nil || attributes&syscall.FILE_ATTRIBUTE_DIRECTORY == 0) {
			return albumUploadSavePending("explicit write root is not an existing directory")
		}
		if parent := filepath.Dir(current); parent == current {
			break
		}
	}
	return nil
}

func openAlbumUploadSaveTarget(name string) (*os.File, error) {
	pointer, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	// The captured Framework ctor is ReadWrite / FileShare.Read. Do not
	// inherit os.OpenFile's Windows FILE_SHARE_READ|FILE_SHARE_WRITE profile.
	handle, err := syscall.CreateFile(pointer, syscall.GENERIC_READ|syscall.GENERIC_WRITE, syscall.FILE_SHARE_READ, nil, syscall.CREATE_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		cause := &os.PathError{Op: "SaveAs", Path: name, Err: err}
		switch {
		case errors.Is(err, syscall.ERROR_PATH_NOT_FOUND):
			return nil, &wapAlbumUploadSaveException{cause: cause, clrType: "System.IO.DirectoryNotFoundException"}
		case errors.Is(err, syscall.ERROR_ACCESS_DENIED):
			return nil, &wapAlbumUploadSaveException{cause: cause, clrType: "System.UnauthorizedAccessException"}
		default:
			return nil, cause // Other original exception type/text domains are not claimed.
		}
	}
	return os.NewFile(uintptr(handle), name), nil
}
