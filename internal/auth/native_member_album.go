package auth

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/legacy"
)

var ErrNativeMemberAlbum = errors.New("native member album dependency or original evidence unavailable")
var ErrNativeMemberAlbumOwner = errors.New("native member album owner admission denied")

type NativeAlbumScope struct{ SiteID, ActorID, ClassID int64 }
type NativeAlbumReceipt struct {
	Stage                                  string
	ID, Rows                               int64
	Attempted, Committed, ReadBackVerified bool
	Path, BeforeSHA256, AfterSHA256        string
	Bytes                                  int64
}
type NativeAlbumMutation struct {
	Operation       string
	Scope           NativeAlbumScope
	ID              int64
	Values          map[string]legacy.Text
	ActorUserIDText legacy.Text
	InitialBook     *WAPAlbumBook
	InitialCategory *WAPAlbumListSubject
	PreviousContent legacy.Text
	Review          int64
}
type NativeAlbumMutationResult struct {
	Info           string
	Book           *WAPAlbumBook
	Category       *WAPAlbumListSubject
	Receipts       []NativeAlbumReceipt
	RetryForbidden bool
}
type NativeAlbumMutationStore interface {
	ReadAlbumPhoto(context.Context, NativeAlbumScope, int64) (*WAPAlbumBook, error)
	ReadAlbumCategory(context.Context, NativeAlbumScope, int64) (*WAPAlbumListSubject, error)
	InsertAlbumCategory(context.Context, NativeAlbumScope, *WAPAlbumListSubject) (NativeAlbumReceipt, error)
	UpdateAlbumCategory(context.Context, NativeAlbumScope, *WAPAlbumListSubject) (NativeAlbumReceipt, error)
	DeleteAlbumCategories(context.Context, NativeAlbumScope, *int64) (NativeAlbumReceipt, error)
	UpdateAlbumPhoto(context.Context, NativeAlbumScope, *WAPAlbumBook) (NativeAlbumReceipt, error)
	DeleteAlbumPhoto(context.Context, NativeAlbumScope, int64) (NativeAlbumReceipt, error)
	IncrementAlbumCounter(context.Context, NativeAlbumScope, int64, bool) (NativeAlbumReceipt, error)
	InsertAlbumReply(context.Context, NativeAlbumScope, *WAPAlbumReply) (NativeAlbumReceipt, error)
	SetAlbumAvatar(context.Context, NativeAlbumScope, legacy.Text) (NativeAlbumReceipt, error)
}
type NativeAlbumMutationSteps struct {
	Store       NativeAlbumMutationStore
	Clock       func() (time.Time, error)
	Elapsed     func(context.Context) (int64, error)
	WaitSeconds int64
	Nickname    legacy.Text
	DeleteFiles func(context.Context, *WAPAlbumBook) (NativeAlbumReceipt, error)
	SetContent  func(legacy.Text) error
	VisitReply  func(context.Context, legacy.Text) error
}

func NativeAlbumScopeValid(s NativeAlbumScope) bool {
	return s.SiteID > 0 && s.ActorID > 0 && s.ClassID >= 0
}

// The latest WapTool.IsNumeric rejects a leading minus, then catches every
// long.Parse error (including overflow). It is not IsDecimal/VB IsNumeric.
func NativeAlbumIsNumeric(v legacy.Text) (bool, error) {
	if len(v) == 0 {
		return false, nil
	}
	if strings.HasPrefix(v.Trim().String(), "-") {
		return false, nil
	}
	_, err := legacy.ParseCLRInt64ZhCN(v)
	return err == nil, nil
}

// The caller supplies values only after native request filtering and the actual
// page/password admission. Original album writes do not have a CSRF gate.
// No request userid can become Scope.ActorID or ActorUserIDText.
func MutateNativeAlbum(ctx context.Context, in NativeAlbumMutation, p NativeAlbumMutationSteps) (out NativeAlbumMutationResult, err error) {
	if ctx == nil || !NativeAlbumScopeValid(in.Scope) || p.Store == nil {
		return out, ErrNativeMemberAlbum
	}
	value := func(name string) legacy.Text {
		v, ok := in.Values[name]
		if !ok || v == nil {
			return legacy.Text{}
		}
		return slices.Clone(v)
	}
	number := func(name string) (int64, error) { return legacy.ParseCLRInt64ZhCN(value(name)) }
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
	switch in.Operation {
	case "category-add":
		order := int64(0)
		numeric, e := NativeAlbumIsNumeric(value("ordernum"))
		if e != nil {
			return out, e
		}
		if numeric {
			order, e = number("ordernum")
			if e != nil {
				return out, e
			}
		}
		model := &WAPAlbumListSubject{SiteID: in.Scope.SiteID, UserID: in.Scope.ActorID, Name: value("subjectname"), OrderNum: order}
		out.Category = model
		if len(model.Name.Trim()) == 0 {
			out.Info = "NULL"
			return out, nil
		}
		r, e := p.Store.InsertAlbumCategory(ctx, in.Scope, model)
		if e := record(r, e); e != nil {
			return out, e
		}
		model.ID = r.ID
		out.Info = "ADDOK"
	case "category-edit":
		var model *WAPAlbumListSubject
		var e error
		if in.InitialCategory != nil {
			copy := *in.InitialCategory
			copy.Name = slices.Clone(copy.Name)
			model = &copy
		} else {
			model, e = p.Store.ReadAlbumCategory(ctx, in.Scope, in.ID)
		}
		if e != nil {
			return out, e
		}
		if model == nil || model.ID != in.ID {
			return out, ErrNativeMemberAlbum
		}
		if model.SiteID != in.Scope.SiteID || strconv.FormatInt(model.UserID, 10) != in.ActorUserIDText.String() {
			return out, ErrNativeMemberAlbumOwner
		}
		model.Name = value("subjectname")
		numeric, e := NativeAlbumIsNumeric(value("ordernum"))
		if e != nil {
			return out, e
		}
		if numeric {
			model.OrderNum, e = number("ordernum")
			if e != nil {
				return out, e
			}
		}
		out.Category = model
		if len(model.Name.Trim()) == 0 {
			out.Info = "NULL"
			return out, nil
		}
		r, e := p.Store.UpdateAlbumCategory(ctx, in.Scope, model)
		if e := record(r, e); e != nil {
			return out, e
		}
		out.Info = "MODOK"
	case "category-delete", "category-clear":
		var id *int64
		if in.Operation == "category-delete" {
			id = &in.ID
		}
		r, e := p.Store.DeleteAlbumCategories(ctx, in.Scope, id)
		if e := record(r, e); e != nil {
			return out, e
		}
		out.Info = "OK"
	case "photo-edit", "photo-move", "photo-delete", "avatar":
		var book *WAPAlbumBook
		var e error
		if in.InitialBook != nil && (in.Operation == "photo-edit" || in.Operation == "avatar") {
			copy := *in.InitialBook
			copy.Title = slices.Clone(copy.Title)
			copy.Content = slices.Clone(copy.Content)
			copy.Image = slices.Clone(copy.Image)
			copy.File = slices.Clone(copy.File)
			book = &copy
		} else {
			book, e = p.Store.ReadAlbumPhoto(ctx, in.Scope, in.ID)
		}
		if e != nil {
			return out, e
		}
		if book == nil || book.ID != in.ID {
			return out, ErrNativeMemberAlbum
		}
		out.Book = book
		// albumlist_change intentionally has no record ownership/site check.
		// Book_View addhead checks maker only; edit/delete check both fields.
		if in.Operation != "photo-move" {
			actorText := in.ActorUserIDText.String()
			if actorText == "" {
				return out, ErrNativeMemberAlbum
			}
			if strconv.FormatInt(book.MakerID, 10) != actorText || in.Operation != "avatar" && book.UserID != in.Scope.SiteID {
				return out, ErrNativeMemberAlbumOwner
			}
		}
		switch in.Operation {
		case "photo-edit":
			book.Title = value("book_title")
			if len(book.Title) > 200 {
				book.Title = append(slices.Clone(book.Title[:200]), legacy.TextFromString("...")...)
			}
			book.Image = value("book_img")
			book.File = value("book_file")
			book.Content = value("book_content")
			book.IsHidden, e = number("ishidden")
			if e != nil {
				return out, e
			}
			book.ClassID, e = number("toclassid")
			if e != nil {
				return out, e
			}
			book.SmallType, e = number("smalltypeid")
			if e != nil {
				return out, e
			}
			if len(book.Title.Trim()) == 0 {
				out.Info = "NULL"
				return out, nil
			}
			r, e := p.Store.UpdateAlbumPhoto(ctx, in.Scope, book)
			if e := record(r, e); e != nil {
				return out, e
			}
		case "photo-move":
			target := value("tosmalltypeid")
			if len(target) == 0 {
				target = value("smalltypeid")
			}
			book.SmallType, e = legacy.ParseCLRInt64ZhCN(target)
			if e != nil {
				return out, e
			}
			book.ClassID, e = number("toclassid")
			if e != nil {
				return out, e
			}
			if len(value("smalltypeid")) == 0 {
				out.Info = "NULL"
				return out, nil
			}
			r, e := p.Store.UpdateAlbumPhoto(ctx, in.Scope, book)
			if e := record(r, e); e != nil {
				return out, e
			}
		case "photo-delete":
			if p.DeleteFiles == nil {
				return out, ErrNativeMemberAlbum
			}
			r, e := p.DeleteFiles(ctx, book)
			if e := record(r, e); e != nil {
				return out, e
			}
			r, e = p.Store.DeleteAlbumPhoto(ctx, in.Scope, in.ID)
			if e := record(r, e); e != nil {
				return out, e
			}
		case "avatar":
			r, e := p.Store.SetAlbumAvatar(ctx, in.Scope, append(legacy.TextFromString("album/"), book.Image...))
			if e := record(r, e); e != nil {
				return out, e
			}
		}
		out.Info = "OK"
	case "reply":
		content := value("content")
		if len(content.Trim()) == 0 {
			out.Info = "NULL"
			return out, nil
		}
		if strings.Contains(content.String(), "$(") {
			out.Info = "ERR_FORMAT"
			return out, nil
		}
		if in.PreviousContent != nil && slices.Equal(content, in.PreviousContent) {
			out.Info = "REPEAT"
			return out, nil
		}
		if p.WaitSeconds != 0 {
			if p.Elapsed == nil {
				return out, ErrNativeMemberAlbum
			}
			elapsed, e := p.Elapsed(ctx)
			if e != nil {
				return out, e
			}
			if p.WaitSeconds > elapsed {
				out.Info = "WAITING"
				return out, nil
			}
		}
		if p.Clock == nil || p.SetContent == nil || p.VisitReply == nil || p.Nickname == nil {
			return out, ErrNativeMemberAlbum
		}
		r, e := p.Store.IncrementAlbumCounter(ctx, in.Scope, in.ID, true)
		if e := record(r, e); e != nil {
			return out, e
		}
		now, e := p.Clock()
		if e != nil {
			return out, e
		}
		date, e := legacy.CLRBusinessDateTime(now, 0)
		if e != nil {
			return out, e
		}
		model := &WAPAlbumReply{DeviceID: legacy.TextFromString(strconv.FormatInt(in.Scope.SiteID, 10)), UserID: in.Scope.ActorID, Nickname: slices.Clone(p.Nickname), ClassID: in.Scope.ClassID, BookID: in.ID, Content: content, Date: date, IsCheck: in.Review}
		r, e = p.Store.InsertAlbumReply(ctx, in.Scope, model)
		if e := record(r, e); e != nil {
			return out, e
		}
		out.Info = "OK"
		if e := p.SetContent(slices.Clone(content)); e != nil {
			return out, e
		}
		out.RetryForbidden = true
		if len(content) > 10 {
			content = append(slices.Clone(content[:10]), legacy.TextFromString("...")...)
		}
		if e := p.VisitReply(ctx, content); e != nil {
			return out, e
		}
	default:
		return out, ErrNativeMemberAlbum
	}
	return out, nil
}
