package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type wapVisitUnreadBody struct{ reads int }

func (b *wapVisitUnreadBody) Read([]byte) (int, error) { b.reads++; return 0, io.EOF }
func (*wapVisitUnreadBody) Close() error               { return nil }

func TestWAPHomepageVisitCompositionIsLazyAndUsesLiveTransportAndModels(t *testing.T) {
	text := legacy.TextFromString
	f := runtimeWAPRender(t)
	f.WAPBLL = &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		t.Fatal("constructing Visit steps resolved a database")
		return nil, nil
	}}
	r := httptest.NewRequest("POST", "http://localhost/WapIndex.aspx?siteid=1000", nil)
	body := &wapVisitUnreadBody{}
	r.Body = body
	r.Header.Set("Referer", "http://localhost/old")
	h, _ := homepageHTTPForTest(r, WAPHomepageHTTPOptions{})
	reads := 0
	p := auth.WAPHomepageSteps{}.WithUserModelAccessors()
	p.Body.Clock = func() (time.Time, error) {
		reads++
		return time.Date(2026, 10, 31, 16, reads, 0, 0, time.UTC), nil
	}
	f.Now = func() time.Time { t.Fatal("flow clock replaced the request clock"); return time.Time{} }
	visit := f.homepageVisitSteps(context.Background(), p, h)
	if reads != 0 || body.reads != 0 || p.Page.Visit != nil {
		t.Fatal("Visit construction ran business work or enabled the route")
	}
	for _, want := range []string{"2026/11/1 0:01:00", "2026/11/1 0:02:00"} {
		now, err := visit.Now()
		formatted, formatErr := legacy.FormatCLRVisitGeneralDateZhCN(now)
		if err != nil || formatErr != nil || now.Kind != 2 || formatted.String() != want {
			t.Fatal("Visit lost independent Shanghai DateTime.Now reads", now, formatted, err, formatErr)
		}
	}
	request, err := visit.Request()
	if err != nil {
		t.Fatal(err)
	}
	variables, err := request.ServerVariables()
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Referer", "http://localhost/new")
	if got, err := variables.Get(text("HTTP_REFERER")); err != nil || got.String() != "http://localhost/new" || body.reads != 0 {
		t.Fatal("Visit copied a stale header or parsed Request.Form", got, err, body.reads)
	}
	model := auth.NewWAPUserModel()
	model.Username = legacy.Text{0xD800, 'w'}
	if got, err := visit.SiteText(model, "username"); err != nil || !slices.Equal(got, model.Username) {
		t.Fatal("Visit reduced the model or repaired raw UTF16", got, err)
	}
	model.LvlRegular = text("updated")
	if got, err := visit.SiteText(model, "lvlRegular"); err != nil || got.String() != "updated" {
		t.Fatal("Visit copied old site properties", got, err)
	}
	for _, model := range []any{nil, (*auth.WAPUserModel)(nil)} {
		if _, err := visit.SiteText(model, "username"); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("null model getter changed", err)
		}
	}
	if _, err := visit.SiteText(struct{}{}, "username"); !visit.IsPending(err) {
		t.Fatal("wrong site model was not explicit pending", err)
	}
	h.vars.Get = nil
	if _, err := variables.Get(text("HTTP_REFERER")); !visit.IsPending(err) {
		t.Fatal("late missing server-variable getter became empty referer", err)
	}
	h.request.ServerVariables = nil
	if _, err := request.ServerVariables(); !visit.IsPending(err) {
		t.Fatal("late missing server-variable collection became success", err)
	}
}

func TestWAPHomepageVisitCompositionMissingDependenciesRemainPending(t *testing.T) {
	text := legacy.TextFromString
	visit := (LegacyFlow{}).homepageVisitSteps(context.Background(), auth.WAPHomepageSteps{}, nil)
	if _, err := visit.Now(); !visit.IsPending(err) {
		t.Fatal("missing clock was silently replaced", err)
	}
	if _, err := visit.Config(text("InstanceName")); !visit.IsPending(err) {
		t.Fatal("missing settings became an empty instance", err)
	}
	if _, err := visit.SiteText(auth.NewWAPUserModel(), "username"); !visit.IsPending(err) {
		t.Fatal("absent site accessor became zero value", err)
	}
	if _, err := visit.NewCounter(text("anything")); !visit.IsPending(err) {
		t.Fatal("missing counter constructor became an object", err)
	}
	if _, err := visit.OS(text("xNT")); !visit.IsPending(err) {
		t.Fatal("absent culture caused ordinal OS search or swallowed pending", err)
	}
	if got, err := visit.OS(nil); err != nil || got == nil || len(got) != 0 {
		t.Fatal("null UA incorrectly reached missing culture", got, err)
	}
	if _, err := visit.Request(); !errors.Is(err, legacy.ErrCLRNullString) || visit.IsPending(err) {
		t.Fatal("null original Request became migration pending", err)
	}
	for _, err := range []error{legacy.ErrCLRNullString, legacy.ErrCLRFormat, &repository.WAPVcountVisitWriteOverflow{}, &repository.WAPVcountVisitWriteTruncation{}} {
		if visit.IsPending(err) {
			t.Fatal("original CLR business error escaped the original catch", err)
		}
	}
	gap := errors.New("controlled request clock failure")
	p := auth.WAPHomepageSteps{}
	p.Body.Clock = func() (time.Time, error) { return time.Time{}, gap }
	visit = (LegacyFlow{}).homepageVisitSteps(context.Background(), p, nil)
	if _, err := visit.Now(); err != gap {
		t.Fatal("request clock error changed", err)
	}
	for _, referer := range []string{"http://localhost/\u4e2d", "http://localhost/first"} {
		r := httptest.NewRequest("GET", "http://localhost/", nil)
		r.Header.Set("Referer", referer)
		if strings.HasSuffix(referer, "first") {
			r.Header.Add("Referer", "http://localhost/second")
		}
		h, _ := homepageHTTPForTest(r, WAPHomepageHTTPOptions{})
		visit = (LegacyFlow{}).homepageVisitSteps(context.Background(), p, h)
		request, _ := visit.Request()
		variables, _ := request.ServerVariables()
		if _, err := variables.Get(text("HTTP_REFERER")); !visit.IsPending(err) {
			t.Fatal("unproved header transport domain became business success", err)
		}
	}
}

func TestWAPHomepageVisitCultureFaultIsNotAnOriginalCaughtException(t *testing.T) {
	if wapHomepageVisitCultureIndexOf(nil) != nil {
		t.Fatal("absent culture was replaced with a callback")
	}
	for _, fault := range []error{legacy.ErrCLRNullString, auth.ErrWAPCultureValueNull, auth.ErrWAPCultureStartIndex} {
		index := wapHomepageVisitCultureIndexOf(func(legacy.Text, legacy.Text) (int, error) { return -1, fault })
		if got, err := index(nil, nil); got != -1 || err != fault || wapHomepageVisitPending(err) {
			t.Fatal("original culture exception identity changed", got, err)
		}
	}
	fault := errors.New("controlled internal NLS adapter failure")
	index := wapHomepageVisitCultureIndexOf(func(legacy.Text, legacy.Text) (int, error) { return -1, fault })
	if got, err := index(nil, nil); got != 0 || !wapHomepageVisitPending(err) || !errors.Is(err, fault) {
		t.Fatal("unproved internal adapter error entered the original catch", got, err)
	}
}

// Controlled BLL outcomes isolate composition/order. This does not prove native
// database writes; those need the separate saved-provider/native storage tests.
func TestWAPHomepageVisitComposedOnlineSequenceAndOriginalBrowseShortcut(t *testing.T) {
	text := legacy.TextFromString
	f := runtimeWAPRender(t)
	r := httptest.NewRequest("GET", "http://localhost/WapIndex.aspx?siteid=7", nil)
	h, _ := homepageHTTPForTest(r, WAPHomepageHTTPOptions{})
	p := auth.WAPHomepageSteps{}.WithUserModelAccessors()
	p.Body.Clock = func() (time.Time, error) { return time.Date(2026, 10, 31, 12, 0, 0, 0, legacy.Shanghai()), nil }
	visit := f.homepageVisitSteps(context.Background(), p, h)
	s := auth.NewWAPHomepageState()
	s.SiteID, s.UserID, s.ClassID, s.IP, s.Nickname, s.UA = text("7"), text("8"), text("9"), text("127.0.0.1"), text("nick"), text("xN\u00adT")
	s.BLL = &struct{}{}
	s.Site = &auth.WAPUserModel{LvlRegular: text("0|0|0|0|0|0|0|0|0|0|3")}
	var events, updates []string
	visit.IsOnline = func(receiver any, site, user, ip legacy.Text) (bool, error) {
		if receiver != s.BLL || site.String() != "7" || user.String() != "8" || ip.String() != "127.0.0.1" {
			t.Fatal("Visit lost live identity")
		}
		events = append(events, "online")
		return true, nil
	}
	visit.Elapsed = func(receiver any, site, user, ip, unit legacy.Text) (int64, error) {
		if receiver != s.BLL || unit.String() != "n" {
			t.Fatal("Visit elapsed receiver/unit changed")
		}
		events = append(events, "elapsed")
		return 2, nil
	}
	visit.UpdateSQL = func(receiver any, source legacy.Text) (int64, error) {
		if receiver != s.BLL {
			t.Fatal("Visit did not use current MainBll")
		}
		updates = append(updates, source.String())
		events = append(events, "update")
		return 1, nil
	}
	visit.Config = func(legacy.Text) (legacy.Text, error) { t.Fatal("online browse created a counter"); return nil, nil }
	if err := auth.RunWAPLiveVisit(s, text("\u6d4f\u89c8'"), visit); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"update fcount set userid=8,nickname='nick',classid=9,classname='\u6d4f\u89c8\u2019',ftime=getdate() where fip='127.0.0.1' and fuserid=7 and userid=8",
		"update [user] set lastLogintime=getdate(),LoginTimes=LoginTimes+120,expR=expR+6 where userid=8",
	}
	if !slices.Equal(updates, want) || !slices.Equal(events, []string{"online", "update", "elapsed", "update"}) {
		t.Fatal("original online order/quote replacement/time award/browse log shortcut changed", updates, events)
	}
}
