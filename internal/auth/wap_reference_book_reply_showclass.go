package auth

import (
	"errors"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPReferenceBookReplyShowClassSteps struct {
	WAPBookReplyShowClassSteps
	GetListTopVo func(any, legacy.Text, int32) (*WAPBBSReplyList, error)
	GetListCount func(any, legacy.Text) (int32, error)
	PageLink     func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text, legacy.Text) (legacy.Text, error)
	SiteText     func(any, string) (legacy.Text, error)
	SiteDefault  func(legacy.Text, int32) (legacy.Text, error)
	ArrayPart    func(legacy.Text, uint16, int) (legacy.Text, error)
	GetUsers     func(legacy.Text, []int64) ([]*WAPUserModel, error)
}

// This source has no Visit or per-row content conversion. Rendering performs
// the single whole-page ToWML after the final top+ordinary list is prepared.
func LoadWAPReferenceBookReplyShowClass(s *WAPReferenceBookReplyState, p WAPReferenceBookReplyShowClassSteps) (err error) {
	defer wapReferenceBookReplyRecover(&err)
	if !wapReferenceBookReplyValid(s) {
		return legacy.ErrCLRNullString
	}
	r, t := s.Page, legacy.TextFromString
	request := func(name string) legacy.Text {
		if p.RequestValue == nil {
			panic(wapBookReplyFailure{wapBookReplyPending("reference request " + name)})
		}
		return wapBookReplyMust(p.RequestValue(t(name)))
	}
	s.MainUserID = wapReferencePositiveID(request("mainuserid"))
	id := wapReferencePositiveID(r.ID)
	if len(id) == 0 {
		r.ERROR = t("Invalid topic id.")
		return nil
	}
	r.Condition = concatWAPGateText(t("devid='"), r.SiteID, t("' and bookid="), id, t(" and ischeck=0 and book_top=0 "))
	if len(s.MainUserID) != 0 {
		r.Condition = concatWAPGateText(r.Condition, t(" and userid="), s.MainUserID)
	}
	unfinished := func(err error) bool {
		return errors.Is(err, ErrWAPLayoutPaginationPending) || wapBookReplyShowClassPending(err, p.WAPBookReplyShowClassSteps)
	}
	func() {
		defer func() {
			if caught := recover(); caught != nil {
				f, ok := caught.(wapBookReplyFailure)
				if !ok || unfinished(f.err) {
					panic(caught)
				}
				r.ERROR = t("Operation failed.")
			}
		}()
		classNumber := func() int64 {
			if r.Class == nil {
				panic(wapBookReplyFailure{legacy.ErrCLRNullString})
			}
			if p.ClassNumber != nil {
				return wapBookReplyMust(p.ClassNumber(r.Class, "ismodel"))
			}
			return r.Class.IsModel
		}
		classText := func(name string) legacy.Text {
			if r.Class == nil {
				panic(wapBookReplyFailure{legacy.ErrCLRNullString})
			}
			if p.ClassText != nil {
				return wapBookReplyMust(p.ClassText(r.Class, name))
			}
			switch name {
			case "smallimg":
				return r.Class.SmallImg
			case "bbsFace":
				return r.Class.BBSFace
			default:
				return r.Class.BBSType
			}
		}
		classSet := func(name string, value legacy.Text) {
			if r.Class == nil {
				panic(wapBookReplyFailure{legacy.ErrCLRNullString})
			}
			if p.ClassSetText != nil {
				wapBookReplyMust(true, p.ClassSetText(r.Class, name, value))
				return
			}
			if name == "bbsFace" {
				r.Class.BBSFace = value
			} else {
				r.Class.BBSType = value
			}
		}
		if classNumber() < 1 {
			if wapNullModelReference(r.Site) {
				panic(wapBookReplyFailure{legacy.ErrCLRNullString})
			}
			getter := p.SiteNumber
			if getter == nil {
				getter = WAPUserModelAccessors().UserNumber
			}
			s.PageSize = wapReferenceReplyPageSize(wapBookReplyMust(getter(r.Site, "MaxPerPage_Default")))
		} else {
			s.PageSize = wapReferenceReplyPageSize(classNumber())
		}
		if p.NewReply == nil {
			panic(wapBookReplyFailure{wapBookReplyPending("reference new reply BLL")})
		}
		reply := wapBookReplyMust(p.NewReply(r.InstanceName))
		if len(s.MainUserID) == 0 {
			if r.Book == nil {
				panic(wapBookReplyFailure{legacy.ErrCLRNullString})
			}
			total := r.Book.BookRe
			if p.BookNumber != nil {
				total = wapBookReplyMust(p.BookNumber(r.Book, "book_re"))
			}
			r.Total = wapReferenceReplyTotal(total)
		} else {
			if wapNullModelReference(reply) {
				panic(wapBookReplyFailure{legacy.ErrCLRNullString})
			}
			if p.GetListCount == nil {
				panic(wapBookReplyFailure{wapBookReplyPending("reference GetListCount")})
			}
			r.Total = wapReferenceReplyTotal(int64(wapBookReplyMust(p.GetListCount(reply, r.Condition))))
		}
		s.CurrentPage = wapReferenceReplyRequestPage(request("page"))
		s.CurrentPage = wapBookReplyMust(WAPCheckCurrentPage(r.Total, s.PageSize, s.CurrentPage))
		r.Index = s.PageSize * (s.CurrentPage - 1)
		r.LinkURL = concatWAPGateText(r.HTTPStart, t("bbs/book_re.aspx?action=class&amp;siteid="), r.SiteID,
			t("&amp;classid="), r.ClassID, t("&amp;id="), r.ID, t("&amp;lpage="), r.LPage,
			t("&amp;getTotal="), t(strconv.FormatInt(r.Total, 10)), t("&amp;ot="), r.OT, t("&amp;mainuserid="), s.MainUserID)
		ver, lang, total, size, page, url := r.Ver, r.Lang, r.Total, s.PageSize, s.CurrentPage, r.LinkURL
		style := classText("smallimg")
		if p.ArrayPart != nil {
			style = wapBookReplyMust(p.ArrayPart(style, '|', 40))
		} else {
			style = BasePageArrayPart(style, '|', 40)
		}
		if p.PageLink == nil {
			panic(wapBookReplyFailure{wapBookReplyPending("reference 7-argument GetPageLink")})
		}
		r.LinkURL = wapBookReplyMust(p.PageLink(ver, lang, total, size, page, url, style))
		policy := func() legacy.Text {
			if p.OpenCache == nil {
				panic(wapBookReplyFailure{wapBookReplyPending("reference KL_OpenCache")})
			}
			return wapBookReplyMust(p.OpenCache())
		}
		dictionary := func() any {
			if p.CacheDictionary == nil {
				panic(wapBookReplyFailure{wapBookReplyPending("reference DataBBSReArray")})
			}
			return wapBookReplyMust(p.CacheDictionary())
		}
		key := func() legacy.Text { return concatWAPGateText(t("bbsRe"), r.SiteID, r.ID) }
		query := func(direction int32) *WAPBBSReplyList {
			if wapNullModelReference(reply) {
				panic(wapBookReplyFailure{legacy.ErrCLRNullString})
			}
			if p.GetListVo == nil {
				panic(wapBookReplyFailure{wapBookReplyPending("reference GetListVo")})
			}
			return wapBookReplyMust(p.GetListVo(reply, s.PageSize, s.CurrentPage, r.Condition, t("*"), t("id"), r.Total, direction))
		}
		topAndMerge := func(direction int32) {
			if wapNullModelReference(reply) {
				panic(wapBookReplyFailure{legacy.ErrCLRNullString})
			}
			if p.GetListTopVo == nil {
				panic(wapBookReplyFailure{wapBookReplyPending("reference GetListTopVo")})
			}
			// The DAL maps ALL rows before this page caps insertion at ten.
			r.ReplyListTop = wapBookReplyMust(p.GetListTopVo(reply, r.Condition.Replace("book_top=0", "book_top=1"), direction))
			if wapNullModelReference(r.ReplyList) {
				r.ReplyList = &WAPBBSReplyList{Rows: []*WAPBBSReplyModel{}}
			}
			for i := 0; ; i++ {
				top := wapBookReplyMust(wapBookViewReplyListReference(r.ReplyListTop))
				if top == nil || i >= len(top.Rows) || i >= 10 {
					break
				}
				list := wapBookReplyMust(wapBookViewReplyListReference(r.ReplyList))
				if list == nil {
					panic(wapBookReplyFailure{legacy.ErrCLRNullString})
				}
				item := top.Rows[i]
				list.Rows = append(list.Rows, nil)
				copy(list.Rows[1:], list.Rows[:len(list.Rows)-1])
				list.Rows[0] = item
			}
		}
		if textEqual(r.OT, "1") {
			r.ReplyList = query(0)
			if s.CurrentPage == 1 {
				topAndMerge(0)
			}
		} else {
			if textEqual(policy(), "1") && s.CurrentPage == 1 {
				dict, cacheKey := dictionary(), key()
				if wapNullModelReference(dict) {
					panic(wapBookReplyFailure{legacy.ErrCLRNullString})
				}
				if p.CacheGet == nil {
					panic(wapBookReplyFailure{wapBookReplyPending("reference cache get")})
				}
				lookup := wapBookReplyMust(p.CacheGet(dict, cacheKey))
				r.ReplyList = lookup.List
			}
			if wapNullModelReference(r.ReplyList) {
				r.ReplyList = query(1)
				if s.CurrentPage == 1 {
					topAndMerge(1)
					if textEqual(policy(), "1") {
						func() {
							defer func() {
								if caught := recover(); caught != nil {
									f, ok := caught.(wapBookReplyFailure)
									if !ok || unfinished(f.err) {
										panic(caught)
									}
								}
							}()
							dict, cacheKey, list := dictionary(), key(), r.ReplyList
							if wapNullModelReference(dict) {
								panic(wapBookReplyFailure{legacy.ErrCLRNullString})
							}
							if p.CacheAdd == nil {
								panic(wapBookReplyFailure{wapBookReplyPending("reference cache add")})
							}
							wapBookReplyMust(true, p.CacheAdd(dict, cacheKey, list))
						}()
					}
				}
			}
		}
		part := func(raw legacy.Text, i int) legacy.Text {
			if raw == nil {
				panic(wapBookReplyFailure{legacy.ErrCLRNullString})
			}
			parts := splitUnits(raw, '_')
			if i >= len(parts) {
				panic(wapBookReplyFailure{&WAPBookViewContentError{Kind: "System.IndexOutOfRangeException"}})
			}
			return parts[i]
		}
		for _, name := range []string{"bbsFace", "bbsType"} {
			raw := classText(name)
			if raw == nil {
				panic(wapBookReplyFailure{legacy.ErrCLRNullString})
			}
			if !slices.Contains(raw, uint16('_')) {
				classSet(name, t("_"))
			}
			if name == "bbsFace" {
				r.Faces = splitUnits(part(classText(name), 0), '|')
				r.FaceImages = splitUnits(part(classText(name), 1), '|')
			}
		}
		choices := splitUnits(part(classText("bbsType"), 1), '|')
		if p.NewRandom == nil {
			panic(wapBookReplyFailure{wapBookReplyPending("reference new Random")})
		}
		random := wapBookReplyMust(p.NewRandom())
		if wapNullModelReference(random) {
			panic(wapBookReplyFailure{legacy.ErrCLRNullString})
		}
		index := wapBookReplyMust(random.NextRange(0, len(choices)-1))
		if index < 0 || index >= len(choices) {
			panic(wapBookReplyFailure{&WAPBookViewContentError{Kind: "System.IndexOutOfRangeException"}})
		}
		r.ReplyShowInfo = choices[index]
		if wapNullModelReference(r.Site) {
			panic(wapBookReplyFailure{legacy.ErrCLRNullString})
		}
		siteText := p.SiteText
		if siteText == nil {
			siteText = WAPUserModelAccessors().UserText
		}
		version := wapBookReplyMust(siteText(r.Site, "Version"))
		var setting legacy.Text
		if p.SiteDefault != nil {
			setting = wapBookReplyMust(p.SiteDefault(version, 33))
		} else {
			setting = legacy.WAPSiteDefault(version, 33)
		}
		if !textEqual(setting, "1") && !wapNullModelReference(r.ReplyList) {
			list := wapBookReplyMust(wapBookViewReplyListReference(r.ReplyList))
			ids, seen := []int64{}, map[int64]bool{}
			for _, row := range list.Rows {
				if row == nil {
					panic(wapBookReplyFailure{legacy.ErrCLRNullString})
				}
				if row.UserID > 0 && !seen[row.UserID] {
					ids = append(ids, row.UserID)
					seen[row.UserID] = true
				}
			}
			if len(ids) == 0 {
				s.Users = []*WAPUserModel{}
			} else {
				if p.GetUsers == nil {
					panic(wapBookReplyFailure{wapBookReplyPending("reference full reply users")})
				}
				s.Users = wapBookReplyMust(p.GetUsers(r.SiteID, ids))
			}
		}
	}()
	return nil
}

func (r *WAPCacheRuntime) BindReferenceBookReplyShowClass(p WAPReferenceBookReplyShowClassSteps) WAPReferenceBookReplyShowClassSteps {
	cache := r.BindReferenceBookViewReplyCache(WAPBookViewReplyCacheSteps{
		OpenCache: p.OpenCache, CacheDictionary: p.CacheDictionary, TryGetValue: p.CacheGet,
	})
	list := r.BindReferenceBookViewReplyList(WAPBookViewReplyListSteps{CacheAdd: p.CacheAdd})
	p.OpenCache, p.CacheDictionary, p.CacheGet, p.CacheAdd = cache.OpenCache, cache.CacheDictionary, cache.TryGetValue, list.CacheAdd
	return p
}
