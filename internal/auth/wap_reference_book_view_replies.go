package auth

import (
	"errors"
	"strconv"

	"kelin-go/internal/legacy"
)

// Reference Book_View creates an empty ordinary list before inserting up to
// ten top replies. The retained page's nil/self-insertion behavior is separate.
func LoadWAPReferenceBookViewReplies(s *WAPBookViewState, user, ad, bbs any, p WAPBookViewReplyListSteps, topQuery func(any, legacy.Text, int32) (*WAPBBSReplyList, error)) (err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if f, ok := caught.(wapBookViewFailure); ok {
				err = f.err
			} else {
				panic(caught)
			}
		}
	}()
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	need := func(ok bool) {
		if !ok {
			panic(wapBookViewFailure{wapBookViewPending("reference preview replies")})
		}
	}
	x := legacy.TextFromString
	need(p.NewReply != nil)
	reply := wapBookViewMust(p.NewReply(s.InstanceName))
	site, id := wapBookViewMust(legacy.ParseCLRInt64ZhCN(s.SiteID)), wapBookViewMust(legacy.ParseCLRInt64ZhCN(s.ID))
	if site < 1 || id < 1 {
		return wapBookViewPending("reference preview positive IDs")
	}
	prefix := "  devid='" + strconv.FormatInt(site, 10) + "' and bookid=" + strconv.FormatInt(id, 10) + " and ischeck=0 and book_top="
	topCondition, condition := x(prefix+"1 "), x(prefix+"0 ")
	if wapNullModelReference(reply) {
		return legacy.ErrCLRNullString
	}
	need(topQuery != nil)
	s.ReplyListTop = wapBookViewMust(topQuery(reply, topCondition, 1))
	classNumber := func() int64 {
		if s.Class == nil {
			panic(wapBookViewFailure{legacy.ErrCLRNullString})
		}
		if p.ClassNumber != nil {
			return wapBookViewMust(p.ClassNumber(s.Class, "ismodel"))
		}
		return s.Class.IsModel
	}
	var size int64
	if classNumber() >= 1 {
		size = classNumber()
	} else {
		if wapNullModelReference(s.Site) {
			return legacy.ErrCLRNullString
		}
		getter := p.SiteNumber
		if getter == nil {
			getter = WAPUserModelAccessors().UserNumber
		}
		size = wapBookViewMust(getter(s.Site, "MaxPerPage_Default"))
	}
	if size < 1 {
		size = 10
	}
	if size > 100 {
		size = 100
	}
	if s.Book == nil {
		return legacy.ErrCLRNullString
	}
	total := s.Book.BookRe
	if p.BookNumber != nil {
		total = wapBookViewMust(p.BookNumber(s.Book, "book_re"))
	}
	need(p.GetListVo != nil)
	s.ReplyList = wapBookViewMust(p.GetListVo(reply, size, 1, condition, x("*"), x("id"), total, 1))
	if wapNullModelReference(s.ReplyList) {
		s.ReplyList = &WAPBBSReplyList{Rows: []*WAPBBSReplyModel{}}
	}
	for i := 0; ; i++ {
		top := wapBookViewMust(wapBookViewReplyListReference(s.ReplyListTop))
		if top == nil || i >= len(top.Rows) || i >= 10 {
			break
		}
		list := wapBookViewMust(wapBookViewReplyListReference(s.ReplyList))
		if list == nil {
			return legacy.ErrCLRNullString
		}
		item := top.Rows[i]
		list.Rows = append(list.Rows, nil)
		copy(list.Rows[1:], list.Rows[:len(list.Rows)-1])
		list.Rows[0] = item
	}
	need(p.OpenCache != nil)
	if textEqual(wapBookViewMust(p.OpenCache()), "1") {
		need(p.CacheDictionary != nil && p.CacheAdd != nil)
		err := func() error {
			dictionary, err := p.CacheDictionary()
			if err != nil {
				return err
			}
			if wapNullModelReference(dictionary) {
				return legacy.ErrCLRNullString
			}
			return p.CacheAdd(dictionary, concatWAPGateText(x("bbsRe"), s.SiteID, s.ID), s.ReplyList)
		}()
		if errors.Is(err, ErrWAPBookViewPending) || errors.Is(err, ErrWAPBBSAccessPending) {
			return err
		}
		// Original cache Add failures are ignored, not failed page loads.
	}
	need(p.FaceGetter != nil)
	return p.FaceGetter(s, user, ad, bbs, s.Class)
}
