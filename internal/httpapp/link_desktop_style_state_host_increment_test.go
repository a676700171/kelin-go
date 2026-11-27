package httpapp

import (
	"errors"
	"math"
	"testing"

	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

// Source-only bootstrap helpers build a registered same-Page tree. No previous
// Test/native execution or HTTP/SQL calls are made by these new Style vectors.
func linkDesktopStyleHostNewWeb(t *testing.T) *linkDesktopWebControlStateBinding {
	t.Helper()
	x := linkDesktopAddUserHostTestNew(t)
	b := x.Host.Dropdown.Web
	if err := bindLinkDesktopWebControlStyleHost(b); err != nil {
		t.Fatal(err)
	}
	return b
}

func linkDesktopStyleHostNewStyle(t *testing.T, b *linkDesktopWebControlStateBinding) *linkDesktopStyleStateHost {
	t.Helper()
	value, err := b.controlStyle()
	if err != nil {
		t.Fatal(err)
	}
	s, err := linkDesktopStyleExactReceiver(value)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func linkDesktopStyleHostNewWidth(t *testing.T, b *linkDesktopWebControlStateBinding, width int32) {
	t.Helper()
	unit, err := linkDesktopStylePixelUnit(width)
	if err != nil {
		t.Fatal(err)
	}
	if err := linkDesktopWebControlStyleHostSetWidth(b, unit); err != nil {
		t.Fatal(err)
	}
}

func TestLinkDesktopStyleHostNewSharedWidth(t *testing.T) {
	x := linkDesktopAddUserHostTestNew(t)
	for _, item := range []struct {
		control *linkDesktopControlRuntime
		width   int32
	}{{x.Bridge.Title, 185}, {x.Bridge.URL, 294}, {x.Save.Runtime, 70}} {
		b := &linkDesktopWebControlStateBinding{Runtime: item.control}
		if err := bindLinkDesktopWebControlStyleHost(b); err != nil {
			t.Fatal(err)
		}
		if created, err := b.controlStyleCreated(); err != nil || created {
			t.Fatal("Style was eagerly created", created, err)
		}
		got, err := render.ReadLinkDesktopWebControlStyleUnit(linkDesktopWebControlStyleHostReadonlySteps(b), "Width")
		if err != nil || got != (render.LinkDesktopStyleUnitValue{}) || b.ControlStyle != nil {
			t.Fatal("unset Width getter created Style or changed Empty", got, err)
		}
		linkDesktopStyleHostNewWidth(t, b, item.width)
		s := linkDesktopStyleHostNewStyle(t, b)
		c, err := b.control()
		if err != nil || s.Bag != c.Bag || s.Web != b || s.OwnStateBag || s.Marked || s.SetBits != 256 || s.MarkedBits != 0 || !s.FinalizationSuppressed {
			t.Fatal("declarative Width did not use the real shared Style fields", s, err)
		}
		got, err = render.ReadLinkDesktopWebControlStyleUnit(linkDesktopWebControlStyleHostReadonlySteps(b), "Width")
		if err != nil || got != (render.LinkDesktopStyleUnitValue{Type: 1, Value: float64(item.width)}) {
			t.Fatal("A Width getter did not read the real Unit box", got, err)
		}
		if err := b.track(); err != nil || !s.Marked || !s.Bag.Tracking {
			t.Fatal("shared tracking did not follow inherited Control", err)
		}
		if saved, err := b.save(); err != nil || saved != nil {
			t.Fatal("pretracking Width unexpectedly entered saved wire", saved, err)
		}
		if err := bindLinkDesktopWebControlStyleHost(b); err == nil {
			t.Fatal("duplicate Style host admitted")
		}
	}
}

func TestLinkDesktopStyleHostNewLazyLoadedBits(t *testing.T) {
	b := linkDesktopStyleHostNewWeb(t)
	if err := b.track(); err != nil {
		t.Fatal(err)
	}
	if err := b.load(&linkDesktopStatePair{}); err != nil || b.WebControlFlags&1 == 0 || b.ControlStyle != nil {
		t.Fatal("uncreated load did not retain deferred Style marker", b.WebControlFlags, err)
	}
	bag, err := b.viewState()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bag.add(legacy.TextFromString("_!SB"), int32(256)); err != nil {
		t.Fatal(err)
	}
	if _, err := bag.add(legacy.TextFromString("Width"), &linkDesktopStyleUnitBox{Value: render.LinkDesktopStyleUnitValue{Type: 1, Value: 211}}); err != nil {
		t.Fatal(err)
	}
	s := linkDesktopStyleHostNewStyle(t, b)
	if s.Bag != bag || !s.Marked || s.MarkedBits != 256 || s.SetBits != 256 || b.WebControlFlags&1 != 0 {
		t.Fatal("lazy create/store/track/clear/load order differs", s, b.WebControlFlags)
	}
	got, err := render.ReadLinkDesktopWebControlStyleUnit(linkDesktopWebControlStyleHostReadonlySteps(b), "Width")
	if err != nil || got != (render.LinkDesktopStyleUnitValue{Type: 1, Value: 211}) || linkDesktopStyleHostNewStyle(t, b) != s {
		t.Fatal("lazy Width getter replaced the same Style", got, err)
	}
	if _, err := bag.add(legacy.TextFromString("_!SB"), int32(128)); err != nil {
		t.Fatal(err)
	}
	if err := b.styleLoad(s, "ignored shared saved payload"); err != nil || s.SetBits != 384 || s.MarkedBits != 128 {
		t.Fatal("shared Load parsed payload or reset existing setBits", s, err)
	}
}

func TestLinkDesktopStyleHostNewOwnBag(t *testing.T) {
	s := newLinkDesktopOwnedStyleStateHost()
	if saved, err := s.save(); err != nil || saved != nil || s.Bag != nil {
		t.Fatal("empty own Style save allocated state", saved, err)
	}
	if err := s.track(); err != nil || s.Bag == nil || !s.Bag.Tracking || !s.Marked {
		t.Fatal("own Style tracking failed", err)
	}
	if err := s.setWidth(render.LinkDesktopStyleUnitValue{Type: 1, Value: 123}); err != nil {
		t.Fatal(err)
	}
	saved, err := s.save()
	list, ok := saved.(*linkDesktopStateList)
	if err != nil || !ok || len(list.Items) != 4 || s.SetBits != 256 || s.MarkedBits != 256 {
		t.Fatal("own Style did not save Unit and markedBits", saved, err)
	}
	n := newLinkDesktopOwnedStyleStateHost()
	if err := n.track(); err != nil {
		t.Fatal(err)
	}
	if err := n.load(saved); err != nil || n.SetBits != 256 || n.MarkedBits != 256 {
		t.Fatal("own Style readback failed", n, err)
	}
	p := linkDesktopStyleReadonlyHostSteps()
	p.Style = n
	if got, err := render.ReadLinkDesktopStyleUnit(p, "Width"); err != nil || got != (render.LinkDesktopStyleUnitValue{Type: 1, Value: 123}) {
		t.Fatal("own readback Width differs", got, err)
	}
	sharedNull := newLinkDesktopSharedStyleStateHost(nil)
	if err := sharedNull.track(); err != nil || sharedNull.Bag != nil || !sharedNull.Marked || sharedNull.OwnStateBag {
		t.Fatal("Style(StateBag null) became own Style", err)
	}
	if err := sharedNull.setWidth(render.LinkDesktopStyleUnitValue{}); err != nil || !sharedNull.Bag.Tracking || sharedNull.MarkedBits != 256 {
		t.Fatal("marked lazy StateBag failed", err)
	}
	if saved, err := sharedNull.save(); err != nil || saved != nil {
		t.Fatal("shared-null Style unexpectedly owns its wire", saved, err)
	}
}

func TestLinkDesktopStyleHostNewFailureFrontiers(t *testing.T) {
	b := linkDesktopStyleHostNewWeb(t)
	c, err := b.control()
	if err != nil {
		t.Fatal(err)
	}
	stop := errors.New("new Style ViewState virtual failure")
	c.ViewStateGetter = func() (*linkDesktopStateBag, error) { return nil, stop }
	if _, err := b.controlStyle(); !errors.Is(err, stop) || b.ControlStyle != nil {
		t.Fatal("creation failure committed Style", err)
	}
	c.ViewStateGetter = nil
	if err := b.track(); err != nil {
		t.Fatal(err)
	}
	bag, err := b.viewState()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bag.add(legacy.TextFromString("_!SB"), "wrong Int32 box"); err != nil {
		t.Fatal(err)
	}
	b.WebControlFlags |= 1
	if _, err := b.controlStyle(); err == nil || b.ControlStyle == nil || b.WebControlFlags&1 != 0 {
		t.Fatal("failed deferred load lost store/clear frontier", err)
	}
	s := b.ControlStyle.(*linkDesktopStyleStateHost)
	if !s.Marked || s.SetBits != 0 || s.MarkedBits != 0 {
		t.Fatal("failed marker unbox changed bits or rolled back tracking", s)
	}
	fresh := newLinkDesktopOwnedStyleStateHost()
	if err := fresh.setWidth(render.LinkDesktopStyleUnitValue{Type: 1, Value: -1}); err == nil || fresh.Bag != nil || fresh.SetBits != 0 {
		t.Fatal("negative Width changed state before throwing", err)
	}
	if err := fresh.setWidth(render.LinkDesktopStyleUnitValue{Type: 7, Value: math.NaN()}); err != nil || fresh.SetBits != 256 {
		t.Fatal("bge.un rejected NaN", err)
	}
	for _, value := range []int32{-32769, 32768} {
		if _, err := linkDesktopStylePixelUnit(value); err == nil {
			t.Fatal("Unit constructor range was widened", value)
		}
	}
	for _, value := range []int32{-32768, 32767} {
		if got, err := linkDesktopStylePixelUnit(value); err != nil || got.Type != 1 || got.Value != float64(value) {
			t.Fatal("Unit constructor boundary differs", got, err)
		}
	}
	if err := b.styleTrack(newLinkDesktopOwnedStyleStateHost()); err == nil {
		t.Fatal("cross-owner Style admitted")
	}
}

func TestLinkDesktopStyleHostNewWebControlSaveRoundtrip(t *testing.T) {
	b := linkDesktopStyleHostNewWeb(t)
	linkDesktopStyleHostNewWidth(t, b, 185)
	if err := b.track(); err != nil {
		t.Fatal(err)
	}
	linkDesktopStyleHostNewWidth(t, b, 220)
	s := linkDesktopStyleHostNewStyle(t, b)
	if styleSaved, err := b.styleSave(s); err != nil || styleSaved != nil {
		t.Fatal("shared Style returned a separate wire", styleSaved, err)
	}
	saved, err := b.save()
	pair, ok := saved.(*linkDesktopStatePair)
	if err != nil || !ok || pair.Second != nil {
		t.Fatal("WebControl did not save its original shared state Pair", saved, err)
	}
	list, ok := pair.First.(*linkDesktopStateList)
	if !ok || len(list.Items) != 4 {
		t.Fatal("shared wire must contain exactly dirty Width and _!SB", pair.First)
	}
	n := linkDesktopStyleHostNewWeb(t)
	linkDesktopStyleHostNewWidth(t, n, 185)
	if err := n.track(); err != nil {
		t.Fatal(err)
	}
	if err := n.load(saved); err != nil {
		t.Fatal(err)
	}
	ns := linkDesktopStyleHostNewStyle(t, n)
	if ns.SetBits != 256 || ns.MarkedBits != 256 || ns.Bag == s.Bag {
		t.Fatal("roundtrip fields/independent request ownership differ", ns)
	}
	got, err := render.ReadLinkDesktopWebControlStyleUnit(linkDesktopWebControlStyleHostReadonlySteps(n), "Width")
	if err != nil || got != (render.LinkDesktopStyleUnitValue{Type: 1, Value: 220}) {
		t.Fatal("real shared-state roundtrip Width differs", got, err)
	}
	if _, err := ns.Bag.add(legacy.TextFromString("Width"), int32(220)); err != nil {
		t.Fatal(err)
	}
	if _, err := render.ReadLinkDesktopWebControlStyleUnit(linkDesktopWebControlStyleHostReadonlySteps(n), "Width"); err == nil {
		t.Fatal("set Width bit accepted a non-Unit box")
	}
}
