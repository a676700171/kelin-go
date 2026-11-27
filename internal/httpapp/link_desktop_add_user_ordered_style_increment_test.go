package httpapp

import (
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// These synthetic registries test adapter timing, not original constructors,
// deployment state, a rendered Page or HTTP acceptance.
func linkDesktopOrderedStyleNewFixture(t *testing.T) (*linkDesktopAddUserOrderedStyleHost, linkDesktopAddUserOrderedConstructed, *linkDesktopTextBoxStateBinding, *linkDesktopWebControlStateBinding) {
	t.Helper()
	tree := &linkDesktopControlTreeOwner{}
	life := &linkDesktopControlLifecycleOwner{TreeOwner: tree}
	runtime := &linkDesktopControlRuntimeOwner{Lifecycle: life}
	dispatch := &linkDesktopPageDispatchOwner{Runtime: runtime, Controls: make(map[*linkDesktopControlRuntime]*linkDesktopDispatchHandlers)}
	makeControl := func() *linkDesktopControlRuntime {
		node := &linkDesktopControlTree{Control: &linkDesktopControlState{}}
		loading, err := tree.bind(node, nil)
		if err != nil {
			t.Fatal(err)
		}
		l, err := life.bind(loading)
		if err != nil {
			t.Fatal(err)
		}
		r, err := runtime.bind(l)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	page, control := makeControl(), makeControl()
	text, err := newLinkDesktopTextBoxStateOwner(dispatch)
	if err != nil {
		t.Fatal(err)
	}
	b, err := text.bindTextBox(control)
	if err != nil {
		t.Fatal(err)
	}
	h := &linkDesktopAddUserOrderedStyleHost{
		Page: &linkDesktopPageDispatch{Owner: dispatch}, PageRuntime: page, TextBoxes: text,
		Web:   make(map[*linkDesktopControlRuntime]*linkDesktopWebControlStateBinding),
		Types: make(map[*linkDesktopControlRuntime]*linkDesktopPageConcreteType),
		Text:  make(map[*linkDesktopControlRuntime]*linkDesktopTextBoxStateBinding),
	}
	h.SaveReceiver = &linkDesktopAddUserStyleTreeHost{Web: h.Web, Types: h.Types}
	return h, linkDesktopAddUserOrderedConstructed{Class: "System.Web.UI.WebControls.TextBox", Runtime: control}, b, &linkDesktopWebControlStateBinding{Runtime: control}
}

func TestLinkDesktopOrderedStyleNewDetachedRegistrationAndWidth(t *testing.T) {
	h, value, binding, web := linkDesktopOrderedStyleNewFixture(t)
	r := value.Runtime
	var typedNull *linkDesktopPageDispatch
	r.Life.PageField = typedNull
	pageReads, bagReads, confirmations := 0, 0, 0
	r.Life.GetPage = func() (any, error) { pageReads++; return nil, nil }
	c := r.Life.Loading.Node.Control
	c.ViewStateGetter = func() (*linkDesktopStateBag, error) {
		bagReads++
		if c.Bag == nil {
			c.Bag = &linkDesktopStateBag{}
		}
		return c.Bag, nil
	}
	// Deliberately synthetic confirmation: only the original provider can
	// establish constructor defaults in production.
	h.Steps.RequireOriginalConstructor = func(actual linkDesktopAddUserOrderedConstructed, actualWeb *linkDesktopWebControlStateBinding) error {
		confirmations++
		if actual.Runtime != r || actual.Class != value.Class || actualWeb != web {
			t.Fatal("constructor confirmation lost same object")
		}
		return nil
	}
	if err := h.installTextBox(value, binding, web); err != nil {
		t.Fatal(err)
	}
	if confirmations != 1 || pageReads != 0 || bagReads != 0 || c.Bag != nil || web.ControlStyle != nil || r.Life.Loading.Parent != nil || r.Life.Loading.RawID != nil {
		t.Fatal("registration ran Page/state/property/attachment work early")
	}
	if r.Life.Track == nil || r.Life.Loading.LoadSelf == nil || r.Life.Loading.Node.SaveSelf == nil {
		t.Fatal("per-control lifecycle slots missing")
	}
	unit := auth.LinkDesktopFreeTextBoxToolbarUnit{Type: 7, Value: 45.25}
	if err := h.setWidth(r, unit); err != nil {
		t.Fatal(err)
	}
	stored, err := c.Bag.get(legacy.TextFromString("Width"))
	if err != nil {
		t.Fatal(err)
	}
	box, ok := stored.(*linkDesktopStyleUnitBox)
	if !ok || box.Value.Type != unit.Type || box.Value.Value != unit.Value || bagReads == 0 || pageReads != 0 {
		t.Fatal("already-constructed Double Unit was changed or queried Page")
	}
	if _, err := r.Life.Loading.Node.SaveSelf(); err == nil {
		t.Fatal("TextBox save bypassed attached Bridge prerequisite")
	}
	if err := h.installTextBox(value, binding, web); err == nil || confirmations != 1 {
		t.Fatal("duplicate registration accepted or re-confirmed")
	}
}

func TestLinkDesktopOrderedStyleNewPendingAndForgedAttachment(t *testing.T) {
	h, value, binding, web := linkDesktopOrderedStyleNewFixture(t)
	r := value.Runtime
	if err := h.installTextBox(value, binding, web); err == nil {
		t.Fatal("missing constructor proof accepted")
	}
	if len(h.Web) != 0 || len(h.Types) != 0 || web.ControlStyleSlot != nil || r.Life.Track != nil || r.Life.Loading.LoadSelf != nil || r.Life.Loading.Node.SaveSelf != nil {
		t.Fatal("pending prerequisite mutated Style/lifecycle registration")
	}
	r.Life.PageField = h.Page
	pageReads := 0
	r.Life.GetPage = func() (any, error) { pageReads++; return h.Page, nil }
	if err := h.requireAttached(r); err == nil || pageReads != 0 {
		t.Fatal("PageField alone forged an attachment")
	}
	r.Life.Loading.Parent = h.PageRuntime.Life.Loading
	h.PageRuntime.Life.Loading.Node.Children = &linkDesktopControlTreeCollection{}
	if err := h.requireAttached(r); err == nil || pageReads != 0 {
		t.Fatal("Parent alone forged an uncommitted collection edge")
	}
	h.PageRuntime.Life.Loading.Node.Children.Items = []*linkDesktopControlTree{r.Life.Loading.Node, r.Life.Loading.Node}
	if err := h.requireAttached(r); err == nil || pageReads != 0 {
		t.Fatal("duplicate committed children accepted")
	}
	r.Life.Loading.Parent = r.Life.Loading
	if err := h.requireAttached(r); err == nil {
		t.Fatal("cyclic attachment accepted")
	}
}
