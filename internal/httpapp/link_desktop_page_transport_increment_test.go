package httpapp

import (
	"errors"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func TestLinkDesktopPageTransportIncrementCollectionSelection(t *testing.T) {
	for _, verb := range []int32{2, 5, 6} {
		for _, secondTry := range []bool{false, true} {
			for _, exists := range []bool{false, true} {
				var trace []string
				form, query := &linkDesktopPageValueCollection{}, &linkDesktopPageValueCollection{}
				request := &linkDesktopPageTransportRequest{
					HttpVerb:       func() (int32, error) { trace = append(trace, "verb"); return verb, nil },
					HasForm:        func() (bool, error) { trace = append(trace, "hasForm"); return exists, nil },
					HasQueryString: func() (bool, error) { trace = append(trace, "hasQuery"); return exists, nil },
					Form:           func() (*linkDesktopPageValueCollection, error) { trace = append(trace, "form"); return form, nil },
					QueryString:    func() (*linkDesktopPageValueCollection, error) { trace = append(trace, "query"); return query, nil },
				}
				got, err := linkDesktopPageCollectionBasedOnMethod(func() (*linkDesktopPageTransportRequest, error) {
					trace = append(trace, "request")
					return request, nil
				}, secondTry)
				expected := []string{"request", "verb"}
				has, read, want := "hasQuery", "query", query
				if verb == 5 {
					has, read, want = "hasForm", "form", form
				}
				if !secondTry {
					expected = append(expected, "request", has)
				}
				if secondTry || exists {
					expected = append(expected, "request", read)
				} else {
					want = nil
				}
				if err != nil || got != want || !slices.Equal(trace, expected) {
					t.Fatalf("verb=%d second=%v exists=%v: %p %v %v", verb, secondTry, exists, got, err, trace)
				}
			}
		}
	}
}

func newLinkDesktopPageModeFixture(trace *[]string) (linkDesktopPageTransportSteps, *linkDesktopPageValueCollection, map[string]legacy.Text) {
	values := map[string]legacy.Text{}
	collection := &linkDesktopPageValueCollection{
		GetValues: func(key legacy.Text) ([]legacy.Text, error) {
			if key != nil {
				return nil, errors.New("GetValues did not receive CLR null key")
			}
			*trace = append(*trace, "GetValues:null")
			return nil, nil
		},
		Get: func(key legacy.Text) (legacy.Text, error) {
			*trace = append(*trace, "Get:"+key.String())
			return values[key.String()], nil
		},
	}
	request := &linkDesktopPageTransportRequest{QueryStringText: func() (legacy.Text, error) {
		*trace = append(*trace, "QueryStringText")
		return legacy.TextFromString("a=1&b=2"), nil
	}}
	context := &linkDesktopPageTransportContext{
		Request: func() (*linkDesktopPageTransportRequest, error) {
			*trace = append(*trace, "Context.Request")
			return request, nil
		},
		PreventPostBack: func() (bool, error) {
			*trace = append(*trace, "PreventPostBack")
			return false, nil
		},
	}
	steps := linkDesktopPageTransportSteps{
		Context: func() (*linkDesktopPageTransportContext, error) {
			*trace = append(*trace, "Context")
			return context, nil
		},
		Request: func() (*linkDesktopPageTransportRequest, error) {
			*trace = append(*trace, "Page.Request")
			return request, nil
		},
		CollectionBasedOnMethod: func(secondTry bool) (*linkDesktopPageValueCollection, error) {
			if secondTry {
				return nil, errors.New("DeterminePostBackMode must pass false")
			}
			*trace = append(*trace, "Collection:false")
			return collection, nil
		},
		RedirectAssignment: legacy.TextFromString("__redir=1"),
	}
	return steps, collection, values
}

func TestLinkDesktopPageTransportIncrementNamedPresenceAndOrder(t *testing.T) {
	for index, key := range []string{"__VIEWSTATE", "__VIEWSTATEFIELDCOUNT", "__EVENTTARGET"} {
		var trace []string
		steps, collection, values := newLinkDesktopPageModeFixture(&trace)
		values[key] = legacy.Text{}
		got, err := linkDesktopPageDeterminePostBackMode(steps)
		if err != nil || got != collection {
			t.Fatalf("nonnull empty %s: %p %v", key, got, err)
		}
		expected := []string{"Context", "Context.Request", "Context", "PreventPostBack", "Collection:false", "GetValues:null"}
		for _, name := range []string{"__VIEWSTATE", "__VIEWSTATEFIELDCOUNT", "__EVENTTARGET"}[:index+1] {
			expected = append(expected, "Get:"+name)
		}
		expected = append(expected, "Page.Request", "QueryStringText")
		if !slices.Equal(trace, expected) {
			t.Fatalf("%s order: %v", key, trace)
		}
	}
	var trace []string
	steps, _, values := newLinkDesktopPageModeFixture(&trace)
	values["bt_ok"] = legacy.TextFromString("save")
	steps.Request = nil
	if got, err := linkDesktopPageDeterminePostBackMode(steps); got != nil || err != nil {
		t.Fatalf("a submit field alone is not Page postback: %p %v", got, err)
	}
}

func TestLinkDesktopPageTransportIncrementUnnamedAndRawRedirect(t *testing.T) {
	for _, vector := range []struct {
		unnamed string
		query   string
		want    bool
	}{
		{"__VIEWSTATEsuffix", "a=1", true}, {"__EVENTTARGET", "a=1", true},
		{"__viewstate", "a=1", false}, {"__EVENTTARGETsuffix", "a=1", false},
		{"__VIEWSTATE", "x=prefix__redir=1suffix", false},
		{"__VIEWSTATE", "__redir=10", false}, {"__VIEWSTATE", "__REDIR=1", true},
		{"__VIEWSTATE", "%5f%5fredir=1", true}, {"__VIEWSTATE", "__redir%3d1", true},
	} {
		var trace []string
		steps, collection, _ := newLinkDesktopPageModeFixture(&trace)
		collection.GetValues = func(legacy.Text) ([]legacy.Text, error) {
			return []legacy.Text{legacy.TextFromString(vector.unnamed)}, nil
		}
		steps.Request = func() (*linkDesktopPageTransportRequest, error) {
			return &linkDesktopPageTransportRequest{QueryStringText: func() (legacy.Text, error) { return legacy.TextFromString(vector.query), nil }}, nil
		}
		got, err := linkDesktopPageDeterminePostBackMode(steps)
		if err != nil || (got == collection) != vector.want {
			t.Fatalf("%+v: %p %v", vector, got, err)
		}
	}
}

func TestLinkDesktopPageTransportIncrementEarlyStopsAndErrors(t *testing.T) {
	if got, err := linkDesktopPageDeterminePostBackMode(linkDesktopPageTransportSteps{Context: func() (*linkDesktopPageTransportContext, error) {
		return &linkDesktopPageTransportContext{Request: func() (*linkDesktopPageTransportRequest, error) { return nil, nil }}, nil
	}}); got != nil || err != nil {
		t.Fatalf("missing request stops before other adapters: %p %v", got, err)
	}
	var trace []string
	steps, collection, _ := newLinkDesktopPageModeFixture(&trace)
	context, _ := steps.Context()
	trace = nil
	context.PreventPostBack = func() (bool, error) { return true, nil }
	steps.CollectionBasedOnMethod = nil
	if got, err := linkDesktopPageDeterminePostBackMode(steps); got != nil || err != nil {
		t.Fatalf("prevent postback short circuit: %p %v", got, err)
	}
	context.PreventPostBack = func() (bool, error) { return false, nil }
	steps.CollectionBasedOnMethod = func(bool) (*linkDesktopPageValueCollection, error) { return collection, nil }
	collection.GetValues = func(legacy.Text) ([]legacy.Text, error) { return []legacy.Text{nil}, nil }
	_, err := linkDesktopPageDeterminePostBackMode(steps)
	var failure *linkDesktopPageFrameworkFailure
	if !errors.As(err, &failure) || failure.Type != "System.NullReferenceException" {
		t.Fatalf("null unnamed receiver must fail: %v", err)
	}
	stop := errors.New("collection getter failed")
	collection.GetValues = func(legacy.Text) ([]legacy.Text, error) { return nil, stop }
	if _, err := linkDesktopPageDeterminePostBackMode(steps); !errors.Is(err, stop) {
		t.Fatalf("getter error lost: %v", err)
	}
}

func TestLinkDesktopPageTransportIncrementIsPostBackPriority(t *testing.T) {
	state := linkDesktopPagePostBackState{CrossPagePostBack: true, PageFlag8: true, LayoutChanged: true}
	if got, err := linkDesktopPageIsPostBack(state); got || err != nil {
		t.Fatalf("missing collection before cross-page: %v %v", got, err)
	}
	state.RequestValues = &linkDesktopPageValueCollection{}
	if got, err := linkDesktopPageIsPostBack(state); !got || err != nil {
		t.Fatalf("cross-page before flags/MAC/context/layout: %v %v", got, err)
	}
	state.CrossPagePostBack = false
	if got, err := linkDesktopPageIsPostBack(state); got || err != nil {
		t.Fatalf("flag8 before MAC/context: %v %v", got, err)
	}
	state.PageFlag8 = false
	state.ViewStateMacErrorWasSuppressed = func() (bool, error) { return true, nil }
	if got, err := linkDesktopPageIsPostBack(state); got || err != nil {
		t.Fatalf("suppressed MAC before context: %v %v", got, err)
	}
	state.ViewStateMacErrorWasSuppressed = func() (bool, error) { return false, nil }
	state.Context = func() (*linkDesktopPageTransportContext, error) {
		return &linkDesktopPageTransportContext{ServerExecuteDepth: func() (int32, error) { return 0, nil }}, nil
	}
	for _, changed := range []bool{false, true} {
		state.LayoutChanged = changed
		if got, err := linkDesktopPageIsPostBack(state); got == changed || err != nil {
			t.Fatalf("layout=%v: %v %v", changed, got, err)
		}
	}
}

func TestLinkDesktopPageTransportIncrementFreshHandlerIdentity(t *testing.T) {
	pageType := &linkDesktopPageTypeToken{name: "original Page type"}
	otherType := &linkDesktopPageTypeToken{name: "different Handler type"}
	for _, handlerType := range []*linkDesktopPageTypeToken{pageType, otherType} {
		var trace []string
		context := &linkDesktopPageTransportContext{ServerExecuteDepth: func() (int32, error) { trace = append(trace, "depth"); return 1, nil }}
		context.Handler = func() (*linkDesktopPageTransportHandler, error) {
			trace = append(trace, "handler")
			return &linkDesktopPageTransportHandler{GetType: func() (*linkDesktopPageTypeToken, error) {
				trace = append(trace, "handlerType")
				return handlerType, nil
			}}, nil
		}
		state := linkDesktopPagePostBackState{
			RequestValues:                  &linkDesktopPageValueCollection{},
			ViewStateMacErrorWasSuppressed: func() (bool, error) { trace = append(trace, "MAC"); return false, nil },
			Context: func() (*linkDesktopPageTransportContext, error) {
				trace = append(trace, "context")
				return context, nil
			},
			GetType: func() (*linkDesktopPageTypeToken, error) { trace = append(trace, "pageType"); return pageType, nil },
		}
		got, err := linkDesktopPageIsPostBack(state)
		if err != nil || got != (pageType == handlerType) || !slices.Equal(trace, []string{"MAC", "context", "depth", "context", "handler", "pageType", "context", "handler", "handlerType"}) {
			t.Fatalf("fresh receiver/type order: %v %v %v", got, err, trace)
		}
		calls := 0
		context.Handler = func() (*linkDesktopPageTransportHandler, error) {
			calls++
			if calls == 1 {
				return &linkDesktopPageTransportHandler{}, nil
			}
			return nil, nil
		}
		_, err = linkDesktopPageIsPostBack(state)
		var failure *linkDesktopPageFrameworkFailure
		if !errors.As(err, &failure) || failure.Type != "System.NullReferenceException" || calls != 2 {
			t.Fatalf("fresh null Handler did not fail: %d %v", calls, err)
		}
	}
}
