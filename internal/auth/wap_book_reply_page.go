package auth

import (
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPBookReplyPageSteps struct {
	Model        WAPBodyUserSteps
	ClassText    func(*WAPClassModel, string) (legacy.Text, error)
	BookNumber   func(*WAPBBSModel, string) (int64, error)
	RequestValue func(legacy.Text) (legacy.Text, error)
	Lower        func(legacy.Text) (legacy.Text, error)
	ArrayPart    func(legacy.Text, uint16, int) (legacy.Text, error)
	IsNumeric    func(legacy.Text) (bool, error)
	ParseInt64   func(legacy.Text) (int64, error)
	NewBBSBLL    func(legacy.Text) (any, error)
	GetModel     func(any, int64) (*WAPBBSModel, error)
	ShowTip      func(legacy.Text, legacy.Text) error
	ShowClass    func(*WAPBookReplyState) error
	Add          func(*WAPBookReplyState) error
	Observe      func(*WAPBookReplyEvent) error
}

func LoadWAPBookReply(s *WAPBookReplyState, base WAPHomepageSteps, page WAPBookReplyPageSteps) error {
	return LoadWAPBookReplySelected(s, base, page, nil)
}

// A profile selector runs after the one shared base load. Returning handled
// prevents the retained derived page from executing as a second lifecycle.
func LoadWAPBookReplySelected(s *WAPBookReplyState, base WAPHomepageSteps, page WAPBookReplyPageSteps, selectPage func(*WAPBookReplyState) (bool, error)) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	if selectPage != nil {
		handled, err := selectPage(s)
		if err != nil || handled {
			return err
		}
	}
	page.Model = base.Body.User
	return LoadWAPBookReplyPage(s, page)
}

// The original Page_Load has no catch. A returning ShowTipInfo continues into
// the next original call; End or dependency errors stop without erasing state.
func LoadWAPBookReplyPage(s *WAPBookReplyState, p WAPBookReplyPageSteps) (err error) {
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
	getter := func(name, role string, action func() (legacy.Text, error)) legacy.Text {
		if p.Observe != nil {
			wapBookReplyMust(true, p.Observe(&WAPBookReplyEvent{Stage: "getter", Name: name, Args: []any{role}}))
		}
		value := wapBookReplyMust(action())
		if p.Observe != nil {
			wapBookReplyMust(true, p.Observe(&WAPBookReplyEvent{Stage: "getter-completed", Name: name, Args: []any{role}, Value: value}))
		}
		return value
	}
	tip := func(message, back legacy.Text) {
		if p.Observe != nil {
			wapBookReplyMust(true, p.Observe(&WAPBookReplyEvent{Stage: "tip", Args: []any{message, back}}))
		}
		if p.ShowTip == nil {
			panic(wapBookReplyFailure{wapBookReplyPending("ShowTipInfo")})
		}
		wapBookReplyMust(true, p.ShowTip(message, back))
	}
	if !textEqual(s.ClassID, "0") {
		path := getter("typePath", "column", func() (legacy.Text, error) {
			if s.Class == nil {
				return nil, legacy.ErrCLRNullString
			}
			if p.ClassText != nil {
				return p.ClassText(s.Class, "typePath")
			}
			return wapIndexClassText(s.Class, "typePath")
		})
		lower := wapBookReplyOp(p.Observe, "lower", "", []any{path}, func() (legacy.Text, error) {
			if path == nil {
				return nil, legacy.ErrCLRNullString
			}
			if p.Lower != nil {
				return p.Lower(path)
			}
			return legacy.CLRLowerZhCN(path)
		})
		if !textEqual(lower, "bbs/index.aspx") {
			tip(t("\u62b1\u6b49\uff0c\u5f53\u524d\u8bbf\u95ee\u7684\u680f\u76eeID\u5bf9\u5e94\u975e\u8bba\u575b\u6a21\u5757\uff0c\u8bf7\u8054\u7cfb\u7ad9\u957f\u5904\u7406\u3002"), t(""))
		}
	}
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{{"action", &s.Action}, {"id", &s.ID}, {"lpage", &s.LPage}, {"ot", &s.OT}, {"reply", &s.Reply}, {"sendmsg", &s.SendMsg}} {
		*field.out = wapBookReplyOp(p.Observe, "request", field.name, nil, func() (legacy.Text, error) {
			if p.RequestValue == nil {
				return nil, wapBookReplyPending("GetRequestValue")
			}
			return p.RequestValue(t(field.name))
		})
	}
	version := getter("Version", "site", func() (legacy.Text, error) {
		if wapNullModelReference(s.Site) {
			return nil, legacy.ErrCLRNullString
		}
		if p.Model.UserText == nil {
			return nil, wapBookReplyPending("site Version")
		}
		return p.Model.UserText(s.Site, "Version")
	})
	s.NeedPasswordFlag = wapBookReplyOp(p.Observe, "array", "", []any{version, uint16('|'), 31}, func() (legacy.Text, error) {
		if p.ArrayPart != nil {
			return p.ArrayPart(version, '|', 31)
		}
		return BasePageArrayPart(version, '|', 31), nil
	})
	numeric := wapBookReplyOp(p.Observe, "numeric", "", []any{s.ID}, func() (bool, error) {
		if p.IsNumeric != nil {
			return p.IsNumeric(s.ID)
		}
		return legacy.CLRIsNumericZhCN(s.ID)
	})
	if !numeric {
		// The original constructs the URL from bookVo before ShowTipInfo; its
		// default NULL book therefore raises NullReferenceException here.
		bookNumber := func(name string) legacy.Text {
			if p.Observe != nil {
				wapBookReplyMust(true, p.Observe(&WAPBookReplyEvent{Stage: "getter", Name: name, Args: []any{"book"}}))
			}
			if s.Book == nil {
				panic(wapBookReplyFailure{legacy.ErrCLRNullString})
			}
			var number int64
			if p.BookNumber != nil {
				number = wapBookReplyMust(p.BookNumber(s.Book, name))
			} else if name == "id" {
				number = s.Book.ID
			} else {
				number = s.Book.BookClassID
			}
			if p.Observe != nil {
				wapBookReplyMust(true, p.Observe(&WAPBookReplyEvent{Stage: "getter-completed", Name: name, Args: []any{"book"}, Value: number}))
			}
			return t(strconv.FormatInt(number, 10))
		}
		classID, id := bookNumber("book_classid"), bookNumber("id")
		back := concatWAPGateText(t("bbs/book_view.aspx?siteid="), s.SiteID, t("&amp;classid="), classID, t("&amp;id="), id, t("&amp;lpage="), s.LPage)
		tip(t("\u8d34\u5b50ID\u53c2\u6570\u4e3a\u975e\u6570\u5b57\uff01"), back)
	}
	s.BBSBLL = wapBookReplyOp(p.Observe, "bbs-constructor", "", []any{s.InstanceName}, func() (any, error) {
		if p.NewBBSBLL == nil {
			return nil, wapBookReplyPending("new wap_bbs_BLL")
		}
		return p.NewBBSBLL(s.InstanceName)
	})
	id := wapBookReplyOp(p.Observe, "parse", "", []any{s.ID}, func() (int64, error) {
		if p.ParseInt64 != nil {
			return p.ParseInt64(s.ID)
		}
		return legacy.ParseCLRInt64ZhCN(s.ID)
	})
	s.Book = wapBookReplyOp(p.Observe, "get-model", "", []any{id}, func() (*WAPBBSModel, error) {
		if wapNullModelReference(s.BBSBLL) {
			return nil, legacy.ErrCLRNullString
		}
		if p.GetModel == nil {
			return nil, wapBookReplyPending("wap_bbs_BLL.GetModel")
		}
		return p.GetModel(s.BBSBLL, id)
	})
	if s.Book == nil {
		tip(t("\u5df2\u5220\u9664\uff01\u6216\u4e0d\u5b58\u5728\uff01"), t(""))
	}
	stage, continuation := "showclass", p.ShowClass
	if textEqual(s.Action, "add") {
		stage, continuation = "add", p.Add
	}
	if p.Observe != nil {
		wapBookReplyMust(true, p.Observe(&WAPBookReplyEvent{Stage: stage}))
	}
	if continuation == nil {
		return wapBookReplyPending(stage)
	}
	return continuation(s)
}
