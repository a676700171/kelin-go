package httpapp

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Root is the configured link directory. SiteID is supplied after page admission,
// never by an uploaded filename. Every operation pins the site's own os.Root.
type NativeWAPLinkFiles struct {
	Root, BackupRoot string
	SiteID           int64
}

type NativeWAPLinkFileReceipt struct {
	auth.WAPLinkAddUploadReceipt
	Path, BeforeSHA256, AfterSHA256 string
	Bytes                           int64
}

func (f NativeWAPLinkFiles) storage() (NativeAlbumFiles, error) {
	if f.SiteID <= 0 || !filepath.IsAbs(f.Root) || !filepath.IsAbs(f.BackupRoot) ||
		filepath.Clean(f.Root) != f.Root || filepath.Clean(f.BackupRoot) != f.BackupRoot {
		return NativeAlbumFiles{}, auth.ErrWAPLinkPending
	}
	return NativeAlbumFiles{Root: f.Root, BackupRoot: f.BackupRoot}, nil
}

func (f NativeWAPLinkFiles) name(value legacy.Text, directory bool) (string, string, error) {
	if _, err := f.storage(); err != nil {
		return "", "", err
	}
	name := value.String()
	if directory {
		name = strings.TrimSuffix(name, "/")
	}
	prefix := "upload/" + strconv.FormatInt(f.SiteID, 10) + "/"
	if strings.Contains(name, "\\") || !strings.HasPrefix(name, prefix) ||
		!slices.Equal(legacy.TextFromString(value.String()), value) {
		return "", "", auth.ErrWAPLinkPending
	}
	valid, err := nativeAlbumFileName(legacy.TextFromString(name))
	if err != nil || valid != name {
		return "", "", auth.ErrWAPLinkPending
	}
	return name, strings.TrimPrefix(name, prefix), nil
}

func nativeWAPLinkPinDirectory(parent *os.Root, name string, create bool) (*os.Root, error) {
	info, err := parent.Lstat(name)
	if errors.Is(err, os.ErrNotExist) && create {
		if err = parent.Mkdir(name, 0755); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		info, err = parent.Lstat(name)
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, auth.ErrWAPLinkPending
	}
	child, err := parent.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	// Reject an alias/replacement around OpenRoot, then keep the opened handle
	// for all I/O. Descendant symlinks cannot escape this pinned site root.
	opened, e1 := child.Stat(".")
	after, e2 := parent.Lstat(name)
	if e1 != nil || e2 != nil || !after.IsDir() || after.Mode()&os.ModeSymlink != 0 ||
		!os.SameFile(info, opened) || !os.SameFile(after, opened) {
		child.Close()
		return nil, errors.Join(auth.ErrWAPLinkPending, e1, e2)
	}
	return child, nil
}

func (f NativeWAPLinkFiles) openSite(ctx context.Context, create bool) (*os.Root, error) {
	if ctx == nil {
		return nil, auth.ErrWAPLinkPending
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if _, err := f.storage(); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(f.Root)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	uploads, err := nativeWAPLinkPinDirectory(root, "upload", create)
	if err != nil {
		return nil, err
	}
	defer uploads.Close()
	return nativeWAPLinkPinDirectory(uploads, strconv.FormatInt(f.SiteID, 10), create)
}

func (f NativeWAPLinkFiles) DirectoryExists(ctx context.Context, value legacy.Text) (bool, error) {
	_, relative, err := f.name(value, true)
	if err != nil {
		return false, err
	}
	root, err := f.openSite(ctx, false)
	if errors.Is(err, auth.ErrWAPLinkPending) {
		return false, err
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer root.Close()
	info, err := root.Stat(filepath.FromSlash(relative))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.IsDir() {
		return false, auth.ErrWAPLinkPending
	}
	return true, nil
}

func (f NativeWAPLinkFiles) EnsureDirectory(ctx context.Context, value legacy.Text) error {
	_, relative, err := f.name(value, true)
	if err != nil {
		return err
	}
	root, err := f.openSite(ctx, true)
	if err != nil {
		return err
	}
	defer root.Close()
	return root.MkdirAll(filepath.FromSlash(relative), 0755)
}

func (f NativeWAPLinkFiles) write(ctx context.Context, root *os.Root, name, relative, stage string, data []byte) (out NativeWAPLinkFileReceipt, err error) {
	out.Stage, out.Path = stage, name
	if err := ctx.Err(); err != nil {
		return out, err
	}
	old, err := nativeAlbumReadFile(root, relative)
	if err == nil {
		out.BeforeSHA256 = nativeAlbumSHA(old)
		storage, _ := f.storage()
		if err := storage.backup(old); err != nil {
			return out, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return out, err
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	out.Attempted = true
	file, err := root.OpenFile(filepath.FromSlash(relative), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		return out, err
	}
	n, e1 := file.Write(data)
	e2 := file.Close()
	if e1 != nil || e2 != nil || n != len(data) {
		return out, errors.Join(e1, e2, io.ErrShortWrite)
	}
	out.Bytes = int64(n)
	read, err := nativeAlbumReadFile(root, relative)
	if err != nil {
		return out, err
	}
	out.AfterSHA256 = nativeAlbumSHA(read)
	if !bytes.Equal(read, data) {
		return out, auth.ErrWAPLinkPending
	}
	out.Confirmed = true
	return out, nil
}

func (f NativeWAPLinkFiles) SaveAs(ctx context.Context, target legacy.Text, data []byte) (NativeWAPLinkFileReceipt, error) {
	name, relative, err := f.name(target, false)
	if err != nil {
		return NativeWAPLinkFileReceipt{}, err
	}
	root, err := f.openSite(ctx, false)
	if err != nil {
		return NativeWAPLinkFileReceipt{}, err
	}
	defer root.Close()
	return f.write(ctx, root, name, relative, "link-file-save", data)
}

func (f NativeWAPLinkFiles) Thumbnail(ctx context.Context, target legacy.Text, width, height int32, mode string) (NativeWAPLinkFileReceipt, error) {
	name, relative, err := f.name(target, false)
	if err != nil {
		return NativeWAPLinkFileReceipt{}, err
	}
	root, err := f.openSite(ctx, false)
	if err != nil {
		return NativeWAPLinkFileReceipt{}, err
	}
	defer root.Close()
	source, err := nativeAlbumReadFile(root, relative)
	if err != nil {
		return NativeWAPLinkFileReceipt{}, err
	}
	storage, _ := f.storage()
	data, err := nativeAlbumThumbnailData(storage, source, target, width, height, mode)
	if err != nil {
		return NativeWAPLinkFileReceipt{}, err
	}
	return f.write(ctx, root, name, relative, "link-thumbnail", data)
}
