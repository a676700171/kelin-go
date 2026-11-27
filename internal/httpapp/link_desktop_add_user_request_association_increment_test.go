package httpapp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Core allocation, native constructor/subscription/static callbacks and local
// HTTP/SQLmock fixtures are SYNTHETIC. The association itself must come from the
// actual new constructor wrapper, not a hand-filled successful association.
// These tests do not qualify original CLR construction or Page/HTTP acceptance.
type linkDesktopRequestAssociationIncrementFixture struct {
	runtime         *LegacySiteRuntime
	http            *WAPHomepageHTTP
	recorder        *httptest.ResponseRecorder
	core            *linkDesktopControlRuntime
	steps           linkDesktopAddUserOrderedHTTPConstructorSteps
	prepared        *linkDesktopAddUserOrderedConstruction
	derived         *auth.LinkDesktopAddUserPageState
	trace           []string
	connectionCalls int
	coreCalls       int
	subscribeCalls  int
	prepareCalls    int
	sessionCalls    int
	checkSQL        func()
}

func linkDesktopNewRequestAssociationIncrementFixture(t *testing.T) *linkDesktopRequestAssociationIncrementFixture {
	t.Helper()
	f, mock := basePageRuntimeFixture(t)
	_, _, core := linkDesktopSharedFieldsFirstFixture(t)
	core.Life.Loading.Node.Control.State = 4
	core.Life.OnLoad = func() error {
		t.Fatal("constructor association executed a lifecycle Load hook")
		return nil
	}
	h, recorder := homepageHTTPForTest(httptest.NewRequest(http.MethodPost,
		"http://127.0.0.1:8080/link/addUser.aspx?classid=83&bookid=4",
		strings.NewReader("bt_ok=save&txtTitle=changed")), WAPHomepageHTTPOptions{})
	h.context.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	x := &linkDesktopRequestAssociationIncrementFixture{runtime: f, http: h, recorder: recorder, core: core}
	x.checkSQL = func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal("constructor association unexpectedly issued a SQL command", err)
		}
	}
	resolve := f.WAPBLL.Resolve
	f.WAPBLL.Resolve = func(name legacy.Text) (*repository.WAPBLLConnection, error) {
		x.connectionCalls++
		x.trace = append(x.trace, "connection")
		return resolve(name)
	}
	sessions, err := NewASPNETSessionStore(20*time.Minute, time.Now, func() (string, error) {
		x.sessionCalls++
		x.trace = append(x.trace, "session")
		return strings.Repeat("a", 24), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	f.Sessions = sessions
	x.steps = linkDesktopAddUserOrderedHTTPConstructorSteps{
		PageConstructor: func() (*linkDesktopControlRuntime, error) {
			x.coreCalls++
			x.trace = append(x.trace, "core")
			return core, nil
		},
		SubscribeLoad: func(r *linkDesktopControlRuntime) error {
			if r != core {
				t.Fatal("Load subscription changed the constructor's core")
			}
			x.subscribeCalls++
			x.trace = append(x.trace, "subscribe")
			return nil
		},
		Prepare: func(s *auth.LinkDesktopAddUserPageState, r *linkDesktopControlRuntime) (*linkDesktopAddUserOrderedConstruction, error) {
			x.prepareCalls++
			x.trace = append(x.trace, "prepare")
			x.derived = s
			ordered, err := newLinkDesktopAddUserOrderedConstruction(s, r, linkDesktopAddUserOrderedConstructionSteps{
				SetTextProperty: func(receiver *linkDesktopControlRuntime, method string, value legacy.Text) error {
					if receiver != core || method != "TemplateControl.set_AppRelativeVirtualPath" || value.String() != "~/link/addUser.aspx" {
						t.Fatal("original generated constructor tail receiver/value changed")
					}
					if x.sessionCalls != 0 || recorder.Header().Get("Set-Cookie") != "" {
						t.Fatal("session acquisition preceded the original constructor tail")
					}
					x.trace = append(x.trace, "tail")
					return nil
				},
				Initialized: func() (bool, error) {
					x.trace = append(x.trace, "initialized")
					return true, nil
				},
				NewDelegate: func(string, *linkDesktopControlRuntime, string) (*linkDesktopAddUserOrderedDelegate, error) {
					t.Fatal("constructor association executed generated event construction")
					return nil, nil
				},
			})
			x.prepared = ordered
			return ordered, err
		},
	}
	return x
}

func linkDesktopRequestAssociationIncrementEntry(t *testing.T, a *linkDesktopAddUserRequestAssociation) *aspnetSessionEntry {
	t.Helper()
	store := a.session.store
	store.mu.Lock()
	entry := store.entries[a.session.ID()]
	store.mu.Unlock()
	if entry == nil {
		t.Fatal("actual acquired session entry is missing")
	}
	return entry
}

func TestAddUserRequestAssociationIncrementActualConstructorTuple(t *testing.T) {
	x := linkDesktopNewRequestAssociationIncrementFixture(t)
	if err := x.runtime.linkDesktopAddUser.WriteBookID(legacy.TextFromString("untouched-book")); err != nil {
		t.Fatal(err)
	}
	a, err := x.runtime.newLinkDesktopAddUserAssociatedHTTP(x.http.context, x.steps)
	if err != nil {
		t.Fatal(err)
	}
	defer a.close()
	if err := a.requireAssociated(); err != nil {
		t.Fatal(err)
	}
	if a.ordered != x.prepared || a.state != x.derived || a.core != x.core || a.base != x.derived.BasePageState || a.base == &a.transport.state || a.http != a.transport.http || a.session != a.transport.session || a.connection != a.transport.owner {
		t.Fatal("new factory replaced/copied the actual returned constructor tuple")
	}
	if x.connectionCalls != 1 || x.coreCalls != 1 || x.subscribeCalls != 1 || x.prepareCalls != 1 || x.sessionCalls != 1 || !slices.Equal(x.trace, []string{"connection", "core", "subscribe", "prepare", "tail", "initialized", "session"}) {
		t.Fatalf("constructor/subscription/tail/session order differs: trace=%v counts=%d/%d/%d/%d/%d", x.trace, x.connectionCalls, x.coreCalls, x.subscribeCalls, x.prepareCalls, x.sessionCalls)
	}
	if a.base.WML == nil || a.base.Connection.String() != "kelinkWAP_Check" || a.transport.state.WML != nil || a.transport.state.Connection != nil || a.base.SiteID.String() != "" || a.base.HTTPStart.String() != "" || a.core.Life.Loading.Node.Control.State != 4 {
		t.Fatal("constructor association copied the shadow state or executed Load")
	}
	if value, err := a.state.Statics.ReadBookID(); err != nil || value.String() != "untouched-book" {
		t.Fatalf("constructor association ran derived Page_Load/static mutation: %v %v", value, err)
	}
	if _, exists := a.session.GetText("Cache:SiteId"); exists || x.http.context.Request.Form != nil || x.http.context.Request.PostForm != nil || x.recorder.Body.Len() != 0 || a.http.ended || !strings.Contains(x.recorder.Header().Get("Set-Cookie"), "ASP.NET_SessionId="+strings.Repeat("a", 24)) {
		t.Fatal("association parsed/submitted/rendered instead of binding constructor and session")
	}
	entry := linkDesktopRequestAssociationIncrementEntry(t, a)
	if entry.request.TryLock() {
		entry.request.Unlock()
		t.Fatal("factory did not retain the actual constructor-acquired request lease")
	}
	x.checkSQL()
	a.close()
	for _, stage := range []string{"prepare", "tail"} {
		x := linkDesktopNewRequestAssociationIncrementFixture(t)
		prepare := x.steps.Prepare
		var original *auth.BasePageState
		x.steps.Prepare = func(s *auth.LinkDesktopAddUserPageState, r *linkDesktopControlRuntime) (*linkDesktopAddUserOrderedConstruction, error) {
			original = s.BasePageState
			ordered, err := prepare(s, r)
			if err != nil {
				return ordered, err
			}
			if stage == "prepare" {
				s.BasePageState = &auth.BasePageState{}
			} else {
				set := ordered.Steps.SetTextProperty
				ordered.Steps.SetTextProperty = func(receiver *linkDesktopControlRuntime, method string, value legacy.Text) error {
					if err := set(receiver, method, value); err != nil {
						return err
					}
					s.BasePageState = &auth.BasePageState{}
					return nil
				}
			}
			return ordered, nil
		}
		bad, err := x.runtime.newLinkDesktopAddUserAssociatedHTTP(x.http.context, x.steps)
		if bad != nil || err == nil || original == nil || original.WML == nil || x.derived.BasePageState == original {
			t.Fatalf("%s replacement was accepted as the original constructor backing: %v", stage, err)
		}
		if x.sessionCalls != 1 || x.core.Life.Loading.Node.Control.State != 4 || x.recorder.Body.Len() != 0 {
			t.Fatal("late association rejection changed original constructor/session effects or ran Load")
		}
		store := x.runtime.Sessions
		store.mu.Lock()
		rejectedEntry := store.entries[strings.Repeat("a", 24)]
		store.mu.Unlock()
		if rejectedEntry == nil || !rejectedEntry.request.TryLock() {
			t.Fatal("late backing rejection leaked its actual constructor-acquired session lease")
		}
		rejectedEntry.request.Unlock()
		x.checkSQL()
	}
}

func TestAddUserRequestAssociationIncrementConstructorFailureBeforeSession(t *testing.T) {
	for _, stage := range []string{"core", "subscribe", "prepare", "tail"} {
		x := linkDesktopNewRequestAssociationIncrementFixture(t)
		stop := errors.New("SYNTHETIC original constructor failure at " + stage)
		x.runtime.Sessions = nil
		switch stage {
		case "core":
			x.steps.PageConstructor = func() (*linkDesktopControlRuntime, error) { return nil, stop }
		case "subscribe":
			x.steps.SubscribeLoad = func(*linkDesktopControlRuntime) error { return stop }
		case "prepare":
			x.steps.Prepare = func(*auth.LinkDesktopAddUserPageState, *linkDesktopControlRuntime) (*linkDesktopAddUserOrderedConstruction, error) {
				return nil, stop
			}
		case "tail":
			prepare := x.steps.Prepare
			x.steps.Prepare = func(s *auth.LinkDesktopAddUserPageState, r *linkDesktopControlRuntime) (*linkDesktopAddUserOrderedConstruction, error) {
				ordered, err := prepare(s, r)
				if err == nil {
					ordered.Steps.SetTextProperty = func(*linkDesktopControlRuntime, string, legacy.Text) error { return stop }
				}
				return ordered, err
			}
		}
		a, err := x.runtime.newLinkDesktopAddUserAssociatedHTTP(x.http.context, x.steps)
		if a != nil || err != stop || x.sessionCalls != 0 || x.recorder.Header().Get("Set-Cookie") != "" || x.recorder.Body.Len() != 0 || x.http.context.Request.PostForm != nil || x.core.Life.Loading.Node.Control.State != 4 {
			t.Fatalf("failure %s changed error/acquired session/executed page: association=%v error=%v trace=%v", stage, a, err, x.trace)
		}
		x.checkSQL()
	}
	x := linkDesktopNewRequestAssociationIncrementFixture(t)
	x.steps.Prepare = nil
	if a, err := x.runtime.newLinkDesktopAddUserAssociatedHTTP(x.http.context, x.steps); a != nil || err == nil || x.connectionCalls != 0 || x.coreCalls != 0 || x.sessionCalls != 0 {
		t.Fatal("missing Prepare did not fail before constructor entry", a, err)
	}
	x.checkSQL()
}

func TestAddUserRequestAssociationIncrementReplacedBackingAndOwners(t *testing.T) {
	cases := []struct {
		name string
		edit func(*linkDesktopAddUserRequestAssociation) func()
	}{
		{"derived backing", func(a *linkDesktopAddUserRequestAssociation) func() {
			old := a.state.BasePageState
			a.state.BasePageState = &auth.BasePageState{}
			return func() { a.state.BasePageState = old }
		}},
		{"shadow backing", func(a *linkDesktopAddUserRequestAssociation) func() {
			old := a.base
			a.base, a.state.BasePageState = &a.transport.state, &a.transport.state
			return func() { a.base, a.state.BasePageState = old, old }
		}},
		{"HTTP", func(a *linkDesktopAddUserRequestAssociation) func() {
			old := a.transport.http
			a.transport.http = &WAPHomepageHTTP{}
			return func() { a.transport.http = old }
		}},
		{"session", func(a *linkDesktopAddUserRequestAssociation) func() {
			old := a.transport.session
			a.transport.session = &ASPNETSession{}
			return func() { a.transport.session = old }
		}},
		{"connection", func(a *linkDesktopAddUserRequestAssociation) func() {
			old := a.transport.owner
			a.transport.owner = &repository.WAPBLLConnection{}
			return func() { a.transport.owner = old }
		}},
		{"derived statics", func(a *linkDesktopAddUserRequestAssociation) func() {
			old := a.state.Statics
			a.state.Statics = auth.NewLinkDesktopAddUserStatics()
			return func() { a.state.Statics = old }
		}},
		{"runtime and derived statics", func(a *linkDesktopAddUserRequestAssociation) func() {
			old := a.statics
			replacement := auth.NewLinkDesktopAddUserStatics()
			a.state.Statics, a.runtime.linkDesktopAddUser = replacement, replacement
			return func() { a.state.Statics, a.runtime.linkDesktopAddUser = old, old }
		}},
		{"ordered state", func(a *linkDesktopAddUserRequestAssociation) func() {
			old := a.ordered.State
			a.ordered.State = &auth.LinkDesktopAddUserPageState{BasePageState: a.base}
			return func() { a.ordered.State = old }
		}},
		{"ordered core", func(a *linkDesktopAddUserRequestAssociation) func() {
			old := a.ordered.Page
			replacement := *old
			a.ordered.Page = &replacement
			return func() { a.ordered.Page = old }
		}},
		{"core owner", func(a *linkDesktopAddUserRequestAssociation) func() {
			old := a.core.Owner
			replacement := *old
			a.core.Owner = &replacement
			return func() { a.core.Owner = old }
		}},
		{"core lifecycle", func(a *linkDesktopAddUserRequestAssociation) func() {
			old := a.core.Life
			replacement := *old
			a.core.Life = &replacement
			return func() { a.core.Life = old }
		}},
		{"lifecycle owner", func(a *linkDesktopAddUserRequestAssociation) func() {
			old := a.life.Owner
			replacement := *old
			a.life.Owner = &replacement
			return func() { a.life.Owner = old }
		}},
		{"loading", func(a *linkDesktopAddUserRequestAssociation) func() {
			old := a.life.Loading
			replacement := *old
			a.life.Loading = &replacement
			return func() { a.life.Loading = old }
		}},
		{"tree owner", func(a *linkDesktopAddUserRequestAssociation) func() {
			old := a.loading.Owner
			replacement := *old
			a.loading.Owner = &replacement
			return func() { a.loading.Owner = old }
		}},
		{"node", func(a *linkDesktopAddUserRequestAssociation) func() {
			old := a.loading.Node
			replacement := *old
			a.loading.Node = &replacement
			return func() { a.loading.Node = old }
		}},
		{"control", func(a *linkDesktopAddUserRequestAssociation) func() {
			old := a.node.Control
			replacement := *old
			a.node.Control = &replacement
			return func() { a.node.Control = old }
		}},
		{"runtime registry", func(a *linkDesktopAddUserRequestAssociation) func() {
			old := a.owner.Nodes[a.loading]
			delete(a.owner.Nodes, a.loading)
			return func() { a.owner.Nodes[a.loading] = old }
		}},
		{"lifecycle registry", func(a *linkDesktopAddUserRequestAssociation) func() {
			old := a.lifeOwner.Nodes[a.loading]
			delete(a.lifeOwner.Nodes, a.loading)
			return func() { a.lifeOwner.Nodes[a.loading] = old }
		}},
		{"tree registry", func(a *linkDesktopAddUserRequestAssociation) func() {
			old := a.treeOwner.Nodes[a.node]
			delete(a.treeOwner.Nodes, a.node)
			return func() { a.treeOwner.Nodes[a.node] = old }
		}},
		{"subscription marker", func(a *linkDesktopAddUserRequestAssociation) func() {
			old := a.transport.loadHandler
			a.transport.loadHandler = false
			return func() { a.transport.loadHandler = old }
		}},
	}
	for _, tc := range cases {
		x := linkDesktopNewRequestAssociationIncrementFixture(t)
		a, err := x.runtime.newLinkDesktopAddUserAssociatedHTTP(x.http.context, x.steps)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(a.close)
		if err := a.requireAssociated(); err != nil {
			t.Fatal("factory association failed before the deliberate replacement", err)
		}
		restore := tc.edit(a)
		if err := a.requireAssociated(); err == nil {
			t.Fatalf("replacement of %s was accepted", tc.name)
		}
		restore()
		if err := a.requireAssociated(); err != nil {
			t.Fatalf("restore of %s did not restore actual constructor tuple: %v", tc.name, err)
		}
		a.close()
		x.checkSQL()
	}
}

func TestAddUserRequestAssociationIncrementCloseInvalidatesBeforeRelease(t *testing.T) {
	for _, panicOnRelease := range []bool{false, true} {
		x := linkDesktopNewRequestAssociationIncrementFixture(t)
		a, err := x.runtime.newLinkDesktopAddUserAssociatedHTTP(x.http.context, x.steps)
		if err != nil {
			t.Fatal(err)
		}
		entry := linkDesktopRequestAssociationIncrementEntry(t, a)
		originalRelease := a.release
		calls := 0
		stop := errors.New("SYNTHETIC lease release panic")
		// Instrument the genuine factory-returned lease, never replace it with
		// a no-op or use an arbitrary callback to claim the lease was acquired.
		a.release = func() {
			calls++
			if !a.closed || a.runtime != nil || a.transport != nil || a.ordered != nil || a.state != nil || a.base != nil || a.core != nil || a.owner != nil || a.life != nil || a.lifeOwner != nil || a.loading != nil || a.treeOwner != nil || a.node != nil || a.control != nil || a.statics != nil || a.connection != nil || a.http != nil || a.session != nil || a.release != nil {
				t.Error("release observed a still-live request association")
			}
			if err := a.requireAssociated(); err == nil {
				t.Error("release callback could reuse the invalidated association")
			}
			defer originalRelease()
			if panicOnRelease {
				panic(stop)
			}
		}
		var recovered any
		func() {
			defer func() { recovered = recover() }()
			a.close()
		}()
		if panicOnRelease && recovered != stop || !panicOnRelease && recovered != nil {
			t.Fatalf("original release panic changed/swallowed: %v", recovered)
		}
		a.close()
		if calls != 1 || a.requireAssociated() == nil {
			t.Fatalf("closed association re-used or released twice: calls=%d", calls)
		}
		if !entry.request.TryLock() {
			t.Fatal("close did not release the actual original request lock")
		}
		entry.request.Unlock()
		x.checkSQL()
	}
	var missing *linkDesktopAddUserRequestAssociation
	missing.close()
}
