package auth

import (
	"errors"
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPBookViewBodySteps struct {
	NewBBS          func(legacy.Text) (any, error)
	RequestValue    func(legacy.Text) (legacy.Text, error)
	FcountFlag      func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	IndexOf         WAPCultureIndexOf
	UpdateXiNuHan   func(any, legacy.Text, legacy.Text, legacy.Text) error
	UpdateSQL       func(any, legacy.Text) error
	GetModel        func(any, int64) (*WAPBBSModel, error)
	BookNumber      func(*WAPBBSModel, string) (int64, error)
	BookText        func(*WAPBBSModel, string) (legacy.Text, error)
	ClassText       func(*WAPClassModel, string) (legacy.Text, error)
	ShowTip         func(legacy.Text, legacy.Text) error
	CheckManagerLvl func(legacy.Text, legacy.Text, legacy.Text) error
	GetShowImg      func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	TitleAuthor     WAPBookViewTitleAuthorSteps
	Content         WAPBookViewContentSteps
	Charge          WAPBookViewChargeSteps
	Navigation      WAPBookViewNavigationSteps
	Next            func(*WAPBookViewState, any) error
	ExceptionString func(error) (legacy.Text, error)
	ErrorToString   func(legacy.Text) (legacy.Text, error)
	CatchBoundary   func(error) error
	IsPending       func(error) bool
	Observe         func(*WAPBookViewEvent) error
}

func wapBookViewBodyUnfinished(err error, classify func(error) bool) bool {
	return errors.Is(err, ErrWAPBookViewPending) || wapBookListUnfinished(err, classify)
}

// This original business try begins before BBS construction. The same BLL
// performs state and first-page increments before the id-only model lookup.
// The remainder of the original body is required, not an empty-page success.
func LoadWAPBookViewBodyGate(s *WAPBookViewState, p WAPBookViewBodySteps) (err error) {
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
	q, t := WAPBookViewPageSteps{Observe: p.Observe}, legacy.TextFromString
	func() {
		defer func() {
			if caught := recover(); caught != nil {
				f, ok := caught.(wapBookViewFailure)
				if !ok {
					panic(caught)
				}
				if p.CatchBoundary != nil {
					wapBookViewMust(true, p.CatchBoundary(f.err))
				}
				if wapBookViewBodyUnfinished(f.err, p.IsPending) {
					panic(caught)
				}
				value := wapBookViewOp(q, "exception-text", "", []any{f.err}, func() (legacy.Text, error) {
					if p.ExceptionString == nil {
						return nil, wapBookViewPending("Exception.ToString")
					}
					return p.ExceptionString(f.err)
				})
				value = wapBookViewOp(q, "error-to-string", "", []any{value}, func() (legacy.Text, error) {
					if p.ErrorToString == nil {
						return nil, wapBookViewPending("WapTool.ErrorToString")
					}
					return p.ErrorToString(value)
				})
				wapBookViewSet(q, "ERROR", &s.ERROR, value)
			}
		}()
		instance := wapBookViewRead(q, "a", &s.InstanceName)
		bbs := wapBookViewOp(q, "bbs-new", "", []any{instance}, func() (any, error) {
			if p.NewBBS == nil {
				return nil, wapBookViewPending("wap_bbs_BLL constructor")
			}
			return p.NewBBS(instance)
		})
		state := wapBookViewOp(q, "request", "state", nil, func() (legacy.Text, error) {
			if p.RequestValue == nil {
				return nil, wapBookViewPending("GetRequestValue(state)")
			}
			return p.RequestValue(t("state"))
		})
		wapBookViewSet(q, "state", &s.State, state)
		update := func(site, id, typ legacy.Text) {
			wapBookViewOp(q, "bbs-update", "", []any{bbs, site, id, typ}, func() (bool, error) {
				if wapNullModelReference(bbs) {
					return false, legacy.ErrCLRNullString
				}
				if p.UpdateXiNuHan == nil {
					return false, wapBookViewPending("UpdateXiNuHan")
				}
				return true, p.UpdateXiNuHan(bbs, site, id, typ)
			})
		}
		if !textEqual(wapBookViewRead(q, "state", &s.State), "") {
			site, user, ip := wapBookViewRead(q, "siteid", &s.SiteID), wapBookViewRead(q, "userid", &s.UserID), wapBookViewRead(q, "IP", &s.IP)
			flags := wapBookViewOp(q, "fcount-flag", "", []any{site, user, ip}, func() (legacy.Text, error) {
				if p.FcountFlag == nil {
					return nil, wapBookViewPending("getFcountSubMoneyFlag")
				}
				return p.FcountFlag(site, user, ip)
			})
			needle := concatWAPGateText(t("BBSH"), wapBookViewRead(q, "id", &s.ID))
			index := wapBookViewOp(q, "index-of", "", []any{flags, needle}, func() (int, error) {
				if flags == nil {
					return 0, legacy.ErrCLRNullString
				}
				if p.IndexOf == nil {
					return 0, wapBookViewPending("String.IndexOf")
				}
				return p.IndexOf(flags, needle)
			})
			if index < 0 {
				update(wapBookViewRead(q, "siteid", &s.SiteID), wapBookViewRead(q, "id", &s.ID), wapBookViewRead(q, "state", &s.State))
				main := wapBookViewRead(q, "MainBll", &s.BLL)
				sql := concatWAPGateText(t("update [fcount] set SubMoneyFlag='"), flags, t("BBSH"), wapBookViewRead(q, "id", &s.ID),
					t(",' where fip='"), wapBookViewRead(q, "IP", &s.IP), t("' and fuserid="), wapBookViewRead(q, "siteid", &s.SiteID),
					t(" and userid="), wapBookViewRead(q, "userid", &s.UserID))
				wapBookViewOp(q, "update-sql", "", []any{main, sql}, func() (bool, error) {
					if wapNullModelReference(main) {
						return false, legacy.ErrCLRNullString
					}
					if p.UpdateSQL == nil {
						return false, wapBookViewPending("MainBll.UpdateSQL")
					}
					return true, p.UpdateSQL(main, sql)
				})
			}
		}
		if wapBookViewRead(q, "CurrentPage", &s.CurrentPage) == 1 {
			update(wapBookViewRead(q, "siteid", &s.SiteID), wapBookViewRead(q, "id", &s.ID), t("0"))
		}
		back := concatWAPGateText(t("bbs/book_list.aspx?siteid="), wapBookViewRead(q, "siteid", &s.SiteID), t("&amp;classid="),
			wapBookViewRead(q, "classid", &s.ClassID), t("&amp;page="), wapBookViewRead(q, "lpage", &s.LPage), wapBookViewRead(q, "stypelink", &s.STypeLink))
		idText := wapBookViewRead(q, "id", &s.ID)
		id := wapBookViewOp(q, "parse-int64", "", []any{idText}, func() (int64, error) { return legacy.ParseCLRInt64ZhCN(idText) })
		book := wapBookViewOp(q, "bbs-model", "", []any{bbs, id}, func() (*WAPBBSModel, error) {
			if wapNullModelReference(bbs) {
				return nil, legacy.ErrCLRNullString
			}
			if p.GetModel == nil {
				return nil, wapBookViewPending("wap_bbs_BLL.GetModel")
			}
			return p.GetModel(bbs, id)
		})
		wapBookViewSet(q, "bookVo", &s.Book, book)
		tip := func(message, url legacy.Text) {
			wapBookViewOp(q, "tip", "", []any{message, url}, func() (bool, error) {
				if p.ShowTip == nil {
					return false, wapBookViewPending("ShowTipInfo")
				}
				return true, p.ShowTip(message, url)
			})
		}
		number := func(name string) int64 {
			model := wapBookViewRead(q, "bookVo", &s.Book)
			if model == nil {
				panic(wapBookViewFailure{legacy.ErrCLRNullString})
			}
			return wapBookViewOp(q, "model-get", name, []any{model}, func() (int64, error) {
				if p.BookNumber != nil {
					return p.BookNumber(model, name)
				}
				switch name {
				case "ischeck":
					return model.IsCheck, nil
				case "book_classid":
					return model.BookClassID, nil
				}
				return 0, wapBookViewPending("book getter " + name)
			})
		}
		if wapBookViewRead(q, "bookVo", &s.Book) == nil {
			message := concatWAPGateText(t("\u53ef\u80fd\u5df2\u5220\u9664\uff01\u6216\u4e0d\u5b58\u5728\uff01\u6216\u5df2\u8f6c\u79fb\u81f3\u5386\u53f2\u8868\u4e2d\uff0c\u70b9\u51fb\u6b64<a href=\""),
				wapBookViewRead(q, "http_start", &s.HTTPStart), t("bbs/book_view_bak.aspx?siteid="), wapBookViewRead(q, "siteid", &s.SiteID),
				t("&amp;classid="), wapBookViewRead(q, "classid", &s.ClassID), t("&amp;id="), wapBookViewRead(q, "id", &s.ID), t("&amp;sid="),
				wapBookViewRead(q, "sid", &s.SID), t("\">\u5c1d\u8bd5\u8bbf\u95ee\u5386\u53f2\u6570\u636e</a>\u3002"))
			tip(message, back)
		} else if number("ischeck") == 1 {
			tip(t("\u6b63\u5728\u5ba1\u6838\u4e2d\uff01"), back)
		} else if func() bool {
			bookClass := strconv.FormatInt(number("book_classid"), 10)
			return !textEqual(wapBookViewRead(q, "classid", &s.ClassID), bookClass)
		}() {
			tip(t("\u680f\u76eeID\u5bf9\u4e0d\u4e0a\uff01\u53ef\u80fd\u6ca1\u6709\u4f20classid\u503c\uff01"), t(""))
		} else if number("ischeck") == 2 {
			model := wapBookViewRead(q, "classVo", &s.Class)
			if model == nil {
				panic(wapBookViewFailure{legacy.ErrCLRNullString})
			}
			admin := wapBookViewOp(q, "model-get", "adminusername", []any{model}, func() (legacy.Text, error) {
				if p.ClassText != nil {
					return p.ClassText(model, "adminusername")
				}
				return model.Admin, nil
			})
			url := concatWAPGateText(t("bbs/book_list.aspx?siteid="), wapBookViewRead(q, "siteid", &s.SiteID), t("&amp;classid="),
				wapBookViewRead(q, "classid", &s.ClassID), t("&amp;lpage="), wapBookViewRead(q, "lpage", &s.LPage), t("&amp;id="), wapBookViewRead(q, "id", &s.ID))
			wapBookViewOp(q, "check-manager", "", []any{t("04"), admin, url}, func() (bool, error) {
				if p.CheckManagerLvl == nil {
					return false, wapBookViewPending("CheckManagerLvl(string,string,string)")
				}
				return true, p.CheckManagerLvl(t("04"), admin, url)
			})
		}
		model := wapBookViewRead(q, "bookVo", &s.Book)
		if model == nil {
			panic(wapBookViewFailure{legacy.ErrCLRNullString})
		}
		title := wapBookViewOp(q, "model-get", "book_title", []any{model}, func() (legacy.Text, error) {
			if p.BookText != nil {
				return p.BookText(model, "book_title")
			}
			return model.BookTitle, nil
		})
		title = wapBookViewOp(q, "show-img", "", []any{title, t("200"), t("bbs")}, func() (legacy.Text, error) {
			if p.GetShowImg == nil {
				return nil, wapBookViewPending("GetShowImg")
			}
			return p.GetShowImg(title, t("200"), t("bbs"))
		})
		wapBookViewOp(q, "model-set", "book_title", []any{model, title}, func() (legacy.Text, error) {
			model.BookTitle = title
			return title, nil
		})
		if p.Next == nil {
			panic(wapBookViewFailure{wapBookViewPending("Book_View title/context/author/content continuation")})
		}
		wapBookViewMust(true, p.Next(s, bbs))
	}()
	return nil
}
