package httpapp

import (
	"reflect"
	"testing"
)

// Synthetic allocation/Page/delegate callbacks isolate the actual table and
// Button accessor sequence; they are not a native Page or delegate certificate.
func TestLinkDesktopEventTableFirstGeneratedSubscriptionsUseLinkedFields(t *testing.T) {
	tree := &linkDesktopControlTreeOwner{}
	life := &linkDesktopControlLifecycleOwner{TreeOwner: tree}
	owner := &linkDesktopControlRuntimeOwner{Lifecycle: life}
	p, err := newLinkDesktopAddUserOrderedProvider(owner, linkDesktopAddUserOrderedProviderSteps{})
	if err != nil {
		t.Fatal(err)
	}
	page, err := p.allocate(linkDesktopAddUserOrderedHtmlForm)
	if err != nil {
		t.Fatal(err)
	}
	button, err := p.allocate(linkDesktopAddUserOrderedButton)
	if err != nil {
		t.Fatal(err)
	}
	button.ConstructorDone = true // Explicit synthetic completed-constructor fact.
	dispatch := &linkDesktopPageDispatchOwner{Runtime: owner, Controls: map[*linkDesktopControlRuntime]*linkDesktopDispatchHandlers{button.Runtime: {}}}
	buttons := &linkDesktopButtonStateOwner{Dispatch: dispatch, Bubble: &linkDesktopControlBubbleOwner{Runtime: owner, Slots: make(map[*linkDesktopControlRuntime]func(any, any) (bool, error))}, Controls: make(map[*linkDesktopControlRuntime]*linkDesktopButtonStateBinding), Events: make(map[*linkDesktopControlRuntime]*linkDesktopButtonEventList)}
	b := &linkDesktopButtonStateBinding{Owner: buttons, Runtime: button.Runtime}
	buttons.Controls[button.Runtime] = b
	style := &linkDesktopAddUserOrderedStyleHost{Page: &linkDesktopPageDispatch{Owner: dispatch}, PageRuntime: page.Runtime, Buttons: buttons, Web: map[*linkDesktopControlRuntime]*linkDesktopWebControlStateBinding{button.Runtime: button.Web}, SaveReceiver: &linkDesktopAddUserStyleTreeHost{}}
	fields, err := newLinkDesktopAddUserSharedFieldHost(p, linkDesktopAddUserSharedFieldSteps{})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []*linkDesktopControlRuntime{page.Runtime, button.Runtime} {
		if err := fields.bindControl(r); err != nil {
			t.Fatal(err)
		}
	}
	h := &linkDesktopAddUserSharedEventDispatchHost{Fields: fields, Style: style}
	var trace []string
	steps := linkDesktopEventHandlerListSteps{
		Remove: func(a, b any) (any, error) { trace = append(trace, "remove"); return nil, nil },
		Combine: func(a, b any) (any, error) {
			if a != nil {
				t.Fatal("Remove result was not committed before second add")
			}
			trace = append(trace, "combine")
			return b, nil
		},
	}
	if err := bindLinkDesktopAddUserEventTable(h, steps); err != nil {
		t.Fatal(err)
	}
	c := &linkDesktopAddUserOrderedConstruction{Page: page.Runtime, KnownDelegates: make(map[*linkDesktopAddUserOrderedDelegate]bool)}
	count := 0
	var last any
	c.Steps.NewDelegate = func(class string, target *linkDesktopControlRuntime, method string) (*linkDesktopAddUserOrderedDelegate, error) {
		count++
		trace = append(trace, "new")
		if count == 2 && (fields.Controls[button.Runtime].Occasional == nil || fields.Controls[button.Runtime].Occasional.Events == nil) {
			t.Fatal("first remove did not get Events before the second new delegate")
		}
		last = &struct{ ID int }{count}
		return &linkDesktopAddUserOrderedDelegate{Class: class, Target: target, Method: method, Value: last}, nil
	}
	if err := bindLinkDesktopAddUserEventTableSubscriptions(c, h); err != nil {
		t.Fatal(err)
	}
	if err := c.click(button.Runtime, "bt_ok_Click"); err != nil || !reflect.DeepEqual(trace, []string{"new", "new"}) {
		t.Fatalf("first empty-table remove/add: %v, %v", trace, err)
	}
	table := fields.Controls[button.Runtime].Occasional.Events.(*linkDesktopEventHandlerList)
	head := table.Head
	if head == nil || head.Key != linkDesktopButtonClickKey || head.Handler != last || len(c.KnownDelegates) != 2 {
		t.Fatal("generated subscription did not store the second fresh delegate")
	}
	trace = nil
	if err := c.click(button.Runtime, "bt_ok_Click"); err != nil || !reflect.DeepEqual(trace, []string{"new", "remove", "new", "combine"}) || table.Head != head || head.Handler != last || len(c.KnownDelegates) != 4 {
		t.Fatalf("existing-entry generated sequence: %v, %v", trace, err)
	}
	if got, err := h.Steps.EventItem(table, linkDesktopButtonClickKey); err != nil || got != last {
		t.Fatal("dispatch Item is not the same linked table")
	}
	if len(buttons.Events) != 0 || button.Runtime.Rare != nil || button.Runtime.Life.Loading.Occasional || fields.Controls[button.Runtime].Occasional.RareFields != nil {
		t.Fatal("subscription wrote legacy event/rare fields")
	}
	if err := bindLinkDesktopAddUserEventTable(h, steps); err == nil {
		t.Fatal("existing table provider was replaced")
	}
}
