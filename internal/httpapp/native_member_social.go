package httpapp

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func (s NativeMemberRelationsService) LoadMemberSocialPage(ctx context.Context, r *http.Request, kind frontend.MemberSocialKind) (frontend.MemberSocialResult, error) {
	return s.social(ctx, r, kind, false)
}
func (s NativeMemberRelationsService) SubmitMemberSocialPage(ctx context.Context, r *http.Request, kind frontend.MemberSocialKind) (frontend.MemberSocialResult, error) {
	return s.social(ctx, r, kind, true)
}

func (s NativeMemberRelationsService) social(ctx context.Context, r *http.Request, kind frontend.MemberSocialKind, submit bool) (result frontend.MemberSocialResult, err error) {
	stage, written := "request", false
	release := func() {}
	var receipts []repository.NativeMemberRelationReceipt
	defer func() {
		defer release()
		if err == nil && result.RedirectURL == "" {
			stage = "native result presentation"
			err = frontend.ValidateMemberSocialView(result.View)
		}
		if err != nil {
			err = nativeRelationsFailure(stage, err, written, receipts...)
			result = frontend.MemberSocialResult{}
		}
	}()
	path, err := frontend.MemberSocialPath(kind)
	if err != nil {
		return result, err
	}
	f, unlock, redirect, err := s.open(ctx, r, path)
	release = unlock
	if err != nil {
		return result, err
	}
	result.SetCookies, result.Status = slices.Clone(f.cookies), http.StatusOK
	if redirect != "" {
		result.Status, result.RedirectURL = http.StatusFound, redirect
		return result, nil
	}
	view := frontend.MemberSocialView{MemberSocialBaseView: f.base, Kind: kind, FriendType: "0"}
	result.View = view
	if f.base.Outcome == frontend.MemberSocialDenied {
		result.Status = http.StatusForbidden
		return result, nil
	}
	stage = "original parameters"
	kindText, err := f.get("friendtype")
	if err != nil {
		return result, err
	}
	numeric, err := auth.NativeMemberRelationsIsNumeric(kindText)
	if err != nil {
		return result, err
	}
	if !numeric {
		kindText = legacy.TextFromString("0")
	}
	if !slices.Contains([]string{"0", "1", "2", "4", "5"}, kindText.String()) {
		result.Status = http.StatusServiceUnavailable
		result.View.Outcome = frontend.MemberSocialPending
		result.View.Admission = nil
		result.View.Feedback.Text = "\u6b64\u597d\u53cb\u7c7b\u578b\u4e0d\u5728\u5df2\u786e\u8ba4\u7684\u539f\u9875\u5206\u652f\u4e2d\u3002"
		return result, nil
	}
	view.FriendType = kindText.String()
	id, err := nativeRelationsNumber(f.raw("id"), 0)
	if err != nil {
		return result, err
	}
	view.RecordID = strconv.FormatInt(id, 10)
	page, _ := strconv.ParseInt(view.OriginalPage, 10, 64)
	listReturn := f.link("/bbs/friendlist.html", "\u8fd4\u56de\u5217\u8868", map[string]string{"action": "class", "friendtype": view.FriendType, "page": view.OriginalPage, "backurl": view.BackURL})
	if kind != frontend.MemberSocialList {
		view.SourceReturn = listReturn
	}
	writeAction := ""
	switch kind {
	case frontend.MemberSocialList:
		if f.action == "addfriend" {
			writeAction = f.action
		}
	case frontend.MemberSocialRemark:
		if f.action == "gomod" {
			writeAction = f.action
		}
	case frontend.MemberSocialDelete:
		if f.action == "godel" || f.action == "godelall" {
			writeAction = f.action
		}
	}
	allowed := false
	if kind == frontend.MemberSocialList && writeAction == "addfriend" && submit && !f.post && s.SourceFriendAddGET {
		allowed = true
	}
	if writeAction != "" && submit && f.post {
		stage = "session action reservation"
		object := view.RecordID
		if kind == frontend.MemberSocialList {
			target, err := f.get("touserid")
			if err != nil {
				return result, err
			}
			object = target.String()
		}
		allowed, err = f.consume(path, writeAction, object, view.FriendType)
		if err != nil {
			return result, err
		}
	}
	if kind == frontend.MemberSocialList && writeAction == "addfriend" && submit && !f.post && !s.SourceFriendAddGET {
		view.Outcome = frontend.MemberSocialPending
		view.Admission = nil
		view.Feedback.Text = "\u539f\u7248 GET \u6dfb\u52a0\u597d\u53cb\u5206\u652f\u5c1a\u672a\u663e\u5f0f\u63a5\u901a"
		result.Status = http.StatusServiceUnavailable
		result.View = view
		return result, nil
	}
	if writeAction != "" && !allowed && kind != frontend.MemberSocialDelete {
		nativeRelationsInvalid(&view.MemberSocialBaseView, "\u8bf7\u4f7f\u7528\u5f53\u524d\u4f1a\u8bdd\u7684 POST \u786e\u8ba4\u8868\u5355\u3002")
	}
	var receipt repository.NativeMemberRelationReceipt
	switch kind {
	case frontend.MemberSocialList:
		if allowed {
			stage = "original friend add"
			target, err := f.get("touserid")
			if err != nil {
				return result, err
			}
			limit, err := s.Pages.setting("KL_ADDFriendCount")
			if err != nil {
				return result, err
			}
			// Fail before INSERT when the full lock/action schema witnesses are missing.
			if storage, ok := s.Storage.(repository.NativeMemberRelationsRepository); ok && (storage.Schema.ActionDDL == "" || storage.Schema.LockDDL == "") {
				return result, auth.ErrNativeMemberRelations
			}
			snapshot, err := s.Storage.FriendActionSnapshot(ctx, f.owner)
			if err != nil {
				return result, err
			}
			var actionTip legacy.Text
			out, addErr := auth.RunNativeMemberFriendAdd(ctx, f.owner, target, kindText, limit, f.body.Nickname, auth.NativeMemberFriendAddSteps{
				Lookup: func(raw legacy.Text) (legacy.Text, bool, error) {
					id, err := legacy.ParseCLRInt64ZhCN(raw)
					if err != nil || id <= 0 {
						return nil, false, nil
					}
					site, _, _ := f.owner.IDs()
					user, err := s.Pages.Profiles.GetUserInfo(ctx, id, site, s.Now())
					if err != nil || user == nil {
						return nil, false, err
					}
					if user.SiteID != site || user.UserID != id {
						return nil, false, auth.ErrNativeMemberRelations
					}
					nick := legacy.TextFromString(user.Nickname)
					nick, err = auth.ReadWAPReferenceUserInfoNickname(&nick)
					return nick, true, err
				},
				TodayCount: func() (int64, error) { return s.Storage.FriendToday(ctx, f.owner) }, Locked: func() (int64, error) { return s.Storage.FriendLocked(ctx, f.owner) },
				Exists: func(target, kind int64) (bool, error) { return s.Storage.FriendExists(ctx, f.owner, target, kind) },
				Insert: func(target int64, nickname legacy.Text, kind int64) error {
					var err error
					receipt, err = s.Storage.AddFriend(ctx, f.owner, target, kind, nickname)
					receipts = append(receipts, receipt)
					written = written || receipt.Attempted || receipt.Committed
					return err
				},
				Notify: func(target int64, title, content legacy.Text) error {
					return s.Storage.NotifyFriend(ctx, f.owner, target, f.body.Nickname, title, content)
				},
				Action6: func() error {
					var err error
					actionTip, err = s.Storage.FriendAction6(ctx, f.owner, f.page.envelope.Site, snapshot, f.body.Nickname, f.body.IP, s.Now)
					return err
				},
				Now: s.now, GetLang: func(text legacy.Text) (legacy.Text, error) { return auth.GetWAPLang(text, f.body.Lang) },
			})
			written = written || out.Inserted
			if addErr != nil {
				return result, addErr
			}
			view.Feedback.Info = out.Info
			view.Feedback.Text = nativeSocialInfo(out.Info)
			if len(actionTip) != 0 {
				view.Feedback.Text = actionTip.String()
			}
			if out.Info == "OK" {
				if !out.Inserted || !out.ActionReturned || !receipt.Committed || !receipt.ReadBackVerified {
					return result, auth.ErrNativeMemberRelations
				}
				view.Outcome = frontend.MemberSocialSucceeded
				view.RecordID = strconv.FormatInt(receipt.RecordID, 10)
				view.Receipt = nativeRelationsReceipt(f, receipt, "", "")
			} else if out.Info != "" {
				view.Outcome = frontend.MemberSocialInvalid
			}
		}
		stage = "original friend list"
		key, err := f.get("key")
		if err != nil {
			return result, err
		}
		where := " siteid= " + f.body.SiteID.String() + " and  userid=" + f.body.UserID.String() + " and friendtype=" + view.FriendType
		incoming := view.FriendType == "4"
		if incoming {
			where = " siteid= " + f.body.SiteID.String() + " and frienduserid=" + f.body.UserID.String()
		}
		if len(key.Trim()) != 0 {
			keyID, err := legacy.ParseCLRInt64ZhCN(key)
			if err != nil {
				return result, err
			}
			column := "frienduserid"
			if incoming {
				column = "userid"
			}
			where += " and  " + column + " = " + strconv.FormatInt(keyID, 10) + " "
		}
		var total int64
		rawTotal, err := f.get("getTotal")
		if err != nil {
			return result, err
		}
		if len(rawTotal) != 0 {
			total, err = legacy.ParseCLRInt64ZhCN(rawTotal)
		} else {
			total, err = s.Storage.FriendCount(ctx, f.owner, legacy.TextFromString(where), incoming)
		}
		if err != nil {
			return result, err
		}
		size := f.page.envelope.Site.MaxPerPageDefault
		page, err = auth.WAPCheckCurrentPage(total, size, page)
		if err != nil {
			return result, err
		}
		view.OriginalPage = strconv.FormatInt(page, 10)
		f.base.OriginalPage = view.OriginalPage
		rows, err := s.Storage.FriendList(ctx, f.owner, auth.WAPReferenceUserInfoListQuery{Size: size, Page: page, Where: legacy.TextFromString(where), Fields: legacy.TextFromString("*"), Order: legacy.TextFromString("id"), Total: total, Direction: 1}, incoming)
		if err != nil {
			return result, err
		}
		view.RowsNull = rows == nil
		for i, row := range rows {
			if row == nil {
				return result, legacy.ErrCLRNullString
			}
			target, nickname, remark := row.FriendUserID, row.FriendNickname, row.FriendUsername.String()
			if incoming {
				target = row.UserID
				remark = ""
				site, _, _ := f.owner.IDs()
				user, err := s.Pages.Profiles.GetUserInfo(ctx, target, site, s.Now())
				if err != nil {
					return result, err
				}
				nickname = legacy.Text{}
				if user != nil {
					if user.SiteID != site || user.UserID != target {
						return result, auth.ErrNativeMemberRelations
					}
					nickname = legacy.TextFromString(user.Nickname)
					nickname, err = auth.ReadWAPReferenceUserInfoNickname(&nickname)
					if err != nil {
						return result, err
					}
				}
			}
			date, err := nativeRelationsDate(row.AddTime)
			if err != nil {
				return result, err
			}
			rowID, targetID := strconv.FormatInt(row.ID, 10), strconv.FormatInt(target, 10)
			item := frontend.MemberSocialRow{ID: rowID, IndexText: strconv.FormatInt(size*(page-1)+int64(i)+1, 10), TargetUserID: targetID, Nickname: nickname.String(), Remark: remark, Date: date,
				Profile: frontend.BookListLink{Key: "profile", Label: "\u8d44\u6599", PendingReason: "\u539f\u751f\u4f1a\u5458\u8d44\u6599\u9875\u5c1a\u672a\u63a5\u5165"}, Message: frontend.BookListLink{Key: "message", Label: "\u4fe1\u606f", PendingReason: "\u539f\u751f\u6d88\u606f\u5199\u5165\u9875\u5c1a\u672a\u63a5\u5165"}}
			if s.ProfileRouteEnabled {
				item.Profile = f.link("/bbs/userinfo.html", "\u8d44\u6599", map[string]string{"touserid": targetID})
			}
			if s.MessageRouteEnabled {
				item.Message = f.link("/bbs/messagelist_add.html", "\u4fe1\u606f", map[string]string{"touserid": targetID})
			}
			if !incoming {
				params := map[string]string{"id": rowID, "friendtype": view.FriendType, "page": view.OriginalPage, "backurl": view.BackURL}
				del := f.link("/bbs/friendlist_del.html", "\u5220\u9664", params)
				mod := f.link("/bbs/friendlist_mod.html", "\u5907\u6ce8", params)
				item.Delete, item.RemarkLink = &del, &mod
			}
			view.Rows = append(view.Rows, item)
		}
		view.Search = &frontend.MemberSocialSearch{Key: key.String(), HiddenFields: f.fields(map[string]string{"action": "class", "friendtype": view.FriendType, "backurl": view.BackURL}, "")}
		if !incoming || view.Variant == "TEXT" {
			clear := f.link("/bbs/friendlist_del.html", "\u6e05\u7a7a", map[string]string{"action": "delall", "friendtype": view.FriendType, "page": view.OriginalPage, "backurl": view.BackURL})
			view.Clear = &clear
		}
		view.TopPager, err = f.pager(path, "friendtype", view.FriendType, key.String(), total, size, page)
		if err != nil {
			return result, err
		}
		view.BottomPager = view.TopPager
	case frontend.MemberSocialRemark:
		stage = "friend owner model"
		target, err := nativeRelationsNumber(f.raw("touserid"), 0)
		if err != nil {
			return result, err
		}
		model, err := s.Storage.Friend(ctx, f.owner, id, target)
		if err != nil {
			return result, err
		}
		if model == nil {
			view.Outcome = frontend.MemberSocialDenied
			view.Admission = nil
			view.Feedback.Text = "Ta\u8fd8\u4e0d\u662f\u6211\u7684\u597d\u53cb\uff0c\u8bf7\u5148\u6dfb\u52a0\u4e3a\u597d\u53cb\u3002"
			result.Status = http.StatusForbidden
			break
		}
		view.RecordID = strconv.FormatInt(model.ID, 10)
		if allowed {
			stage = "original friend remark"
			remark, err := f.get("remark")
			if err != nil {
				return result, err
			}
			model.FriendUsername = slices.Clone(remark[:min(len(remark), 30)])
			receipt, err = s.Storage.RemarkFriend(ctx, f.owner, model)
			receipts = append(receipts, receipt)
			written = written || receipt.Attempted || receipt.Committed
			if err != nil {
				return result, err
			}
			view.Outcome = frontend.MemberSocialSucceeded
			view.Feedback = frontend.MemberSocialFeedback{Info: "OK", Text: "\u64cd\u4f5c\u6210\u529f"}
			view.Receipt = nativeRelationsReceipt(f, receipt, "", "")
		} else {
			token, err := f.token(path, "gomod", view.RecordID, view.FriendType)
			if err != nil {
				return result, err
			}
			view.RemarkForm = &frontend.MemberSocialRemarkForm{Remark: model.FriendUsername.String(), HiddenFields: f.fields(map[string]string{"action": "gomod", "id": view.RecordID, "page": view.OriginalPage, "friendtype": view.FriendType, "backurl": view.BackURL}, token)}
		}
	case frontend.MemberSocialDelete:
		operation := "godel"
		if f.action == "delall" || f.action == "godelall" {
			operation = "godelall"
		}
		if allowed {
			stage = "original friend delete"
			number, _ := strconv.ParseInt(view.FriendType, 10, 64)
			receipt, err = s.Storage.DeleteRelations(ctx, f.owner, false, id, number, operation == "godelall")
			receipts = append(receipts, receipt)
			written = written || receipt.Attempted || receipt.Committed
			if err != nil {
				return result, err
			}
			view.Outcome = frontend.MemberSocialSucceeded
			view.Feedback = frontend.MemberSocialFeedback{Info: "OK", Text: "\u64cd\u4f5c\u6210\u529f"}
			view.Receipt = nativeRelationsReceipt(f, receipt, "", "")
		} else if f.post && writeAction != "" {
			nativeRelationsInvalid(&view.MemberSocialBaseView, "\u64cd\u4f5c\u786e\u8ba4\u5df2\u5931\u6548\uff0c\u8bf7\u8fd4\u56de\u5217\u8868\u91cd\u65b0\u786e\u8ba4\u3002")
		} else {
			token, err := f.token(path, operation, view.RecordID, view.FriendType)
			if err != nil {
				return result, err
			}
			view.Outcome = frontend.MemberSocialConfirm
			view.Confirmation = &frontend.MemberSocialDeleteConfirmation{ActionURL: path, Operation: operation, HiddenFields: f.fields(map[string]string{"action": operation, "id": view.RecordID, "page": view.OriginalPage, "friendtype": view.FriendType, "backurl": view.BackURL}, token)}
		}
	default:
		return result, errors.New("unknown original member social page")
	}
	result.View = view
	return result, nil
}

func nativeSocialInfo(info string) string {
	switch info {
	case "NOTUSER":
		return "\u7528\u6237\u4e0d\u5b58\u5728"
	case "MAX":
		return "\u4eca\u5929\u6dfb\u52a0\u597d\u53cb\u5df2\u8d85\u8fc7\u9650\u5236"
	case "MY":
		return "\u4e0d\u80fd\u6dfb\u52a0\u81ea\u5df1"
	case "LOCK":
		return "\u60a8\u5df2\u88ab\u9501\u5b9a"
	case "HASEXIST":
		return "\u5df2\u7ecf\u5b58\u5728"
	case "OK":
		return "\u64cd\u4f5c\u6210\u529f"
	}
	return ""
}
