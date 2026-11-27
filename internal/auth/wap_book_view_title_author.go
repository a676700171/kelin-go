package auth

import "kelin-go/internal/legacy"

type WAPBookViewTitleAuthorSteps struct {
	PrepareURL   func(*WAPBookViewState, WAPBookViewTitleAuthorSteps) error
	BookText     func(*WAPBBSModel, string) (legacy.Text, error)
	BookNumber   func(*WAPBBSModel, string) (int64, error)
	WMLText      func(*WAPWMLContext, string, legacy.Text) error
	WMLNumber    func(*WAPWMLContext, string, int64) error
	NewUser      func(legacy.Text) (any, error)
	UserInfo     func(any, legacy.Text, legacy.Text) (any, error)
	NewUserModel func() (any, error)
	UserText     func(any, string, legacy.Text) error
	NewAd        func(legacy.Text) (any, error)
	AdModel      func(any, legacy.Text) (*WAPAdShowModel, error)
	Next         func(*WAPBookViewState, any, any) error
	Observe      func(*WAPBookViewEvent) error
	AfterStore   func(*WAPBookViewState, string, any) error
}

// Continue on the same page after GetShowImg has written book_title. Errors
// belong to the caller's original business catch, not a second nested catch.
func LoadWAPBookViewTitleAuthor(s *WAPBookViewState, p WAPBookViewTitleAuthorSteps) (err error) {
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
	afterStore := func(name string, value any) {
		if p.AfterStore != nil {
			wapBookViewMust(true, p.AfterStore(s, name, value))
		}
	}
	bookText := func(name string) legacy.Text {
		book := wapBookViewRead(q, "bookVo", &s.Book)
		return wapBookViewOp(q, "model-get", name, []any{book}, func() (legacy.Text, error) {
			if p.BookText != nil {
				return p.BookText(book, name)
			}
			if book == nil {
				return nil, legacy.ErrCLRNullString
			}
			switch name {
			case "book_title":
				return book.BookTitle, nil
			case "book_pub":
				return book.BookPub, nil
			}
			return nil, wapBookViewPending("book getter " + name)
		})
	}
	wml := wapBookViewRead(q, "wmlVo", &s.WML)
	title := bookText("book_title")
	wapBookViewOp(q, "model-set", "title", []any{wml, title}, func() (bool, error) {
		if p.WMLText != nil {
			return true, p.WMLText(wml, "title", title)
		}
		if wml == nil {
			return false, legacy.ErrCLRNullString
		}
		wml.Title = title
		return true, nil
	})
	wml = wapBookViewRead(q, "wmlVo", &s.WML)
	book := wapBookViewRead(q, "bookVo", &s.Book)
	id := wapBookViewOp(q, "model-get", "id", []any{book}, func() (int64, error) {
		if p.BookNumber != nil {
			return p.BookNumber(book, "id")
		}
		if book == nil {
			return 0, legacy.ErrCLRNullString
		}
		return book.ID, nil
	})
	wapBookViewOp(q, "model-set", "id", []any{wml, id}, func() (bool, error) {
		if p.WMLNumber != nil {
			return true, p.WMLNumber(wml, "id", id)
		}
		if wml == nil {
			return false, legacy.ErrCLRNullString
		}
		wml.ID = id
		return true, nil
	})
	instance := wapBookViewRead(q, "a", &s.InstanceName)
	user := wapBookViewOp(q, "user-new", "", []any{instance}, func() (any, error) {
		if p.NewUser == nil {
			return nil, wapBookViewPending("author user_BLL constructor")
		}
		return p.NewUser(instance)
	})
	pub, site := bookText("book_pub"), wapBookViewRead(q, "siteid", &s.SiteID)
	author := wapBookViewOp(q, "user-info", "", []any{user, pub, site}, func() (any, error) {
		if wapNullModelReference(user) {
			return nil, legacy.ErrCLRNullString
		}
		if p.UserInfo == nil {
			return nil, wapBookViewPending("author getUserInfo")
		}
		return p.UserInfo(user, pub, site)
	})
	wapBookViewSet(q, "toUserVo", &s.ToUser, author)
	afterStore("toUserVo", author)
	if wapNullModelReference(wapBookViewRead(q, "toUserVo", &s.ToUser)) {
		author = wapBookViewOp(q, "user-model-new", "", nil, func() (any, error) {
			if p.NewUserModel != nil {
				return p.NewUserModel()
			}
			return NewWAPUserModel(), nil
		})
		wapBookViewSet(q, "toUserVo", &s.ToUser, author)
		afterStore("toUserVo", author)
		author = wapBookViewRead(q, "toUserVo", &s.ToUser)
		wapBookViewOp(q, "model-set", "city", []any{author, t("")}, func() (bool, error) {
			if p.UserText != nil {
				return true, p.UserText(author, "city", t(""))
			}
			if wapNullModelReference(author) {
				return false, legacy.ErrCLRNullString
			}
			model, ok := author.(*WAPUserModel)
			if !ok {
				return false, wapBookViewPending("author model city setter")
			}
			model.City = t("")
			return true, nil
		})
	}
	if p.PrepareURL != nil {
		if err := p.PrepareURL(s, p); err != nil {
			return err
		}
	} else {
		url := concatWAPGateText(wapBookViewRead(q, "http_start", &s.HTTPStart), t("bbs/book_view.aspx?siteid="),
			wapBookViewRead(q, "siteid", &s.SiteID), t("&amp;classid="), wapBookViewRead(q, "classid", &s.ClassID),
			t("&amp;lpage="), wapBookViewRead(q, "lpage", &s.LPage), wapBookViewRead(q, "stypelink", &s.STypeLink),
			t("&amp;sid="), wapBookViewRead(q, "sid", &s.SID))
		wapBookViewSet(q, "http_start_url", &s.HTTPStartURL, url)
		afterStore("http_start_url", url)
	}
	instance = wapBookViewRead(q, "a", &s.InstanceName)
	ad := wapBookViewOp(q, "ad-new", "", []any{instance}, func() (any, error) {
		if p.NewAd == nil {
			return nil, wapBookViewPending("sys_ad_show_BLL constructor")
		}
		return p.NewAd(instance)
	})
	where := concatWAPGateText(t(" and systype='bbs' and siteid="), wapBookViewRead(q, "siteid", &s.SiteID))
	model := wapBookViewOp(q, "ad-model", "", []any{ad, where}, func() (*WAPAdShowModel, error) {
		if wapNullModelReference(ad) {
			return nil, legacy.ErrCLRNullString
		}
		if p.AdModel == nil {
			return nil, wapBookViewPending("sys_ad_show_BLL.GetModelBySQL")
		}
		return p.AdModel(ad, where)
	})
	wapBookViewSet(q, "adVo", &s.Ad, model)
	if p.Next == nil {
		return wapBookViewPending("Book_View content/paging/charging continuation")
	}
	return p.Next(s, user, ad)
}
