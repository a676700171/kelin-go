package render

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func tailRenderTestState() *auth.WAPBookViewState {
	s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState(), Ad: &auth.WAPAdShowModel{ThreeShowDown: legacy.TextFromString("AD")}}
	body := legacy.TextFromString("prefix<div class=\"subtitle\">body")
	s.HTML = &body
	s.DownLink = legacy.TextFromString("LINK")
	s.ERROR = legacy.TextFromString("ERROR")
	s.View = legacy.TextFromString("unrelated original field")
	return s
}

func TestWAPBookViewTailEndNormalAndFailureNeverContinue(t *testing.T) {
	for _, endError := range []error{nil, errors.New("actual transport End failure")} {
		s := tailRenderTestState()
		var events []string
		p := WAPBookViewTailRenderSteps{
			Web:     legacy.TextFromString("[view]"),
			IndexOf: func(legacy.Text, legacy.Text) (int, error) { events = append(events, "index"); return 6, nil },
			Clear:   func() error { events = append(events, "clear"); return nil },
			Convert: func(value legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
				events = append(events, "convert")
				return value, nil
			},
			Write: func(value legacy.Text) error { events = append(events, "write"); return nil },
			End:   func() error { events = append(events, "end"); return endError },
			Down:  func(*auth.WAPWMLContext) (legacy.Text, error) { t.Fatal("WEB End continued to Down"); return nil, nil },
			GetVS: func(*auth.WAPWMLContext) (legacy.Text, error) { t.Fatal("WEB End continued to GetVS"); return nil, nil },
		}
		before := s.HTML.String()
		ended, err := AppendWAPBookViewTail(s, false, p)
		if !ended || err != endError || !reflect.DeepEqual(events, []string{"index", "clear", "convert", "write", "end"}) || s.HTML.String() != before || s.View.String() != "unrelated original field" {
			t.Fatal("End lifecycle/error identity or original fields changed", ended, err, events)
		}
	}
}

func TestWAPBookViewTailMissingCallbacksRemainLazyPending(t *testing.T) {
	for _, c := range []struct {
		name    string
		web     bool
		missing string
		events  []string
	}{
		{"normal-vs", false, "vs", nil}, {"normal-convert", false, "convert", []string{"vs"}}, {"normal-write", false, "write", []string{"vs", "convert"}}, {"normal-down", false, "down", []string{"vs", "convert", "write"}},
		{"web-index", true, "index", nil}, {"web-clear", true, "clear", []string{"index"}}, {"web-convert", true, "convert", []string{"index", "clear"}}, {"web-write", true, "write", []string{"index", "clear", "convert"}}, {"web-end", true, "end", []string{"index", "clear", "convert", "write"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := tailRenderTestState()
			var events []string
			p := WAPBookViewTailRenderSteps{Web: legacy.Text{}}
			if c.web {
				p.Web = legacy.TextFromString("[view]")
			}
			p.IndexOf = func(legacy.Text, legacy.Text) (int, error) { events = append(events, "index"); return 6, nil }
			p.Clear = func() error { events = append(events, "clear"); return nil }
			p.End = func() error { events = append(events, "end"); return nil }
			p.Convert = func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
				events = append(events, "convert")
				return v, nil
			}
			p.Write = func(legacy.Text) error { events = append(events, "write"); return nil }
			p.GetVS = func(*auth.WAPWMLContext) (legacy.Text, error) { events = append(events, "vs"); return nil, nil }
			p.Down = func(*auth.WAPWMLContext) (legacy.Text, error) { events = append(events, "down"); return nil, nil }
			switch c.missing {
			case "index":
				p.IndexOf = nil
			case "clear":
				p.Clear = nil
			case "end":
				p.End = nil
			case "convert":
				p.Convert = nil
			case "write":
				p.Write = nil
			case "vs":
				p.GetVS = nil
			case "down":
				p.Down = nil
			}
			ended, err := AppendWAPBookViewTail(s, false, p)
			if ended || !errors.Is(err, auth.ErrWAPBookViewPending) || !reflect.DeepEqual(events, c.events) {
				t.Fatal("missing lazy dependency converted to completion or ran later callbacks", ended, err, events, c.events)
			}
		})
	}
}

func TestWAPBookViewTailVSAppendKeepsOriginalEvaluatedReceiver(t *testing.T) {
	s := tailRenderTestState()
	original := s.HTML
	replacement := legacy.TextFromString("replacement:")
	p := WAPBookViewTailRenderSteps{Web: legacy.Text{},
		GetVS: func(*auth.WAPWMLContext) (legacy.Text, error) {
			s.HTML = &replacement
			return legacy.TextFromString("VS"), nil
		},
		Convert: func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) { return v, nil },
		Write:   func(legacy.Text) error { return nil }, Down: func(*auth.WAPWMLContext) (legacy.Text, error) { return nil, nil },
	}
	ended, err := AppendWAPBookViewTail(s, false, p)
	if err != nil || ended || original.String() != "prefix<div class=\"subtitle\">bodyAD<div class=\"mylink\">LINKVS" || replacement.String() != "replacement:</div>ERROR" {
		t.Fatal("helper changed the already evaluated Append receiver", original.String(), replacement.String(), err)
	}
}
