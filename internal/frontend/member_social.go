package frontend

import (
	"errors"
	"io"
	"net/url"
	"strings"
)

func MemberSocialPath(kind MemberSocialKind) (string, error) {
	switch kind {
	case MemberSocialList:
		return "/bbs/friendlist.html", nil
	case MemberSocialRemark:
		return "/bbs/friendlist_mod.html", nil
	case MemberSocialDelete:
		return "/bbs/friendlist_del.html", nil
	}
	return "", errors.New("unknown member social page")
}
func memberSocialTypeTitle(value, lang string) (string, error) {
	m := map[string][2]string{"0": {"我的好友", "my friend"}, "1": {"我的黑名单", "black"}, "2": {"我的追求", "my love"}, "4": {"追求我的人", "who love me"}, "5": {"我推荐的人", "我推荐的人"}}
	v, ok := m[value]
	if !ok {
		return "", errors.New("member social original friendtype is unknown")
	}
	if lang != "0" && lang != "1" {
		return v[1], nil
	}
	return v[0], nil
}
func memberSocialSearchPrepare(search *MemberSocialSearch, base MemberSocialBaseView, name, value string) (*MemberSocialSearch, error) {
	if search == nil {
		return nil, errors.New("member social original search form is missing")
	}
	if err := memberSocialText(search.Key); err != nil {
		return nil, err
	}
	copy := *search
	var err error
	copy.HiddenFields, err = memberSocialHidden(search.HiddenFields, base, []string{"action", "siteid", "classid", "backurl", name, "sid"}, map[string]string{"action": "class", "backurl": base.BackURL, name: value}, false)
	return &copy, err
}
func memberSocialConfirmationPrepare(form *MemberSocialDeleteConfirmation, base MemberSocialBaseView, path, typeName, typeID string) (*MemberSocialDeleteConfirmation, error) {
	if form == nil || form.ActionURL != path || form.Operation != "godel" && form.Operation != "godelall" {
		return nil, errors.New("member social delete confirmation lacks actual native write capability")
	}
	copy := *form
	var err error
	copy.HiddenFields, err = memberSocialHidden(form.HiddenFields, base, []string{"action", "siteid", "classid", "id", "page", typeName, "backurl", "sid"}, map[string]string{"action": form.Operation, "id": base.RecordID, "page": base.OriginalPage, typeName: typeID, "backurl": base.BackURL}, true)
	return &copy, err
}
func RenderMemberSocial(w io.Writer, source MemberSocialView) error {
	view := source
	view.PageContext = ClonePageContext(source.PageContext)
	path, err := MemberSocialPath(view.Kind)
	if err != nil {
		return err
	}
	title, err := memberSocialTypeTitle(view.FriendType, view.Lang)
	if err != nil {
		return err
	}
	if view.Kind == MemberSocialRemark {
		title = "修改备注"
		if view.Lang != "0" && view.Lang != "1" {
			title = "delete"
		}
	}
	if view.Kind == MemberSocialDelete {
		title = "删除"
		if view.Lang != "0" && view.Lang != "1" {
			title = "delete"
		}
	}
	ops := []string{"addfriend"}
	if view.Kind == MemberSocialRemark {
		ops = []string{"gomod"}
	}
	if view.Kind == MemberSocialDelete {
		ops = []string{"godel", "godelall"}
	}
	if err := memberSocialBaseValidate(view.MemberSocialBaseView, ops, view.Kind == MemberSocialList && len(view.Rows) == 0); err != nil {
		return err
	}
	if view.Outcome == MemberSocialAdded {
		return errors.New("friend list does not use ADDOK")
	}
	safe := view.Outcome == MemberSocialDenied || view.Outcome == MemberSocialPending
	if !safe {
		for _, code := range []string{"", "MY", "NOTUSER", "HASEXIST", "MAX", "LOCK", "OK"} {
			if view.Feedback.Info == code {
				err = nil
				break
			}
			err = errors.New("friend list original INFO is unknown")
		}
		if err != nil {
			return err
		}
		if view.Feedback.Info != "" && strings.TrimSpace(view.Feedback.Text) == "" {
			return errors.New("friend INFO has no actual display text")
		}
		switch view.Kind {
		case MemberSocialList:
			if view.Outcome != MemberSocialReady && view.Outcome != MemberSocialInvalid && view.Outcome != MemberSocialSucceeded {
				return errors.New("friend list outcome is not an original list result")
			}
			if view.RemarkForm != nil || view.Confirmation != nil {
				return errors.New("friend list carries another page form")
			}
			view.Search, err = memberSocialSearchPrepare(view.Search, view.MemberSocialBaseView, "friendtype", view.FriendType)
			if err != nil {
				return err
			}
			if view.RowsNull && len(view.Rows) != 0 {
				return errors.New("friend original null-list disagrees with rows")
			}
			view.Rows = append([]MemberSocialRow(nil), view.Rows...)
			seen := map[string]bool{}
			for _, r := range view.Rows {
				if !memberSocialNumber(r.ID, false) || !memberSocialNumber(r.TargetUserID, false) || seen[r.ID] || strings.TrimSpace(r.IndexText) == "" {
					return errors.New("friend original row identity/order is missing")
				}
				seen[r.ID] = true
				if memberSocialText(r.IndexText, r.Nickname, r.Remark, r.Date) != nil {
					return errors.New("friend row contains invalid display text")
				}
				target := map[string]string{"touserid": r.TargetUserID}
				if err := memberSocialLink(r.Profile, view.MemberSocialBaseView, "/bbs/userinfo.html", target, true); err != nil {
					return err
				}
				if err := memberSocialLink(r.Message, view.MemberSocialBaseView, "/bbs/messagelist_add.html", target, true); err != nil {
					return err
				}
				if view.FriendType == "4" {
					if r.Delete != nil || r.RemarkLink != nil || r.Remark != "" {
						return errors.New("reverse pursuit exposes nonexistent owner edit")
					}
				} else {
					if r.Delete == nil || r.RemarkLink == nil {
						return errors.New("friend row omitted original delete/remark controls")
					}
					q := map[string]string{"id": r.ID, "friendtype": view.FriendType, "page": view.OriginalPage}
					if err := memberSocialLink(*r.Delete, view.MemberSocialBaseView, "/bbs/friendlist_del.html", q, true); err != nil {
						return err
					}
					if err := memberSocialLink(*r.RemarkLink, view.MemberSocialBaseView, "/bbs/friendlist_mod.html", q, true); err != nil {
						return err
					}
				}
			}
			clearRequired := view.FriendType != "4" || view.Variant == "TEXT"
			if (view.Clear != nil) != clearRequired {
				return errors.New("friend clear control differs from original variant")
			}
			if view.Clear != nil {
				if err := memberSocialLink(*view.Clear, view.MemberSocialBaseView, "/bbs/friendlist_del.html", map[string]string{"action": "delall", "friendtype": view.FriendType}, true); err != nil {
					return err
				}
			}
			for _, p := range []*MemberSocialPager{view.TopPager, view.BottomPager} {
				if err := memberSocialPagerValidate(p, view.MemberSocialBaseView, path, "friendtype", view.FriendType); err != nil {
					return err
				}
			}
		case MemberSocialRemark:
			if view.Outcome != MemberSocialReady && view.Outcome != MemberSocialInvalid && view.Outcome != MemberSocialSucceeded {
				return errors.New("friend remark outcome is not an original editor result")
			}
			if !memberSocialNumber(view.RecordID, false) || view.Search != nil || view.Confirmation != nil || len(view.Rows) != 0 || view.Clear != nil || view.TopPager != nil || view.BottomPager != nil {
				return errors.New("friend remark mixes list/confirmation data")
			}
			if view.Outcome == MemberSocialSucceeded {
				if view.RemarkForm != nil {
					return errors.New("friend remark success exposes a form hidden by original INFO")
				}
			} else {
				if view.RemarkForm == nil {
					return errors.New("friend original remark form is missing")
				}
				f := *view.RemarkForm
				if err := memberSocialText(f.Remark); err != nil {
					return err
				}
				f.HiddenFields, err = memberSocialHidden(f.HiddenFields, view.MemberSocialBaseView, []string{"action", "classid", "siteid", "id", "page", "backurl", "friendtype", "sid"}, map[string]string{"action": "gomod", "id": view.RecordID, "page": view.OriginalPage, "backurl": view.BackURL, "friendtype": view.FriendType}, true)
				if err != nil {
					return err
				}
				view.RemarkForm = &f
			}
		case MemberSocialDelete:
			if view.Search != nil || view.RemarkForm != nil || len(view.Rows) != 0 || view.Clear != nil || view.TopPager != nil || view.BottomPager != nil {
				return errors.New("friend delete mixes list/edit data")
			}
			if view.Outcome == MemberSocialConfirm {
				view.Confirmation, err = memberSocialConfirmationPrepare(view.Confirmation, view.MemberSocialBaseView, path, "friendtype", view.FriendType)
				if err != nil {
					return err
				}
			} else if view.Confirmation != nil || view.Outcome != MemberSocialSucceeded && view.Outcome != MemberSocialInvalid {
				return errors.New("friend deletion requires confirmation or actual result")
			}
		}
		if view.Kind != MemberSocialList {
			u, _ := url.Parse(view.SourceReturn.URL)
			if u.Path != "/bbs/friendlist.html" || u.Query().Get("friendtype") != view.FriendType || u.Query().Get("page") != view.OriginalPage {
				return errors.New("friend return lost original list state")
			}
		}
	}
	data := memberSocialFavoriteData{MemberSocialBaseView: view.MemberSocialBaseView, Social: &view, Title: title, Text: view.Variant == "TEXT", Safe: safe, Success: view.Outcome == MemberSocialSucceeded, Labels: memberSocialLabels(view.Lang)}
	return memberSocialFavoriteRender(w, data)
}
func ValidateMemberSocialView(view MemberSocialView) error {
	return RenderMemberSocial(io.Discard, view)
}
