package httpapp

import (
	"errors"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

// Markers, virtual/native callbacks, resource text and thrown errors are
// SYNTHETIC. These tests qualify only the two saved entry bodies, not actual
// CLR delegate identity, effective slots, localized exceptions or a real Page.
func TestLinkDesktopDelegateEntryFirstNullShortCircuits(t *testing.T) {
	source, value := &struct{ ID int }{1}, &struct{ ID int }{2}
	var pointer *struct{ ID int }
	var text legacy.Text
	var dictionary map[string]int
	steps := linkDesktopDelegateEntrySteps{
		CombineImpl:        func(any, any) (any, error) { t.Fatal("null Combine entered callvirt"); return nil, nil },
		RemoveImpl:         func(any, any) (any, error) { t.Fatal("null Remove entered callvirt"); return nil, nil },
		InternalEqualTypes: func(any, any) (bool, error) { t.Fatal("null Remove entered native type test"); return false, nil },
	}
	for _, null := range []any{nil, pointer, text, dictionary} {
		if got, err := linkDesktopDelegateCombine(null, value, steps); err != nil || got != value {
			t.Fatalf("left-null Combine did not return its unchanged right: %v", err)
		}
		if got, err := linkDesktopDelegateRemove(null, value, steps); err != nil || got != nil {
			t.Fatalf("source-null Remove did not return null: %v", err)
		}
		if got, err := linkDesktopDelegateRemove(source, null, steps); err != nil || got != source {
			t.Fatalf("value-null Remove did not return its unchanged source: %v", err)
		}
	}
	if got, err := linkDesktopDelegateCombine(nil, pointer, linkDesktopDelegateEntrySteps{}); err != nil || got != pointer {
		t.Fatal("Combine normalized the returned typed-null right instead of returning arg1")
	}
	if got, err := linkDesktopDelegateRemove(nil, nil, linkDesktopDelegateEntrySteps{}); err != nil || got != nil {
		t.Fatal("Remove reversed its source-null and value-null short circuits")
	}
}

func TestLinkDesktopDelegateEntryFirstCombineVirtualOnly(t *testing.T) {
	left, right, combined := &struct{ ID int }{1}, &struct{ ID int }{2}, &struct{ ID int }{3}
	boom := errors.New("synthetic CombineImpl failure")
	steps := linkDesktopDelegateEntrySteps{
		InternalEqualTypes: func(any, any) (bool, error) { t.Fatal("Combine invented an entry type test"); return false, nil },
		RemoveImpl:         func(any, any) (any, error) { t.Fatal("Combine selected RemoveImpl"); return nil, nil },
	}
	for _, test := range []struct {
		right   any
		result  any
		failure error
	}{
		{right, combined, nil},
		{nil, left, nil},
		{right, combined, boom},
	} {
		calls := 0
		steps.CombineImpl = func(receiver, value any) (any, error) {
			calls++
			if receiver != left || value != test.right {
				t.Fatal("Combine changed the retained receiver or arg1")
			}
			return test.result, test.failure
		}
		got, err := linkDesktopDelegateCombine(left, test.right, steps)
		if calls != 1 || got != test.result || err != test.failure {
			t.Fatal("Combine skipped callvirt or changed its result/failure")
		}
	}
}

func TestLinkDesktopDelegateEntryFirstRemoveTypeGateAndVirtual(t *testing.T) {
	source, value, removed := &struct{ ID int }{1}, &struct{ ID int }{2}, &struct{ ID int }{3}
	nativeFailure := errors.New("synthetic InternalEqualTypes failure")
	virtualFailure := errors.New("synthetic RemoveImpl failure")
	for _, test := range []struct {
		typeFailure    error
		virtualFailure error
	}{
		{},
		{typeFailure: nativeFailure},
		{virtualFailure: virtualFailure},
	} {
		trace := []string{}
		steps := linkDesktopDelegateEntrySteps{
			InternalEqualTypes: func(a, b any) (bool, error) {
				trace = append(trace, "types")
				if a != source || b != value {
					t.Fatal("Remove changed native call arguments")
				}
				return true, test.typeFailure
			},
			RemoveImpl: func(a, b any) (any, error) {
				trace = append(trace, "remove")
				if a != source || b != value {
					t.Fatal("Remove changed virtual receiver or arg1")
				}
				return removed, test.virtualFailure
			},
			GetResourceString: func(legacy.Text) (legacy.Text, error) {
				t.Fatal("matching types entered mismatch resource branch")
				return nil, nil
			},
		}
		got, err := linkDesktopDelegateRemove(source, value, steps)
		if test.typeFailure != nil {
			if got != nil || err != nativeFailure || !slices.Equal(trace, []string{"types"}) {
				t.Fatal("failed native call reached virtual removal or changed failure")
			}
		} else if got != removed || err != test.virtualFailure || !slices.Equal(trace, []string{"types", "remove"}) {
			t.Fatal("Remove virtual path changed ordering, return or failure")
		}
	}
}

func TestLinkDesktopDelegateEntryFirstMismatchResourceConstructorAndFailures(t *testing.T) {
	source, value := &struct{ ID int }{1}, &struct{ ID int }{2}
	resourceFailure := errors.New("synthetic GetResourceString failure")
	constructorFailure := errors.New("synthetic ArgumentException constructor failure")
	thrown := errors.New("synthetic constructed ArgumentException object")
	// A lone surrogate keeps this fixture from silently testing UTF-8 decoding.
	message := legacy.Text{0x0041, 0xD800, 0x0000, 0xDC00}
	for _, test := range []struct {
		resourceFailure    error
		constructorFailure error
	}{
		{},
		{resourceFailure: resourceFailure},
		{constructorFailure: constructorFailure},
	} {
		trace := []string{}
		mutation := 0
		steps := linkDesktopDelegateEntrySteps{
			InternalEqualTypes: func(a, b any) (bool, error) {
				trace = append(trace, "types")
				if a != source || b != value {
					t.Fatal("mismatch native call arguments changed")
				}
				return false, nil
			},
			GetResourceString: func(key legacy.Text) (legacy.Text, error) {
				trace = append(trace, "resource")
				mutation++
				if !slices.Equal(key, legacy.TextFromString("Arg_DlgtTypeMis")) {
					t.Fatal("saved resource key was replaced by guessed exception text")
				}
				return message, test.resourceFailure
			},
			NewArgumentException: func(got legacy.Text) (error, error) {
				trace = append(trace, "ctor")
				mutation++
				if !slices.Equal(got, message) || &got[0] != &message[0] {
					t.Fatal("constructor did not receive the original UTF-16 resource result")
				}
				return thrown, test.constructorFailure
			},
			RemoveImpl: func(any, any) (any, error) { t.Fatal("mismatch called RemoveImpl"); return nil, nil },
		}
		got, err := linkDesktopDelegateRemove(source, value, steps)
		expectedFailure, expectedTrace, expectedMutation := thrown, []string{"types", "resource", "ctor"}, 2
		if test.resourceFailure != nil {
			expectedFailure, expectedTrace, expectedMutation = resourceFailure, []string{"types", "resource"}, 1
		} else if test.constructorFailure != nil {
			expectedFailure = constructorFailure
		}
		if got != nil || err != expectedFailure || !slices.Equal(trace, expectedTrace) || mutation != expectedMutation {
			t.Fatal("mismatch reordered calls, changed thrown identity or rolled back late side effects")
		}
	}
}

func TestLinkDesktopDelegateEntryFirstMissingBindingsRemainPending(t *testing.T) {
	source, value := &struct{ ID int }{1}, &struct{ ID int }{2}
	if _, err := linkDesktopDelegateCombine(source, value, linkDesktopDelegateEntrySteps{}); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("missing CombineImpl was treated as success")
	}
	for _, test := range []struct {
		steps    linkDesktopDelegateEntrySteps
		expected []string
	}{
		{},
		{steps: linkDesktopDelegateEntrySteps{InternalEqualTypes: func(any, any) (bool, error) { return true, nil }}, expected: []string{"types"}},
		{steps: linkDesktopDelegateEntrySteps{InternalEqualTypes: func(any, any) (bool, error) { return false, nil }}, expected: []string{"types"}},
		{steps: linkDesktopDelegateEntrySteps{InternalEqualTypes: func(any, any) (bool, error) { return false, nil }, GetResourceString: func(legacy.Text) (legacy.Text, error) { return nil, nil }}, expected: []string{"types", "resource"}},
	} {
		trace := []string{}
		steps := test.steps
		if original := steps.InternalEqualTypes; original != nil {
			steps.InternalEqualTypes = func(a, b any) (bool, error) { trace = append(trace, "types"); return original(a, b) }
		}
		if original := steps.GetResourceString; original != nil {
			steps.GetResourceString = func(key legacy.Text) (legacy.Text, error) { trace = append(trace, "resource"); return original(key) }
		}
		got, err := linkDesktopDelegateRemove(source, value, steps)
		if got != nil || !errors.Is(err, errLinkDesktopStateObjectPending) || !slices.Equal(trace, test.expected) {
			t.Fatal("missing Remove binding guessed a result or skipped required earlier calls")
		}
	}
}

type linkDesktopDelegateEntrySyntheticError struct{ Label string }

func (e *linkDesktopDelegateEntrySyntheticError) Error() string { return e.Label }

func TestLinkDesktopDelegateEntryFirstNullThrowAndResourceReference(t *testing.T) {
	source, value := &struct{ ID int }{1}, &struct{ ID int }{2}
	var typedNull *linkDesktopDelegateEntrySyntheticError
	thrown := errors.New("synthetic exception from null/empty resource")
	for _, test := range []struct {
		message         legacy.Text
		thrown          error
		expectNullThrow bool
	}{
		{message: nil, thrown: thrown},
		{message: legacy.Text{}, thrown: thrown},
		{message: nil, expectNullThrow: true},
		{message: legacy.Text{}, thrown: typedNull, expectNullThrow: true},
	} {
		constructorCalls := 0
		steps := linkDesktopDelegateEntrySteps{
			InternalEqualTypes: func(any, any) (bool, error) { return false, nil },
			GetResourceString:  func(legacy.Text) (legacy.Text, error) { return test.message, nil },
			NewArgumentException: func(message legacy.Text) (error, error) {
				constructorCalls++
				if (message == nil) != (test.message == nil) || !slices.Equal(message, test.message) {
					t.Fatal("null/empty resource reference was normalized before construction")
				}
				return test.thrown, nil
			},
		}
		got, err := linkDesktopDelegateRemove(source, value, steps)
		if got != nil || constructorCalls != 1 {
			t.Fatal("mismatch skipped construction or returned a delegate")
		}
		if test.expectNullThrow {
			var failure *linkDesktopPageFrameworkFailure
			if !errors.As(err, &failure) || failure.Type != "System.NullReferenceException" || failure.Operation != "Delegate.Remove throw null" {
				t.Fatal("throw null invented a successful no-op or wrong failure")
			}
		} else if err != thrown {
			t.Fatal("constructed exception identity changed")
		}
	}
}
