package render

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
)

// Independently transcribed from saved gourl.asp, not built from production
// literal segments. This is a SOURCE fixture, not a native ASP response.
const linkClassicGoURLSourceBody = "<?xml version=\"1.0\" encoding=\"utf-8\"?><!DOCTYPE wml PUBLIC \"-//WAPFORUM//DTD WML 1.1//EN\" \"http://www.wapforum.org/DTD/wml_1.1.xml\">\r\n<wml>\r\n<head>\r\n<meta http-equiv=\"Cache-Control\" content=\"max-age=0\"/>\r\n<meta http-equiv=\"Cache-Control\" content=\"no-cache\"/>\r\n</head>\r\n<card id=\"main\" title=\"\u8bf7\u7a0d\u540e\" ontimer=\"http://MiXeD.example:8080/link/gourl.aspx?id=raw\"&<\">\r\n<timer value=\"10\"/>  \r\n<p align=\"left\">\r\n\u8bf7\u7a0d\u540e\uff0c\u6b63\u5728\u8f6c\u5411\u4e2d...\r\n</p>\r\n</card>\r\n</wml>"

func TestLinkClassicGoURLRenderSourceIncrement(t *testing.T) {
	t.Run("exact-source-body-through-opaque-value-adapter", func(t *testing.T) {
		start, id := new(int), new(int)
		s := &auth.LinkClassicGoURLState{HTTPStart: start, ID: id}
		var output strings.Builder
		var events []string
		p := LinkClassicGoURLRenderSteps{
			WriteLiteral: func(v string) error {
				events = append(events, "literal")
				output.WriteString(v)
				return nil
			},
			WriteValue: func(v any) error {
				if v == start {
					events = append(events, "start")
					output.WriteString("http://MiXeD.example:8080/")
				} else if v == id {
					events = append(events, "id")
					output.WriteString("raw\"&<")
				} else {
					t.Fatal("opaque value changed")
				}
				return nil
			},
		}
		if err := RenderLinkClassicGoURL(s, p); err != nil {
			t.Fatal(err)
		}
		if output.String() != linkClassicGoURLSourceBody || !reflect.DeepEqual(events, []string{"literal", "start", "literal", "id", "literal"}) {
			t.Fatalf("body %q events %v", output.String(), events)
		}
	})
	t.Run("each-expression-reads-current-state-after-preceding-output", func(t *testing.T) {
		start, id := new(int), new(int)
		s := &auth.LinkClassicGoURLState{HTTPStart: "old start", ID: "old id"}
		literals, values := 0, 0
		p := LinkClassicGoURLRenderSteps{
			WriteLiteral: func(string) error {
				literals++
				if literals == 1 {
					s.HTTPStart = start
				}
				if literals == 2 {
					s.ID = id
				}
				return nil
			},
			WriteValue: func(v any) error {
				values++
				if values == 1 && v != start || values == 2 && v != id || values > 2 {
					t.Fatal("expression was snapshotted before preceding output")
				}
				return nil
			},
		}
		if err := RenderLinkClassicGoURL(s, p); err != nil || literals != 3 || values != 2 {
			t.Fatalf("error %v literals %d values %d", err, literals, values)
		}
	})
	t.Run("nil-and-typed-nil-values-are-forwarded-not-coerced", func(t *testing.T) {
		var id *int
		s := &auth.LinkClassicGoURLState{HTTPStart: nil, ID: id}
		calls := 0
		p := LinkClassicGoURLRenderSteps{
			WriteLiteral: func(string) error { return nil },
			WriteValue: func(v any) error {
				calls++
				if calls == 1 && v != nil || calls == 2 && v != s.ID || calls > 2 {
					t.Fatal("Variant value normalized")
				}
				return nil
			},
		}
		if err := RenderLinkClassicGoURL(s, p); err != nil || calls != 2 {
			t.Fatalf("error %v calls %d", err, calls)
		}
	})
}

func TestLinkClassicGoURLRenderFailureIncrement(t *testing.T) {
	for failAt := 1; failAt <= 5; failAt++ {
		t.Run([]string{"prefix", "start", "middle", "id", "tail"}[failAt-1], func(t *testing.T) {
			failure := errors.New("Classic render fixture boundary")
			var events []string
			record := func(event string) error {
				events = append(events, event)
				if len(events) == failAt {
					return failure
				}
				return nil
			}
			s := &auth.LinkClassicGoURLState{HTTPStart: "start", ID: "id"}
			p := LinkClassicGoURLRenderSteps{
				WriteLiteral: func(string) error { return record("literal") },
				WriteValue: func(v any) error {
					return record(v.(string))
				},
			}
			err := RenderLinkClassicGoURL(s, p)
			want := []string{"literal", "start", "literal", "id", "literal"}[:failAt]
			if err != failure || !reflect.DeepEqual(events, want) || s.HTTPStart != "start" || s.ID != "id" {
				t.Fatalf("error %v events %v state %#v", err, events, s)
			}
		})
	}
}

func TestLinkClassicGoURLRenderPendingIncrement(t *testing.T) {
	t.Run("nil-state", func(t *testing.T) {
		if !errors.Is(RenderLinkClassicGoURL(nil, LinkClassicGoURLRenderSteps{}), auth.ErrLinkClassicGoURLPending) {
			t.Fatal("missing state was not pending")
		}
	})
	t.Run("missing-literal-adapter", func(t *testing.T) {
		s := &auth.LinkClassicGoURLState{HTTPStart: "start", ID: "id"}
		p := LinkClassicGoURLRenderSteps{
			WriteValue: func(any) error {
				t.Fatal("value output preceded missing literal output")
				return nil
			},
		}
		if !errors.Is(RenderLinkClassicGoURL(s, p), auth.ErrLinkClassicGoURLPending) {
			t.Fatal("missing literal adapter was not pending")
		}
	})
	t.Run("missing-value-adapter-retains-prefix-only", func(t *testing.T) {
		calls := 0
		s := &auth.LinkClassicGoURLState{}
		p := LinkClassicGoURLRenderSteps{
			WriteLiteral: func(v string) error {
				calls++
				if calls != 1 || !strings.HasSuffix(v, "ontimer=\"") {
					t.Fatal("unexpected literal output")
				}
				return nil
			},
		}
		if !errors.Is(RenderLinkClassicGoURL(s, p), auth.ErrLinkClassicGoURLPending) || calls != 1 {
			t.Fatalf("missing value adapter output count %d", calls)
		}
	})
}
