package httpapp

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

func linkDesktopEventTailError(t *testing.T, err error, expected *linkDesktopEventNativeError) {
	t.Helper()
	var types []string
	for current := err; current != nil; current = errors.Unwrap(current) {
		switch value := current.(type) {
		case *linkDesktopPageFrameworkFailure:
			types = append(types, value.Type)
		case *linkDesktopEventStateError:
			types = append(types, "System.Web.HttpException")
		case *linkDesktopEventViewStateException:
			types = append(types, "System.Web.UI.ViewStateException")
		default:
			t.Fatal("Unqualified request exception", current)
		}
	}
	if expected == nil {
		if err != nil {
			t.Fatal("Unexpected request exception", types)
		}
		return
	}
	if expected.MAC || !slices.Equal(types, expected.Types) {
		t.Fatal("Actual complete native request exception chain differs", types, expected)
	}
}

// The failed first test reached mode3's first exception, but none of its
// following assertions or modes4..8. Modes0..2 and the15 PASS nodes are sealed.
func linkDesktopEventTailCache(t *testing.T, mode int) {
	t.Helper()
	f := linkDesktopEventTestNative(t)
	row := f.Caches[mode]
	if mode < 3 || mode > 8 || row.Mode != mode {
		t.Fatal("Only the unqualified tail is selected")
	}
	p, _ := linkDesktopEventTestPage(t, f, &f.Flows[0])
	p.MaxPageStateFieldLength = 4
	if mode == 7 || mode == 8 {
		p.MaxPageStateFieldLength = -1
	}
	trace := []string{}
	throw := mode == 7
	p.Persister.RequestValues = func() (any, error) {
		return &linkDesktopPageValueCollection{Get: func(key legacy.Text) (legacy.Text, error) {
			name := key.String()
			trace = append(trace, name)
			if name == "__VIEWSTATEFIELDCOUNT" {
				return linkDesktopEventText(row.Count), nil
			}
			if name == "__VIEWSTATE" && throw {
				throw = false
				return nil, linkDesktopStateFailure("InvalidOperationException", "new event view getter fixture")
			}
			if name == "__VIEWSTATE" && mode == 8 || name == "__VIEWSTATE1" && mode == 6 {
				return nil, nil
			}
			for i, part := range []string{"__VIEWSTATE", "__VIEWSTATE1", "__VIEWSTATE2"} {
				if name == part {
					return legacy.TextFromString("cache-event-" + strconv.Itoa(mode) + "-" + string(rune('a'+i))), nil
				}
			}
			return nil, nil
		}}, nil
	}
	text, err := p.Persister.RequestViewState()
	linkDesktopEventTailError(t, err, row.Error)
	if !reflect.DeepEqual(text, linkDesktopEventText(row.Text)) || p.CachedRequestViewState != row.First.Cached || !reflect.DeepEqual(p.RequestViewState, linkDesktopEventText(row.First.Text)) {
		t.Fatal("Actual first tail cache/partial commit differs", mode)
	}
	again, err := p.Persister.RequestViewState()
	linkDesktopEventTailError(t, err, row.SecondError)
	if !reflect.DeepEqual(again, linkDesktopEventText(row.Again)) || p.CachedRequestViewState != row.Second.Cached || !reflect.DeepEqual(p.RequestViewState, linkDesktopEventText(row.Second.Text)) || !slices.Equal(trace, row.Trace) {
		t.Fatal("Actual tail retry/getter order differs", mode, trace, row.Trace)
	}
}

func TestLinkDesktopEventValidationTailIncrementNegative(t *testing.T) {
	linkDesktopEventTailCache(t, 3)
}
func TestLinkDesktopEventValidationTailIncrementOverflow(t *testing.T) {
	linkDesktopEventTailCache(t, 4)
}
func TestLinkDesktopEventValidationTailIncrementFormat(t *testing.T) {
	linkDesktopEventTailCache(t, 5)
}
func TestLinkDesktopEventValidationTailIncrementMissingPart(t *testing.T) {
	linkDesktopEventTailCache(t, 6)
}
func TestLinkDesktopEventValidationTailIncrementFastGetterCommit(t *testing.T) {
	linkDesktopEventTailCache(t, 7)
}
func TestLinkDesktopEventValidationTailIncrementAbsent(t *testing.T) {
	linkDesktopEventTailCache(t, 8)
}
func TestLinkDesktopEventValidationTailIncrementCauseIdentity(t *testing.T) {
	cause := linkDesktopStateFailure("OverflowException", "independent cause identity fixture")
	text := legacy.TextFromString("tail-cause-state-20261114")
	err := linkDesktopEventThrowViewStateError(cause, text)
	outer, ok := err.(*linkDesktopEventStateError)
	if !ok || errors.Unwrap(outer) != outer.Inner || errors.Unwrap(outer.Inner) != cause || !errors.Is(err, cause) || !slices.Equal(outer.Inner.PersistedState, text) {
		t.Fatal("Supplied InnerException identity/persisted state not preserved")
	}
	text[0] = 'X'
	if outer.Inner.PersistedState[0] == 'X' {
		t.Fatal("Mutable request text was not copied")
	}
}
