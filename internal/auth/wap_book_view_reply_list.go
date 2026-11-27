package auth

import (
	"errors"

	"kelin-go/internal/legacy"
)

type WAPBookViewReplyListSteps struct {
	NewReply        func(legacy.Text) (any, error)
	GetListVo       func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPBBSReplyList, error)
	ClassNumber     func(*WAPClassModel, string) (int64, error)
	SiteNumber      func(any, string) (int64, error)
	BookNumber      func(*WAPBBSModel, string) (int64, error)
	OpenCache       func() (legacy.Text, error)
	CacheDictionary func() (any, error)
	CacheAdd        func(any, legacy.Text, any) error
	FaceGetter      func(*WAPBookViewState, any, any, any, *WAPClassModel) error
	// Self-insertion is an unfinished compatibility domain, not an original
	// business guard. A nil continuation stops before the unbounded mutation.
	MergeContinue           func(int32, *WAPBBSReplyList, *WAPBBSReplyList) error
	Observe, AfterOperation func(*WAPBookViewEvent) error
	AfterStore              func(*WAPBookViewState, string, any, int) error
}

func wapBookViewReplyListReference(value any) (*WAPBBSReplyList, error) {
	if wapNullModelReference(value) {
		return nil, nil
	}
	if list, ok := value.(*WAPBBSReplyList); ok {
		return list, nil
	}
	return nil, wapBookViewPending("reply list typed holder")
}

// Entry is the reached IL_233d constructor, not a cache miss recheck. Both
// queries retain its same receiver and the caller's saved BBS/context.
func LoadWAPBookViewReplyList(s *WAPBookViewState, user, ad, bbs any, p WAPBookViewReplyListSteps) (err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if failure, ok := caught.(wapBookViewFailure); ok {
				err = failure.err
			} else {
				panic(caught)
			}
		}
	}()
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	observe := WAPBookViewChargeSteps{Observe: p.Observe, AfterOperation: p.AfterOperation}
	store := func(name string, list *WAPBBSReplyList, offset int) {
		if name == "relistVoTop" {
			s.ReplyListTop = list
		} else {
			s.ReplyList = list
		}
		if p.AfterStore != nil {
			wapBookViewMust(true, p.AfterStore(s, name, list, offset))
		}
	}
	instance := s.InstanceName
	reply := wapBookViewChargeOp(observe, "reply-constructor", "", []any{instance}, func() (any, error) {
		if p.NewReply == nil {
			return nil, wapBookViewPending("reply list bbsre constructor")
		}
		return p.NewReply(instance)
	})
	where := func(top bool) legacy.Text {
		suffix := " and ischeck=0 and book_top=0 "
		if top {
			suffix = " and ischeck=0 and book_top=1 "
		}
		return concatWAPGateText(legacy.TextFromString("  devid='"), s.SiteID,
			legacy.TextFromString("' and bookid="), s.ID, legacy.TextFromString(suffix))
	}
	query := func(stage string, size, total int64, condition legacy.Text) *WAPBBSReplyList {
		projection, order := legacy.TextFromString("*"), legacy.TextFromString("id")
		return wapBookViewChargeOp(observe, stage, "", []any{reply, size, int64(1), condition, projection, order, total, int32(1)}, func() (*WAPBBSReplyList, error) {
			if wapNullModelReference(reply) {
				return nil, legacy.ErrCLRNullString
			}
			if p.GetListVo == nil {
				return nil, wapBookViewPending("reply list GetListVo")
			}
			return p.GetListVo(reply, size, 1, condition, projection, order, total, 1)
		})
	}
	store("relistVoTop", query("top-query", 10, 10, where(true)), 0x239d)
	classNumber := func() int64 {
		column := s.Class
		return wapBookViewChargeOp(observe, "class-number", "ismodel", []any{column}, func() (int64, error) {
			if column == nil {
				return 0, legacy.ErrCLRNullString
			}
			if p.ClassNumber != nil {
				return p.ClassNumber(column, "ismodel")
			}
			return column.IsModel, nil
		})
	}
	var size int64
	offset := 0x22cd
	if classNumber() >= 1 {
		size, offset = classNumber(), 0x168b
	} else {
		site := s.Site
		size = wapBookViewChargeOp(observe, "site-number", "MaxPerPage_Default", []any{site}, func() (int64, error) {
			if wapNullModelReference(site) {
				return 0, legacy.ErrCLRNullString
			}
			if p.SiteNumber != nil {
				return p.SiteNumber(site, "MaxPerPage_Default")
			}
			if model, ok := site.(*WAPUserModel); ok {
				return model.MaxPerPageDefault, nil
			}
			return 0, wapBookViewPending("reply list site getter")
		})
	}
	size = int64(wapBookViewChargeOp(observe, "checked-int32", "", []any{size, offset}, func() (int32, error) {
		if size < -2147483648 || size > 2147483647 {
			return 0, legacy.ErrCLROverflow
		}
		return int32(size), nil
	}))
	// Construct this condition before the reached book_re getter, as in IL.
	condition, book := where(false), s.Book
	total := wapBookViewChargeOp(observe, "book-number", "book_re", []any{book}, func() (int64, error) {
		if book == nil {
			return 0, legacy.ErrCLRNullString
		}
		if p.BookNumber != nil {
			return p.BookNumber(book, "book_re")
		}
		return book.BookRe, nil
	})
	store("relistVo", query("ordinary-query", size, total, condition), 0x1704)
	for index := int32(0); ; index = int32(uint32(index) + 1) {
		if wapNullModelReference(s.ReplyListTop) {
			break
		}
		top := wapBookViewMust(wapBookViewReplyListReference(s.ReplyListTop))
		count := wapBookViewChargeOp(observe, "merge-count", "", []any{top, index}, func() (int32, error) {
			if top == nil {
				return 0, legacy.ErrCLRNullString
			}
			return int32(len(top.Rows)), nil
		})
		if index >= count {
			break
		}
		if wapNullModelReference(s.ReplyList) {
			store("relistVo", wapBookViewMust(wapBookViewReplyListReference(s.ReplyListTop)), 0x24da)
			continue
		}
		receiver := wapBookViewMust(wapBookViewReplyListReference(s.ReplyList))
		top = wapBookViewMust(wapBookViewReplyListReference(s.ReplyListTop))
		item := wapBookViewChargeOp(observe, "merge-item", "", []any{top, index}, func() (*WAPBBSReplyModel, error) {
			if top == nil {
				return nil, legacy.ErrCLRNullString
			}
			if index < 0 || int64(index) >= int64(len(top.Rows)) {
				return nil, &WAPBookViewContentError{Kind: "System.ArgumentOutOfRangeException", Parameter: "index"}
			}
			return top.Rows[index], nil
		})
		if receiver == top {
			if p.MergeContinue == nil {
				return wapBookViewPending("reply list original self-insertion continuation")
			}
			wapBookViewMust(true, p.MergeContinue(index, receiver, top))
		}
		wapBookViewChargeOp(observe, "merge-insert", "", []any{receiver, int32(0), item}, func() (bool, error) {
			if receiver == nil {
				return false, legacy.ErrCLRNullString
			}
			receiver.Rows = append(receiver.Rows, nil)
			copy(receiver.Rows[1:], receiver.Rows[:len(receiver.Rows)-1])
			receiver.Rows[0] = item
			return true, nil
		})
	}
	policy := wapBookViewChargeOp(observe, "open-cache", "", nil, func() (legacy.Text, error) {
		if p.OpenCache == nil {
			return nil, wapBookViewPending("reply list KL_OpenCache")
		}
		return p.OpenCache()
	})
	if textEqual(policy, "1") {
		func() {
			defer func() {
				if caught := recover(); caught != nil {
					failure, ok := caught.(wapBookViewFailure)
					if !ok || errors.Is(failure.err, ErrWAPBookViewPending) {
						panic(caught)
					}
					if p.Observe != nil {
						wapBookViewMust(true, p.Observe(&WAPBookViewEvent{Stage: "cache-add-catch", Args: []any{failure.err}}))
					}
				}
			}()
			dictionary := wapBookViewChargeOp(observe, "cache-dictionary", "", nil, func() (any, error) {
				if p.CacheDictionary == nil {
					return nil, wapBookViewPending("reply list DataBBSReArray")
				}
				return p.CacheDictionary()
			})
			key := concatWAPGateText(legacy.TextFromString("bbsRe"), s.SiteID, s.ID)
			list := s.ReplyList
			wapBookViewChargeOp(observe, "cache-add", "", []any{dictionary, key, list}, func() (bool, error) {
				if wapNullModelReference(dictionary) {
					return false, legacy.ErrCLRNullString
				}
				if p.CacheAdd == nil {
					return false, wapBookViewPending("reply list Dictionary.Add")
				}
				return true, p.CacheAdd(dictionary, key, list)
			})
		}()
	}
	column := s.Class
	wapBookViewChargeOp(observe, "face-getter", "", []any{column, bbs}, func() (bool, error) {
		if p.FaceGetter == nil {
			return false, wapBookViewPending("reply list face/render continuation")
		}
		return true, p.FaceGetter(s, user, ad, bbs, column)
	})
	return nil
}
