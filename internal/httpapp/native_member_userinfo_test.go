package httpapp

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Ordinary source-only tests. The callbacks attest sequencing, not live SQL.
type nativeUserInfoFlowStore struct {
	events    []string
	fail      string
	flag      legacy.Text
	completed int64
}

func (f *nativeUserInfoFlowStore) event(stage string) error {
	f.events = append(f.events, stage)
	if f.fail == stage {
		return errors.New("private fixture database failure")
	}
	return nil
}
func (f *nativeUserInfoFlowStore) command(stage string) (repository.NativeMemberUserInfoReceipt, error) {
	err := f.event(stage)
	return repository.NativeMemberUserInfoReceipt{Stage: stage, Attempted: true, Committed: err == nil, ReadBackVerified: err == nil, Affected: 1}, err
}
func (f *nativeUserInfoFlowStore) ReadSummary(context.Context, int64, int64, legacy.Text) (repository.NativeMemberUserInfoSummary, error) {
	return repository.NativeMemberUserInfoSummary{}, f.event("summary")
}
func (f *nativeUserInfoFlowStore) VisitZoneCount(context.Context, int64, int64) (int64, error) {
	return 0, f.event("visit-count")
}
func (f *nativeUserInfoFlowStore) SaveVisitZone(context.Context, int64, int64, int64, int64, legacy.Text, legacy.Text) (repository.NativeMemberUserInfoReceipt, error) {
	return f.command("visit-save")
}
func (f *nativeUserInfoFlowStore) TodayZoneCount(context.Context, int64) (int64, error) {
	return 2, f.event("today")
}
func (f *nativeUserInfoFlowStore) ReadZoneFlag(context.Context, int64, int64, legacy.Text) (legacy.Text, error) {
	return slices.Clone(f.flag), f.event("flag-read")
}
func (f *nativeUserInfoFlowStore) IncrementZone(context.Context, int64, int64) (repository.NativeMemberUserInfoReceipt, error) {
	return f.command("zone-increment")
}
func (f *nativeUserInfoFlowStore) WriteZoneFlag(context.Context, int64, int64, legacy.Text, legacy.Text) (repository.NativeMemberUserInfoReceipt, error) {
	return f.command("flag-write")
}
func (f *nativeUserInfoFlowStore) ReadClan(context.Context, int64) ([][2]legacy.Text, error) {
	return nil, f.event("clan")
}
func (f *nativeUserInfoFlowStore) ReadFriendRemark(context.Context, int64, int64, int64) (legacy.Text, error) {
	return legacy.Text{}, f.event("friend")
}
func (f *nativeUserInfoFlowStore) AdvanceAction4(context.Context, int64, int64) (repository.NativeMemberUserInfoReceipt, error) {
	return f.command("action4")
}
func (f *nativeUserInfoFlowStore) CompletedActionCount(context.Context, int64, int64) (int64, error) {
	return f.completed, f.event("completed")
}
func (f *nativeUserInfoFlowStore) RewardActions(context.Context, int64, int64, int64, int64) (repository.NativeMemberUserInfoReceipt, error) {
	return f.command("reward")
}
func (f *nativeUserInfoFlowStore) SaveActionBankLog(context.Context, int64, int64, legacy.Text, legacy.Text, legacy.Text, legacy.Text) (repository.NativeMemberUserInfoReceipt, error) {
	return f.command("bank")
}
func (f *nativeUserInfoFlowStore) ReadBackground(context.Context, int64, int64) (legacy.Text, error) {
	return legacy.TextFromString("/background/sysimg/1.jpg"), f.event("background")
}

type nativeUserInfoDisplayStore struct{}

func (nativeUserInfoDisplayStore) IsClassAdmin(context.Context, int64, legacy.Text) (bool, error) {
	return false, nil
}
func (nativeUserInfoDisplayStore) Mobile(context.Context, legacy.Text, legacy.Text) (legacy.Text, error) {
	return legacy.Text{}, nil
}

type nativeUserInfoPendingPresenter struct {
	store  *nativeUserInfoFlowStore
	called bool
}

func (p *nativeUserInfoPendingPresenter) PresentNativeMemberUserInfo(_ context.Context, in NativeMemberUserInfoPresentationInput) (*frontend.MemberUserInfoData, bool, error) {
	p.called = true
	if in.Viewer == nil || !in.Viewer.LatestProfileFieldsRead || in.Viewer.ActionState != "0" || in.TodayCount != 2 {
		return nil, false, errors.New("cached viewer presentation mismatch")
	}
	return nil, true, p.store.event("presentation")
}

func nativeUserInfoFlowService(t *testing.T) (NativeMemberUserInfoService, *nativeUserInfoFlowStore, *nativePageFixture, *nativeUserInfoPendingPresenter) {
	pages, fixture, sessions, _ := nativePageTestSource(t)
	pages.Settings = nativePageTestSettings(t, map[string]string{"KL_DelOnlineTime": "0", "KL_VisiteCount_Close": "0", "KL_VisiteCount_Detail": "0", "KL_CLOSE_LOG_INFO": "1"})
	fixture.profile.LatestProfileFieldsRead = true
	fixture.profile.ActionTime = fixture.envelope.clock
	fixture.profile.ActionState = "0"
	parts := strings.Split(fixture.envelope.site.Version, "|")
	parts[36], parts[37], parts[38] = "3", "5", "7"
	fixture.envelope.site.Version = strings.Join(parts, "|")
	store := &nativeUserInfoFlowStore{flag: legacy.Text{}, completed: 2}
	presenter := &nativeUserInfoPendingPresenter{store: store}
	visits := nativeVisitTestExecutor(t, func(_ NativeMemberVisitBinding, frame NativeMemberCountFrame) (NativeMemberVisitResult, error) {
		if frame.Title != nil {
			return NativeMemberVisitResult{}, errors.New("constructor title was invented")
		}
		if err := store.event("count"); err != nil {
			return NativeMemberVisitResult{}, err
		}
		return nativeVisitConfirmed("count"), nil
	}, func(NativeMemberVisitBinding, repository.NativeMemberOnlineVisitInput) (NativeMemberVisitResult, error) {
		if err := store.event("online"); err != nil {
			return NativeMemberVisitResult{}, err
		}
		return nativeVisitConfirmed("online"), nil
	})
	service := NativeMemberUserInfoService{Base: NativeMemberProfileViewService{Pages: pages, Sessions: sessions, Storage: nativeUserInfoDisplayStore{}, Now: func() time.Time { return fixture.envelope.clock }}, Store: store, Visits: visits, Presentation: presenter}
	return service, store, fixture, presenter
}

func TestNativeMemberUserInfoOrderedRealFlowEndsPendingNotFakeReady(t *testing.T) {
	service, store, fixture, presenter := nativeUserInfoFlowService(t)
	request, _ := nativePageRequest(t, frontend.MemberUserInfoPath, true, "&touserid=1001")
	request.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: strings.Repeat("c", 24)})
	result, err := service.LoadMemberUserInfoPage(context.Background(), request)
	if err != nil || result.View.Outcome != frontend.MemberUserInfoPending || result.Status != http.StatusServiceUnavailable || result.View.Data != nil || !presenter.called {
		t.Fatalf("full pending flow differs: %v %+v", err, result.View)
	}
	want := []string{"summary", "visit-count", "visit-save", "today", "flag-read", "zone-increment", "flag-write", "clan", "friend", "count", "online", "action4", "completed", "background", "presentation"}
	if !slices.Equal(store.events, want) || fixture.profileReads != 2 {
		t.Fatalf("source sequence/cache reload differs: %v reads=%d", store.events, fixture.profileReads)
	}
	if fixture.profile.ActionState != "0" {
		t.Fatal("cached viewer was mutated by effects")
	}
}

func TestNativeMemberUserInfoFailureRetainsCommittedPrefixWithoutRetry(t *testing.T) {
	service, store, _, presenter := nativeUserInfoFlowService(t)
	store.fail = "flag-write"
	request, _ := nativePageRequest(t, frontend.MemberUserInfoPath, true, "&touserid=1001")
	request.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: strings.Repeat("c", 24)})
	result, err := service.LoadMemberUserInfoPage(context.Background(), request)
	var operation *NativeMemberUserInfoOperationError
	if !errors.As(err, &operation) || !operation.RetryForbidden || operation.Stage != "original fcount flag update" || operation.CommonEffects == nil || len(operation.Receipts) != 3 || !operation.Receipts[0].Committed || !operation.Receipts[1].Committed || operation.Receipts[2].Committed || presenter.called || result.View.Data != nil {
		t.Fatalf("failed prefix escaped: %v", err)
	}
	if strings.Contains(err.Error(), "private") || !slices.Equal(store.events, []string{"summary", "visit-count", "visit-save", "today", "flag-read", "zone-increment", "flag-write"}) {
		t.Fatal("failure leaked internals or continued/retried")
	}
}

func TestNativeMemberUserInfoRewardTerminatesBeforeBackgroundAndPresentation(t *testing.T) {
	service, store, fixture, presenter := nativeUserInfoFlowService(t)
	store.completed = 3
	request, _ := nativePageRequest(t, frontend.MemberUserInfoPath, true, "&touserid=1001")
	request.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: strings.Repeat("c", 24)})
	result, err := service.LoadMemberUserInfoPage(context.Background(), request)
	if err != nil || result.View.Outcome != frontend.MemberUserInfoPending || result.View.RewardNotice != nil || presenter.called || fixture.profileReads != 2 {
		t.Fatalf("unsupported empty-backurl branch manufactured notice: %v", err)
	}
	if !slices.Equal(store.events[len(store.events)-3:], []string{"completed", "reward", "bank"}) {
		t.Fatal("reward did not terminate after bank", store.events)
	}
}

func TestNativeMemberUserInfoMissingDependenciesDoNotStartPage(t *testing.T) {
	service := NativeMemberUserInfoService{}
	request, _ := nativePageRequest(t, frontend.MemberUserInfoPath, true, "&touserid=1001")
	result, err := service.LoadMemberUserInfoPage(context.Background(), request)
	var operation *NativeMemberUserInfoOperationError
	if !errors.As(err, &operation) || operation.RetryForbidden || operation.CommonEffects != nil || len(operation.Receipts) != 0 || result.View.Data != nil {
		t.Fatal("missing dependencies invented effects or data")
	}
}

func TestNativeMemberUserInfoCountTitleLeftNormalizesOnlyAtCountDetail(t *testing.T) {
	if value := nativeMemberVisitLeft(nil, 50); value == nil || len(value) != 0 {
		t.Fatal("left(null) did not return non-null empty")
	}
	value := legacy.TextFromString(strings.Repeat("x", 51))
	got := nativeMemberVisitLeft(value, 50)
	if len(got) != 50 || len(value) != 51 {
		t.Fatal("left mutated or overran source")
	}
}
