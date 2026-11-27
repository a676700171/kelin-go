package frontend

import (
	"errors"
	"io"
	"net/url"
	"strings"
)

func MemberFavoritePath(kind MemberFavoriteKind) (string, error) {
	switch kind {
	case MemberFavoriteOverview:
		return "/bbs/myfav.html", nil
	case MemberFavoriteList:
		return "/bbs/favlist.html", nil
	case MemberFavoriteAdd:
		return "/bbs/favlist_add.html", nil
	case MemberFavoriteMove:
		return "/bbs/favlist_change.html", nil
	case MemberFavoriteDelete:
		return "/bbs/favlist_del.html", nil
	}
	return "", errors.New("unknown member favorite page")
}
func memberFavoriteItemValidate(item MemberFavoriteItem, base MemberSocialBaseView) error {
	if !memberSocialNumber(item.ID, false) || strings.TrimSpace(item.IndexText) == "" || memberSocialText(item.IndexText, item.Title, item.URL, item.Date) != nil {
		return errors.New("favorite original item is invalid")
	}
	u, err := url.Parse(item.URL)
	if err != nil || u.User != nil || strings.ContainsAny(item.URL, "\r\n\x00") {
		return errors.New("favorite bookmark URL is invalid")
	}
	if u.IsAbs() {
		if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return errors.New("favorite external bookmark is not http(s)")
		}
		return nil
	}
	_, err = memberSocialNativeURL(item.URL, base, 0)
	return err
}
func memberFavoriteOptionsValidate(options []MemberFavoriteOption) error {
	if len(options) == 0 || options[0].Value != "0" || options[0].Label != "0_系统分类所有" {
		return errors.New("favorite original system category option is missing")
	}
	seen := map[string]bool{}
	selected := 0
	for _, o := range options {
		if !memberSocialNumber(o.Value, true) || seen[o.Value] || strings.TrimSpace(o.Label) == "" || memberSocialText(o.Label) != nil {
			return errors.New("favorite actual category option is invalid")
		}
		seen[o.Value] = true
		if o.Selected {
			selected++
		}
	}
	if selected > 1 {
		return errors.New("favorite original selection is ambiguous")
	}
	return nil
}
func RenderMemberFavorite(w io.Writer, source MemberFavoriteView) error {
	view := source
	view.PageContext = ClonePageContext(source.PageContext)
	path, err := MemberFavoritePath(view.Kind)
	if err != nil {
		return err
	}
	if !memberSocialNumber(view.FavTypeID, true) || memberSocialText(view.ToFavTypeID, view.Title) != nil {
		return errors.New("favorite actual category context is missing")
	}
	ops := []string{}
	switch view.Kind {
	case MemberFavoriteAdd:
		ops = []string{"goadd"}
	case MemberFavoriteMove:
		ops = []string{"gomod"}
	case MemberFavoriteDelete:
		ops = []string{"godel", "godelall"}
	}
	if err := memberSocialBaseValidate(view.MemberSocialBaseView, ops, view.Kind == MemberFavoriteList && view.Outcome == MemberSocialReady && len(view.Items) == 0); err != nil {
		return err
	}
	safe := view.Outcome == MemberSocialDenied || view.Outcome == MemberSocialPending
	title := view.Title
	if view.Kind == MemberFavoriteOverview {
		title = "我的收藏"
		if view.Lang != "0" && view.Lang != "1" {
			title = "my fav"
		}
	}
	if view.Kind == MemberFavoriteAdd {
		title = "添加收藏"
		if view.Lang != "0" && view.Lang != "1" {
			title = "add favlist"
		}
	}
	if view.Kind == MemberFavoriteMove {
		title = "修改操作"
		if view.Lang != "0" && view.Lang != "1" {
			title = "Modify operation"
		}
	}
	if view.Kind == MemberFavoriteDelete {
		title = "删除"
		if view.Lang != "0" && view.Lang != "1" {
			title = "delete"
		}
	}
	if strings.TrimSpace(title) == "" {
		return errors.New("favorite original selected category title is missing")
	}
	if !safe {
		if view.Feedback.Info != "" && view.Feedback.Info != "NULL" && view.Feedback.Info != "OK" && view.Feedback.Info != "ADDOK" {
			return errors.New("favorite original INFO is unknown")
		}
		if view.Feedback.Info != "" && strings.TrimSpace(view.Feedback.Text) == "" {
			return errors.New("favorite INFO display text is missing")
		}
		if view.Receipt != nil {
			if view.Receipt.FromTypeID != view.FavTypeID {
				return errors.New("favorite receipt changes admitted original category")
			}
			if view.Kind == MemberFavoriteMove && view.Receipt.ToTypeID != view.ToFavTypeID {
				return errors.New("favorite receipt changes admitted destination category")
			}
		}
		switch view.Kind {
		case MemberFavoriteOverview:
			if view.Outcome != MemberSocialReady || view.ListForm != nil || view.AddForm != nil || view.MoveForm != nil || view.Confirmation != nil || len(view.Items) != 0 || view.Clear != nil || view.TopPager != nil || view.BottomPager != nil {
				return errors.New("myfav overview cannot impersonate category list or mutation")
			}
			if view.RowsNull && len(view.RecentItems) != 0 || view.CategoriesNull && len(view.Categories) != 0 {
				return errors.New("myfav null projection contradicts original collections")
			}
			seen := map[string]bool{}
			for _, r := range view.RecentItems {
				if err := memberFavoriteItemValidate(r, view.MemberSocialBaseView); err != nil {
					return err
				}
				if seen[r.ID] || r.Move != nil || r.Delete != nil {
					return errors.New("myfav latest summary contains duplicate or extra list controls")
				}
				seen[r.ID] = true
			}
			if err := memberSocialLink(view.DefaultCategory, view.MemberSocialBaseView, "/bbs/favlist.html", map[string]string{"favtypeid": "0"}, false); err != nil {
				return err
			}
			seen = map[string]bool{}
			for _, c := range view.Categories {
				if !memberSocialNumber(c.ID, false) || seen[c.ID] || memberSocialText(c.Title) != nil {
					return errors.New("myfav actual category is invalid")
				}
				seen[c.ID] = true
				if err := memberSocialLink(c.Link, view.MemberSocialBaseView, "/bbs/favlist.html", map[string]string{"favtypeid": c.ID}, false); err != nil {
					return err
				}
			}
			if err := memberSocialLink(view.Add, view.MemberSocialBaseView, "/bbs/favlist_add.html", nil, true); err != nil {
				return err
			}
			if err := memberSocialLink(view.AddCategory, view.MemberSocialBaseView, "/bbs/myfav_admin.html", nil, true); err != nil {
				return err
			}
		case MemberFavoriteList:
			if view.Outcome != MemberSocialReady || view.AddForm != nil || view.MoveForm != nil || view.Confirmation != nil || len(view.RecentItems) != 0 || len(view.Categories) != 0 {
				return errors.New("favlist mixes overview or write DTO")
			}
			view.ListForm, err = memberSocialSearchPrepare(view.ListForm, view.MemberSocialBaseView, "favtypeid", view.FavTypeID)
			if err != nil {
				return err
			}
			if view.RowsNull && len(view.Items) != 0 {
				return errors.New("favlist original null projection contradicts items")
			}
			seen := map[string]bool{}
			for _, r := range view.Items {
				if err := memberFavoriteItemValidate(r, view.MemberSocialBaseView); err != nil {
					return err
				}
				if seen[r.ID] || r.Move == nil || r.Delete == nil {
					return errors.New("favlist omits original transfer/delete controls or duplicates row")
				}
				seen[r.ID] = true
				q := map[string]string{"id": r.ID, "favtypeid": view.FavTypeID, "page": view.OriginalPage}
				if err := memberSocialLink(*r.Move, view.MemberSocialBaseView, "/bbs/favlist_change.html", q, true); err != nil {
					return err
				}
				if err := memberSocialLink(*r.Delete, view.MemberSocialBaseView, "/bbs/favlist_del.html", q, true); err != nil {
					return err
				}
			}
			if err := memberSocialLink(view.Add, view.MemberSocialBaseView, "/bbs/favlist_add.html", map[string]string{"favtypeid": view.FavTypeID}, true); err != nil {
				return err
			}
			if view.Clear == nil {
				return errors.New("favlist original clear control is missing")
			}
			if err := memberSocialLink(*view.Clear, view.MemberSocialBaseView, "/bbs/favlist_del.html", map[string]string{"action": "delall", "favtypeid": view.FavTypeID}, true); err != nil {
				return err
			}
			if err := memberSocialLink(view.Overview, view.MemberSocialBaseView, "/bbs/myfav.html", nil, false); err != nil {
				return err
			}
			for _, p := range []*MemberSocialPager{view.TopPager, view.BottomPager} {
				if err := memberSocialPagerValidate(p, view.MemberSocialBaseView, path, "favtypeid", view.FavTypeID); err != nil {
					return err
				}
			}
		case MemberFavoriteAdd:
			if view.ListForm != nil || view.MoveForm != nil || view.Confirmation != nil || len(view.Items) != 0 || len(view.RecentItems) != 0 || view.TopPager != nil || view.BottomPager != nil {
				return errors.New("favorite add mixes list or another form")
			}
			if view.Outcome == MemberSocialAdded {
				if view.AddForm != nil {
					return errors.New("favorite ADDOK displays a form hidden by original INFO")
				}
			} else {
				if view.Outcome != MemberSocialReady && view.Outcome != MemberSocialInvalid || view.AddForm == nil {
					return errors.New("favorite original add form is missing")
				}
				f := *view.AddForm
				if err := memberSocialText(f.Title, f.URL); err != nil {
					return err
				}
				if err := memberFavoriteOptionsValidate(f.Options); err != nil {
					return err
				}
				f.HiddenFields, err = memberSocialHidden(f.HiddenFields, view.MemberSocialBaseView, []string{"action", "siteid", "classid", "backurl", "sid"}, map[string]string{"action": "goadd", "backurl": view.BackURL}, true)
				if err != nil {
					return err
				}
				view.AddForm = &f
			}
			if err := memberSocialLink(view.Overview, view.MemberSocialBaseView, "/bbs/favlist.html", map[string]string{"favtypeid": view.FavTypeID}, false); err != nil {
				return err
			}
		case MemberFavoriteMove:
			if view.ListForm != nil || view.AddForm != nil || view.Confirmation != nil || len(view.Items) != 0 || len(view.RecentItems) != 0 || view.TopPager != nil || view.BottomPager != nil || !memberSocialNumber(view.RecordID, false) || view.MoveForm == nil {
				return errors.New("favorite move omits original form or mixes another page")
			}
			if view.Outcome != MemberSocialReady && view.Outcome != MemberSocialInvalid && view.Outcome != MemberSocialSucceeded {
				return errors.New("favorite move outcome differs from original branch")
			}
			f := *view.MoveForm
			if err := memberFavoriteOptionsValidate(f.Options); err != nil {
				return err
			}
			f.HiddenFields, err = memberSocialHidden(f.HiddenFields, view.MemberSocialBaseView, []string{"action", "id", "classid", "siteid", "page", "favtypeid", "sid"}, map[string]string{"action": "gomod", "id": view.RecordID, "page": view.OriginalPage, "favtypeid": view.FavTypeID}, true)
			if err != nil {
				return err
			}
			view.MoveForm = &f
			if err := memberSocialLink(view.SourceReturn, view.MemberSocialBaseView, "/bbs/favlist.html", map[string]string{"favtypeid": view.FavTypeID, "page": view.OriginalPage}, false); err != nil {
				return err
			}
			if view.Outcome == MemberSocialSucceeded {
				if !memberSocialNumber(view.ToFavTypeID, true) {
					return errors.New("favorite transfer success has no actual destination")
				}
				if err := memberSocialLink(view.Overview, view.MemberSocialBaseView, "/bbs/favlist.html", map[string]string{"favtypeid": view.ToFavTypeID, "page": "1"}, false); err != nil {
					return err
				}
			}
		case MemberFavoriteDelete:
			if view.ListForm != nil || view.AddForm != nil || view.MoveForm != nil || len(view.Items) != 0 || len(view.RecentItems) != 0 || view.TopPager != nil || view.BottomPager != nil {
				return errors.New("favorite delete mixes list/form data")
			}
			if view.Outcome == MemberSocialConfirm {
				view.Confirmation, err = memberSocialConfirmationPrepare(view.Confirmation, view.MemberSocialBaseView, path, "favtypeid", view.FavTypeID)
				if err != nil {
					return err
				}
			} else if view.Confirmation != nil || view.Outcome != MemberSocialSucceeded && view.Outcome != MemberSocialInvalid {
				return errors.New("favorite deletion requires original confirmation or actual result")
			}
			if err := memberSocialLink(view.SourceReturn, view.MemberSocialBaseView, "/bbs/favlist.html", map[string]string{"favtypeid": view.FavTypeID, "page": view.OriginalPage}, false); err != nil {
				return err
			}
		}
	}
	data := memberSocialFavoriteData{MemberSocialBaseView: view.MemberSocialBaseView, Favorite: &view, Title: title, Text: view.Variant == "TEXT", Safe: safe, Success: view.Outcome == MemberSocialSucceeded || view.Outcome == MemberSocialAdded, Labels: memberSocialLabels(view.Lang)}
	return memberSocialFavoriteRender(w, data)
}
func ValidateMemberFavoriteView(view MemberFavoriteView) error {
	return RenderMemberFavorite(io.Discard, view)
}
