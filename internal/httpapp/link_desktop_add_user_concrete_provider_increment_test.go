package httpapp

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

// Registries, core Page/OccasionalFields/rare receivers and virtual collection
// callbacks below are SYNTHETIC. Captured helper bodies are real source ports;
// these tests do not qualify the missing core Page/FTB/HTTP lifecycle providers.
func linkDesktopConcreteProviderNewFixture(t *testing.T) *linkDesktopAddUserOrderedProvider {
	t.Helper()
	tree := &linkDesktopControlTreeOwner{}
	life := &linkDesktopControlLifecycleOwner{TreeOwner: tree}
	p, err := newLinkDesktopAddUserOrderedProvider(&linkDesktopControlRuntimeOwner{Lifecycle: life}, linkDesktopAddUserOrderedProviderSteps{})
	if err != nil {
		t.Fatal(err)
	}
	if err := bindLinkDesktopAddUserConcreteConstructorHelpers(p, linkDesktopAddUserConcreteConstructorSteps{}); err != nil {
		t.Fatal(err)
	}
	p.Steps.InstallCompleted = func(*linkDesktopAddUserOrderedObject) error { return nil }
	return p
}

func TestLinkDesktopConcreteProviderNewConstructorFlagsAndResourceFields(t *testing.T) {
	p := linkDesktopConcreteProviderNewFixture(t)
	literal, err := p.construct(linkDesktopAddUserOrderedLiteral.class(), []any{nil})
	if err != nil {
		t.Fatal(err)
	}
	o := p.Objects[literal.Runtime]
	if o.LiteralText == nil || len(o.LiteralText) != 0 || o.Runtime.Life.Loading.Node.Control.Flags != 68 || o.Runtime.Life.Loading.Node.Control.Bag != nil || o.Runtime.Life.Loading.RawID != nil {
		t.Fatal("literal constructor normalization/flags introduced state or ID")
	}
	state := o.Runtime.Life.Loading.Node.Control
	state.Flags = 128
	if err := p.Steps.PreventAutoID(o.Runtime); err != nil || state.Flags != 128 {
		t.Fatal("naming container was marked idNotRequired")
	}
	state.Flags = 1
	if got, err := linkDesktopAddUserConcreteFlagsItem(state, 3); err != nil || got {
		t.Fatal("get_Item accepted only one mask bit")
	}
	if got, err := linkDesktopAddUserConcreteFlagsItem(state, 0); err != nil || !got {
		t.Fatal("zero mask must compare equal")
	}
	state.Flags = 69
	if err := p.Steps.SetEnableViewStateBase(o.Runtime, true); err != nil || state.Flags != 65 {
		t.Fatal("Clear changed other flags")
	}
	head, err := p.construct(linkDesktopAddUserOrderedHtmlHead.class(), []any{nil})
	if err != nil {
		t.Fatal(err)
	}
	if h := p.Objects[head.Runtime]; h.TagName == nil || len(h.TagName) != 0 || h.HeadTitle != nil || h.CachedTitleText != nil || h.Runtime.Life.Loading.Node.Control.Bag != nil {
		t.Fatal("HtmlGeneric/Head normalization or late defaults changed")
	}
	fields := &linkDesktopAddUserOrderedTemplateFields{MaxResourceOffset: 99}
	if err := p.registerTemplateFields(head.Runtime, fields); err != nil {
		t.Fatal(err)
	}
	resource := newLinkDesktopAddUserSafeStringResource(-123, -7)
	if err := p.setStringResourcePointer(head.Runtime, resource, 54321); err != nil || fields.StringResourcePointer != int64(-123) || fields.MaxResourceOffset != -7 {
		t.Fatal("SafeStringResource fields or ignored argument changed")
	}
	if got, err := p.Steps.MaxResourceOffset(head.Runtime); err != nil || got != -7 {
		t.Fatal("MaxResourceOffset getter changed")
	}
	var typedNull *linkDesktopAddUserSafeStringResource
	if err := p.setStringResourcePointer(head.Runtime, typedNull, 0); err == nil || fields.StringResourcePointer != int64(-123) || fields.MaxResourceOffset != -7 {
		t.Fatal("null cast/getter changed committed fields")
	}
}

func TestLinkDesktopConcreteProviderNewTitleConsumesLiteral(t *testing.T) {
	p := linkDesktopConcreteProviderNewFixture(t)
	pageObject, err := p.allocate(linkDesktopAddUserOrderedHtmlForm)
	if err != nil {
		t.Fatal(err)
	}
	h, err := newLinkDesktopAddUserConcreteParser(p, pageObject.Runtime, linkDesktopAddUserConcreteParserSteps{})
	if err != nil {
		t.Fatal(err)
	}
	collectionReads := 0
	h.Steps.ResolveObject = func(object *linkDesktopAddUserOrderedObject) (linkDesktopAddUserConcreteParserSlots, error) {
		parser := h.originalControlParsed
		if object.Kind == linkDesktopAddUserOrderedHtmlTitle {
			parser = h.originalHtmlTitleParsed
		}
		return linkDesktopAddUserConcreteParserSlots{AddParsedSubObject: parser, GetControls: func(*linkDesktopControlRuntime) (*linkDesktopControlCollectionState, error) {
			collectionReads++
			return nil, errors.New("synthetic collection getter should not run")
		}}, nil
	}
	p.Steps.InstallCompleted = h.bindCompleted
	title, err := p.construct(linkDesktopAddUserOrderedHtmlTitle.class(), nil)
	if err != nil {
		t.Fatal(err)
	}
	text := legacy.Text{0x53CB, 0x60C5, 0xD800}
	child, err := p.construct(linkDesktopAddUserOrderedLiteral.class(), []any{text})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.addParsedSubObject(title.Runtime, child.Runtime); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(p.Objects[title.Runtime].TitleText, text) || title.Runtime.Life.Loading.Node.Children != nil || child.Runtime.Life.Loading.Parent != nil || collectionReads != 0 {
		t.Fatal("HtmlTitle literal parser allocated/added a child or changed UTF16")
	}
	if err := h.originalHtmlTitleParsed(title.Runtime, nil); err != nil || collectionReads != 0 {
		t.Fatal("null parsed object should be ignored")
	}
}

func TestLinkDesktopConcreteProviderNewGetterCapturesFieldReceiver(t *testing.T) {
	control := &linkDesktopControlRuntime{}
	created, returned := &linkDesktopControlCollectionState{}, &linkDesktopControlCollectionState{}
	old := &linkDesktopAddUserConcreteCollectionFields{}
	newFields := &linkDesktopAddUserConcreteCollectionFields{Controls: returned}
	current := old
	var events []string
	steps := linkDesktopAddUserConcreteCollectionBodySteps{
		ReadOccasionalFields: func(*linkDesktopControlRuntime) (*linkDesktopAddUserConcreteCollectionFields, error) {
			events = append(events, "read")
			return current, nil
		},
		EnsureOccasionalFields: func(*linkDesktopControlRuntime) error { events = append(events, "ensure"); return nil },
		CreateCollection: func(*linkDesktopControlRuntime) (*linkDesktopControlCollectionState, error) {
			events = append(events, "create")
			current = newFields
			return created, nil
		},
		StoreControls: func(receiver *linkDesktopAddUserConcreteCollectionFields, collection *linkDesktopControlCollectionState) error {
			events = append(events, "store")
			receiver.Controls = collection
			return nil
		},
	}
	got, err := linkDesktopAddUserConcreteGetControls(control, steps)
	if err != nil || got != returned || old.Controls != created || !reflect.DeepEqual(events, []string{"read", "read", "ensure", "read", "create", "store", "read"}) {
		t.Fatalf("captured stfld/late return mismatch: %v/%#v", err, events)
	}
	events = nil
	got, err = linkDesktopAddUserConcreteGetControls(control, steps)
	if err != nil || got != returned || !reflect.DeepEqual(events, []string{"read", "read", "read"}) {
		t.Fatal("ready getter cached a field or reran construction")
	}
	events = nil
	current = nil
	if _, err := linkDesktopAddUserConcreteGetControls(control, steps); err == nil || !reflect.DeepEqual(events, []string{"read", "ensure", "read", "create"}) {
		t.Fatalf("null stfld receiver was checked before Create: %v/%#v", err, events)
	}
}

func TestLinkDesktopConcreteProviderNewSkinUsesDetachedPageArgument(t *testing.T) {
	p := linkDesktopConcreteProviderNewFixture(t)
	value, err := p.construct(linkDesktopAddUserOrderedTextBox.class(), nil)
	if err != nil {
		t.Fatal(err)
	}
	page, err := p.allocate(linkDesktopAddUserOrderedHtmlForm)
	if err != nil {
		t.Fatal(err)
	}
	control := value.Runtime
	control.Life.GetPage = func() (any, error) { t.Fatal("skin queried get_Page"); return nil, nil }
	calls := 0
	boom := errors.New("synthetic localized skin exception")
	steps := linkDesktopAddUserConcreteSkinSteps{
		ApplyControlStyleSheet: func(actualPage, actualControl *linkDesktopControlRuntime) (bool, error) {
			calls++
			if actualPage != page.Runtime || actualControl != control || control.Life.Loading.Parent != nil || control.Life.PageField != nil {
				t.Fatal("skin used foreign/attached control")
			}
			control.Life.Loading.Node.Control.Flags |= 4
			return true, nil
		},
		StyleAlreadyAppliedException: func() error { return boom },
	}
	if err := linkDesktopAddUserConcreteApplyStyleSheetSkin(p, control, page.Runtime, steps); err != nil || control.Life.Loading.Node.Control.Flags != 16388 || calls != 1 {
		t.Fatal("skin did not preserve callback mutation before Set")
	}
	if err := linkDesktopAddUserConcreteApplyStyleSheetSkin(p, control, page.Runtime, steps); err != boom || calls != 1 {
		t.Fatal("duplicate skin reached Page or replaced original exception")
	}
	if err := linkDesktopAddUserConcreteApplyStyleSheetSkin(nil, nil, nil, linkDesktopAddUserConcreteSkinSteps{}); err != nil {
		t.Fatal("null Page branch read Control")
	}
}

func TestLinkDesktopConcreteProviderNewRenderStoreBeforeReadOnly(t *testing.T) {
	p := linkDesktopConcreteProviderNewFixture(t)
	value, err := p.construct(linkDesktopAddUserOrderedHtmlForm.class(), nil)
	if err != nil {
		t.Fatal(err)
	}
	collection, err := linkDesktopAddUserConcreteCreateBaseCollection(value.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	if value.Runtime.Life.Loading.Node.Children != nil || collection.DefaultCapacity != 5 || collection.GrowthFactor != 4 {
		t.Fatal("CreateControlCollection attached early or changed ctor defaults")
	}
	rare := &linkDesktopAddUserConcreteRenderRareFields{}
	method := &linkDesktopAddUserOrderedDelegate{}
	var events []string
	steps := linkDesktopAddUserConcreteRenderMethodSteps{
		RareFieldsEnsured: func(*linkDesktopControlRuntime) (*linkDesktopAddUserConcreteRenderRareFields, error) {
			events = append(events, "rare")
			return rare, nil
		},
		GetControls: func(*linkDesktopControlRuntime) (*linkDesktopControlCollectionState, error) {
			events = append(events, "controls")
			if rare.RenderMethod != method {
				t.Fatal("GetControls preceded render store")
			}
			return collection, nil
		},
		SetReadOnly: func(c *linkDesktopControlCollectionState, key legacy.Text) (legacy.Text, error) {
			events = append(events, "readonly")
			if key.String() != "Collection_readonly_Codeblocks" {
				t.Fatal("raw read-only key was localized/replaced")
			}
			return linkDesktopAddUserConcreteSetCollectionReadOnly(c, key)
		},
	}
	if err := linkDesktopAddUserConcreteSetRenderMethod(value.Runtime, method, steps); err != nil || !reflect.DeepEqual(events, []string{"rare", "controls", "readonly"}) {
		t.Fatal("render setter statement order changed")
	}
	stored := collection.ReadOnlyOwner.ReadOnly[collection.Collection]
	if stored.String() != "Collection_readonly_Codeblocks" {
		t.Fatal("read-only field not on same collection")
	}
	previous, err := linkDesktopAddUserConcreteSetCollectionReadOnly(collection, nil)
	if err != nil || previous.String() != stored.String() || collection.ReadOnlyOwner.ReadOnly[collection.Collection] != nil {
		t.Fatal("read-only setter return/store changed")
	}
	boom := errors.New("synthetic late collection failure")
	events = nil
	steps.GetControls = func(*linkDesktopControlRuntime) (*linkDesktopControlCollectionState, error) {
		events = append(events, "failed-controls")
		return nil, boom
	}
	if err := linkDesktopAddUserConcreteSetRenderMethod(value.Runtime, method, steps); err != boom || rare.RenderMethod != method || !reflect.DeepEqual(events, []string{"rare", "failed-controls"}) {
		t.Fatal("late getter failure rolled back delegate or advanced read-only setter")
	}
}
