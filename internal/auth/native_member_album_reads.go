package auth

import (
	"context"
	"math"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

type NativeAlbumReadStore interface {
	ReadAlbumPhoto(context.Context, NativeAlbumScope, int64) (*WAPAlbumBook, error)
	ReadAlbumCategory(context.Context, NativeAlbumScope, int64) (*WAPAlbumListSubject, error)
	ReadAlbumCategories(context.Context, NativeAlbumScope, int64) ([]*WAPAlbumListSubject, error)
	ListAlbumPhotos(context.Context, NativeAlbumScope, WAPMyAlbumQuery, bool) ([]*WAPAlbumBook, error)
	CountAlbumPhotos(context.Context, NativeAlbumScope, legacy.Text, bool) (int64, error)
	ListAlbumReplies(context.Context, NativeAlbumScope, WAPMyAlbumQuery) ([]*WAPAlbumReply, error)
	CountAlbumReplies(context.Context, NativeAlbumScope, legacy.Text) (int64, error)
	ReadAlbumPreviousNext(context.Context, NativeAlbumScope, int64) ([]*WAPAlbumBook, error)
}

type NativeAlbumListInput struct {
	Scope                                    NativeAlbumScope
	ActorText, TargetText, SmallTypeText     legacy.Text
	Action, SearchType, Key, Page, TotalHint legacy.Text
	Public                                   bool
	DefaultPageSize, ClassPageSize           int64
}

type NativeAlbumListResult struct {
	Query                                                      WAPMyAlbumQuery
	Total, PageSize, CurrentPage, Index, TargetID, SmallTypeID int64
	Rows                                                       []*WAPAlbumBook
	Category                                                   *WAPAlbumListSubject
	EscapedSearchKey                                           legacy.Text
}

// A raw getTotal is an original stored-procedure hint, not a live recount.
// Selection precedes conversion of model fields, including nullable counters.
func ReadNativeAlbumList(ctx context.Context, in NativeAlbumListInput, store NativeAlbumReadStore) (out NativeAlbumListResult, err error) {
	if ctx == nil || store == nil || in.Scope.SiteID <= 0 || in.Scope.ActorID < 0 || in.Scope.ClassID < 0 {
		return out, ErrNativeMemberAlbum
	}
	x := legacy.TextFromString
	n := func(v int64) legacy.Text { return x(strconv.FormatInt(v, 10)) }
	join := func(parts ...legacy.Text) legacy.Text {
		var v legacy.Text
		for _, p := range parts {
			v = append(v, p...)
		}
		return v
	}
	out.PageSize = in.DefaultPageSize
	where := join(x(" userid="), n(in.Scope.SiteID))
	order := x("id")
	if in.Public {
		where = join(x("ischeck=0 and ishidden=0 and userid="), n(in.Scope.SiteID))
		action := in.Action.String()
		if action != "new" && action != "hot" && action != "search" {
			action = "class"
		}
		if action == "class" {
			if in.ClassPageSize >= 1 {
				out.PageSize = in.ClassPageSize
			}
			if in.Scope.ClassID != 0 {
				where = join(where, x(" and book_classid="), n(in.Scope.ClassID))
			}
		} else if in.Scope.ClassID != 0 {
			where = join(where, x(" and book_classid in (select classid from [class] where childid="), n(in.Scope.ClassID), x(" union select '"), n(in.Scope.ClassID), x("')"))
		}
		if action == "hot" {
			order = x("book_click")
		}
		if action == "search" {
			key := in.Key.Replace("[", "[[]").Replace("%", "[%]").Replace("_", "[_]")
			out.EscapedSearchKey = slices.Clone(key)
			if len(key.Trim()) != 0 {
				switch in.SearchType.String() {
				case "title":
					where = join(where, x(" and book_title like '%"), key, x("%'"))
				case "author":
					where = join(where, x(" and book_author like '%"), key, x("%'"))
				case "days":
					numeric, e := NativeAlbumIsNumeric(key)
					if e != nil {
						return out, e
					}
					if !numeric {
						key = x("0")
					}
					where = join(where, x(" and (DATEDIFF(dd, book_date, GETDATE()) < "), key, x(")"))
				}
			}
		}
	} else {
		target := slices.Clone(in.TargetText)
		if len(target) == 0 {
			target = slices.Clone(in.ActorText)
		}
		out.TargetID, err = legacy.ParseCLRInt64ZhCN(target)
		if err != nil {
			return out, err
		}
		where = join(where, x(" and makerid="), target)
		if in.Scope.ActorID == 0 || !slices.Equal(target, in.ActorText) {
			where = join(where, x(" and ishidden=0"))
		}
		small := slices.Clone(in.SmallTypeText)
		numeric, e := NativeAlbumIsNumeric(small)
		if e != nil {
			return out, e
		}
		if !numeric {
			small = x("0")
		}
		if len(small) != 0 && small.String() != "0" {
			out.SmallTypeID, err = legacy.ParseCLRInt64ZhCN(small)
			if err != nil {
				return out, err
			}
			where = join(where, x(" and smalltype="), small)
		}
		if len(in.Key.Trim()) != 0 {
			where = join(where, x(" and book_title like '%"), in.Key, x("%'"))
		}
	}
	if out.PageSize < math.MinInt32 || out.PageSize > math.MaxInt32 {
		return out, legacy.ErrCLROverflow
	}
	if len(in.TotalHint) != 0 {
		out.Total, err = legacy.ParseCLRInt64ZhCN(in.TotalHint)
	} else {
		out.Total, err = store.CountAlbumPhotos(ctx, in.Scope, where, in.Public)
	}
	if err != nil {
		return out, err
	}
	out.CurrentPage = 1
	if len(in.Page) != 0 {
		if in.Public {
			var p int32
			p, err = wapBookViewParseInt32(in.Page)
			out.CurrentPage = int64(p)
		} else {
			out.CurrentPage, err = legacy.ParseCLRInt64ZhCN(in.Page)
		}
		if err != nil {
			return out, err
		}
	}
	out.CurrentPage, err = WAPCheckCurrentPage(out.Total, out.PageSize, out.CurrentPage)
	if err != nil {
		return out, err
	}
	out.Index = out.PageSize * (out.CurrentPage - 1)
	out.Query = WAPMyAlbumQuery{PageSize: out.PageSize, PageIndex: out.CurrentPage, Where: where, Fields: x("*"), OrderField: order, TotalCount: out.Total, OrderType: 1, ReferenceTemplate: true}
	out.Rows, err = store.ListAlbumPhotos(ctx, in.Scope, out.Query, in.Public)
	if err != nil {
		return out, err
	}
	if !in.Public && out.SmallTypeID != 0 {
		out.Category, err = store.ReadAlbumCategory(ctx, in.Scope, out.SmallTypeID)
	}
	return out, err
}

type NativeAlbumOverviewResult struct {
	TargetID   int64
	Photos     []*WAPAlbumBook
	Categories []*WAPAlbumListSubject
}

func ReadNativeAlbumOverview(ctx context.Context, scope NativeAlbumScope, target legacy.Text, store NativeAlbumReadStore) (out NativeAlbumOverviewResult, err error) {
	if scope.SiteID <= 0 || scope.ActorID < 0 || store == nil {
		return out, ErrNativeMemberAlbum
	}
	if len(target) == 0 {
		out.TargetID = scope.ActorID
	} else {
		out.TargetID, err = legacy.ParseCLRInt64ZhCN(target)
		if err != nil {
			return out, err
		}
	}
	x := legacy.TextFromString
	where := x("userid=" + strconv.FormatInt(scope.SiteID, 10) + " and ishidden=0 and makerid=" + strconv.FormatInt(out.TargetID, 10))
	q := WAPMyAlbumQuery{PageSize: 5, PageIndex: 1, Where: where, Fields: x("*"), OrderField: x("id"), TotalCount: 100, OrderType: 1, ReferenceTemplate: true}
	out.Photos, err = store.ListAlbumPhotos(ctx, scope, q, false)
	if err != nil {
		return out, err
	}
	out.Categories, err = store.ReadAlbumCategories(ctx, scope, out.TargetID)
	return out, err
}

type NativeAlbumContentInput struct {
	Content, View, Leave  legacy.Text
	PageSize, CurrentPage int32
}
type NativeAlbumContentResult struct {
	Content                legacy.Text
	TotalPage, CurrentPage int32
}

func SliceNativeAlbumContent(in NativeAlbumContentInput) (out NativeAlbumContentResult, err error) {
	if in.Content == nil {
		return out, legacy.ErrCLRNullString
	}
	out.Content, out.CurrentPage = slices.Clone(in.Content), max(in.CurrentPage, 1)
	if in.View.String() == "all" {
		out.Content = out.Content.Replace("[next]", "")
		return out, nil
	}
	marker := legacy.TextFromString("[next]")
	index := -1
	for i := 0; i+len(marker) <= len(out.Content); i++ {
		if slices.Equal(out.Content[i:i+len(marker)], marker) {
			index = i
			break
		}
	}
	if index > 0 {
		// U+FF3E is the original intermediate delimiter; pre-existing units
		// with that value are split too, not only newly replaced markers.
		content := out.Content.Replace("[next]", "\uff3e")
		var parts []legacy.Text
		start := 0
		for i, unit := range content {
			if unit == 0xff3e {
				parts = append(parts, slices.Clone(content[start:i]))
				start = i + 1
			}
		}
		parts = append(parts, slices.Clone(content[start:]))
		out.TotalPage = int32(len(parts))
		if len(parts[len(parts)-1]) == 0 {
			out.TotalPage--
		}
		if len(in.Leave) != 0 {
			leave, e := wapBookViewParseInt32(in.Leave)
			if e != nil {
				return out, e
			}
			if leave < out.TotalPage {
				if leave < 0 {
					return out, ErrNativeMemberAlbum
				}
				out.Content = legacy.Text{}
				for _, p := range parts[leave:out.TotalPage] {
					out.Content = append(out.Content, p...)
				}
			} else {
				out.Content = content
			}
		} else {
			if out.CurrentPage <= 0 || int(out.CurrentPage) > len(parts) {
				return out, ErrNativeMemberAlbum
			}
			out.Content = slices.Clone(parts[out.CurrentPage-1])
		}
	} else {
		if in.PageSize == 0 || in.PageSize < 0 {
			return out, ErrNativeMemberAlbum
		}
		out.TotalPage = int32(len(out.Content)) / in.PageSize
		if int32(len(out.Content)) > out.TotalPage*in.PageSize {
			out.TotalPage++
		}
		if len(in.Leave) != 0 {
			leave, e := wapBookViewParseInt32(in.Leave)
			if e != nil {
				return out, e
			}
			start := leave * in.PageSize
			if start < int32(len(out.Content)) {
				if start < 0 {
					return out, ErrNativeMemberAlbum
				}
				out.Content = slices.Clone(out.Content[start:])
			}
		} else if out.TotalPage > 1 {
			if out.CurrentPage >= out.TotalPage {
				out.CurrentPage = out.TotalPage
				out.Content = slices.Clone(out.Content[(out.CurrentPage-1)*in.PageSize:])
			} else {
				out.Content = slices.Clone(out.Content[(out.CurrentPage-1)*in.PageSize : out.CurrentPage*in.PageSize])
			}
		}
	}
	if len(out.Content) != 0 {
		out.Content = append(append(legacy.TextFromString("<!--listS-->"), out.Content...), legacy.TextFromString("<!--listE-->")...)
	}
	out.Content = append(out.Content, legacy.TextFromString("<span id=\"KL_show_next_list\"></span>")...)
	out.Content = out.Content.Replace("[next]", "")
	return out, nil
}
