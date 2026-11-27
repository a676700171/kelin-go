package render

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type linkAdminDelResponse struct {
	writeString func(legacy.Text) error
	writeObject func(*auth.WAPTextBuffer) error
}

func (r *linkAdminDelResponse) WriteString(v legacy.Text) error         { return r.writeString(v) }
func (r *linkAdminDelResponse) WriteObject(v *auth.WAPTextBuffer) error { return r.writeObject(v) }
func (*linkAdminDelResponse) End() error                                { panic("Delete never calls Response.End") }

type linkAdminDelRenderFixture struct {
	s         *auth.WAPLinkAdminDelState
	p         WAPLinkAdminDelRenderSteps
	events    []string
	body      legacy.Text
	response  *linkAdminDelResponse
	top, down *auth.WAPTextBuffer
}

func newLinkAdminDelRenderFixture(t *testing.T) *linkAdminDelRenderFixture {
	t.Helper()
	x := legacy.TextFromString
	f := &linkAdminDelRenderFixture{s: auth.NewWAPLinkAdminDelState(x("instance")), body: x("")}
	f.s.HTTPStart, f.s.ID, f.s.SiteID, f.s.ClassID, f.s.Page, f.s.SID = x("http://fixture/"), x("9\"<raw>"), x("1000"), x("41"), x("raw+page"), x("raw&sid")
	f.s.Ver = x("2")
	f.top, f.down = &auth.WAPTextBuffer{Text: x("TOP")}, &auth.WAPTextBuffer{Text: x("DOWN")}
	f.response = &linkAdminDelResponse{
		writeString: func(v legacy.Text) error {
			f.events = append(f.events, "string")
			f.body = append(f.body, v...)
			return nil
		},
		writeObject: func(v *auth.WAPTextBuffer) error {
			if v != f.top && v != f.down {
				t.Fatal("lost Top/Down object identity")
			}
			f.events = append(f.events, "object:"+v.Text.String())
			f.body = append(f.body, v.Text...)
			return nil
		},
	}
	f.p = WAPLinkAdminDelRenderSteps{
		Response: func() (auth.WAPMessageResponse, error) {
			f.events = append(f.events, "response")
			return f.response, nil
		},
		GetLang: func(v legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "lang:"+v.String())
			parts := strings.Split(v.String(), "|")
			if len(parts) != 3 {
				t.Fatal(v)
			}
			return x(parts[2]), nil
		},
		Top: func(title legacy.Text, w *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
			if title.String() != "Content of the link" || w != f.s.WML {
				t.Fatal(title, w)
			}
			f.events = append(f.events, "top")
			return f.top, nil
		},
		VS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
			if w != f.s.WML {
				t.Fatal(w)
			}
			f.events = append(f.events, "vs")
			return x("VS"), nil
		},
		Down: func(w *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
			if w != f.s.WML {
				t.Fatal(w)
			}
			f.events = append(f.events, "down")
			return f.down, nil
		},
	}
	return f
}

func TestWAPLinkAdminDelRenderIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("exact-wml-and-modern-confirmation-success-error", func(t *testing.T) {
		for _, ver := range []string{"1", "2", "3", ""} {
			for _, info := range []string{"", "OK", "<raw>\r\n", "ok"} {
				f := newLinkAdminDelRenderFixture(t)
				f.s.Ver, f.s.INFO = x(ver), x(info)
				ended, err := RenderWAPLinkAdminDel(f.s, f.p)
				confirm := "<a href=\"http://fixture/link/admin_WAPdel.aspx?action=godel&amp;id=9\"<raw>&amp;siteid=1000&amp;classid=41&amp;page=raw+page&amp;sid=raw&sid\">Are you sure? YES</a>"
				back := "<a href=\"http://fixture/link/admin_userlistWAP.aspx?siteid=1000&amp;classid=41&amp;page=raw+page&amp;sid=raw&sid\">Back to list</a>"
				middle := "<div class=\"tip\">" + info + "</div>"
				if info == "" {
					middle = "<div class=\"content\">" + confirm + "</div>"
				}
				if info == "OK" {
					middle = "<div class=\"tip\"><b>Deleted successfully!</b></div>"
				}
				want := "TOP<div class=\"title\">delete</div>" + middle + "<div class=\"mylink\">" + back + "VS</div>DOWN"
				if ver == "1" {
					middle = info
					if info == "" {
						middle = confirm + "<br/>"
					}
					if info == "OK" {
						middle = "<b>Deleted successfully!</b><br/>"
					}
					want = "TOP<p>" + middle + "<br/>" + back + "VS</p>DOWN"
				}
				if err != nil || ended || !slices.Equal(f.body, x(want)) {
					t.Fatalf("ver=%q info=%q ended=%v error=%v body=%q", ver, info, ended, err, f.body.String())
				}
				if !slices.Equal(f.events[:4], []string{"response", "lang:\u53cb\u60c5\u94fe\u63a5\u5185\u5bb9|\u53cb\u60c5\u94fe\u63a5\u5167\u5bb9|Content of the link", "top", "object:TOP"}) ||
					!slices.Equal(f.events[len(f.events)-7:], []string{"vs", "string", "response", "string", "response", "down", "object:DOWN"}) {
					t.Fatal(f.events)
				}
			}
		}
	})
	t.Run("raw-null-and-unpaired-utf16-info", func(t *testing.T) {
		for _, ver := range []string{"1", "2"} {
			for _, info := range []legacy.Text{nil, {0xde00, '<', '&'}} {
				f := newLinkAdminDelRenderFixture(t)
				f.s.Ver, f.s.INFO = x(ver), info
				if ended, err := RenderWAPLinkAdminDel(f.s, f.p); err != nil || ended {
					t.Fatal(ended, err)
				}
				prefix := "TOP<p>"
				if ver != "1" {
					prefix = "TOP<div class=\"title\">delete</div><div class=\"tip\">"
				}
				at := len(x(prefix))
				if !slices.Equal(f.body[at:at+len(info)], info) || strings.Contains(f.body.String(), "Are you sure?") {
					t.Fatal(f.body)
				}
			}
		}
	})
	t.Run("receiver-acquired-before-top-and-rhs-before-null-check", func(t *testing.T) {
		f := newLinkAdminDelRenderFixture(t)
		f.p.Response = func() (auth.WAPMessageResponse, error) { f.events = append(f.events, "response"); return nil, nil }
		ended, err := RenderWAPLinkAdminDel(f.s, f.p)
		var clr *WAPPersonalRenderError
		if ended || !errors.As(err, &clr) || clr.CLRType() != "System.NullReferenceException" || len(f.body) != 0 ||
			!slices.Equal(f.events, []string{"response", "lang:\u53cb\u60c5\u94fe\u63a5\u5185\u5bb9|\u53cb\u60c5\u94fe\u63a5\u5167\u5bb9|Content of the link", "top"}) {
			t.Fatal(ended, err, f.events)
		}
	})
	t.Run("rhs-exception-wins-over-null-receiver", func(t *testing.T) {
		f := newLinkAdminDelRenderFixture(t)
		failure := errors.New("GetLang failed")
		f.p.Response = func() (auth.WAPMessageResponse, error) { f.events = append(f.events, "response"); return nil, nil }
		f.p.GetLang = func(legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "lang-fail")
			return x("not-written"), failure
		}
		if ended, err := RenderWAPLinkAdminDel(f.s, f.p); ended || err != failure || !slices.Equal(f.events, []string{"response", "lang-fail"}) {
			t.Fatal(ended, err, f.events)
		}
	})
	t.Run("later-write-failure-keeps-committed-prefix", func(t *testing.T) {
		f := newLinkAdminDelRenderFixture(t)
		failure := errors.New("confirmation Write failed")
		original, n := f.response.writeString, 0
		f.response.writeString = func(v legacy.Text) error {
			n++
			if n == 2 {
				f.events = append(f.events, "failed-string")
				return failure
			}
			return original(v)
		}
		if ended, err := RenderWAPLinkAdminDel(f.s, f.p); ended || err != failure || f.body.String() != "TOP<div class=\"title\">delete</div>" || slices.Contains(f.events, "vs") || slices.Contains(f.events, "down") {
			t.Fatal(ended, err, f.body.String(), f.events)
		}
	})
	t.Run("vs-failure-after-backlink-before-closing-and-down", func(t *testing.T) {
		f := newLinkAdminDelRenderFixture(t)
		failure := errors.New("VS failed")
		f.p.VS = func(*auth.WAPWMLContext) (legacy.Text, error) {
			f.events = append(f.events, "vs-fail")
			return x("must-not-write"), failure
		}
		if ended, err := RenderWAPLinkAdminDel(f.s, f.p); ended || err != failure || !strings.HasSuffix(f.body.String(), "Back to list</a>") || slices.Contains(f.events, "down") {
			t.Fatal(ended, err, f.body.String(), f.events)
		}
	})
}
