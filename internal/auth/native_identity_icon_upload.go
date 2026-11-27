package auth

import (
	"context"
	"errors"
	"io"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrNativeIdentityIconUpload = errors.New("native identity icon upload dependencies are unavailable")

type NativeIdentityIconUploadStore interface {
	UpdateAlbumSpace(context.Context, NativeAlbumScope, int64) (NativeAlbumReceipt, error)
	InsertAlbumUploadLog(context.Context, NativeAlbumScope, WAPAlbumUploadLog) (NativeAlbumReceipt, error)
}

type NativeIdentityIconUploadSteps struct {
	Store           NativeIdentityIconUploadStore
	Clock           func() (legacy.CLRDateTimeValue, error)
	DatePath        func() (legacy.Text, error)
	Extension       func(legacy.Text) (legacy.Text, error)
	IndexOf         WAPCultureIndexOf
	EnsureDirectory func(context.Context, legacy.Text) error
	SaveStream      func(context.Context, legacy.Text, io.Reader, int64) (NativeAlbumReceipt, error)
}

type NativeIdentityIconUploadInput struct {
	Scope       NativeAlbumScope
	Site        *SiteInfo
	SubjectName legacy.Text
	Files       []NativeAlbumUploadFile
}

type NativeIdentityIconUploadResult struct {
	SubjectName                        legacy.Text
	INFO                               string
	Aborted, Attempted, RetryForbidden bool
	Receipts                           []NativeAlbumReceipt
	SavedURLs                          []legacy.Text
}

// Preserve the original independent quota/log/file prefix, including quota
// notices that do not stop saving and the two separate date-path observations.
func UploadNativeIdentityIcons(ctx context.Context, in NativeIdentityIconUploadInput, p NativeIdentityIconUploadSteps) (out NativeIdentityIconUploadResult, err error) {
	out.SubjectName = slices.Clone(in.SubjectName)
	defer func() {
		if err != nil && out.Attempted {
			out.RetryForbidden = true
		}
	}()
	if ctx == nil || !NativeAlbumScopeValid(in.Scope) || in.Site == nil || in.Site.UserID != in.Scope.SiteID ||
		p.Store == nil || p.Clock == nil || p.DatePath == nil || p.Extension == nil || p.IndexOf == nil || p.EnsureDirectory == nil || p.SaveStream == nil {
		return out, ErrNativeIdentityIconUpload
	}
	text := legacy.TextFromString
	prefix := "/UploadFiles/" + strconv.FormatInt(in.Scope.SiteID, 10) + "/"
	receipt := func(value NativeAlbumReceipt, cause error) error {
		out.Receipts = append(out.Receipts, value)
		out.Attempted = out.Attempted || value.Attempted
		if cause != nil {
			return cause
		}
		if !value.Committed || !value.ReadBackVerified {
			return ErrNativeIdentityIconUpload
		}
		return nil
	}
	for index, file := range in.Files {
		if len(file.Name) == 0 {
			break
		}
		lower, e := legacy.CLRLowerZhCN(file.Name)
		if e != nil {
			break
		}
		extension, e := p.Extension(lower)
		if e != nil {
			break
		} // FileInfo failure is swallowed and breaks, not skipped.
		if file.Length < 0 || file.Reader == nil {
			return out, ErrNativeIdentityIconUpload
		}
		size := file.Length / 1024
		space := in.Site.MySpace + size // Source uses the original site snapshot per file.
		now, e := p.Clock()
		if e != nil {
			return out, e
		}
		clockText, e := legacy.NativeIdentityIconClockText(now)
		if e != nil {
			return out, e
		}
		name := strconv.FormatInt(in.Scope.ActorID, 10) + "-" + clockText.String() + strconv.Itoa(index) + extension.String()
		date, e := p.DatePath()
		if e != nil {
			return out, e
		}
		url := text(prefix + date.String() + name)
		lowerExtension, e := legacy.CLRLowerZhCN(extension.Replace(".", ""))
		if e != nil {
			return out, e
		}
		position, e := p.IndexOf(text("|jpg|jpeg|gif|png|"), lowerExtension)
		if e != nil {
			return out, e
		}
		if position < 0 {
			out.INFO, out.Aborted = "NULL", true
			return out, nil
		}
		if space > in.Site.SiteSpace*1024 {
			out.INFO = "NOTSPACE"
		} else if size > in.Site.MaxFileSize {
			out.INFO = "MAXFILE"
		}
		r, e := p.Store.UpdateAlbumSpace(ctx, in.Scope, space)
		if e := receipt(r, e); e != nil {
			return out, e
		}
		entry := WAPAlbumUploadLog{SiteID: text(strconv.FormatInt(in.Scope.SiteID, 10)), UserID: text(strconv.FormatInt(in.Scope.ActorID, 10)),
			ClassID: text("1"), Title: text("\u8eab\u4efd\u56fe\u6807"), Extension: slices.Clone(extension),
			Size: text(strconv.FormatInt(size, 10)), Path: slices.Clone(url), IsCheck: text(strconv.FormatInt(in.Site.IsCheck, 10))}
		r, e = p.Store.InsertAlbumUploadLog(ctx, in.Scope, entry)
		if e := receipt(r, e); e != nil {
			return out, e
		}
		date, e = p.DatePath()
		if e != nil {
			return out, e
		}
		directory := text(prefix + date.String())
		out.Attempted = true
		if e := p.EnsureDirectory(ctx, directory); e != nil {
			return out, e
		}
		reader, e := file.Reader()
		if e != nil {
			return out, e
		}
		if reader == nil {
			return out, ErrNativeIdentityIconUpload
		}
		r, e = p.SaveStream(ctx, text(directory.String()+name), reader, file.Length)
		if closer, ok := reader.(io.Closer); ok {
			e = errors.Join(e, closer.Close())
		}
		if e := receipt(r, e); e != nil {
			return out, e
		}
		out.SubjectName = slices.Clone(url)
		out.SavedURLs = append(out.SavedURLs, slices.Clone(url))
	}
	return out, nil
}
