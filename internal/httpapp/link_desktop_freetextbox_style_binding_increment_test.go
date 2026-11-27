package httpapp

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Fixed raw Color fields are an explicit provider fixture, not a CLR oracle
// or the complete ColorTranslator implementation. No old Test is invoked.
func linkDesktopFTBStyleNewFixture(t *testing.T) (*linkDesktopAddUserHostTest, *linkDesktopFreeTextBoxStyleBinding) {
	t.Helper()
	x := linkDesktopAddUserHostTestNew(t)
	runtime := x.Bridge.Editor
	if runtime.Life.Track == nil || runtime.Life.Loading.LoadSelf != nil || runtime.Life.Loading.Node.SaveSelf != nil {
		t.Fatal("readonly bootstrap shape changed")
	}
	runtime.Life.Track = nil
	binding, err := x.Bridge.editor(runtime)
	if err != nil {
		t.Fatal(err)
	}
	binding.Configuration.EmptyColor = func() (auth.LinkDesktopFreeTextBoxToolbarColor, error) {
		return auth.LinkDesktopFreeTextBoxToolbarColor{}, nil
	}
	binding.Configuration.ColorFromHtml = func(text legacy.Text) (auth.LinkDesktopFreeTextBoxToolbarColor, error) {
		colors := map[string]int64{"#D4D0C8": 0xFFD4D0C8, "#000000": 0xFF000000, "#808080": 0xFF808080, "#000080": 0xFF000080}
		value, ok := colors[text.String()]
		if !ok {
			return auth.LinkDesktopFreeTextBoxToolbarColor{}, errors.New("unconfigured new Color fixture")
		}
		return auth.LinkDesktopFreeTextBoxToolbarColor{Value: value, State: 2}, nil
	}
	if err := auth.SetLinkDesktopFreeTextBoxConfiguration(binding.Configuration, "ButtonPath", auth.LinkDesktopFreeTextBoxConfigurationValue{Text: legacy.TextFromString("../images/ftb/office2003/")}); err != nil {
		t.Fatal(err)
	}
	h, err := newLinkDesktopFreeTextBoxStyleBinding(x.Bridge)
	if err != nil {
		t.Fatal(err)
	}
	return x, h
}

func linkDesktopFTBStyleNewGet(t *testing.T, h *linkDesktopFreeTextBoxStyleBinding, button bool) *auth.LinkDesktopFreeTextBoxDerivedStyle {
	t.Helper()
	var style *auth.LinkDesktopFreeTextBoxDerivedStyle
	var err error
	if button {
		style, err = auth.ReadLinkDesktopFreeTextBoxButtonStyle(h.Styles, h.Owner)
	} else {
		style, err = auth.ReadLinkDesktopFreeTextBoxScrollbarStyle(h.Styles, h.Owner)
	}
	if err != nil {
		t.Fatal(err)
	}
	return style
}

func linkDesktopFTBStyleNewSet(t *testing.T, h *linkDesktopFreeTextBoxStyleBinding, style *auth.LinkDesktopFreeTextBoxDerivedStyle, property string, value auth.LinkDesktopFreeTextBoxToolbarColor) {
	t.Helper()
	if err := auth.SetLinkDesktopFreeTextBoxDerivedStyle(h.Styles, style, property, auth.LinkDesktopFreeTextBoxConfigurationValue{Color: value}); err != nil {
		t.Fatal(err)
	}
}

func TestLinkDesktopFTBStyleNewColorValueIdentity(t *testing.T) {
	p := bindLinkDesktopFreeTextBoxColorValues(bindLinkDesktopFreeTextBoxConfiguration(auth.LinkDesktopFreeTextBoxConfigurationSteps{}, &linkDesktopControlState{}))
	input := auth.LinkDesktopFreeTextBoxToolbarColor{Value: -123, State: 8, KnownColor: 95, Name: legacy.Text{0xD800, 'A'}}
	boxed, err := p.Box(auth.LinkDesktopFreeTextBoxConfigurationValue{Type: "System.Drawing.Color", Color: input})
	if err != nil {
		t.Fatal(err)
	}
	input.Name[1] = 'B'
	address, err := p.Unbox(boxed, "System.Drawing.Color")
	if err != nil {
		t.Fatal(err)
	}
	box := boxed.(*linkDesktopFreeTextBoxColorBox)
	box.Value.Value = 456
	got, err := p.ReadUnboxed(address, "ldobj", "System.Drawing.Color")
	if err != nil || got.Type != "System.Drawing.Color" || got.Color.Value != 456 || got.Color.State != 8 || got.Color.KnownColor != 95 || !slices.Equal(got.Color.Name, legacy.Text{0xD800, 'A'}) {
		t.Fatal("Color unbox did not retain address/exact raw fields", got, err)
	}
	got.Color.Name[1] = 'C'
	if box.Value.Name[1] != 'A' {
		t.Fatal("ldobj result aliased Color storage")
	}
	for _, wrong := range []any{int32(1), legacy.TextFromString("red"), &linkDesktopStyleUnitBox{}} {
		if _, err := p.Unbox(wrong, "System.Drawing.Color"); err == nil {
			t.Fatal("Color accepted another CLR type")
		}
	}
	var nullColor *linkDesktopFreeTextBoxColorBox
	if _, err := p.Unbox(nullColor, "System.Drawing.Color"); err == nil {
		t.Fatal("typed null Color accepted")
	}
	if _, err := p.ReadUnboxed(address, "ldind.i4", "System.Drawing.Color"); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("wrong load opcode accepted", err)
	}
	if boxed, err := p.Box(auth.LinkDesktopFreeTextBoxConfigurationValue{Type: "System.Int32", Int32: 9}); err != nil || boxed != int32(9) {
		t.Fatal("Color overlay broke existing boxes", boxed, err)
	}
}

func TestLinkDesktopFTBStyleNewTreeOwnerGuards(t *testing.T) {
	x := linkDesktopAddUserHostTestNew(t)
	if _, err := newLinkDesktopFreeTextBoxStyleBinding(x.Bridge); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("occupied Track slot overwritten", err)
	}
	_, h := linkDesktopFTBStyleNewFixture(t)
	if _, err := newLinkDesktopFreeTextBoxStyleBinding(h.Bridge); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("duplicate FTB Style owner installed", err)
	}
	style := linkDesktopFTBStyleNewGet(t, h, false)
	_, other := linkDesktopFTBStyleNewFixture(t)
	if _, err := other.context(style); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("foreign Style context accepted", err)
	}
	copy := *style
	if _, err := h.context(&copy); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("different derived object with same context accepted", err)
	}
	old := h.Bridge.Editors[h.Runtime]
	h.Bridge.Editors[h.Runtime] = newLinkDesktopFreeTextBoxStateBinding(old.Control)
	if err := h.track(); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("replaced control binding accepted", err)
	}
	h.Bridge.Editors[h.Runtime] = old
}

func TestLinkDesktopFTBStyleNewLazyTracking(t *testing.T) {
	_, h := linkDesktopFTBStyleNewFixture(t)
	base := h.Binding.Control.Bag
	before := len(base.Entries)
	saved, err := h.Runtime.Life.Loading.Node.SaveSelf()
	if err != nil || saved.(*linkDesktopStateArray).Length != 3 || h.Owner.Button != nil || h.Owner.Scrollbar != nil || len(h.Contexts) != 0 || len(base.Entries) != before {
		t.Fatal("save forced lazy Styles or initialization writes", saved, err)
	}
	scrollbar := linkDesktopFTBStyleNewGet(t, h, false)
	s, err := h.context(scrollbar)
	if err != nil || s.Bag == base || len(s.Bag.Entries) != 8 || s.Marked || s.Bag.Tracking || s.SetBits != 0 {
		t.Fatal("Scrollbar did not use own untracked constructor state", s, err)
	}
	if err := h.Runtime.Life.Track(); err != nil || s.Marked || s.Bag.Tracking {
		t.Fatal("inherited Control Track tracked old cached Style", err)
	}
	if again := linkDesktopFTBStyleNewGet(t, h, false); again != scrollbar || s.Marked {
		t.Fatal("cached getter retracked old Style")
	}
	button := linkDesktopFTBStyleNewGet(t, h, true)
	b, err := h.context(button)
	if err != nil || b.Bag == base || b.Bag == s.Bag || !b.Marked || !b.Bag.Tracking || len(b.Bag.Entries) != 8 {
		t.Fatal("new getter did not track the same fresh cached Style", b, err)
	}
	image, err := auth.ReadLinkDesktopFreeTextBoxDerivedStyle(h.Styles, button, "OverBackgroundImage")
	if err != nil || image.Text.String() != "../images/ftb/office2003/toolbarbutton.over.gif" {
		t.Fatal("mixed-image default constructor changed", image, err)
	}
	if saved, err := b.save(); err != nil || saved != nil {
		t.Fatal("constructor fields became dirty on Track", saved, err)
	}
}

func TestLinkDesktopFTBStyleNewCacheFailureCommit(t *testing.T) {
	_, h := linkDesktopFTBStyleNewFixture(t)
	stop := errors.New("new tracking query failure")
	h.Styles.IsTrackingViewState = func() (bool, error) { return false, stop }
	if _, err := auth.ReadLinkDesktopFreeTextBoxButtonStyle(h.Styles, h.Owner); !errors.Is(err, stop) || h.Owner.Button == nil {
		t.Fatal("cache did not commit before tracking query", err)
	}
	style := h.Owner.Button
	h.Styles.IsTrackingViewState = func() (bool, error) { t.Fatal("cached getter queried tracking again"); return false, nil }
	if got := linkDesktopFTBStyleNewGet(t, h, true); got != style {
		t.Fatal("cache was rolled back")
	}
	_, h = linkDesktopFTBStyleNewFixture(t)
	if err := h.track(); err != nil {
		t.Fatal(err)
	}
	realTrack := h.Styles.TrackViewState
	h.Styles.TrackViewState = func(style *auth.LinkDesktopFreeTextBoxDerivedStyle) error {
		if h.Owner.Scrollbar != style {
			t.Fatal("Track received a noncached Style")
		}
		if err := realTrack(style); err != nil {
			return err
		}
		return stop
	}
	if _, err := auth.ReadLinkDesktopFreeTextBoxScrollbarStyle(h.Styles, h.Owner); !errors.Is(err, stop) {
		t.Fatal("tracking failure swallowed", err)
	}
	s, err := h.context(h.Owner.Scrollbar)
	if err != nil || !s.Marked || !s.Bag.Tracking {
		t.Fatal("already committed tracking flags rolled back", err)
	}
	h.Styles.TrackViewState = func(*auth.LinkDesktopFreeTextBoxDerivedStyle) error {
		t.Fatal("cached Style tracking retried")
		return nil
	}
	linkDesktopFTBStyleNewGet(t, h, false)
}

func TestLinkDesktopFTBStyleNewEnvelopeRoundtrip(t *testing.T) {
	_, h := linkDesktopFTBStyleNewFixture(t)
	if err := h.track(); err != nil {
		t.Fatal(err)
	}
	button, scrollbar := linkDesktopFTBStyleNewGet(t, h, true), linkDesktopFTBStyleNewGet(t, h, false)
	color := auth.LinkDesktopFreeTextBoxToolbarColor{Value: 123456, State: 2}
	linkDesktopFTBStyleNewSet(t, h, button, "BorderColorLight", color)
	linkDesktopFTBStyleNewSet(t, h, scrollbar, "TrackColor", color)
	if err := h.Binding.setText(legacy.TextFromString("<b>new own Style</b>")); err != nil {
		t.Fatal(err)
	}
	saved, err := h.save()
	if err != nil {
		t.Fatal(err)
	}
	array := saved.(*linkDesktopStateArray)
	for i := int32(0); i < 3; i++ {
		if array.at(i) == nil {
			t.Fatal("FTB envelope lost base/derived state", i)
		}
	}
	_, restored := linkDesktopFTBStyleNewFixture(t)
	if err := restored.track(); err != nil {
		t.Fatal(err)
	}
	if err := restored.Runtime.Life.Loading.LoadSelf(saved); err != nil {
		t.Fatal(err)
	}
	text, err := restored.Binding.rawText()
	if err != nil || text.String() != "<b>new own Style</b>" {
		t.Fatal("base Control state did not restore", text, err)
	}
	for _, pair := range []struct {
		style *auth.LinkDesktopFreeTextBoxDerivedStyle
		key   string
	}{{restored.Owner.Button, "BorderColorLight"}, {restored.Owner.Scrollbar, "TrackColor"}} {
		got, err := auth.ReadLinkDesktopFreeTextBoxDerivedStyle(restored.Styles, pair.style, pair.key)
		if err != nil || !reflect.DeepEqual(got.Color, color) {
			t.Fatal("own derived Style did not restore", got, err)
		}
	}
	again, err := restored.save()
	if err != nil || !reflect.DeepEqual(saved, again) {
		t.Fatal("same objects/envelope failed save-load-save", err)
	}
}

func TestLinkDesktopFTBStyleNewLoadFailureFrontiers(t *testing.T) {
	_, h := linkDesktopFTBStyleNewFixture(t)
	if err := h.track(); err != nil {
		t.Fatal(err)
	}
	p, err := h.lifecycle()
	if err != nil {
		t.Fatal(err)
	}
	array, err := p.NewObjectArray(3)
	if err != nil {
		t.Fatal(err)
	}
	p.SetObjectArrayElement(array, 1, &linkDesktopStateList{})
	color := auth.LinkDesktopFreeTextBoxToolbarColor{Value: 77, State: 2}
	box, err := p.Configuration.Box(auth.LinkDesktopFreeTextBoxConfigurationValue{Type: "System.Drawing.Color", Color: color})
	if err != nil {
		t.Fatal(err)
	}
	p.ButtonStyle = func() (*auth.LinkDesktopFreeTextBoxDerivedStyle, error) {
		style, err := auth.ReadLinkDesktopFreeTextBoxButtonStyle(h.Styles, h.Owner)
		if err != nil {
			return nil, err
		}
		if err := p.SetObjectArrayElement(array, 1, &linkDesktopStateList{Items: []any{&linkDesktopStateIndexedString{Text: legacy.TextFromString("BorderColorDark")}, box}}); err != nil {
			return nil, err
		}
		return style, nil
	}
	if err := auth.LinkDesktopFreeTextBoxLoadViewState(p, h.Owner, array); err != nil {
		t.Fatal(err)
	}
	got, err := auth.ReadLinkDesktopFreeTextBoxDerivedStyle(h.Styles, h.Owner.Button, "BorderColorDark")
	if err != nil || got.Color.Value != 77 {
		t.Fatal("second slot read collapsed before getter", got, err)
	}
	short, err := p.NewObjectArray(1)
	if err != nil {
		t.Fatal(err)
	}
	p.SetObjectArrayElement(short, 0, &linkDesktopStateList{Items: []any{&linkDesktopStateIndexedString{Text: legacy.TextFromString("Text")}, legacy.TextFromString("committed before bounds")}})
	if err := h.load(short); err == nil {
		t.Fatal("short envelope passed")
	}
	text, err := h.Binding.rawText()
	if err != nil || text.String() != "committed before bounds" {
		t.Fatal("base load rolled back after bounds failure", text, err)
	}
}

func TestLinkDesktopFTBStyleNewBorderAndCutover(t *testing.T) {
	_, h := linkDesktopFTBStyleNewFixture(t)
	style, err := auth.NewLinkDesktopFreeTextBoxDerivedStyle(h.Styles, "ToolbarButtonStyle")
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Styles.TrackViewState(style); err != nil {
		t.Fatal(err)
	}
	linkDesktopFTBStyleNewSet(t, h, style, "BorderColor", auth.LinkDesktopFreeTextBoxToolbarColor{Value: 91, State: 2})
	s, err := h.context(style)
	if err != nil || s.SetBits != 16 || s.MarkedBits != 16 || len(s.Bag.Entries) != 3 {
		t.Fatal("base BorderColor write/SetBit/derived writes changed", s, err)
	}
	if saved, err := s.save(); err != nil || saved == nil || len(s.Bag.Entries) != 4 {
		t.Fatal("own Style marked bits were not saved", saved, err)
	}
	button := linkDesktopFTBStyleNewGet(t, h, true)
	b, err := h.context(button)
	if err != nil {
		t.Fatal(err)
	}
	err = auth.SetLinkDesktopFreeTextBoxDerivedStyle(h.Styles, button, "OverBackColor", auth.LinkDesktopFreeTextBoxConfigurationValue{Color: auth.LinkDesktopFreeTextBoxToolbarColor{Value: 1, State: 2}})
	if !errors.Is(err, errLinkDesktopStateObjectPending) || len(b.Bag.Entries) != 8 || b.SetBits != 0 {
		t.Fatal("ninth-key Hashtable gap bypassed", b, err)
	}
}
