package auth

import "kelin-go/internal/legacy"

type WAPBookViewTailSteps struct {
	BookNumber              func(*WAPBBSModel, string) (int64, error)
	BookText                func(*WAPBBSModel, string) (legacy.Text, error)
	NewVote                 func(legacy.Text) (any, error)
	GetVoteListVo           func(any, int32, int32, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPBBSVoteList, error)
	BeforeVisit             func(*WAPBookViewState) error
	Visit                   func(legacy.Text) error
	Next                    func(*WAPBookViewState, any, any, any) error
	Observe, AfterOperation func(*WAPBookViewEvent) error
	AfterStore              func(*WAPBookViewState, string, any, int) error
}

// This starts at the common face exit. The original Page_Load outer catch is
// owned by the caller; Next is an ASPX continuation, not a Page_Load operation.
func LoadWAPBookViewTail(s *WAPBookViewState, user, ad, bbs any, p WAPBookViewTailSteps) (err error) {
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
	op := WAPBookViewChargeSteps{Observe: p.Observe, AfterOperation: p.AfterOperation}
	field := func(name string, value *legacy.Text, offset int) legacy.Text {
		return wapBookViewChargeOp(op, "field-get", name, []any{offset}, func() (legacy.Text, error) { return *value, nil })
	}
	book := s.Book
	isVote := wapBookViewChargeOp(op, "tail-book-number", "isVote", []any{book, 0x10e1}, func() (int64, error) {
		if book == nil {
			return 0, legacy.ErrCLRNullString
		}
		if p.BookNumber != nil {
			return p.BookNumber(book, "isVote")
		}
		return book.IsVote, nil
	})
	if isVote == 1 {
		instance := field("a", &s.InstanceName, 0x17bc)
		vote := wapBookViewChargeOp(op, "tail-vote-constructor", "", []any{instance, 0x17c1}, func() (any, error) {
			if p.NewVote == nil {
				return nil, wapBookViewPending("vote BLL constructor")
			}
			return p.NewVote(instance)
		})
		site := field("siteid", &s.SiteID, 0x17d4)
		id := field("id", &s.ID, 0x17df)
		where := concatWAPGateText(legacy.TextFromString(" siteid="), site, legacy.TextFromString(" and id="), id)
		list := wapBookViewChargeOp(op, "tail-vote-list", "", []any{vote, int32(100), int32(1), where, legacy.TextFromString("*"), legacy.TextFromString("vid"), int64(100), int32(0), 0x17f7}, func() (*WAPBBSVoteList, error) {
			if wapNullModelReference(vote) {
				return nil, legacy.ErrCLRNullString
			}
			if p.GetVoteListVo == nil {
				return nil, wapBookViewPending("vote GetListVo")
			}
			return p.GetVoteListVo(vote, 100, 1, where, legacy.TextFromString("*"), legacy.TextFromString("vid"), 100, 0)
		})
		if list == nil {
			s.VoteList = nil
		} else {
			s.VoteList = list
		}
		if p.AfterStore != nil {
			wapBookViewMust(true, p.AfterStore(s, "vlistVo", s.VoteList, 0x17fc))
		}
	}
	if p.BeforeVisit != nil {
		if err := p.BeforeVisit(s); err != nil {
			return err
		}
	}
	httpStart := field("http_start", &s.HTTPStart, 0x553a)
	site := field("siteid", &s.SiteID, 0x554d)
	class := field("classid", &s.ClassID, 0x5560)
	id := field("id", &s.ID, 0x5573)
	book = s.Book
	title := wapBookViewChargeOp(op, "tail-book-text", "book_title", []any{book, 0x558c}, func() (legacy.Text, error) {
		if book == nil {
			return nil, legacy.ErrCLRNullString
		}
		if p.BookText != nil {
			return p.BookText(book, "book_title")
		}
		return book.BookTitle, nil
	})
	message := concatWAPGateText(legacy.TextFromString("\u6b63\u5728\u6d4f\u89c8\u8d34\u5b50:<a href=\""), httpStart, legacy.TextFromString("bbs/book_view.aspx?siteid="), site, legacy.TextFromString("&amp;classid="), class, legacy.TextFromString("&amp;id="), id, legacy.TextFromString("&amp;sid=[sid]\">"), title, legacy.TextFromString("</a>"))
	wapBookViewChargeOp(op, "tail-visit", "", []any{message, 0x55a3}, func() (bool, error) {
		if p.Visit == nil {
			return false, wapBookViewPending("VisiteCount")
		}
		return true, p.Visit(message)
	})
	if p.Next != nil {
		return p.Next(s, user, ad, bbs)
	}
	return nil
}
