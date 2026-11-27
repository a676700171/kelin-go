package auth

import (
	"errors"
	"fmt"
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPBookReplyShowClassSteps struct {
	ClassNumber     func(*WAPClassModel, string) (int64, error)
	SiteNumber      func(any, string) (int64, error)
	BookNumber      func(*WAPBBSModel, string) (int64, error)
	ClassText       func(*WAPClassModel, string) (legacy.Text, error)
	ClassSetText    func(*WAPClassModel, string, legacy.Text) error
	RequestValue    func(legacy.Text) (legacy.Text, error)
	ParseInt32      func(legacy.Text) (int32, error)
	NewReply        func(legacy.Text) (any, error)
	GetListVo       func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPBBSReplyList, error)
	GetPageLink     func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error)
	OpenCache       func() (legacy.Text, error)
	CacheDictionary func() (any, error)
	CacheGet        func(any, legacy.Text) (WAPBookViewReplyCacheLookup, error)
	CacheAdd        func(any, legacy.Text, any) error
	NewRandom       func() (WAPChromeRandom, error)
	ExceptionString func(error) (legacy.Text, error)
	ErrorToString   func(legacy.Text) (legacy.Text, error)
	// Aliased original lists can grow without bound. Missing continuation is
	// an unported domain, not a business rule that clones or truncates them.
	MergeContinue func(int32, *WAPBBSReplyList, *WAPBBSReplyList) error
	IsPending     func(error) bool
	Observe       func(*WAPBookReplyEvent) error
}

func wapBookReplyShowClassPending(err error, p WAPBookReplyShowClassSteps) bool {
	for _, pending := range []error{ErrWAPBookReplyPending, ErrWAPBookViewPending, ErrWAPBBSReplyListPending,
		ErrWAPLoadInputPending, ErrWAPBootstrapPending, ErrWAPLoadClassPending, ErrWAPLoadDefaultsPending, legacy.ErrLegacyTickCountPending} {
		if errors.Is(err, pending) {
			return true
		}
	}
	return wapBookListUnfinished(err, p.IsPending)
}

func wapBookReplyShowClassOp[T any](p WAPBookReplyShowClassSteps, stage string, offset int, args []any, action func() (T, error)) T {
	if p.Observe != nil {
		wapBookReplyMust(true, p.Observe(&WAPBookReplyEvent{Stage: stage, Offset: offset, Args: args}))
	}
	value := wapBookReplyMust(action())
	if p.Observe != nil {
		wapBookReplyMust(true, p.Observe(&WAPBookReplyEvent{Stage: stage + "-completed", Offset: offset, Value: value}))
	}
	return value
}

// Book_Re owns this complete showclass flow. Its condition is outside the try;
// only the original inner Add catch and outer Exception catch are handled.
func LoadWAPBookReplyShowClass(s *WAPBookReplyState, p WAPBookReplyShowClassSteps) (err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if f, ok := caught.(wapBookReplyFailure); ok {
				err = f.err
			} else {
				panic(caught)
			}
		}
	}()
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	t := legacy.TextFromString
	emit := func(stage, name string, offset int, value any, args ...any) {
		if p.Observe != nil {
			wapBookReplyMust(true, p.Observe(&WAPBookReplyEvent{Stage: stage, Name: name, Offset: offset, Value: value, Args: args}))
		}
	}
	store := func(name string, offset int, value any) { emit("store-"+name, name, offset, value) }
	checked := func(value int64) int32 {
		if value < -2147483648 || value > 2147483647 {
			panic(wapBookReplyFailure{legacy.ErrCLROverflow})
		}
		return int32(value)
	}
	classNumber := func(offset int) int64 {
		emit("model-getter", "ismodel", offset, nil, "class", s.Class)
		if s.Class == nil {
			panic(wapBookReplyFailure{legacy.ErrCLRNullString})
		}
		value := s.Class.IsModel
		if p.ClassNumber != nil {
			value = wapBookReplyMust(p.ClassNumber(s.Class, "ismodel"))
		}
		emit("model-getter-completed", "ismodel", offset, value)
		emit(fmt.Sprintf("model-get-%04x", offset), "ismodel", offset, value)
		return value
	}
	classText := func(name string, offset int) legacy.Text {
		if s.Class == nil {
			panic(wapBookReplyFailure{legacy.ErrCLRNullString})
		}
		var value legacy.Text
		if p.ClassText != nil {
			value = wapBookReplyMust(p.ClassText(s.Class, name))
		} else if name == "bbsFace" {
			value = s.Class.BBSFace
		} else {
			value = s.Class.BBSType
		}
		emit(fmt.Sprintf("model-get-%04x", offset), name, offset, value)
		return value
	}
	classSet := func(name string, offset int, value legacy.Text) {
		if s.Class == nil {
			panic(wapBookReplyFailure{legacy.ErrCLRNullString})
		}
		if p.ClassSetText != nil {
			wapBookReplyMust(true, p.ClassSetText(s.Class, name, value))
		} else if name == "bbsFace" {
			s.Class.BBSFace = value
		} else {
			s.Class.BBSType = value
		}
		emit(fmt.Sprintf("model-set-%04x", offset), name, offset, value)
	}
	request := func(offset int) legacy.Text {
		return wapBookReplyShowClassOp(p, "request", offset, []any{t("page")}, func() (legacy.Text, error) {
			if p.RequestValue == nil {
				return nil, wapBookReplyPending("GetRequestValue(page)")
			}
			return p.RequestValue(t("page"))
		})
	}
	s.Condition = concatWAPGateText(t("devid='"), s.SiteID, t("' and bookid="), s.ID, t(" and ischeck=0 and book_top=0 "))
	store("condition", 0x0040, s.Condition)
	func() {
		defer func() {
			if caught := recover(); caught != nil {
				failure, ok := caught.(wapBookReplyFailure)
				if !ok || wapBookReplyShowClassPending(failure.err, p) {
					panic(caught)
				}
				emit("outer-catch", "", 0x0a77, nil, failure.err)
				if p.ExceptionString == nil || p.ErrorToString == nil {
					panic(wapBookReplyFailure{wapBookReplyPending("showclass Exception.ToString/ErrorToString")})
				}
				value := wapBookReplyMust(p.ExceptionString(failure.err))
				s.ERROR = wapBookReplyShowClassOp(p, "error-formatter", 0x0a80, []any{value}, func() (legacy.Text, error) { return p.ErrorToString(value) })
				store("ERROR", 0x0a85, s.ERROR)
			}
		}()
		if classNumber(0x0140) >= 1 {
			s.PageSize = checked(classNumber(0x04db))
			store("pageSize", 0x04e5, s.PageSize)
		} else {
			emit("model-getter", "MaxPerPage_Default", 0x09c3, nil, "site", s.Site)
			if wapNullModelReference(s.Site) {
				panic(wapBookReplyFailure{legacy.ErrCLRNullString})
			}
			var size int64
			if p.SiteNumber != nil {
				size = wapBookReplyMust(p.SiteNumber(s.Site, "MaxPerPage_Default"))
			} else if model, ok := s.Site.(*WAPUserModel); ok {
				size = model.MaxPerPageDefault
			} else {
				panic(wapBookReplyFailure{wapBookReplyPending("showclass site MaxPerPage_Default")})
			}
			emit("model-getter-completed", "MaxPerPage_Default", 0x09c3, size)
			emit("model-get-09c3", "MaxPerPage_Default", 0x09c3, size)
			s.PageSize = checked(size)
			store("pageSize", 0x09cd, s.PageSize)
		}
		reply := wapBookReplyShowClassOp(p, "reply-new", 0x081a, []any{s.InstanceName}, func() (any, error) {
			if p.NewReply == nil {
				return nil, wapBookReplyPending("new wap_bbsre_BLL")
			}
			return p.NewReply(s.InstanceName)
		})
		if s.Book == nil {
			panic(wapBookReplyFailure{legacy.ErrCLRNullString})
		}
		total := s.Book.BookRe
		if p.BookNumber != nil {
			total = wapBookReplyMust(p.BookNumber(s.Book, "book_re"))
		}
		emit("model-get-0827", "book_re", 0x0827, total)
		s.Total = total
		store("total", 0x082c, s.Total)
		if !textEqual(request(0x0837), "") {
			value := request(0x05a0)
			emit("parse", "Int32", 0x05a5, nil, value)
			if p.ParseInt32 != nil {
				s.CurrentPage = wapBookReplyMust(p.ParseInt32(value))
			} else {
				s.CurrentPage = checked(wapBookReplyMust(legacy.ParseCLRInt64ZhCN(value)))
			}
			emit("parse-completed", "Int32", 0x05a5, s.CurrentPage)
			store("CurrentPage", 0x05aa, s.CurrentPage)
		}
		s.Index = int64(int32(uint32(s.PageSize) * (uint32(s.CurrentPage) - 1)))
		store("index", 0x0342, s.Index)
		s.LinkURL = concatWAPGateText(s.HTTPStart, t("bbs/book_re.aspx?action=class&amp;siteid="), s.SiteID,
			t("&amp;classid="), s.ClassID, t("&amp;id="), s.ID, t("&amp;lpage="), s.LPage,
			t("&amp;getTotal="), t(strconv.FormatInt(s.Total, 10)), t("&amp;ot="), s.OT, t("&amp;sid="), s.SID)
		store("linkURL", 0x03f2, s.LinkURL)
		linkTotal := int64(checked(s.Total))
		s.LinkURL = wapBookReplyShowClassOp(p, "page-link", 0x0424, []any{s.Ver, s.Lang, linkTotal, int64(s.PageSize), int64(s.CurrentPage), s.LinkURL}, func() (legacy.Text, error) {
			if p.GetPageLink == nil {
				return nil, wapBookReplyPending("GetPageLink")
			}
			return p.GetPageLink(s.Ver, s.Lang, linkTotal, int64(s.PageSize), int64(s.CurrentPage), s.LinkURL)
		})
		store("linkURL", 0x0429, s.LinkURL)
		policy := func(offset int) legacy.Text {
			return wapBookReplyShowClassOp(p, "cache-enabled", offset, nil, func() (legacy.Text, error) {
				if p.OpenCache == nil {
					return nil, wapBookReplyPending("KL_OpenCache")
				}
				return p.OpenCache()
			})
		}
		dictionary := func(offset int) any {
			return wapBookReplyShowClassOp(p, "cache-dictionary", offset, nil, func() (any, error) {
				if p.CacheDictionary == nil {
					return nil, wapBookReplyPending("DataBBSReArray")
				}
				return p.CacheDictionary()
			})
		}
		key := func() legacy.Text { return concatWAPGateText(t("bbsRe"), s.SiteID, s.ID) }
		query := func(top bool, direction int32, offset int) *WAPBBSReplyList {
			stage, condition, size, page, total := "ordinary-query", s.Condition, int64(s.PageSize), int64(s.CurrentPage), s.Total
			if top {
				stage, condition, size, page, total = "top-query", s.Condition.Replace("book_top=0", "book_top=1"), 10, 1, 10
			}
			return wapBookReplyShowClassOp(p, stage, offset, []any{reply, size, page, condition, t("*"), t("id"), total, direction}, func() (*WAPBBSReplyList, error) {
				if wapNullModelReference(reply) {
					return nil, legacy.ErrCLRNullString
				}
				if p.GetListVo == nil {
					return nil, wapBookReplyPending("wap_bbsre_BLL.GetListVo")
				}
				return p.GetListVo(reply, size, page, condition, t("*"), t("id"), total, direction)
			})
		}
		merge := func(ascending bool) {
			for i := int32(0); ; i = int32(uint32(i) + 1) {
				top := wapBookReplyMust(wapBookViewReplyListReference(s.ReplyListTop))
				if top == nil || int64(i) >= int64(len(top.Rows)) {
					return
				}
				if !ascending && wapNullModelReference(s.ReplyList) {
					s.ReplyList = s.ReplyListTop
					store("listVo", 0x088f, s.ReplyList)
					continue
				}
				receiver := wapBookReplyMust(wapBookViewReplyListReference(s.ReplyList))
				top = wapBookReplyMust(wapBookViewReplyListReference(s.ReplyListTop))
				if top == nil || i < 0 || int64(i) >= int64(len(top.Rows)) {
					panic(wapBookReplyFailure{&WAPBookViewContentError{Kind: "System.ArgumentOutOfRangeException", Parameter: "index"}})
				}
				item, offset := top.Rows[i], 0x08bc
				if ascending {
					offset = 0x057a
				}
				wapBookReplyShowClassOp(p, "merge-insert", offset, []any{receiver, int32(0), item}, func() (*WAPBBSReplyList, error) {
					if receiver == nil {
						return nil, legacy.ErrCLRNullString
					}
					if receiver == top {
						if p.MergeContinue == nil {
							return nil, wapBookReplyPending("showclass original aliased list insertion")
						}
						if err := p.MergeContinue(i, receiver, top); err != nil {
							return nil, err
						}
					}
					receiver.Rows = append(receiver.Rows, nil)
					copy(receiver.Rows[1:], receiver.Rows[:len(receiver.Rows)-1])
					receiver.Rows[0] = item
					return receiver, nil
				})
			}
		}
		ascending := textEqual(s.OT, "1")
		if ascending {
			s.ReplyList = query(false, 0, 0x0526)
			store("listVo", 0x052b, s.ReplyList)
			if s.CurrentPage == 1 {
				s.ReplyListTop = query(true, 1, 0x0625)
				store("listVoTop", 0x062a, s.ReplyListTop)
				merge(true)
			}
		} else {
			if textEqual(policy(0x01b5), "1") && s.CurrentPage == 1 {
				dict, key := dictionary(0x025b), key()
				wapBookReplyShowClassOp(p, "cache-get", 0x027c, []any{dict, key}, func() (WAPBookViewReplyCacheLookup, error) {
					if wapNullModelReference(dict) {
						return WAPBookViewReplyCacheLookup{}, legacy.ErrCLRNullString
					}
					if p.CacheGet == nil {
						return WAPBookViewReplyCacheLookup{}, wapBookReplyPending("Dictionary.TryGetValue")
					}
					lookup, err := p.CacheGet(dict, key)
					if err == nil {
						s.ReplyList = lookup.List
					}
					return lookup, err
				})
			}
			if wapNullModelReference(s.ReplyList) {
				s.ReplyList = query(false, 1, 0x0493)
				store("listVo", 0x0498, s.ReplyList)
				if s.CurrentPage == 1 {
					s.ReplyListTop = query(true, 1, 0x02e6)
					store("listVoTop", 0x02eb, s.ReplyListTop)
					merge(false)
					if textEqual(policy(0x0649), "1") {
						func() {
							defer func() {
								if caught := recover(); caught != nil {
									failure, ok := caught.(wapBookReplyFailure)
									if !ok || wapBookReplyShowClassPending(failure.err, p) {
										panic(caught)
									}
									emit("inner-cache-catch", "", 0x06ae, nil, failure.err)
								}
							}()
							dict, key, list := dictionary(0x0681), key(), s.ReplyList
							wapBookReplyShowClassOp(p, "cache-add", 0x06a2, []any{dict, key, list}, func() (any, error) {
								if wapNullModelReference(dict) {
									return nil, legacy.ErrCLRNullString
								}
								if p.CacheAdd == nil {
									return nil, wapBookReplyPending("Dictionary.Add")
								}
								return list, p.CacheAdd(dict, key, list)
							})
						}()
					}
				}
			}
		}
		indexOfUnderscore := func(value legacy.Text) int {
			if value == nil {
				panic(wapBookReplyFailure{legacy.ErrCLRNullString})
			}
			for i, unit := range value {
				if unit == '_' {
					return i
				}
			}
			return -1
		}
		part := func(value legacy.Text, index int) legacy.Text {
			if value == nil {
				panic(wapBookReplyFailure{legacy.ErrCLRNullString})
			}
			parts := splitUnits(value, '_')
			if index < 0 || index >= len(parts) {
				panic(wapBookReplyFailure{&WAPBookViewContentError{Kind: "System.IndexOutOfRangeException"}})
			}
			return parts[index]
		}
		if indexOfUnderscore(classText("bbsFace", 0x097f)) < 0 {
			classSet("bbsFace", 0x0196, t("_"))
		}
		s.Faces = splitUnits(part(classText("bbsFace", 0x073e), 0), '|')
		store("facelist", 0x076f, s.Faces)
		s.FaceImages = splitUnits(part(classText("bbsFace", 0x077b), 1), '|')
		store("facelistImg", 0x07ac, s.FaceImages)
		if indexOfUnderscore(classText("bbsType", 0x07b7)) < 0 {
			classSet("bbsType", 0x07fb, t("_"))
		}
		choices := splitUnits(part(classText("bbsType", 0x0a18), 1), '|')
		random := wapBookReplyShowClassOp(p, "random-new", 0x0a4a, nil, func() (WAPChromeRandom, error) {
			if p.NewRandom == nil {
				return nil, wapBookReplyPending("new Random")
			}
			return p.NewRandom()
		})
		index := wapBookReplyShowClassOp(p, "random-next", 0x0a5b, []any{random, 0, len(choices) - 1}, func() (int, error) {
			if wapNullModelReference(random) {
				return 0, legacy.ErrCLRNullString
			}
			return random.NextRange(0, len(choices)-1)
		})
		if index < 0 || index >= len(choices) {
			panic(wapBookReplyFailure{&WAPBookViewContentError{Kind: "System.IndexOutOfRangeException"}})
		}
		s.ReplyShowInfo = choices[index]
		store("reShowInfo", 0x0a61, s.ReplyShowInfo)
	}()
	return nil
}
