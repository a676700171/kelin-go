package auth

import (
	"context"
	"errors"
	"io"
	"slices"
	"strconv"
	"time"

	"kelin-go/internal/legacy"
)

type NativeAlbumUploadFile struct {
	Name   legacy.Text
	Data   []byte
	Length int64
	Reader func() (io.Reader, error)
}
type NativeAlbumUploadInput struct {
	Scope                                                                                 NativeAlbumScope
	Site                                                                                  *SiteInfo
	Nickname                                                                              legacy.Text
	Title, Content, ClassText, SmallTypeText, HiddenText, Width, Height, DeniedExtensions legacy.Text
	Files                                                                                 []NativeAlbumUploadFile
	Host                                                                                  string
}
type NativeAlbumUploadStore interface {
	UpdateAlbumSpace(context.Context, NativeAlbumScope, int64) (NativeAlbumReceipt, error)
	InsertAlbumUploadLog(context.Context, NativeAlbumScope, WAPAlbumUploadLog) (NativeAlbumReceipt, error)
	InsertAlbumPhoto(context.Context, NativeAlbumScope, *WAPAlbumBook) (NativeAlbumReceipt, error)
	AlbumUploadLock(context.Context, NativeAlbumScope) (int64, error)
}
type NativeAlbumUploadSteps struct {
	Store           NativeAlbumUploadStore
	Clock           func() (time.Time, error)
	DatePath        func() (legacy.Text, error)
	Extension       func(legacy.Text) (legacy.Text, error)
	IndexOf         WAPCultureIndexOf
	EnsureDirectory func(context.Context, legacy.Text) error
	SaveAs          func(context.Context, legacy.Text, []byte) (NativeAlbumReceipt, error)
	SaveStream      func(context.Context, legacy.Text, io.Reader, int64) (NativeAlbumReceipt, error)
	Thumbnail       func(context.Context, legacy.Text, legacy.Text, int32, int32, string) (NativeAlbumReceipt, error)
	Watermark       func(context.Context, legacy.Text, string, legacy.Text, int64, legacy.Text) (NativeAlbumReceipt, error)
	Action8         func(context.Context) ([]NativeAlbumReceipt, string, error)
}
type NativeAlbumUploadResult struct {
	Info, ActionMessage  string
	Book                 *WAPAlbumBook
	Files                []legacy.Text
	Receipts             []NativeAlbumReceipt
	SwallowedImageErrors []error
	RetryForbidden       bool
}

// This is the latest page's real nontransactional sequence, not the old F/S
// upload profiles. Early validation after a file may retain quota/log/files.
func SubmitNativeAlbumUpload(ctx context.Context, in NativeAlbumUploadInput, p NativeAlbumUploadSteps) (out NativeAlbumUploadResult, err error) {
	if ctx == nil || !NativeAlbumScopeValid(in.Scope) || in.Site == nil || in.Site.UserID != in.Scope.SiteID || in.Nickname == nil || p.Store == nil || p.Clock == nil || p.DatePath == nil || p.Extension == nil || p.IndexOf == nil || p.EnsureDirectory == nil || p.SaveAs == nil || p.Thumbnail == nil || p.Watermark == nil || p.Action8 == nil {
		return out, ErrNativeMemberAlbum
	}
	x := legacy.TextFromString
	join := func(parts ...legacy.Text) legacy.Text {
		var v legacy.Text
		for _, t := range parts {
			v = append(v, t...)
		}
		return v
	}
	relative := func(name legacy.Text) (legacy.Text, error) {
		date, e := p.DatePath()
		if e != nil {
			return nil, e
		}
		return join(x("upload/"+strconv.FormatInt(in.Scope.SiteID, 10)+"/"), date, name), nil
	}
	directory, e := relative(x(""))
	if e != nil {
		return out, e
	}
	if e := p.EnsureDirectory(ctx, directory); e != nil {
		return out, e
	}
	record := func(r NativeAlbumReceipt, e error) error {
		out.Receipts = append(out.Receipts, r)
		out.RetryForbidden = out.RetryForbidden || r.Attempted
		if e != nil {
			return e
		}
		if !r.Committed || !r.ReadBackVerified {
			return ErrNativeMemberAlbum
		}
		return nil
	}
	log := func(ext legacy.Text, size int64, path legacy.Text) error {
		entry := WAPAlbumUploadLog{SiteID: x(strconv.FormatInt(in.Scope.SiteID, 10)), UserID: x(strconv.FormatInt(in.Scope.ActorID, 10)), ClassID: x("1"), Title: x("\u76f8\u518c\u4e0a\u4f20"), Extension: ext, Size: x(strconv.FormatInt(size, 10)), Path: join(x("album/"), path), IsCheck: x(strconv.FormatInt(in.Site.IsCheck, 10))}
		r, e := p.Store.InsertAlbumUploadLog(ctx, in.Scope, entry)
		return record(r, e)
	}
	contains := func(source, value legacy.Text) (bool, error) { n, e := p.IndexOf(source, value); return n >= 0, e }
	slot := func(n int) legacy.Text { return nativeAlbumVersionPart(in.Site.Version, n) }
	var total int64
	ext, image, urls := x(""), x(""), x("")
	for index, file := range in.Files {
		if len(file.Name) == 0 {
			break
		}
		lower, e := legacy.CLRLowerZhCN(file.Name)
		if e != nil {
			return out, e
		}
		ext, e = p.Extension(lower)
		// Latest FileInfo construction catch breaks the loop. Explicit
		// capability/pending errors must not be mistaken for CLR exceptions.
		if e != nil {
			if !NativeAlbumOriginalPathException(e) {
				return out, e
			}
			break
		}
		length := int64(len(file.Data))
		if file.Reader != nil {
			length = file.Length
			if length < 0 || p.SaveStream == nil {
				return out, ErrNativeMemberAlbum
			}
		}
		size := length / 1024
		total += size
		space := in.Site.MySpace + size
		now, e := p.Clock()
		if e != nil {
			return out, e
		}
		name := x(strconv.FormatInt(in.Scope.ActorID, 10) + "_" + now.In(legacy.Shanghai()).Format("150405") + strconv.Itoa(index))
		name = join(name, ext).Replace(";", "_").Replace("'", "_").Replace(" ", "")
		path, e := relative(name)
		if e != nil {
			return out, e
		}
		noDot := ext.Replace(".", "")
		allow, e := legacy.CLRLowerZhCN(x(in.Site.UpFileType))
		if e != nil {
			return out, e
		}
		lowered, e := legacy.CLRLowerZhCN(noDot)
		if e != nil {
			return out, e
		}
		listed, e := contains(allow, lowered)
		if e != nil {
			return out, e
		}
		ascii, e := legacy.CLRIsNotChineseZhCN(noDot)
		if e != nil {
			return out, e
		}
		denied, e := contains(in.DeniedExtensions, lowered)
		if e != nil {
			return out, e
		}
		if !listed || !ascii || denied {
			out.Info = "EXTERR"
			break
		}
		if space > in.Site.SiteSpace*1024 {
			out.Info = "NOTSPACE"
		} else if size > in.Site.MaxFileSize {
			out.Info = "MAXFILE"
		}
		if out.Info != "" {
			return out, nil
		}
		r, e := p.Store.UpdateAlbumSpace(ctx, in.Scope, space)
		if e := record(r, e); e != nil {
			return out, e
		}
		if e := log(ext, size, path); e != nil {
			return out, e
		}
		// SaveAs uses the initial directory, whereas logged relative paths
		// observe GetDatePathString again, preserving the midnight boundary.
		target := join(directory, name)
		if file.Reader != nil {
			var reader io.Reader
			reader, e = file.Reader()
			if e != nil {
				return out, e
			}
			r, e = p.SaveStream(ctx, target, reader, length)
		} else {
			r, e = p.SaveAs(ctx, target, file.Data)
		}
		if e := record(r, e); e != nil {
			return out, e
		}
		urls = join(urls, path, x("|"))
		out.Files = append(out.Files, slices.Clone(path))
		imageType, e := contains(x(".gif|.jpg|.jpeg|.png|.bmp"), ext)
		if e != nil {
			return out, e
		}
		thumbnail := func(source, dest legacy.Text, width, height int32, mode string) error {
			r, e := p.Thumbnail(ctx, source, dest, width, height, mode)
			out.Receipts = append(out.Receipts, r)
			out.RetryForbidden = out.RetryForbidden || r.Attempted
			// Latest MakeThumbnail's catch(Exception) is empty. Preserve it
			// with a diagnostic; never fabricate a generated-file receipt.
			if errors.Is(e, ErrNativeMemberAlbum) {
				return e
			}
			if e != nil {
				out.SwallowedImageErrors = append(out.SwallowedImageErrors, e)
				return nil
			}
			if !r.Committed || !r.ReadBackVerified {
				return ErrNativeMemberAlbum
			}
			return nil
		}
		if imageType {
			if len(in.Width) != 0 || len(in.Height) != 0 {
				var w, h int32
				if len(in.Width) != 0 {
					w, e = wapBookViewParseInt32(in.Width)
					if e != nil {
						return out, e
					}
				}
				if len(in.Height) != 0 {
					h, e = wapBookViewParseInt32(in.Height)
					if e != nil {
						return out, e
					}
				}
				mode := "HW"
				if len(in.Height) == 0 {
					mode = "W"
				} else if len(in.Width) == 0 {
					mode = "H"
				}
				if e := thumbnail(target, target, w, h, mode); e != nil {
					return out, e
				}
			}
			waterType, e := contains(x(".jpg|.jpeg|.png|.bmp"), ext)
			if e != nil {
				return out, e
			}
			if slot(4).String() == "1" && waterType {
				font := slot(13)
				numeric, e := NativeAlbumIsNumeric(font)
				if e != nil {
					return out, e
				}
				if !numeric {
					font = x("0")
				}
				fontSize, e := legacy.ParseCLRInt64ZhCN(font)
				if e != nil {
					return out, e
				}
				r, e := p.Watermark(ctx, target, in.Host, slot(12), fontSize, slot(16))
				if e := record(r, e); e != nil {
					return out, e
				}
			}
		}
		if index == 0 {
			width, height := slot(8), slot(9)
			numeric, e := NativeAlbumIsNumeric(width)
			if e != nil {
				return out, e
			}
			if !numeric {
				width = x("130")
			}
			numeric, e = NativeAlbumIsNumeric(height)
			if e != nil {
				return out, e
			}
			if !numeric {
				height = x("0")
			}
			w, e := wapBookViewParseInt32(width)
			if e != nil {
				return out, e
			}
			h, e := wapBookViewParseInt32(height)
			if e != nil {
				return out, e
			}
			w = max(int32(50), min(int32(500), w))
			h = min(int32(500), h)
			mode := "HW"
			if h == 0 {
				mode = "W"
			}
			if e := thumbnail(target, join(directory, x("S"), name), w, h, mode); e != nil {
				return out, e
			}
			image, e = relative(join(x("S"), name))
			if e != nil {
				return out, e
			}
			if e := log(ext, size, image); e != nil {
				return out, e
			}
		}
	}
	if out.Info != "" {
		return out, nil
	}
	if in.Title == nil {
		return out, legacy.ErrCLRNullString
	}
	if len(in.Title.Trim()) < 3 {
		out.Info = "NULL"
		return out, nil
	}
	invalid, e := contains(in.Title, x("$("))
	if e != nil {
		return out, e
	}
	if invalid {
		out.Info = "ERR_FORMAT"
		return out, nil
	}
	locked, e := p.Store.AlbumUploadLock(ctx, in.Scope)
	if e != nil {
		return out, e
	}
	if locked > -1 {
		out.Info = "LOCK"
		return out, nil
	}
	class := in.ClassText
	if len(class) == 0 {
		class = x("0")
	}
	small := in.SmallTypeText
	if len(small) == 0 {
		small = x("0")
	}
	book := &WAPAlbumBook{UserID: in.Scope.SiteID, MakerID: in.Scope.ActorID, Title: slices.Clone(in.Title), Author: slices.Clone(in.Nickname), Ext: ext.Replace(".", ""), Size: x(strconv.FormatInt(total, 10)), Image: image, File: urls, Content: slices.Clone(in.Content), IsCheck: in.Site.IsCheck}
	book.ClassID, e = legacy.ParseCLRInt64ZhCN(class)
	if e != nil {
		return out, e
	}
	book.SmallType, e = legacy.ParseCLRInt64ZhCN(small)
	if e != nil {
		return out, e
	}
	book.IsHidden, e = legacy.ParseCLRInt64ZhCN(in.HiddenText)
	if e != nil {
		return out, e
	}
	now, e := p.Clock()
	if e != nil {
		return out, e
	}
	book.Date, e = legacy.CLRBusinessDateTime(now, 0)
	if e != nil {
		return out, e
	}
	r, e := p.Store.InsertAlbumPhoto(ctx, in.Scope, book)
	if e := record(r, e); e != nil {
		return out, e
	}
	book.ID = r.ID
	out.Book = book
	out.Info = "OK"
	receipts, message, e := p.Action8(ctx)
	out.Receipts = append(out.Receipts, receipts...)
	for _, r := range receipts {
		out.RetryForbidden = out.RetryForbidden || r.Attempted
	}
	out.ActionMessage = message
	return out, e
}

func nativeAlbumVersionPart(version string, slot int) legacy.Text {
	start, index := 0, 0
	for i := 0; i <= len(version); i++ {
		if i != len(version) && version[i] != '|' {
			continue
		}
		if index == slot {
			return legacy.TextFromString(version[start:i])
		}
		start = i + 1
		index++
	}
	return legacy.TextFromString("")
}

// A concrete native path exception can opt into the original FileInfo catch.
// Errors representing unimplemented capabilities must leave this false.
func NativeAlbumOriginalPathException(err error) bool {
	type clr interface{ CLRType() string }
	var value clr
	return errors.As(err, &value) && (value.CLRType() == "System.ArgumentException" || value.CLRType() == "System.ArgumentNullException" || value.CLRType() == "System.NotSupportedException" || value.CLRType() == "System.IO.PathTooLongException")
}
