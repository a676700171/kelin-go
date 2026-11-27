package main

import (
	"net/url"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
)

// Only the exact seven-argument pager's source path is projected. Parsed values
// validate its purpose; RawQuery is never rebuilt, reordered or given a SID/go.
func nativeAccountGuestbookPagerSource(source string, view httpapp.NativeMemberGuestbookView) (string, error) {
	u, err := url.Parse(strings.ReplaceAll(source, "&amp;", "&"))
	if err != nil {
		return "", err
	}
	if u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" || u.Path != "/bbs/userGuessBook.aspx" ||
		u.RawPath != "" || u.Fragment != "" || u.ForceQuery {
		return "", errNativeAccountGuestbookFrontend
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", err
	}
	expected := map[string]string{"action": "class", "siteid": view.Page.SiteID, "classid": view.Page.ClassID,
		"touserid": view.TargetUserIDText, "ot": view.Order, "getTotal": strconv.FormatInt(view.Total, 10)}
	if len(query) != len(expected) {
		return "", errNativeAccountGuestbookFrontend
	}
	for key, value := range expected {
		if len(query[key]) != 1 || query.Get(key) != value {
			return "", errNativeAccountGuestbookFrontend
		}
	}
	u.Path = frontend.MemberGuestbookPath
	return u.String(), nil
}

func nativeAccountGuestbookPager(source *auth.NativeMemberGuestbookPager, view httpapp.NativeMemberGuestbookView) (*frontend.MemberGuestbookPager, error) {
	if source == nil {
		return nil, nil
	}
	if source.SourceNonce != view.SourceNonce {
		return nil, errNativeAccountGuestbookFrontend
	}
	link, err := nativeAccountGuestbookPagerSource(source.SourceLink, view)
	if err != nil {
		return nil, err
	}
	out := &frontend.MemberGuestbookPager{
		Version: source.Version, Language: source.Language, Flag: source.Flag, Mode: source.Mode,
		SourceLink: link, SourceNonce: source.SourceNonce, Total: source.Total, PageSize: source.PageSize,
		PageCount: source.PageCount, TopPage: source.TopPage, BottomPage: source.BottomPage,
		TopVisible: source.TopVisible, TopWrapped: source.TopWrapped, TopTextBreak: source.TopTextBreak,
		TopNext: source.TopNext, TopPrevious: source.TopPrevious, BottomVisible: source.BottomVisible,
		BottomWrapped: source.BottomWrapped, BottomPreviousVisible: source.BottomPreviousVisible,
		BottomNext: source.BottomNext, BottomPrevious: source.BottomPrevious, InputPage: source.InputPage,
		GroupFirst: source.GroupFirst, GroupLast: source.GroupLast, SelectFirst: source.SelectFirst, SelectLast: source.SelectLast,
		LoadMore: source.LoadMore, Classic: source.Classic, TextForm: source.TextForm, NeedsNativeScript: source.NeedsNativeScript,
	}
	if source.GETFields != nil {
		out.GETFields = make([]frontend.NativeHiddenField, len(source.GETFields))
		for i, field := range source.GETFields {
			out.GETFields[i] = frontend.NativeHiddenField{Name: field.Name, Value: field.Value}
		}
	}
	return out, nil
}

func nativeAccountGuestbookView(source httpapp.NativeMemberGuestbookView) (frontend.MemberGuestbookView, error) {
	if source.Reward != nil || source.Outcome == "REWARD_NOTICE" || source.Outcome == "REDIRECT" {
		return frontend.MemberGuestbookView{}, errNativeAccountGuestbookFrontend
	}
	pager, err := nativeAccountGuestbookPager(source.Pager, source)
	if err != nil {
		return frontend.MemberGuestbookView{}, err
	}
	out := frontend.MemberGuestbookView{
		Page: source.Page, CustomLayout: source.CustomLayout, Outcome: source.Outcome, Info: source.Info,
		PublicError: source.PublicError, PendingReason: source.PendingReason, Version: source.Version,
		LPage: source.LPage, Order: source.Order, TargetUserIDText: source.TargetUserIDText, Face: source.Face,
		IPTimeText: source.IPTimeText, ZoneLimitText: source.ZoneLimitText, ModerationNotice: source.ModerationNotice,
		SourceNoncePending: source.SourceNoncePending, SourceNonce: source.SourceNonce,
		ContentInputName: source.ContentInputName, ContentPostFieldName: source.ContentPostFieldName, PagerInputName: source.PagerInputName,
		OrderActions: slices.Clone(source.OrderActions), FacePicker: source.FacePicker, Total: source.Total, PageSize: source.PageSize,
		CurrentPage: source.CurrentPage, Index: source.Index, ListAttempted: source.ListAttempted, ListReached: source.ListReached,
		SourceListNil: source.SourceListNil, Pager: pager, Form: source.Form, Parent: source.Parent, MyFile: source.MyFile, TextTail: source.TextTail,
	}
	if source.Entries != nil {
		out.Entries = make([]frontend.MemberGuestbookEntry, len(source.Entries))
		for i, entry := range source.Entries {
			projected := frontend.MemberGuestbookEntry{Number: entry.Number, Alternate: entry.Alternate,
				Content: entry.Content, PendingReason: entry.PendingReason, Reply: entry.Reply}
			if entry.Delete != nil {
				copy := *entry.Delete
				projected.Delete = &copy
			}
			out.Entries[i] = projected
		}
	}
	if source.PendingSlots != nil {
		out.PendingSlots = make([]frontend.MemberUserInfoPendingSlot, len(source.PendingSlots))
		for i, slot := range source.PendingSlots {
			out.PendingSlots[i] = frontend.MemberUserInfoPendingSlot{Key: slot.Key, Reason: slot.Reason}
		}
	}
	return out, nil
}
