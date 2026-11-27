package httpapp

import (
	"errors"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Native/core/static/subscription and local HTTP/SQLmock fixtures are SYNTHETIC.
// The association is returned by the real constructor and Load calls the real
// retained BasePage adapter. Neither fact qualifies the complete original Page.
func linkDesktopBaseLoadTargetIncrementFixture(t *testing.T) (*linkDesktopRequestAssociationIncrementFixture, *linkDesktopAddUserRequestAssociation, *linkDesktopAddUserBaseLoadTarget) {
	t.Helper()
	x := linkDesktopNewRequestAssociationIncrementFixture(t)
	var target *linkDesktopAddUserBaseLoadTarget
	subscribe := x.steps.SubscribeLoad
	x.steps.SubscribeLoad = func(core *linkDesktopControlRuntime) error {
		if err := subscribe(core); err != nil {
			return err
		}
		var err error
		target, err = newLinkDesktopAddUserBaseLoadTarget(core)
		if err != nil {
			return err
		}
		if x.derived != nil || x.sessionCalls != 0 {
			t.Fatal("forward Base Load target was created after derived/session binding")
		}
		if err := target.invoke(core, nil, nil); err == nil || target.started || target.completed || target.failed || target.failure != nil {
			t.Fatal("unbound constructor target executed or completed Base Load", err)
		}
		return nil
	}
	a, err := x.runtime.newLinkDesktopAddUserAssociatedHTTP(x.http.context, x.steps)
	if err != nil {
		t.Fatal(err)
	}
	if target == nil {
		a.close()
		t.Fatal("constructor did not create the forward Base Load target")
	}
	if err := target.bind(a); err != nil {
		a.close()
		t.Fatal(err)
	}
	t.Cleanup(func() { target.close(); a.close() })
	return x, a, target
}

func linkDesktopBaseLoadTargetIncrementNoPageEffects(t *testing.T, x *linkDesktopRequestAssociationIncrementFixture, a *linkDesktopAddUserRequestAssociation) {
	t.Helper()
	if x.http.context.Request.Form != nil || x.http.context.Request.PostForm != nil || x.core.Life.Loading.Node.Control.State != 4 || a.transport.state.WML != nil || a.transport.state.HTTPStart != nil || a.transport.state.SiteID != nil {
		t.Fatal("Base Load parsed a submit, ran the old lifecycle hook or copied the shadow backing")
	}
	x.checkSQL()
}

func linkDesktopBaseLoadTargetIncrementLeaseHeld(t *testing.T, entry *aspnetSessionEntry) {
	t.Helper()
	if entry.request.TryLock() {
		entry.request.Unlock()
		t.Fatal("Base Load target released the actual constructor request lease")
	}
}

func TestAddUserBaseLoadTargetIncrementActualDerivedLoad(t *testing.T) {
	x, a, b := linkDesktopBaseLoadTargetIncrementFixture(t)
	entry := linkDesktopRequestAssociationIncrementEntry(t, a)
	base, wml := a.base, a.base.WML
	if err := a.statics.WriteBookID(legacy.TextFromString("untouched-book")); err != nil {
		t.Fatal(err)
	}
	clock, nowCalls := x.runtime.Now, 0
	x.runtime.Now = func() time.Time { nowCalls++; return clock() }
	foreignSender := &linkDesktopControlRuntime{}
	if err := b.invoke(a.core, foreignSender, struct{}{}); err != nil {
		t.Fatal("original unused sender/args became the closed target", err)
	}
	if !b.started || !b.completed || b.failed || b.failure != nil || nowCalls != 3 {
		t.Fatalf("actual Base Load outcome differs: started=%v completed=%v failed=%v error=%v calls=%d", b.started, b.completed, b.failed, b.failure, nowCalls)
	}
	if a.base != base || a.state.BasePageState != base || base.WML != wml || base.Registration.String() != "1" || base.Version.String() != "3" || base.SiteID.String() != "1000" || base.HTTPStart.String() != "http://127.0.0.1:8080/" {
		t.Fatal("actual registration/HTTPStart did not mutate the original derived backing")
	}
	if wml.Ver.String() != "2" || wml.SiteID.String() != "1000" || wml.HTTPStart.String() != base.HTTPStart.String() || wml.ClassID.String() != "0" || wml.ParentID.String() != "0" || wml.SID.String() != "-0-0-0-0-0" {
		t.Fatal("actual Base Load did not reach its original WML property writes")
	}
	if site, ok := a.session.GetText("Cache:SiteId"); !ok || site.String() != "1000" {
		t.Fatal("actual Base Load did not use the retained session SiteId setter")
	}
	if book, err := a.statics.ReadBookID(); err != nil || book.String() != "untouched-book" || a.http.ended || len(a.http.buffer) != 0 || x.recorder.Body.Len() != 0 {
		t.Fatal("Base Load executed derived Page_Load, a business body or response completion", err)
	}
	linkDesktopBaseLoadTargetIncrementNoPageEffects(t, x, a)
	linkDesktopBaseLoadTargetIncrementLeaseHeld(t, entry)
	if err := b.invoke(a.core, nil, nil); err == nil || nowCalls != 3 {
		t.Fatal("a second target invocation retried the completed Load", err)
	}
	b.close()
	linkDesktopBaseLoadTargetIncrementLeaseHeld(t, entry)
	a.close()
	if !entry.request.TryLock() {
		t.Fatal("the constructor association did not release its own lease")
	}
	entry.request.Unlock()
}

func TestAddUserBaseLoadTargetIncrementEarlyForeignAndClosed(t *testing.T) {
	if value, err := newLinkDesktopAddUserBaseLoadTarget(nil); value != nil || err == nil {
		t.Fatal("nil constructor core was accepted")
	}
	for _, mode := range []string{"nil-target", "foreign-target", "unbound", "closed-target", "closed-association", "compatible-runtime", "compatible-transport"} {
		x, a, b := linkDesktopBaseLoadTargetIncrementFixture(t)
		entry := linkDesktopRequestAssociationIncrementEntry(t, a)
		if err := b.bind(a); err == nil {
			t.Fatal("a descriptor accepted a second association binding")
		}
		if err := b.bind(nil); err == nil {
			t.Fatal("nil association was accepted")
		}
		originalRuntime, originalTransport := a.runtime, a.transport
		target := a.core
		invoke := b
		switch mode {
		case "nil-target":
			target = nil
		case "foreign-target":
			target = &linkDesktopControlRuntime{}
		case "unbound":
			var err error
			invoke, err = newLinkDesktopAddUserBaseLoadTarget(a.core)
			if err != nil {
				t.Fatal(err)
			}
			defer invoke.close()
		case "closed-target":
			b.close()
			linkDesktopBaseLoadTargetIncrementLeaseHeld(t, entry)
		case "closed-association":
			a.close()
		case "compatible-runtime":
			copy := *a.runtime
			a.runtime = &copy
			if err := a.requireAssociated(); err != nil {
				t.Fatal("compatible replacement did not exercise the descriptor's independent runtime pin", err)
			}
		case "compatible-transport":
			copy := *a.transport
			a.transport = &copy
			if err := a.requireAssociated(); err != nil {
				t.Fatal("compatible replacement did not exercise the descriptor's independent transport pin", err)
			}
		}
		if err := invoke.invoke(target, a.core, nil); err == nil || invoke.started || invoke.completed || invoke.failed || invoke.failure != nil {
			t.Fatalf("pre-entry %s executed or completed Base Load: %v", mode, err)
		}
		if mode == "closed-association" {
			if !entry.request.TryLock() {
				t.Fatal("association close did not release the actual request lease")
			}
			entry.request.Unlock()
		} else {
			a.runtime, a.transport = originalRuntime, originalTransport
			linkDesktopBaseLoadTargetIncrementLeaseHeld(t, entry)
			linkDesktopBaseLoadTargetIncrementNoPageEffects(t, x, a)
			if a.base.HTTPStart.String() != "" || a.base.Version.String() != "" || x.recorder.Body.Len() != 0 {
				t.Fatal("rejected target invocation mutated original Base Load fields")
			}
		}
		x.checkSQL()
	}
}

func TestAddUserBaseLoadTargetIncrementTerminalEnd(t *testing.T) {
	x, a, b := linkDesktopBaseLoadTargetIncrementFixture(t)
	entry := linkDesktopRequestAssociationIncrementEntry(t, a)
	x.runtime.statics.CloseTip = legacy.TextFromString("SYNTHETIC terminal")
	x.runtime.Now = func() time.Time { t.Fatal("terminal CloseTip reached registration"); return time.Time{} }
	err := b.invoke(a.core, nil, nil)
	if err != ErrWAPHomepageResponseEnded || b.failure != err || !b.started || !b.failed || b.completed || !a.http.ended {
		t.Fatal("terminal End became successful Base Load", err)
	}
	want := "<html><title>\u6e29\u99a8\u63d0\u793a</title><body>SYNTHETIC terminal</body></html>"
	if x.recorder.Body.String() != want || x.recorder.Header().Get("Content-Type") != "text/html; charset=utf-8" || a.base.Registration.String() != "0" || a.base.Version.String() != "" || a.base.HTTPStart.String() != "" || a.base.WML.Ver != nil {
		t.Fatal("terminal End lost its original reached output or continued Load")
	}
	if _, ok := a.session.GetText("Cache:SiteId"); ok {
		t.Fatal("terminal CloseTip wrote SiteId")
	}
	if retry := b.invoke(a.core, nil, nil); retry == nil || x.recorder.Body.String() != want {
		t.Fatal("terminal target invocation retried Load or changed output", retry)
	}
	linkDesktopBaseLoadTargetIncrementLeaseHeld(t, entry)
	linkDesktopBaseLoadTargetIncrementNoPageEffects(t, x, a)
}

func TestAddUserBaseLoadTargetIncrementPendingSQLRetainsEffects(t *testing.T) {
	x, a, b := linkDesktopBaseLoadTargetIncrementFixture(t)
	entry := linkDesktopRequestAssociationIncrementEntry(t, a)
	x.runtime.statics.InOpen = legacy.TextFromString("0")
	clock, nowCalls := x.runtime.Now, 0
	x.runtime.Now = func() time.Time { nowCalls++; return clock() }
	err := b.invoke(a.core, nil, nil)
	if err != auth.ErrBasePagePending || b.failure != err || !b.started || !b.failed || b.completed || nowCalls != 3 {
		t.Fatal("real pending CheckSQL was bypassed or marked completed", err)
	}
	if a.base.Registration.String() != "1" || a.base.Version.String() != "3" || a.base.SiteID.String() != "1000" || a.base.HTTPStart.String() != "http://127.0.0.1:8080/" || a.base.WML.Ver != nil || a.base.WML.HTTPStart != nil {
		t.Fatal("pending CheckSQL rolled back early effects or continued WML writes")
	}
	if value, ok := a.session.GetText("Cache:SiteId"); !ok || value.String() != "1000" {
		t.Fatal("pending CheckSQL lost the earlier actual session mutation")
	}
	if retry := b.invoke(a.core, nil, nil); retry == nil || nowCalls != 3 || b.failure != err {
		t.Fatal("failed Base Load was retried or its original failure replaced", retry)
	}
	if a.http.ended || x.recorder.Body.Len() != 0 {
		t.Fatal("pending CheckSQL completed the response")
	}
	linkDesktopBaseLoadTargetIncrementLeaseHeld(t, entry)
	linkDesktopBaseLoadTargetIncrementNoPageEffects(t, x, a)
}

func TestAddUserBaseLoadTargetIncrementPanicNoRetry(t *testing.T) {
	x, a, b := linkDesktopBaseLoadTargetIncrementFixture(t)
	entry := linkDesktopRequestAssociationIncrementEntry(t, a)
	stop, nowCalls := errors.New("SYNTHETIC original Now panic"), 0
	x.runtime.Now = func() time.Time { nowCalls++; panic(stop) }
	var caught any
	func() {
		defer func() { caught = recover() }()
		_ = b.invoke(a.core, nil, nil)
	}()
	if caught != stop || !b.started || !b.failed || b.completed || b.failure != nil || nowCalls != 1 {
		t.Fatal("panic was swallowed, rewritten or treated as completed Load", caught)
	}
	if retry := b.invoke(a.core, nil, nil); retry == nil || nowCalls != 1 {
		t.Fatal("panicked Base Load was retried", retry)
	}
	if a.base.Registration.String() != "0" || a.base.Version.String() != "" || a.base.HTTPStart.String() != "" || a.http.ended || x.recorder.Body.Len() != 0 {
		t.Fatal("panic continued the original registration body or response")
	}
	linkDesktopBaseLoadTargetIncrementLeaseHeld(t, entry)
	linkDesktopBaseLoadTargetIncrementNoPageEffects(t, x, a)
}

func TestAddUserBaseLoadTargetIncrementChangedAssociationDuringLoad(t *testing.T) {
	for _, mode := range []string{"derived-backing", "compatible-runtime", "association-close", "descriptor-close", "owner-registry"} {
		x, a, b := linkDesktopBaseLoadTargetIncrementFixture(t)
		entry := linkDesktopRequestAssociationIncrementEntry(t, a)
		base, session, http, core := a.base, a.session, a.http, a.core
		owner, loading := a.owner, a.loading
		clock, nowCalls := x.runtime.Now, 0
		x.runtime.Now = func() time.Time {
			nowCalls++
			if nowCalls == 1 {
				switch mode {
				case "derived-backing":
					a.state.BasePageState = &auth.BasePageState{}
				case "compatible-runtime":
					copy := *a.runtime
					a.runtime = &copy
				case "association-close":
					a.close()
				case "descriptor-close":
					b.close()
				case "owner-registry":
					delete(owner.Nodes, loading)
				}
			}
			return clock()
		}
		err := b.invoke(core, nil, nil)
		if err == nil || b.failure != err || !b.started || !b.failed || b.completed || nowCalls != 3 {
			t.Fatalf("late %s replacement was accepted as completed Base Load: %v", mode, err)
		}
		if base.Registration.String() != "1" || base.Version.String() != "3" || base.SiteID.String() != "1000" || base.HTTPStart.String() != "http://127.0.0.1:8080/" || base.WML.Ver.String() != "2" || base.WML.SiteID.String() != "1000" {
			t.Fatal("late association rejection rolled back original retained Base Load effects")
		}
		if value, ok := session.GetText("Cache:SiteId"); !ok || value.String() != "1000" || http.ended || x.recorder.Body.Len() != 0 || x.http.context.Request.Form != nil || x.http.context.Request.PostForm != nil || core.Life.Loading.Node.Control.State != 4 {
			t.Fatal("late rejection lost session effects or executed Page/submit/response completion")
		}
		if retry := b.invoke(core, nil, nil); retry == nil || nowCalls != 3 || b.failure != err {
			t.Fatal("late failed Base Load retried or replaced its initial failure", retry)
		}
		if mode == "association-close" {
			if !entry.request.TryLock() {
				t.Fatal("actual association close did not release its lease")
			}
			entry.request.Unlock()
		} else {
			linkDesktopBaseLoadTargetIncrementLeaseHeld(t, entry)
		}
		x.checkSQL()
	}
}
