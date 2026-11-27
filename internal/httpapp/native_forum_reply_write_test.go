package httpapp

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type replyNextStore struct {
	log                             []string
	failed, unconfirmed             string
	model                           *auth.WAPBBSReplyModel
	messages                        []repository.NativeForumReplyMessage
	state                           repository.NativeForumReplyUserState
	target                          *repository.NativeForumDetailReply
	page                            repository.NativeForumReplyPage
	elapsed, daily, lock, completed int64
	today                           []bool
	mentions                        map[string][2]string
	reward                          auth.NativeForumReplyReward
}

func (f *replyNextStore) effect(stage string) (repository.NativeForumReplyReceipt, error) {
	f.log = append(f.log, stage)
	receipt := repository.NativeForumReplyReceipt{Stage: stage, Attempted: true, Confirmed: f.unconfirmed != stage, Rows: 1, Identity: 99}
	if f.failed == stage {
		return receipt, errors.New("injected unknown prefix")
	}
	return receipt, nil
}
func (f *replyNextStore) ReadReplyPost(context.Context, repository.NativeForumPostQuery) (*repository.NativeForumPostSnapshot, error) {
	f.log = append(f.log, "read-post")
	return nil, nil
}
func (f *replyNextStore) ReadReplyUserState(context.Context, int64, int64) (repository.NativeForumReplyUserState, error) {
	f.log = append(f.log, "read-user-state")
	return f.state, nil
}
func (f *replyNextStore) ReadReplyTarget(context.Context, repository.NativeForumReplyQuery, int64) (*repository.NativeForumDetailReply, error) {
	f.log = append(f.log, "target")
	return f.target, nil
}
func (f *replyNextStore) ReadReplyPage(context.Context, repository.NativeForumReplyQuery, int64, bool) (repository.NativeForumReplyPage, error) {
	f.log = append(f.log, "read-page")
	return f.page, nil
}
func (f *replyNextStore) ReplyElapsed(context.Context, int64, int64, string) (int64, error) {
	f.log = append(f.log, "elapsed")
	return f.elapsed, nil
}
func (f *replyNextStore) ReplyCountToday(context.Context, int64, int64) (int64, error) {
	f.log = append(f.log, "daily")
	return f.daily, nil
}
func (f *replyNextStore) HasReplyToday(context.Context, int64, int64, int64) (bool, error) {
	f.log = append(f.log, "today")
	if len(f.today) == 0 {
		return false, nil
	}
	value := f.today[0]
	f.today = f.today[1:]
	return value, nil
}
func (f *replyNextStore) ReplyLock(context.Context, int64, int64, int64) (int64, error) {
	f.log = append(f.log, "lock")
	return f.lock, nil
}
func (f *replyNextStore) ReplyMention(_ context.Context, _ int64, text string, _ bool) (string, string, error) {
	f.log = append(f.log, "mention:"+text)
	value := f.mentions[text]
	if value == [2]string{} {
		value = [2]string{"0", text}
	}
	return value[0], value[1], nil
}
func (f *replyNextStore) InsertReply(_ context.Context, model *auth.WAPBBSReplyModel) (repository.NativeForumReplyReceipt, error) {
	copy := *model
	f.model = &copy
	return f.effect("reply-insert")
}
func (f *replyNextStore) UpdateReplyPost(context.Context, int64, int64, int64, int64, *time.Time) (repository.NativeForumReplyReceipt, error) {
	return f.effect("post-counter")
}
func (f *replyNextStore) InsertReplyMessage(_ context.Context, value repository.NativeForumReplyMessage) (repository.NativeForumReplyReceipt, error) {
	f.messages = append(f.messages, value)
	return f.effect("notice")
}
func (f *replyNextStore) UpdateReplyUser(_ context.Context, site, user, money, expr, count int64) (repository.NativeForumReplyReceipt, error) {
	if site != 7 || user != 8 || count != 11 {
		return repository.NativeForumReplyReceipt{}, errors.New("wrong actor reward/count")
	}
	f.reward.MoneyDelta, f.reward.ExperienceDelta = money, expr
	return f.effect("member-reward-count")
}
func (f *replyNextStore) ReplyBankLog(context.Context, int64, int64, int64, string, string, string, string) (repository.NativeForumReplyReceipt, error) {
	return f.effect("bank-log")
}
func (f *replyNextStore) ReplyActionProgress(context.Context, int64, int64) (repository.NativeForumReplyReceipt, error) {
	return f.effect("reply-action-progress")
}
func (f *replyNextStore) ReplyCompletedActions(context.Context, int64, int64) (int64, error) {
	f.log = append(f.log, "action-count")
	return f.completed, nil
}
func (f *replyNextStore) ReplyActionReward(context.Context, int64, int64, int64, int64) (repository.NativeForumReplyReceipt, error) {
	return f.effect("reply-action-reward")
}
func (f *replyNextStore) ReplyStorageReady() bool { return true }

type replyNextIdentity struct {
	record auth.NativeMemberIdentityRecord
}

func (f replyNextIdentity) LoadNativeMemberIdentity(context.Context, int64, int64) (*auth.NativeMemberIdentityRecord, error) {
	copy := f.record
	return &copy, nil
}
func replyNextHTTPParts(values map[int]string) string {
	parts := make([]string, 70)
	for i, v := range values {
		parts[i] = v
	}
	return strings.Join(parts, "|")
}

func replyNextFixture(t *testing.T) (NativeForumReplyService, nativeReplyPage, *replyNextStore, *http.Request) {
	t.Helper()
	ctx := context.Background()
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, time.FixedZone("business", 8*3600))
	store, err := NewASPNETSessionStore(time.Hour, func() time.Time { return now }, func() (string, error) { return strings.Repeat("a", 24), nil })
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	token, err := legacy.EncodeSIDPayload("x_7_8_x_rank")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := (auth.NativeMemberIdentityService{Store: replyNextIdentity{record: auth.NativeMemberIdentityRecord{SiteID: 7, UserID: 8, Password: legacy.TextFromString("pw"), ManagerLevel: legacy.TextFromString("02"), SIDTimeOut: legacy.TextFromString("rank")}}}).Verify(ctx, 7, legacy.TextFromString(token))
	if err != nil || identity.Member == nil {
		t.Fatal(identity, err)
	}
	settingsMap := map[string]*string{}
	for key, value := range map[string]string{"KL_BBSRE_Anonymous_Open": "1", "KL_CheckIPTime": "0", "KL_CheckBBSreCount": "0", "KL_OpenCache": "0"} {
		copy := value
		settingsMap[key] = &copy
	}
	settings, err := legacy.NewAppSettings(settingsMap)
	if err != nil {
		t.Fatal(err)
	}
	application := &auth.WAPApplicationState{}
	backend := &replyNextStore{lock: -1, state: repository.NativeForumReplyUserState{SiteID: 7, UserID: 8, ReplyCount: 10, ActionTime: now.AddDate(0, 0, -1), ActionState: "0"}}
	service := NativeForumReplyService{Public: NativeForumPublicService{Pages: NativeMemberPages{Settings: settings, Application: application, Matching: auth.WAPCultureSteps{IndexOf: func(source, value legacy.Text) (int, error) {
		return strings.Index(source.String(), value.String()), nil
	}}}}, Storage: backend, Cache: NewNativeForumReplyCache(application), Now: func() (time.Time, error) { return now, nil }, Random: func() (*legacy.FrameworkRandom, error) { return legacy.NewFrameworkRandom(42), nil }}
	site := &auth.SiteInfo{SiteID: 7, Version: replyNextHTTPParts(nil), MoneyRegular: "0|2", LvlRegular: "0|3", SiteMoneyName: "gold", MaxPerPageDefault: 10}
	column := &auth.ClassInfo{UserID: 7, ClassID: 9, TypePath: "bbs/index.html", SmallImg: replyNextHTTPParts(nil), BBSFace: "a_a.gif", BBSType: "_", Name: "bbs"}
	back, err := (NativeForumReturnContext{SiteID: 7, ClassID: 9, Page: 3, Action: "class"}).URL()
	if err != nil {
		t.Fatal(err)
	}
	p := nativeReplyPage{session: session, page: nativeMemberResolvedPage{envelope: NativeMemberRequestEnvelope{Site: site, Identity: identity, RequestTime: now}, class: column, user: &auth.UserInfo{SiteID: 7, UserID: 8, ManagerLevel: "02", Money: 100, RegTime: now.AddDate(-1, 0, 0)}, nickname: legacy.TextFromString("actor"), context: frontend.PageContext{SiteID: "7", ClassID: "9", SID: token, Lang: "0"}, ip: "127.0.0.1"}, query: repository.NativeForumReplyQuery{SiteID: 7, ClassID: 9, PostID: 10, Page: 1, Size: 10}, post: repository.NativeForumDetailPost{ID: 10, SiteID: 7, ClassID: 9, AuthorID: sql.NullString{String: "12", Valid: true}, Title: sql.NullString{String: "topic", Valid: true}, Replies: sql.NullInt64{Int64: 1, Valid: true}}, backURL: back, detailURL: "/bbs/view.html?siteid=7&classid=9&id=10&lpage=3&return=" + url.QueryEscape(back), replyText: "0", replyIDText: "0", toUserText: "0", progress: &NativeForumReplyError{Stage: "test-admitted-writer"}}
	p.policy, err = auth.NativeForumReplyPolicyFrom(*site, *column, "8", "02")
	if err != nil {
		t.Fatal(err)
	}
	csrf, err := nativeReplyToken(p, true)
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{"action": {"add"}, "siteid": {"7"}, "classid": {"9"}, "id": {"10"}, "lpage": {"3"}, "sid": {token}, "csrf": {csrf}, "content": {"fresh reply"}}
	r := httptest.NewRequest(http.MethodPost, "http://localhost:8080/bbs/book_re.html", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	p.values, err = legacy.ParseRequestValues("", []byte(form.Encode()), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	return service, p, backend, r
}

func replyNextFormSet(t *testing.T, p *nativeReplyPage, key, value string) {
	t.Helper()
	values := url.Values{}
	for _, part := range p.values.Form {
		if part.Name != nil {
			values.Add(part.Name.String(), part.Value.String())
		}
	}
	values.Set(key, value)
	parsed, err := legacy.ParseRequestValues("", []byte(values.Encode()), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	p.values = parsed
}

func TestReplyNextWriterActualOrderAndRewards(t *testing.T) {
	s, p, f, r := replyNextFixture(t)
	result, err := s.write(context.Background(), r, &p)
	if err != nil || result.Code != "OK" || !result.TailReached || result.Identity != 99 {
		t.Fatal(result, err)
	}
	if !reflect.DeepEqual(f.log, []string{"lock", "read-user-state", "reply-insert", "post-counter", "member-reward-count", "bank-log"}) {
		t.Fatal(f.log)
	}
	if f.model == nil || f.model.UserID != 8 || f.model.BookID != 10 || f.model.ClassID != 9 || f.model.Content.String() != "fresh reply" || f.reward.MoneyDelta != 2 || f.reward.ExperienceDelta != 3 {
		t.Fatal(f.model, f.reward)
	}
	if content, _ := p.session.GetString("content"); content != "fresh reply" {
		t.Fatal(content)
	}
}
func TestReplyNextWriterRejectsCSRFBeforeAnyReplyEffect(t *testing.T) {
	s, p, f, r := replyNextFixture(t)
	replyNextFormSet(t, &p, "csrf", "wrong")
	_, err := s.write(context.Background(), r, &p)
	if err == nil || len(f.log) != 0 || p.progress.SessionContentWritten {
		t.Fatal(f.log, err)
	}
}
func TestReplyNextWriterUsesFormActionNeverGETAction(t *testing.T) {
	s, p, f, r := replyNextFixture(t)
	replyNextFormSet(t, &p, "action", "")
	p.values.Query = legacy.Values{{Name: legacy.TextFromString("action"), Value: legacy.TextFromString("add")}}
	_, err := s.write(context.Background(), r, &p)
	if err == nil || len(f.log) != 0 {
		t.Fatal(f.log, err)
	}
}
func TestReplyNextWriterOriginalTerminalBranchesDoNotReachTail(t *testing.T) {
	for _, branch := range []string{"closed", "review", "locked", "ended", "registration"} {
		t.Run(branch, func(t *testing.T) {
			s, p, f, r := replyNextFixture(t)
			switch branch {
			case "closed":
				p.policy.Closed = true
			case "review":
				p.post.Check.Int64 = 1
			case "locked":
				p.post.Lock.Int64 = 1
			case "ended":
				p.post.Lock.Int64 = 2
			case "registration":
				p.policy.RegistrationMinutes = 10
				p.page.user.RegTime = p.page.envelope.RequestTime
			}
			result, err := s.write(context.Background(), r, &p)
			if err != nil || result.TailReached || result.Code == "OK" || len(f.log) != 0 {
				t.Fatal(result, f.log, err)
			}
		})
	}
}
func TestReplyNextWriterContentPrecedesSQLValidation(t *testing.T) {
	s, p, f, r := replyNextFixture(t)
	p.policy.Minimum = 100
	result, err := s.write(context.Background(), r, &p)
	if err != nil || result.Code != "NULL" || !result.TailReached || len(f.log) != 0 || p.progress.SessionContentWritten {
		t.Fatal(result, f.log, err)
	}
}
func TestReplyNextWriterWaitingPrecedesDailyAndLock(t *testing.T) {
	s, p, f, r := replyNextFixture(t)
	seconds := "5"
	cap := "1"
	s.Public.Pages.Settings, _ = legacy.NewAppSettings(map[string]*string{"KL_CheckIPTime": &seconds, "KL_CheckBBSreCount": &cap})
	f.elapsed = 2
	result, err := s.write(context.Background(), r, &p)
	if err != nil || result.Code != "WAITING" || !reflect.DeepEqual(f.log, []string{"elapsed"}) {
		t.Fatal(result, f.log, err)
	}
}
func TestReplyNextWriterLockPrecedesSecretAndCharge(t *testing.T) {
	s, p, f, r := replyNextFixture(t)
	f.lock = 0
	p.policy.NeedSecret = true
	p.policy.Secret = "secret"
	p.policy.ChargeText = "-999"
	result, err := s.write(context.Background(), r, &p)
	if err != nil || result.Code != "LOCK" || !reflect.DeepEqual(f.log, []string{"lock"}) {
		t.Fatal(result, f.log, err)
	}
}
func TestReplyNextWriterSecretIsRawFormOnly(t *testing.T) {
	s, p, f, r := replyNextFixture(t)
	p.policy.NeedSecret = true
	p.policy.Secret = "<secret>"
	replyNextFormSet(t, &p, "secret", "<secret>")
	result, err := s.write(context.Background(), r, &p)
	if err != nil || result.Code != "OK" {
		t.Fatal(result, f.log, err)
	}
}
func TestReplyNextWriterFaceFieldNotPrepended(t *testing.T) {
	s, p, f, r := replyNextFixture(t)
	replyNextFormSet(t, &p, "face", "a.gif")
	result, err := s.write(context.Background(), r, &p)
	if err != nil || result.Code != "OK" || f.model.Content.String() != "fresh reply" {
		t.Fatal(result, f.model, err)
	}
}
func TestReplyNextWriterUnknownInsertPrefixIsNeverReplayable(t *testing.T) {
	s, p, f, r := replyNextFixture(t)
	f.failed = "reply-insert"
	_, err := s.write(context.Background(), r, &p)
	if err == nil || !p.progress.RetryForbidden || !p.progress.SessionContentWritten {
		t.Fatal(p.progress, err)
	}
	log := append([]string(nil), f.log...)
	_, err = s.write(context.Background(), r, &p)
	if err == nil || !reflect.DeepEqual(log, f.log) {
		t.Fatal("replayed partial prefix", f.log, err)
	}
}
func TestReplyNextWriterUnconfirmedCounterStopsAllLaterEffects(t *testing.T) {
	s, p, f, r := replyNextFixture(t)
	f.unconfirmed = "post-counter"
	_, err := s.write(context.Background(), r, &p)
	if err == nil || !reflect.DeepEqual(f.log, []string{"lock", "read-user-state", "reply-insert", "post-counter"}) {
		t.Fatal(f.log, err)
	}
}
func TestReplyNextWriterMentionsBeforeInsertAndOriginalNoticeLimit(t *testing.T) {
	s, p, f, r := replyNextFixture(t)
	p.post.ReplyShow.Int64 = 5
	f.mentions = map[string][2]string{}
	names := []string{}
	for i := 0; i < 8; i++ {
		name := "m" + strconv.Itoa(i)
		names = append(names, "@"+name)
		f.mentions[name] = [2]string{strconv.Itoa(20 + i), name}
	}
	replyNextFormSet(t, &p, "content", strings.Join(names, " "))
	result, err := s.write(context.Background(), r, &p)
	if err != nil || result.Code != "OK" || len(f.messages) != 6 {
		t.Fatal(result, f.messages, err)
	}
	insert := -1
	lastMention := -1
	for i, stage := range f.log {
		if stage == "reply-insert" {
			insert = i
		}
		if strings.HasPrefix(stage, "mention:") {
			lastMention = i
		}
	}
	if insert <= lastMention || f.log[2] != "today" {
		t.Fatal(f.log)
	}
}
func TestReplyNextWriterDirectedReplyRejectsReboundActor(t *testing.T) {
	s, p, f, r := replyNextFixture(t)
	p.floor = 2
	p.replyID = 3
	p.toUser = 4
	f.target = &repository.NativeForumDetailReply{ID: 3, SiteID: 7, PostID: 10, ClassID: sql.NullInt64{Int64: 9, Valid: true}, AuthorID: sql.NullInt64{Int64: 5, Valid: true}}
	token, err := nativeReplyToken(p, true)
	if err != nil {
		t.Fatal(err)
	}
	replyNextFormSet(t, &p, "csrf", token)
	_, err = s.write(context.Background(), r, &p)
	if err == nil || !p.progress.SessionContentWritten || f.model != nil {
		t.Fatal(f.log, err)
	}
}
func TestReplyNextWriterFirstNoticeTakesPriorityOverSendmsg(t *testing.T) {
	s, p, f, r := replyNextFixture(t)
	p.post.Replies.Int64 = 0
	replyNextFormSet(t, &p, "sendmsg", "1")
	result, err := s.write(context.Background(), r, &p)
	if err != nil || result.Code != "OK" || len(f.messages) != 1 || !strings.Contains(f.messages[0].Title, "\u7b2c\u4e00\u4e2a") {
		t.Fatal(result, f.messages, err)
	}
}
func TestReplyNextWriterLateRewardParseKeepsInsertedPrefix(t *testing.T) {
	s, p, f, r := replyNextFixture(t)
	p.page.class.SmallImg = replyNextHTTPParts(map[int]string{36: "1--2,0"})
	_, err := s.write(context.Background(), r, &p)
	if err == nil || !reflect.DeepEqual(f.log, []string{"lock", "read-user-state", "reply-insert", "post-counter"}) {
		t.Fatal(f.log, err)
	}
}
func TestReplyNextActionTextThresholdDoesNotTreatZeroPaddedAsCount(t *testing.T) {
	s, p, f, _ := replyNextFixture(t)
	f.state.ActionTime = p.page.envelope.RequestTime
	f.completed = 1
	p.page.envelope.Site.Version = replyNextHTTPParts(map[int]string{36: "01", 37: "3", 38: "4"})
	_, complete, err := s.action(context.Background(), &p, f.state)
	if err != nil || complete || !reflect.DeepEqual(f.log, []string{"reply-action-progress", "action-count"}) {
		t.Fatal(complete, f.log, err)
	}
}
func TestReplyNextActionRewardAndBankLogTerminateOriginalTail(t *testing.T) {
	s, p, f, r := replyNextFixture(t)
	f.state.ActionTime = p.page.envelope.RequestTime
	f.completed = 1
	p.page.envelope.Site.Version = replyNextHTTPParts(map[int]string{36: "1", 37: "3", 38: "4"})
	result, err := s.write(context.Background(), r, &p)
	if err != nil || !result.TaskCompleted || result.TailReached {
		t.Fatal(result, f.log, err)
	}
	if !reflect.DeepEqual(f.log[len(f.log)-4:], []string{"reply-action-progress", "action-count", "reply-action-reward", "bank-log"}) {
		t.Fatal(f.log)
	}
}
