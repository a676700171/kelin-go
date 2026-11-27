package httpapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type nativeAlbumContextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r nativeAlbumContextReader) Read(buffer []byte) (int, error) {
	if e := r.ctx.Err(); e != nil {
		return 0, e
	}
	return r.reader.Read(buffer)
}
func nativeAlbumFileSHA(root *os.Root, name string) (hash string, size int64, err error) {
	file, e := root.Open(filepath.FromSlash(name))
	if e != nil {
		return "", 0, e
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	info, e := file.Stat()
	if e != nil {
		return "", 0, e
	}
	if !info.Mode().IsRegular() {
		return "", 0, auth.ErrNativeMemberAlbum
	}
	digest := sha256.New()
	size, e = io.Copy(digest, file)
	if e != nil {
		return "", size, e
	}
	return strings.ToUpper(hex.EncodeToString(digest.Sum(nil))), size, nil
}
func (f NativeAlbumFiles) backupFile(ctx context.Context, source *os.Root, name, hash string) (err error) {
	backup, e := os.OpenRoot(f.BackupRoot)
	if e != nil {
		return e
	}
	defer func() { err = errors.Join(err, backup.Close()) }()
	destination := hash + ".original"
	file, e := backup.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(e, os.ErrExist) {
		actual, _, e := nativeAlbumFileSHA(backup, destination)
		if e != nil {
			return e
		}
		if actual != hash {
			return auth.ErrNativeMemberAlbum
		}
		return nil
	}
	if e != nil {
		return e
	}
	input, e := source.Open(filepath.FromSlash(name))
	if e != nil {
		return errors.Join(e, file.Close())
	}
	_, copyErr := io.Copy(file, nativeAlbumContextReader{ctx: ctx, reader: input})
	e = errors.Join(copyErr, input.Close(), file.Close())
	if e != nil {
		return e
	}
	actual, _, e := nativeAlbumFileSHA(backup, destination)
	if e != nil {
		return e
	}
	if actual != hash {
		return auth.ErrNativeMemberAlbum
	}
	return nil
}
func (f NativeAlbumFiles) SaveStream(ctx context.Context, value legacy.Text, reader io.Reader, length int64) (out auth.NativeAlbumReceipt, err error) {
	out.Stage = "album-file-save"
	if ctx == nil || reader == nil || length < 0 {
		return out, auth.ErrNativeMemberAlbum
	}
	name, e := nativeAlbumFileName(value)
	if e != nil {
		return out, e
	}
	out.Path = name
	root, e := f.open()
	if e != nil {
		return out, e
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	before, _, e := nativeAlbumFileSHA(root, name)
	if e == nil {
		out.BeforeSHA256 = before
		if e := f.backupFile(ctx, root, name, before); e != nil {
			return out, e
		}
	} else if !errors.Is(e, os.ErrNotExist) {
		return out, e
	}
	if e := ctx.Err(); e != nil {
		return out, e
	}
	out.Attempted = true
	output, e := root.OpenFile(filepath.FromSlash(name), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
	if e != nil {
		return out, e
	}
	digest := sha256.New()
	count, copyErr := io.Copy(io.MultiWriter(output, digest), io.LimitReader(nativeAlbumContextReader{ctx: ctx, reader: reader}, length+1))
	e = errors.Join(copyErr, output.Close())
	out.Bytes = count
	if e != nil {
		return out, e
	}
	if count != length {
		return out, io.ErrUnexpectedEOF
	}
	out.Committed = true
	out.AfterSHA256 = strings.ToUpper(hex.EncodeToString(digest.Sum(nil)))
	actual, size, e := nativeAlbumFileSHA(root, name)
	if e != nil {
		return out, e
	}
	if actual != out.AfterSHA256 || size != length {
		return out, auth.ErrNativeMemberAlbum
	}
	out.ReadBackVerified = true
	out.Rows = 1
	return out, nil
}
