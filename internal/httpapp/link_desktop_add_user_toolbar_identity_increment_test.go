package httpapp

import (
	"errors"
	"testing"
)

// Each test gets independent application/registry fixtures. Core runtime owners
// and injected failure callbacks are synthetic; these tests do not qualify the
// missing Page/FTB lifecycle, live toolbar mutation, HTTP or SQL save/readback.
func linkDesktopToolbarIdentityFirstProviderFixture(t *testing.T) *linkDesktopAddUserOrderedProvider {
	t.Helper()
	tree := &linkDesktopControlTreeOwner{}
	life := &linkDesktopControlLifecycleOwner{TreeOwner: tree}
	p, err := newLinkDesktopAddUserOrderedProvider(&linkDesktopControlRuntimeOwner{Lifecycle: life}, linkDesktopAddUserOrderedProviderSteps{})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLinkDesktopToolbarIdentityFirstApplicationStaticSharing(t *testing.T) {
	domain := &linkDesktopAddUserToolbarArrayStatics{}
	p := linkDesktopToolbarIdentityFirstProviderFixture(t)
	h, err := newLinkDesktopAddUserToolbarIdentityHost(p, linkDesktopAddUserToolbarIdentitySteps{ReadEmptyArray: domain.readEmptyArray})
	if err != nil || domain.emptyArray != nil {
		t.Fatalf("binding initialized static fields early: %v", err)
	}
	first, err := p.Steps.NewToolbarList()
	if err != nil {
		t.Fatal(err)
	}
	second, err := p.Steps.NewToolbarList()
	if err != nil {
		t.Fatal(err)
	}
	firstFields, err := h.listFields(first)
	if err != nil {
		t.Fatal(err)
	}
	secondFields, err := h.listFields(second)
	if err != nil {
		t.Fatal(err)
	}
	if first == second || firstFields.ItemArray == nil || secondFields.ItemArray == nil || firstFields.ItemArray == secondFields.ItemArray || firstFields.Index != -1 || secondFields.Index != -1 || first.Values != nil || second.Values != nil {
		t.Fatal("ToolbarList/ArrayList identity, index or unused Values changed")
	}
	firstArray, err := h.arrayConstructorFields(firstFields.ItemArray)
	if err != nil {
		t.Fatal(err)
	}
	secondArray, err := h.arrayConstructorFields(secondFields.ItemArray)
	if err != nil {
		t.Fatal(err)
	}
	shared, err := domain.readEmptyArray()
	if err != nil || shared == nil || shared.Values == nil || len(shared.Values) != 0 || firstArray.Items != shared || secondArray.Items != shared {
		t.Fatal("constructors did not preserve the same nonnull static Object[0]")
	}
	if firstArray.Object.Buffer == nil || secondArray.Object.Buffer == nil || len(firstArray.Object.Buffer) != 0 || len(secondArray.Object.Buffer) != 0 || firstArray.Object.Size != 0 || secondArray.Object.Size != 0 || firstArray.Object.Version != 0 || secondArray.Object.Version != 0 {
		t.Fatal("ArrayList allocation zeros/static backing changed")
	}
	// The same application domain, not the request-local identity host, owns
	// this reference. A second request must not allocate a second emptyArray.
	otherProvider := linkDesktopToolbarIdentityFirstProviderFixture(t)
	other, err := newLinkDesktopAddUserToolbarIdentityHost(otherProvider, linkDesktopAddUserToolbarIdentitySteps{ReadEmptyArray: domain.readEmptyArray})
	if err != nil {
		t.Fatal(err)
	}
	third, err := otherProvider.Steps.NewToolbarList()
	if err != nil {
		t.Fatal(err)
	}
	thirdFields, err := other.listFields(third)
	if err != nil {
		t.Fatal(err)
	}
	thirdArray, err := other.arrayConstructorFields(thirdFields.ItemArray)
	if err != nil || third == first || third == second || thirdFields.ItemArray == firstFields.ItemArray || thirdFields.ItemArray == secondFields.ItemArray || thirdArray.Items != shared || domain.emptyArray != shared {
		t.Fatal("request-local constructor replaced application static identity")
	}
}

func TestLinkDesktopToolbarIdentityFirstReadFailureDoesNotCommitFields(t *testing.T) {
	p := linkDesktopToolbarIdentityFirstProviderFixture(t)
	boom := errors.New("synthetic static-field read failure")
	returned := &linkDesktopAddUserToolbarObjectArray{Values: make([]any, 0)}
	h, err := newLinkDesktopAddUserToolbarIdentityHost(p, linkDesktopAddUserToolbarIdentitySteps{})
	if err != nil {
		t.Fatal(err)
	}
	reads := 0
	h.Steps.ReadEmptyArray = func() (*linkDesktopAddUserToolbarObjectArray, error) {
		reads++
		if len(h.Lists) != 1 || len(h.Arrays) != 1 {
			t.Fatal("static read moved before ToolbarList/ArrayList allocation")
		}
		for _, fields := range h.Lists {
			if fields.ItemArray != nil || fields.Index != 0 || fields.ConstructorDone {
				t.Fatal("ToolbarList fields committed before static read")
			}
		}
		for _, fields := range h.Arrays {
			if fields.Items != nil || fields.Object.Buffer != nil || fields.Object.Size != 0 || fields.Object.Version != 0 {
				t.Fatal("ArrayList fields committed before static read")
			}
		}
		return returned, boom
	}
	result, err := p.Steps.NewToolbarList()
	if result != nil || err != boom || reads != 1 || len(h.Lists) != 1 || len(h.Arrays) != 1 {
		t.Fatalf("failed ctor returned success or discarded allocation: %v", err)
	}
	for object, fields := range h.Lists {
		if object.Values != nil || fields.ItemArray != nil || fields.Index != 0 || fields.ConstructorDone {
			t.Fatal("failed newobj committed ToolbarList itemArray/index")
		}
	}
	for _, fields := range h.Arrays {
		if fields.Items != nil || fields.Object.Buffer != nil || fields.Object.Size != 0 || fields.Object.Version != 0 {
			t.Fatal("failed ldsfld committed the nonnull returned value")
		}
	}
}

func TestLinkDesktopToolbarIdentityFirstFTBStoreSurvivesBaseFailure(t *testing.T) {
	p := linkDesktopToolbarIdentityFirstProviderFixture(t)
	domain := &linkDesktopAddUserToolbarArrayStatics{}
	h, err := newLinkDesktopAddUserToolbarIdentityHost(p, linkDesktopAddUserToolbarIdentitySteps{ReadEmptyArray: domain.readEmptyArray})
	if err != nil {
		t.Fatal(err)
	}
	boom := errors.New("synthetic Control base constructor failure")
	baseCalls, completedCalls := 0, 0
	p.Steps.ObjectConstructor = func(object *linkDesktopAddUserOrderedObject) error {
		baseCalls++
		if object == nil || object.Kind != linkDesktopAddUserOrderedEditor || p.Objects[object.Runtime] != object || object.Toolbars == nil {
			t.Fatal("Control base ctor ran before FTB Toolbars store")
		}
		fields, err := h.listFields(object.Toolbars)
		if err != nil || fields.Index != -1 || fields.ItemArray == nil || object.Toolbars.Values != nil || object.ConstructorDone || object.AdapterInstalled {
			t.Fatal("FTB store did not retain the completed actual ToolbarList")
		}
		if object.Runtime.Life.Loading.Node.Control.Flags != 0 || object.Runtime.Life.Loading.Node.Control.Bag != nil || object.Runtime.Life.Loading.Node.Children != nil {
			t.Fatal("base constructor effects appeared before the injected failure")
		}
		return boom
	}
	p.Steps.SetFlags = func(*linkDesktopControlState, uint32) error {
		t.Fatal("naming flags ran after failed Object constructor")
		return nil
	}
	p.Steps.InstallCompleted = func(*linkDesktopAddUserOrderedObject) error {
		completedCalls++
		return nil
	}
	value, err := p.construct(linkDesktopAddUserOrderedEditor.class(), nil)
	if err != boom || value.Runtime == nil || baseCalls != 1 || completedCalls != 0 || len(h.Lists) != 1 || len(h.Arrays) != 1 {
		t.Fatalf("FTB late failure lost allocation or advanced ctor: %v", err)
	}
	object := p.Objects[value.Runtime]
	if object == nil || object.Toolbars == nil || object.ConstructorDone || object.AdapterInstalled || object.Runtime.Life.Loading.Node.Control.Flags != 0 {
		t.Fatal("FTB failure rolled back Toolbars or completed the failed constructor")
	}
	fields, err := h.listFields(object.Toolbars)
	if err != nil {
		t.Fatal(err)
	}
	array, err := h.arrayConstructorFields(fields.ItemArray)
	if err != nil || array.Items != domain.emptyArray || fields.Index != -1 || object.Toolbars.Values != nil {
		t.Fatal("late base failure changed committed ToolbarList/static identities")
	}
}
