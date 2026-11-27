package auth

import (
	"kelin-go/internal/legacy"
	"strings"
)

// A source witness, not raw inline JavaScript or a claim of frontend parity.
// Select ranges are lazy so source page counts do not allocate billions of
// options. The frontend owns the equivalent native script and safe controls.
type NativeMemberGuestbookPager struct {
	Version, Language, Flag, Mode, SourceLink string
	// Renderer context only: original strlink/GET fields have no go or r.
	SourceNonce                                         string
	Total, PageSize, PageCount, TopPage, BottomPage     int64
	TopVisible, TopWrapped, TopTextBreak                bool
	TopNext, TopPrevious                                int64
	BottomVisible, BottomWrapped, BottomPreviousVisible bool
	BottomNext, BottomPrevious, InputPage               int64
	GroupFirst, GroupLast, SelectFirst, SelectLast      int64
	LoadMore, Classic, TextForm, NeedsNativeScript      bool
	GETFields                                           []NativeMemberGuestbookPagerField
}
type NativeMemberGuestbookPagerField struct{ Name, Value string }

func NativeMemberGuestbookPageLinks(ver, lang legacy.Text, total, size, page int64, sourceLink, setting legacy.Text, indexOf func(legacy.Text, legacy.Text) (int, error)) (out NativeMemberGuestbookPager, err error) {
	if ver == nil || lang == nil || sourceLink == nil || setting == nil || indexOf == nil {
		return out, ErrNativeMemberGuestbook
	}
	count, err := wapPaginationPageCount(total, size)
	if err != nil {
		return out, err
	}
	out = NativeMemberGuestbookPager{Version: ver.String(), Language: lang.String(), Flag: "1", SourceLink: sourceLink.String(), Total: total, PageSize: size, PageCount: count, TopPage: page, BottomPage: page}
	if out.TopPage > count {
		out.TopPage = count
	} else if out.TopPage < 1 {
		out.TopPage = 1
	}
	out.TopNext, out.TopPrevious = out.TopPage+1, out.TopPage-1
	out.TopVisible = count > 1
	out.TopWrapped = out.TopVisible && out.Version != "1"
	out.TopTextBreak = out.TopVisible && out.Version == "1"
	if len(setting) > 0 {
		out.Flag = setting.String()
	}
	if out.BottomPage < 1 {
		out.BottomPage = 1
	}
	if count < 2 {
		return out, nil
	}
	out.BottomNext, out.BottomPrevious = out.BottomPage+1, out.BottomPage-1
	if out.Flag == "3" || out.Version == "3" {
		out.Mode = "grouped"
		out.BottomVisible = true
		out.BottomPreviousVisible = out.BottomPage > 1
		out.NeedsNativeScript = true
		out.InputPage = out.BottomNext
		group := int64(8)
		if out.Version == "2" {
			group = 3
		}
		out.GroupFirst = ((out.BottomPage+group-1)/group-1)*group + 1
		out.GroupLast = min(out.GroupFirst+group-1, count)
		return out, nil
	}
	if out.Flag == "2" {
		out.Mode = "select"
		out.BottomVisible = true
		out.BottomPreviousVisible = true
		out.NeedsNativeScript = true
		out.SelectFirst, out.SelectLast = 1, count
		return out, nil
	}
	out.Mode = "classic"
	out.LoadMore = (out.Flag == "0" || out.Flag == "1") && out.Version != "1"
	out.NeedsNativeScript = out.LoadMore
	if out.Flag != "1" {
		index, e := indexOf(sourceLink, legacy.TextFromString("classid=0"))
		if e != nil {
			return out, e
		}
		if index < 0 {
			out.BottomVisible = out.LoadMore
			return out, nil
		}
	}
	out.Classic, out.BottomVisible, out.BottomPreviousVisible = true, true, true
	out.BottomWrapped = out.Version != "1"
	out.TextForm = out.Version == "1"
	out.InputPage = out.BottomPage
	if !out.TextForm {
		parts := strings.Split(strings.ReplaceAll(out.SourceLink, "&amp;", "&"), "?")
		if len(parts) < 2 {
			return out, &WAPPaginationIndexError{}
		}
		for _, entry := range strings.Split(parts[1], "&") {
			pair := strings.Split(entry, "=")
			if len(pair) < 2 {
				return out, &WAPPaginationIndexError{}
			}
			out.GETFields = append(out.GETFields, NativeMemberGuestbookPagerField{Name: pair[0], Value: pair[1]})
		}
	}
	return out, nil
}
