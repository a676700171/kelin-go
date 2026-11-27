package httpapp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type NativeForumReplyWriteResult struct {
	Code, Message, ContinueURL string
	Reward                     auth.NativeForumReplyReward
	Identity                   int64
	RefreshSeconds             int
	TaskCompleted              bool
	TailReached                bool
	PasswordState              frontend.BookRepliesPasswordState
}

func (s NativeForumReplyService) clock() (time.Time, error) {
	if s.Now == nil {
		return time.Time{}, auth.ErrNativeForumReply
	}
	value, err := s.Now()
	if err != nil {
		return value, err
	}
	if value.Year() < 1 || value.Year() > 9999 {
		return value, auth.ErrNativeForumReply
	}
	return value, nil
}

func nativeReplyMessage(code string, p nativeReplyPage) string {
	switch code {
	case "NULL":
		return "\u56de\u590d\u5185\u5bb9\u6700\u5c11" + p.policy.MinimumText + "\u5b57\uff01"
	case "TITLEMAX":
		return "\u5185\u5bb9\u6700\u5927" + p.policy.MaximumText + "\u5b57\u3002"
	case "ERR_FORMAT":
		return "\u53d6\u5230\u975e\u6cd5\u503c:\u201c$$(\u201d\u8bf7\u66f4\u6362\u624b\u673a\u6d4f\u89c8\u5668\u6216\u91cd\u65b0\u7f16\u8f91\uff01"
	case "REPEAT":
		return "\u8bf7\u4e0d\u8981\u53d1\u91cd\u590d\u5185\u5bb9\uff01"
	case "WAITING":
		return "\u8bf7\u518d\u8fc7" + p.waitText + "\u79d2\u540e\u64cd\u4f5c\uff01"
	case "MAX":
		return "\u4eca\u5929\u4f60\u5df2\u8d85\u8fc7\u56de\u5e16\u9650\u5236\uff1a" + p.dailyText + " \u4e2a\u56de\u5e16\u4e86\uff0c\u8bf7\u660e\u5929\u518d\u6765\uff01"
	case "LOCK":
		return "\u62b1\u6b49\uff0c\u60a8\u5df2\u7ecf\u88ab\u52a0\u5165\u9ed1\u540d\u5355\uff0c\u8bf7\u6ce8\u610f\u53d1\u5e16\u89c4\u5219\uff01"
	case "ERROR_Secret":
		return "\u6697\u53f7\u9519\u8bef\uff0c\u5982\u679c\u5fd8\u8bb0\u8054\u7cfb\u7ad9\u957f\u7d22\u53d6\uff01"
	case "NOMONEY":
		money := int64(0)
		if p.page.user != nil {
			money = p.page.user.Money
		}
		return fmt.Sprintf("\u4f60\u5f53\u524d\u7684\u53ea\u6709:%d\u4e2a\uff0c\u53d1\u5e16\u9700\u8981\u6263\u6389\uff1a%s\u4e2a", money, p.policy.ChargeText)
	default:
		return code
	}
}

func nativeReplyMoneyName(p nativeReplyPage) (string, error) {
	name, err := auth.WAPSiteMoneyName(legacy.TextFromString(p.page.envelope.Site.SiteMoneyName), legacy.TextFromString(p.page.context.Lang))
	if err != nil {
		return "", err
	}
	return name.String(), nil
}

func (s NativeForumReplyService) password(ctx context.Context, p *nativeReplyPage, r *http.Request) (bool, string, error) {
	if !p.policy.NeedPassword {
		return true, "", nil
	}
	if p.page.user == nil {
		return false, "\u8bf7\u5148\u767b\u5f55\uff01", nil
	}
	submitted, err := p.read("needpassword")
	if err != nil {
		return false, "", err
	}
	identity := p.page.envelope.Identity.Member.PasswordIdentity()
	if identity == nil {
		return false, "", auth.ErrNativeForumReply
	}
	var cookie *auth.NativeMemberPasswordCookie
	if value, e := r.Cookie("GET" + identity.UserIDText.String()); e == nil {
		cookie = &auth.NativeMemberPasswordCookie{Name: value.Name, Value: legacy.TextFromString(value.Value)}
	} else if !errors.Is(e, http.ErrNoCookie) {
		return false, "", e
	}
	result, err := s.PasswordGate.Evaluate(auth.NativeMemberPasswordGateInput{Identity: identity, Submitted: submitted, Cookie: cookie})
	if err != nil {
		return false, "", err
	}
	if result.CookieWrite != nil {
		// This helper does not invent an fcount approval UPDATE. Only the actual
		// reached password submission can issue the original GET<userid> Cookie.
		header := (&http.Cookie{Name: result.CookieWrite.Name, Value: result.CookieWrite.Value.String(), Path: "/", Expires: result.CookieWrite.Expires}).String()
		if header == "" {
			return false, "", auth.ErrNativeForumReply
		}
		p.cookies = append(p.cookies, header)
	}
	switch result.Outcome {
	case auth.NativeMemberPasswordGranted, auth.NativeMemberPasswordBypassed:
		return true, "", nil
	case auth.NativeMemberPasswordLoginRequired:
		return false, "\u8bf7\u5148\u767b\u5f55\uff01", nil
	case auth.NativeMemberPasswordRequired:
		p.passwordState = frontend.BookRepliesPasswordRequired
		return false, "\u8bf7\u8f93\u5165\u60a8\u7684\u5bc6\u7801\uff1a", nil
	case auth.NativeMemberPasswordRejected:
		p.passwordState = frontend.BookRepliesPasswordRejected
		return false, "\u5bc6\u7801\u9519\u8bef\uff01", nil
	default:
		return false, "", auth.ErrNativeForumReply
	}
}

func (s NativeForumReplyService) mentions(ctx context.Context, p *nativeReplyPage, content string) (string, error) {
	matches := auth.NativeForumReplyMentionPattern.FindAllStringSubmatch(content, -1)
	actor := int64(0)
	if p.page.user != nil {
		actor = p.page.user.UserID
	}
	for index, match := range matches {
		name, err := p.page.filter.ToHtm(legacy.TextFromString(match[1]))
		if err != nil {
			return "", err
		}
		if len(name) > 16 {
			continue
		}
		numeric, err := legacy.CLRIsNumericZhCN(name)
		if err != nil {
			return "", err
		}
		id, nickname, err := s.Storage.ReplyMention(ctx, p.query.SiteID, name.String(), numeric)
		if err != nil {
			return "", err
		}
		if id == "" {
			id = "0"
		}
		if nickname == "" {
			nickname = id
		}
		target, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(id))
		if err != nil || target < 0 {
			return "", auth.ErrNativeForumReply
		}
		if target == 0 {
			return "", fmt.Errorf("%w: original zero-ID mention profile display seam is not installed", auth.ErrNativeForumReply)
		}
		if id != strconv.FormatInt(target, 10) {
			return "", fmt.Errorf("%w: original raw numeric mention profile display seam is not installed", auth.ErrNativeForumReply)
		}
		// Original replaces ALL current matches for EACH original match. The
		// original match enumeration still drives up-to-six early notices.
		replacement := "@[url=/bbs/userinfo.html?siteid=" + strconv.FormatInt(p.query.SiteID, 10) + "&touserid=" + id + "]" + nickname + "[/url]"
		content = auth.NativeForumReplyRegexReplace(auth.NativeForumReplyMentionPattern, content, replacement, -1)
		if index < 6 && target != 0 && actor != 0 {
			title, err := p.page.filter.ToHtm(legacy.TextFromString(p.page.nickname.String() + "\u56de\u590d\u5e16\u5b50@\u4f60"))
			if err != nil {
				return "", err
			}
			body, err := p.page.filter.ToHtm(legacy.TextFromString("[url=" + p.detailURL + "]\u70b9\u51fb\u67e5\u770b[/url]"))
			if err != nil {
				return "", err
			}
			receipt, err := s.Storage.InsertReplyMessage(ctx, repository.NativeForumReplyMessage{SiteID: p.query.SiteID, UserID: actor, ToUserID: target, Nickname: p.page.nickname.String(), Title: title.String(), Content: body.String()})
			if err := p.receipt(receipt, err); err != nil {
				return "", err
			}
		}
	}
	return content, nil
}

func (s NativeForumReplyService) notice(ctx context.Context, p *nativeReplyPage, title, content string, target int64) error {
	actor := int64(0)
	if p.page.user != nil {
		actor = p.page.user.UserID
	}
	receipt, err := s.Storage.InsertReplyMessage(ctx, repository.NativeForumReplyMessage{SiteID: p.query.SiteID, UserID: actor, ToUserID: target, Nickname: p.page.nickname.String(), Title: title, Content: content})
	return p.receipt(receipt, err)
}

func (s NativeForumReplyService) action(ctx context.Context, p *nativeReplyPage, state repository.NativeForumReplyUserState) (string, bool, error) {
	if p.page.user == nil {
		return "", false, nil
	}
	now, err := s.clock()
	if err != nil {
		return "", false, err
	}
	if state.SiteID != p.query.SiteID || state.UserID != p.page.user.UserID {
		return "", false, auth.ErrNativeForumReply
	}
	if state.ActionTime.Format("2006-01-02") != now.Format("2006-01-02") {
		return "", false, nil
	}
	receipt, err := s.Storage.ReplyActionProgress(ctx, p.query.SiteID, state.UserID)
	if err := p.receipt(receipt, err); err != nil {
		return "", false, err
	}
	if state.ActionState != "0" {
		return "", false, nil
	}
	count, err := s.Storage.ReplyCompletedActions(ctx, p.query.SiteID, state.UserID)
	if err != nil {
		return "", false, err
	}
	values := make([]string, 3)
	for i, slot := range []int{36, 37, 38} {
		values[i], err = auth.NativeForumReplyNumeric(auth.NativeForumReplyPart(p.page.envelope.Site.Version, slot), "0")
		if err != nil {
			return "", false, err
		}
	}
	// Original compares normalized NUMERIC TEXT, not parsed numeric equality;
	// "01" and "+1" must not complete a count whose ToString is "1".
	if values[0] == "0" || values[0] != strconv.FormatInt(count, 10) {
		return "", false, nil
	}
	money, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(values[1]))
	if err != nil {
		return "", false, err
	}
	expr, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(values[2]))
	if err != nil {
		return "", false, err
	}
	receipt, err = s.Storage.ReplyActionReward(ctx, p.query.SiteID, state.UserID, money, expr)
	if err := p.receipt(receipt, err); err != nil {
		return "", false, err
	}
	date, err := s.clock()
	if err != nil {
		return "", false, err
	}
	civil, err := legacy.CLRBusinessDateTime(date, 0)
	if err != nil {
		return "", false, err
	}
	dateText, err := legacy.FormatCLRVisitGeneralDateZhCN(civil)
	if err != nil {
		return "", false, err
	}
	receipt, err = s.Storage.ReplyBankLog(ctx, p.query.SiteID, state.UserID, money, p.page.nickname.String(), p.page.ip, "\u5b8c\u6210\u4efb\u52a1", "\u5b8c\u6210\u65f6\u95f4["+dateText.String()+"]")
	if err := p.receipt(receipt, err); err != nil {
		return "", false, err
	}
	moneyName, err := nativeReplyMoneyName(*p)
	if err != nil {
		return "", false, err
	}
	message := "\u606d\u559c\u60a8\u4eca\u5929\u5b8c\u6210" + values[0] + "\u4e2a\u4efb\u52a1\uff0c\u9001" + moneyName + ":" + values[1] + "\u4e2a\uff1b\u9001\u7ecf\u9a8c:" + values[2] + "\u4e2a\u3002"
	return message, true, nil
}

func (s NativeForumReplyService) write(ctx context.Context, r *http.Request, p *nativeReplyPage) (out NativeForumReplyWriteResult, err error) {
	if err := nativeReplyCheckToken(*p); err != nil {
		return out, err
	}
	if err := nativeReplyPasswordRestore(p); err != nil {
		return out, err
	}
	if action, e := nativeReplySingle(p.values.Form, "action"); e != nil || action.String() != "add" {
		return out, auth.ErrNativeForumReply
	}
	if p.floor < 0 {
		return out, fmt.Errorf("%w: signed quote floor display seam is not installed", auth.ErrNativeForumReply)
	}
	if p.floor != 0 && p.replyID != 0 && p.toUser == 0 {
		return out, fmt.Errorf("%w: anonymous directed quote profile display seam is not installed", auth.ErrNativeForumReply)
	}
	reject := func(code, message string) (NativeForumReplyWriteResult, error) {
		return NativeForumReplyWriteResult{Code: code, Message: message}, nil
	}
	p.progress.Stage = "latest reply add admission"
	if p.policy.Closed {
		return reject("CLOSED", "\u56de\u5e16\u529f\u80fd\u5df2\u5173\u95ed\uff01\u3010\u7248\u52a1\u3011\u2192\u3010\u66f4\u591a\u680f\u76ee\u5c5e\u6027\u3011\u4e2d\u8bbe\u7f6e\u3002")
	}
	if p.post.ID <= 0 {
		return reject("MISSING", "\u5df2\u5220\u9664\uff01\u6216\u4e0d\u5b58\u5728\uff01")
	}
	if p.post.Check.Int64 == 1 {
		return reject("REVIEW", "\u6b63\u5728\u5ba1\u6838\u4e2d\uff01")
	}
	if p.post.ClassID != p.query.ClassID {
		return reject("CLASS", "\u680f\u76eeID\u5bf9\u4e0d\u4e0a\uff01\u53ef\u80fd\u6ca1\u6709\u4f20classid\u503c\uff01")
	}
	if p.post.Lock.Int64 == 1 {
		return reject("LOCKED", "\u6b64\u5e16\u5df2\u9501\uff01")
	}
	if p.post.Lock.Int64 == 2 {
		return reject("ENDED", "\u6b64\u5e16\u5df2\u7ed3\uff01")
	}
	content, err := p.read("content")
	if err != nil {
		return out, err
	}
	// These requests are read in latest source but are not content prefixes or
	// arbitrary redirect targets. Native return comes from the bound list query.
	if _, err := p.read("backurl"); err != nil {
		return out, err
	}
	if _, err := p.read("face"); err != nil {
		return out, err
	}
	allowed, err := s.formAllowed(*p)
	if err != nil {
		return out, err
	}
	if !allowed {
		return reject("LOGIN", "\u8bf7\u5148\u767b\u5f55\uff01")
	}
	passwordOK, passwordMessage, err := s.password(ctx, p, r)
	if err != nil {
		return out, err
	}
	if !passwordOK {
		if p.passwordState != "" {
			if err := nativeReplyPasswordSave(*p, p.passwordState, passwordMessage); err != nil {
				return out, err
			}
			return NativeForumReplyWriteResult{Code: "PASSWORD", Message: passwordMessage, PasswordState: p.passwordState}, nil
		}
		return reject("LOGIN", passwordMessage)
	}
	if nativeReplyPasswordFieldPresent(p.values.Form) {
		if err := nativeReplyPasswordClear(*p); err != nil {
			return out, err
		}
	}
	actor, role, money, idname := int64(0), "02", int64(0), ""
	registration := time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)
	if p.page.user != nil {
		actor, role, money, idname = p.page.user.UserID, p.page.user.ManagerLevel, p.page.user.Money, p.page.user.IDName
		registration = p.page.user.RegTime
	}
	if p.policy.RegistrationMinutes > 0 {
		now, err := s.clock()
		if err != nil {
			return out, err
		}
		civil, err := legacy.CLRBusinessDateTime(now, 0)
		if err != nil {
			return out, err
		}
		registered, err := legacy.CLRBusinessDateTime(registration, 0)
		if err != nil {
			return out, err
		}
		elapsed, err := legacy.WAPDateDiff(civil, registered, legacy.TextFromString("MM"))
		if err != nil {
			return out, err
		}
		if elapsed < p.policy.RegistrationMinutes {
			return reject("REGISTER_WAIT", fmt.Sprintf("\u8bf7\u518d\u8fc7:%d\u5206\u949f\u624d\u80fd\u56de\u5e16\uff01", p.policy.RegistrationMinutes-elapsed))
		}
	}
	previous, _ := p.session.GetText("content")
	code, err := auth.NativeForumReplyContentDecision(p.policy, content, previous, s.Public.Pages.Matching.IndexOf)
	if err != nil {
		return out, err
	}
	if code == "" {
		threshold, err := s.Public.Pages.setting("KL_CheckIPTime")
		if err != nil {
			return out, err
		}
		p.waitText = threshold.String()
		seconds, err := legacy.ParseCLRInt64ZhCN(threshold)
		if err != nil {
			return out, err
		}
		if seconds != 0 {
			elapsed, err := s.Storage.ReplyElapsed(ctx, p.query.SiteID, actor, p.page.ip)
			if err != nil {
				return out, err
			}
			if seconds > elapsed {
				code = "WAITING"
			}
		}
	}
	if code == "" {
		manager := legacy.ManagerContext{UserID: nativeForumDetailUserText(p.page), Role: role, ClassAdmin: p.page.class.Admin, Path: r.URL.Path}.ManagerAllowed(role)
		if !manager {
			capText, err := s.Public.Pages.setting("KL_CheckBBSreCount")
			if err != nil {
				return out, err
			}
			p.dailyText = capText.String()
			if capText.String() != "0" {
				cap, err := legacy.ParseCLRInt64ZhCN(capText)
				if err != nil {
					return out, err
				}
				count, err := s.Storage.ReplyCountToday(ctx, p.query.SiteID, actor)
				if err != nil {
					return out, err
				}
				if count >= cap {
					code = "MAX"
				}
			}
		}
	}
	if code == "" {
		locked, err := s.Storage.ReplyLock(ctx, p.query.SiteID, actor, p.query.ClassID)
		if err != nil {
			return out, err
		}
		if locked > -1 {
			code = "LOCK"
		}
	}
	if code == "" && p.policy.NeedSecret {
		secret, err := nativeReplySingle(p.values.Form, "secret")
		if err != nil {
			return out, err
		}
		if secret.String() != p.policy.Secret {
			code = "ERROR_Secret"
		}
	}
	if code == "" && strings.HasPrefix(p.policy.ChargeText, "-") {
		fee, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(p.policy.ChargeText))
		if err != nil {
			return out, err
		}
		if money+fee < 0 {
			code = "NOMONEY"
		}
	}
	if code != "" {
		return NativeForumReplyWriteResult{Code: code, Message: nativeReplyMessage(code, *p), TailReached: true}, nil
	}
	out.TailReached = true
	// This state is read before the first reply mutation; it cannot be inferred
	// from UserInfo, which does not map bbsReCount/actionTime/actionState.
	state, err := s.Storage.ReadReplyUserState(ctx, p.query.SiteID, actor)
	if err != nil {
		return out, err
	}
	key := nativeReplyTokenKey(*p)
	token, err := nativeReplyToken(*p, false)
	if err != nil || token == "" {
		return out, auth.ErrNativeForumReply
	}
	if !p.session.SetString(key+":pending", token) {
		return out, auth.ErrNativeForumReply
	}
	// Original prefix survives subsequent mention, INSERT, notice or reward errors.
	if !p.session.SetText("content", content) {
		return out, auth.ErrNativeForumReply
	}
	p.progress.SessionContentWritten = true
	p.progress.RetryForbidden = true
	transformed := auth.NativeForumReplyExpandFaces(content.String(), p.page.class.BBSFace)
	if p.floor != 0 && p.replyID != 0 {
		target, err := s.Storage.ReadReplyTarget(ctx, p.query, p.replyID)
		if err != nil {
			return out, err
		}
		if target == nil || target.AuthorID.Int64 != p.toUser {
			return out, auth.ErrNativeForumReply
		}
		transformed = auth.NativeForumReplyQuote(target.Content.String, target.Nickname.String, p.query.SiteID, target.AuthorID.Int64, p.floor) + transformed
	}
	allGift := int64(0)
	if p.post.ReplyShow.Int64 > 0 {
		seen, err := s.Storage.HasReplyToday(ctx, p.query.SiteID, actor, p.query.PostID)
		if err != nil {
			return out, err
		}
		if !seen {
			allGift = p.post.ReplyShow.Int64
		}
	}
	transformed, err = s.mentions(ctx, p, transformed)
	if err != nil {
		return out, err
	}
	transformed, err = auth.NativeForumReplyProtectShowHTML(transformed, func() error {
		if s.Random == nil {
			return auth.ErrNativeForumReply
		}
		random, err := s.Random()
		if err != nil {
			return err
		}
		if random == nil {
			return auth.ErrNativeForumReply
		}
		return nil
	})
	if err != nil {
		return out, err
	}
	date, err := s.clock()
	if err != nil {
		return out, err
	}
	civil, err := legacy.CLRBusinessDateTime(date, 0)
	if err != nil {
		return out, err
	}
	model := auth.NewWAPBBSReplyModel()
	model.DevID = legacy.TextFromString(p.page.context.SiteID)
	model.UserID = actor
	model.Nickname = p.page.nickname
	model.ClassID = p.query.ClassID
	model.BookID = p.query.PostID
	model.Content = legacy.TextFromString(transformed)
	model.ReDate = civil
	model.IsCheck = p.page.envelope.Site.IsCheck
	model.Reply = p.replyID
	gift, err := auth.NativeForumReplyGiftBeforeInsert(0, p.post.Gift.Int64, p.post.RemainingGift.Int64, p.post.Replies.Int64, p.post.FreeRule.String, func() (bool, error) { return s.Storage.HasReplyToday(ctx, p.query.SiteID, actor, p.query.PostID) })
	if err != nil {
		return out, err
	}
	gift.Total += allGift
	model.MyGetMoney = gift.ReplyGift
	receipt, err := s.Storage.InsertReply(ctx, model)
	if err := p.receipt(receipt, err); err != nil {
		return out, err
	}
	out.Identity = receipt.Identity
	var replyDate *time.Time
	if p.post.Down.Int64 != 2 && p.policy.Order != "1" && p.policy.Order != "2" {
		value, err := s.clock()
		if err != nil {
			return out, err
		}
		replyDate = &value
	}
	receipt, err = s.Storage.UpdateReplyPost(ctx, p.query.SiteID, p.query.ClassID, p.query.PostID, gift.Total, replyDate)
	if err := p.receipt(receipt, err); err != nil {
		return out, err
	}
	first := !p.policy.FirstNoticeDisabled && p.post.Replies.Int64 == 0
	sendmsg, err := p.read("sendmsg")
	if err != nil {
		return out, err
	}
	noticeContent := func() (string, error) {
		now, err := s.clock()
		if err != nil {
			return "", err
		}
		date, err := legacy.CLRBusinessDateTime(now, 0)
		if err != nil {
			return "", err
		}
		text, err := legacy.FormatCLRVisitGeneralDateZhCN(date)
		if err != nil {
			return "", err
		}
		left := content[:min(len(content), 200)]
		return "\u56de\u590d\u65f6\u95f4\uff1a" + text.String() + "<br/>\u56de\u590d\u5185\u5bb9\uff1a" + left.String() + " <br/><a href=\"" + p.detailURL + "\">\u5230\u5e16\u5b50\u4e2d\u67e5\u770b</a>", nil
	}
	if first || sendmsg.String() == "1" {
		target, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(p.post.AuthorID.String))
		if err != nil || target < 0 {
			return out, auth.ErrNativeForumReply
		}
		body, err := noticeContent()
		if err != nil {
			return out, err
		}
		title := p.page.nickname.String() + "\u56de\u590d\u4e86\u4f60\u7684\u5e16\u5b50"
		if first {
			title = p.page.nickname.String() + "\u7b2c\u4e00\u4e2a\u56de\u590d\u4e86\u4f60\u7684\u5e16\u5b50"
		}
		if err := s.notice(ctx, p, title, body, target); err != nil {
			return out, err
		}
	}
	sendmsg2, err := p.read("sendmsg2")
	if err != nil {
		return out, err
	}
	if sendmsg2.String() == "1" && p.toUserText != "" {
		body, err := noticeContent()
		if err != nil {
			return out, err
		}
		if err := s.notice(ctx, p, p.page.nickname.String()+"\u56de\u590d\u4e86\u4f60\u7684\u56de\u590d", body, p.toUser); err != nil {
			return out, err
		}
	}
	// Original late parse/cap order is retained. Malformed configuration can
	// therefore fail after INSERT/notices; do not precompute and reorder it.
	out.Reward, err = auth.NativeForumReplyRewardAfterNotices(*p.page.envelope.Site, *p.page.class, idname, gift.Total)
	if err != nil {
		return out, err
	}
	receipt, err = s.Storage.UpdateReplyUser(ctx, p.query.SiteID, actor, out.Reward.MoneyDelta, out.Reward.ExperienceDelta, state.ReplyCount+1)
	if err := p.receipt(receipt, err); err != nil {
		return out, err
	}
	p.post.Replies.Int64++
	if err := s.Cache.clear(s.Public.Pages.Application, nativeReplyCachePrefix(p.query.SiteID, p.query.PostID)); err != nil {
		return out, err
	}
	out.Code = "OK"
	receipt, err = s.Storage.ReplyBankLog(ctx, p.query.SiteID, actor, out.Reward.MoneyDelta, p.page.nickname.String(), p.page.ip, "\u8bba\u575b\u56de\u5e16", "\u56de\u590d\u5e16\u5b50["+strconv.FormatInt(p.query.PostID, 10)+"]")
	if err := p.receipt(receipt, err); err != nil {
		return out, err
	}
	message, taskCompleted, err := s.action(ctx, p, state)
	if err != nil {
		return out, err
	}
	out.TaskCompleted = taskCompleted
	if taskCompleted {
		out.TailReached = false
	}
	if taskCompleted {
		out.Message = message
		out.ContinueURL = ""
	} else {
		moneyName, err := nativeReplyMoneyName(*p)
		if err != nil {
			return out, err
		}
		lead := "\u56de\u590d\u6210\u529f\uff01 "
		if p.page.envelope.Site.IsCheck == 1 {
			lead += "\u5ba1\u6838\u540e\u663e\u793a\uff01 "
		}
		out.Message = lead + fmt.Sprintf("\u83b7\u5f97%s:%d,\u7ecf\u9a8c:%d", moneyName, out.Reward.TotalMoney, out.Reward.BaseExperience)
		if out.Reward.MoneyPercent != 0 {
			out.Message += fmt.Sprintf("\uff0c\u8eab\u4efd\u52a0\u6210:%d", out.Reward.MoneyPercent)
		}
		if out.Reward.ExperiencePercent != 0 {
			out.Message += fmt.Sprintf("\uff0c\u7ecf\u9a8c\u52a0\u6210:%d", out.Reward.ExperiencePercent)
		}
		out.Message += "\u3002"
		out.ContinueURL = nativeReplyReadURL(*p, nil)
		if auth.NativeForumReplyPart(p.page.class.SmallImg, 1) == "1" {
			out.ContinueURL = p.detailURL
		}
		out.RefreshSeconds = 4
	}
	if err := nativeReplyPasswordClear(*p); err != nil {
		return out, err
	}
	if !p.session.SetString(key, "") || !p.session.SetString(key+":pending", "") {
		return out, auth.ErrNativeForumReply
	}
	return out, nil
}

func (s NativeForumReplyService) SubmitBookRepliesPage(ctx context.Context, r *http.Request) (result frontend.BookRepliesResult, err error) {
	if r == nil || r.Method != http.MethodPost {
		return result, auth.ErrNativeForumReply
	}
	p, cleanup, err := s.prepare(ctx, r, frontend.BookRepliesPath)
	defer cleanup()
	defer func() {
		if err != nil {
			result = frontend.BookRepliesResult{}
			err = nativeReplyFail(p, err)
		}
	}()
	if err != nil {
		return result, err
	}
	if p.page.access == NativeMemberLoginDenied {
		return nativeReplyCommonDenied(p)
	}
	if err = s.identify(ctx, r, &p); err != nil {
		return result, err
	}
	written, err := s.write(ctx, r, &p)
	if err != nil {
		return result, err
	}
	if !written.TailReached {
		if written.TaskCompleted {
			return nativeReplySuccess(p, written)
		}
		if written.PasswordState != "" {
			return nativeReplyPasswordResult(p, written.PasswordState, written.Message)
		}
		return nativeReplyTerminal(p, written.Message)
	}
	if written.TailReached {
		if err = s.visit(ctx, r, &p, "\u56de\u590d\u4e86\u5e16\u5b50:<a href=\""+p.detailURL+"\">"+nativeMemberNoticeText(p.post.Title.String)+"</a>"); err != nil {
			return result, err
		}
	}
	result, err = s.render(ctx, r, &p, written.Message, written.Code != "OK")
	if err != nil {
		return result, err
	}
	if written.Code == "WAITING" {
		if err = s.visit(ctx, r, &p, "\u56de\u590d\u4e86\u5e16\u5b50\u3002"); err != nil {
			return result, err
		}
	}
	return nativeReplyApplyInfo(p, written, result)
}

func (s NativeForumReplyService) SubmitBookViewPage(ctx context.Context, r *http.Request) (result frontend.BookViewResult, err error) {
	if r == nil || r.URL == nil || r.Method != http.MethodPost || r.URL.Path != frontend.BookViewPath {
		return result, auth.ErrNativeForumReply
	}
	// V4 permits ordinary submitted success on POST only. A 303-to-GET would
	// commit a reply, then yield 503 instead of its original success page. The
	// original quick form must reach the native Book_Re POST target directly;
	// do not perform any common/Session/SQL prefix until that ABI is installed.
	return result, fmt.Errorf("%w: native original quick Book_Re POST presentation seam is not installed", auth.ErrNativeForumReply)
}

func nativeReplySuccess(p nativeReplyPage, written NativeForumReplyWriteResult) (frontend.BookRepliesResult, error) {
	if written.Code != "OK" || p.page.class == nil {
		return frontend.BookRepliesResult{}, auth.ErrNativeForumReply
	}
	kind := frontend.BookRepliesSubmitted
	if written.TaskCompleted {
		if written.RefreshSeconds != 0 || written.ContinueURL != "" {
			return frontend.BookRepliesResult{}, auth.ErrNativeForumReply
		}
		kind = frontend.BookRepliesActionReward
	} else if written.RefreshSeconds != 4 {
		return frontend.BookRepliesResult{}, auth.ErrNativeForumReply
	}
	view := frontend.BookRepliesView{PageContext: p.page.context, Outcome: frontend.BookViewReady, PostID: strconv.FormatInt(p.query.PostID, 10), PostTitle: nativeMemberNoticeText(p.post.Title.String), ClassName: p.page.class.Name, OriginalQueryURL: p.backURL, CustomLayout: p.page.layout, ListPresentation: frontend.BookRepliesListHidden, Success: &frontend.BookRepliesSuccess{Kind: kind, Message: written.Message, ContinueURL: written.ContinueURL, RefreshSeconds: written.RefreshSeconds}, ReturnLinks: []frontend.BookListLink{{Key: "topic", Label: "\u8fd4\u56de\u4e3b\u9898", URL: p.detailURL}, {Key: "list", Label: "\u8fd4\u56de\u5217\u8868", URL: p.backURL}}}
	if err := frontend.ValidateBookRepliesView(view); err != nil {
		return frontend.BookRepliesResult{}, err
	}
	return frontend.BookRepliesResult{Status: http.StatusOK, View: view, SetCookies: p.cookies}, nil
}

func nativeReplyApplyInfo(p nativeReplyPage, written NativeForumReplyWriteResult, result frontend.BookRepliesResult) (frontend.BookRepliesResult, error) {
	if result.View.Outcome != frontend.BookViewReady || written.Code == "" || written.TaskCompleted {
		return frontend.BookRepliesResult{}, auth.ErrNativeForumReply
	}
	result.View.ListPresentation = frontend.BookRepliesListHidden
	if auth.NativeForumReplyPart(p.page.class.SmallImg, 47) == "1" {
		result.View.ListPresentation = frontend.BookRepliesListShown
	} else {
		result.View.ReplyForm = nil
		result.View.ReplyPendingReason = ""
	}
	if written.Code == "OK" {
		if written.RefreshSeconds != 4 {
			return frontend.BookRepliesResult{}, auth.ErrNativeForumReply
		}
		result.View.Message = ""
		result.View.Success = &frontend.BookRepliesSuccess{Kind: frontend.BookRepliesSubmitted, Message: written.Message, ContinueURL: written.ContinueURL, RefreshSeconds: written.RefreshSeconds}
	} else {
		result.View.Message = written.Message
		result.View.Success = nil
	}
	if err := frontend.ValidateBookRepliesView(result.View); err != nil {
		return frontend.BookRepliesResult{}, err
	}
	return result, nil
}
