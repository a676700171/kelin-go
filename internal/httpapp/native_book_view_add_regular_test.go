package httpapp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type ordinaryPostTaskTestStore struct {
	events                          []string
	count                           int64
	fail, unconfirmed               string
	money, experience               int64
	moneyText, nickname, remark, ip string
}

func (s *ordinaryPostTaskTestStore) receipt(stage string) (repository.NativeMemberUserInfoReceipt, error) {
	s.events = append(s.events, stage)
	if s.fail == stage {
		return repository.NativeMemberUserInfoReceipt{Attempted: true}, errors.New("fixture independent prefix failed")
	}
	if s.unconfirmed == stage {
		return repository.NativeMemberUserInfoReceipt{Attempted: true, Committed: true}, nil
	}
	return repository.NativeMemberUserInfoReceipt{Stage: stage, Attempted: true, Committed: true, ReadBackVerified: true, Affected: 1, InsertID: 9}, nil
}
func (s *ordinaryPostTaskTestStore) PreflightBookViewAddTaskStore(context.Context) error {
	s.events = append(s.events, "preflight")
	if s.fail == "preflight" {
		return errors.New("preflight fixture")
	}
	return nil
}
func (s *ordinaryPostTaskTestStore) AdvanceBookViewAddAction1(context.Context, int64, int64) (repository.NativeMemberUserInfoReceipt, error) {
	return s.receipt("action1")
}
func (s *ordinaryPostTaskTestStore) CompletedActionCount(context.Context, int64, int64) (int64, error) {
	s.events = append(s.events, "count")
	if s.fail == "count" {
		return 0, errors.New("count fixture")
	}
	return s.count, nil
}
func (s *ordinaryPostTaskTestStore) RewardActions(_ context.Context, _, _, money, experience int64) (repository.NativeMemberUserInfoReceipt, error) {
	s.money, s.experience = money, experience
	return s.receipt("reward")
}
func (s *ordinaryPostTaskTestStore) SaveActionBankLog(_ context.Context, _, _ int64, money, nickname, remark, ip legacy.Text) (repository.NativeMemberUserInfoReceipt, error) {
	s.moneyText, s.nickname, s.remark, s.ip = money.String(), nickname.String(), remark.String(), ip.String()
	return s.receipt("banklog")
}
func ordinaryPostTaskTestPage() (NativeBookViewAddPage, repository.NativeBookViewAddActorExtras, time.Time) {
	now := time.Date(2026, 11, 18, 12, 0, 0, 0, legacy.Shanghai())
	parts := make([]string, 39)
	parts[36], parts[37], parts[38] = "2", "+07", "0003"
	page := NativeBookViewAddPage{Policy: auth.NativeBookViewAddPolicy{Site: &auth.SiteInfo{SiteID: 1000, UserID: 1000, Version: strings.Join(parts, "|"), SiteMoneyName: "actual coin"}, User: &auth.UserInfo{SiteID: 1000, UserID: 42, Nickname: "actual writer", LatestProfileFieldsRead: true}}, IP: "192.0.2.1"}
	extras := repository.NativeBookViewAddActorExtras{SiteID: 1000, UserID: 42, ActionTime: now, ActionState: "0"}
	return page, extras, now
}

func TestNativeOrdinaryPostTaskRunsOriginalActionCountRewardBankLogAndTerminal(t *testing.T) {
	page, extras, now := ordinaryPostTaskTestPage()
	store := &ordinaryPostTaskTestStore{count: 2}
	s := NativeBookViewAddTaskService{Store: store, Now: func() time.Time { return now }}
	if err := s.PreflightBookViewAddTask(context.Background(), page, extras); err != nil || !slices.Equal(store.events, []string{"preflight"}) {
		t.Fatal("preflight performed task mutation", err)
	}
	out, err := s.CompleteBookViewAddTask(context.Background(), page, extras, 1)
	if err != nil || !out.Returned || !out.Ended || !slices.Equal(store.events, []string{"preflight", "action1", "count", "reward", "banklog"}) {
		t.Fatal(out, err, store.events)
	}
	if store.money != 7 || store.experience != 3 || store.moneyText != "+07" || store.nickname != "actual writer" || store.ip != page.IP || !strings.HasPrefix(store.remark, "\u5b8c\u6210\u65f6\u95f4[") {
		t.Fatal("original reward/log source projection changed")
	}
	if !strings.Contains(out.Message, "actual coin:+07") || !strings.Contains(out.Message, "\u9001\u7ecf\u9a8c:0003") {
		t.Fatal("source reward spelling/terminal lost")
	}
}

func TestNativeOrdinaryPostTaskKeepsCachedOldDayAndCompletedStateBranches(t *testing.T) {
	page, extras, now := ordinaryPostTaskTestPage()
	for _, branch := range []string{"old-day", "state-one", "not-complete", "noncanonical-threshold"} {
		p, e := page, extras
		policySite := *page.Policy.Site
		p.Policy.Site = &policySite
		store := &ordinaryPostTaskTestStore{count: 1}
		switch branch {
		case "old-day":
			e.ActionTime = now.AddDate(0, 0, -1)
		case "state-one":
			e.ActionState = "1"
		case "noncanonical-threshold":
			parts := strings.Split(p.Policy.Site.Version, "|")
			parts[36] = "02"
			p.Policy.Site.Version = strings.Join(parts, "|")
			store.count = 2
		}
		out, err := (NativeBookViewAddTaskService{Store: store, Now: func() time.Time { return now }}).CompleteBookViewAddTask(context.Background(), p, e, 1)
		if err != nil || !out.Returned || out.Ended || out.Message != "" {
			t.Fatal(branch, out, err)
		}
		want := []string{"action1", "count"}
		if branch == "old-day" {
			want = nil
		}
		if branch == "state-one" {
			want = []string{"action1"}
		}
		if !slices.Equal(store.events, want) {
			t.Fatal(branch, store.events)
		}
	}
}

func TestNativeOrdinaryPostTaskUnconfirmedPrefixNeverProducesReceiptOrContinues(t *testing.T) {
	page, extras, now := ordinaryPostTaskTestPage()
	for _, stage := range []string{"action1", "count", "reward", "banklog"} {
		store := &ordinaryPostTaskTestStore{count: 2, fail: stage}
		out, err := (NativeBookViewAddTaskService{Store: store, Now: func() time.Time { return now }}).CompleteBookViewAddTask(context.Background(), page, extras, 1)
		if err == nil || out.Returned || out.Ended || out.Message != "" || store.events[len(store.events)-1] != stage {
			t.Fatal("failed independent task prefix became success", stage, out, err)
		}
		if stage != "count" {
			store = &ordinaryPostTaskTestStore{count: 2, unconfirmed: stage}
			out, err = (NativeBookViewAddTaskService{Store: store, Now: func() time.Time { return now }}).CompleteBookViewAddTask(context.Background(), page, extras, 1)
			if err == nil || out.Returned || store.events[len(store.events)-1] != stage {
				t.Fatal("unconfirmed task readback continued", stage)
			}
		}
	}
}

func TestNativeOrdinaryPostTaskRejectsOtherActionScopeAndMissingProvider(t *testing.T) {
	page, extras, now := ordinaryPostTaskTestPage()
	store := &ordinaryPostTaskTestStore{count: 2}
	s := NativeBookViewAddTaskService{Store: store, Now: func() time.Time { return now }}
	if out, err := s.CompleteBookViewAddTask(context.Background(), page, extras, 13); err == nil || out.Returned || len(store.events) != 0 {
		t.Fatal("ordinary post task activated another action")
	}
	extras.SiteID = 999
	if err := s.PreflightBookViewAddTask(context.Background(), page, extras); err == nil || len(store.events) != 0 {
		t.Fatal("foreign task scope preflighted")
	}
	if out, err := (NativeBookViewAddTaskService{}).CompleteBookViewAddTask(context.Background(), page, extras, 1); err == nil || out.Returned {
		t.Fatal("missing provider simulated completed task")
	}
}

type ordinaryPostEntryTestSource struct {
	target string
	err    error
}

func (s ordinaryPostEntryTestSource) ResolveNativeForumPostTarget(context.Context, frontend.PageContext, string) (string, error) {
	return s.target, s.err
}
func TestNativeOrdinaryPostEntryPreservesPendingAndOnlyActualHTMLTarget(t *testing.T) {
	page := frontend.PageContext{SiteID: "1000", ClassID: "12"}
	pending, err := nativeForumPostEntry(context.Background(), nil, page, "3")
	if err != nil || pending.Key != "post" || pending.URL != "" || pending.PendingReason == "" {
		t.Fatal("missing capability lost original entry")
	}
	pending, err = nativeForumPostEntry(context.Background(), ordinaryPostEntryTestSource{err: ErrNativeForumPublicPending}, page, "3")
	if err != nil || pending.URL != "" || pending.PendingReason == "" {
		t.Fatal("uninstalled target fell back")
	}
	link, err := nativeForumPostEntry(context.Background(), ordinaryPostEntryTestSource{target: frontend.BookViewAddPath + "?siteid=1000&classid=12&page=3"}, page, "3")
	if err != nil || link.Key != "post" || link.Label != pending.Label || link.URL == "" || link.PendingReason != "" {
		t.Fatal("actual entry changed label/context")
	}
	if _, err := nativeForumPostEntry(context.Background(), ordinaryPostEntryTestSource{target: "/bbs/book_view_add.aspx"}, page, "3"); err == nil {
		t.Fatal("legacy post URL accepted")
	}
}

func TestNativeOrdinaryPostDirectoryCreatesOriginalRelativeTreeInsideConfiguredSite(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "bbs", "upload")
	directory := NativeBookViewAddDirectory{Root: root, BaseRoot: base}
	now := time.Date(2026, 11, 18, 1, 0, 0, 0, legacy.Shanghai())
	if err := directory.Prepare(1000, now); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(root, "1000", "2026", "11", "18")); err != nil || !info.IsDir() {
		t.Fatal("original date directory missing", err)
	}
	if err := directory.Prepare(1000, now); err != nil {
		t.Fatal("existing original tree not reusable", err)
	}
}

func TestNativeOrdinaryPostDirectoryRejectsConfiguredRootEscapeBeforeCreation(t *testing.T) {
	base := t.TempDir()
	outside := filepath.Join(filepath.Dir(base), "ordinary-post-escape-fixture")
	err := (NativeBookViewAddDirectory{Root: outside, BaseRoot: base}).Prepare(1000, time.Date(2026, 11, 18, 1, 0, 0, 0, legacy.Shanghai()))
	if !errors.Is(err, auth.ErrNativeBookViewAddPending) {
		t.Fatal("root escaped configured public site", err)
	}
}
