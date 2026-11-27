package render

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type bookReRenderCase struct {
	Name, Mode, Exception string
	Input                 map[string]legacy.Text
	Owner                 int64
	Content, Output       legacy.Text
	Events                []bookLockRenderEvent
	Ended                 bool
}

type bookReRenderFixture struct {
	f   *bookLockRenderFixture
	del *auth.WAPBookReDelState
	mod *auth.WAPBookReModState
	top *auth.WAPBookReTopState
	dp  WAPBookReDelRenderSteps
	mp  WAPBookReModRenderSteps
	tp  WAPBookReTopRenderSteps
}

func newBookReRenderFixture(v bookReRenderCase) *bookReRenderFixture {
	f := newBookLockRenderFixture("", "", "", "")
	i, s := v.Input, f.s.WAPLoadBodyState
	s.Ver, s.HTTPStart, s.SiteID, s.ClassID = i["ver"], i["http_start"], i["siteid"], i["classid"]
	s.UserID, s.SID, s.R = i["userid"], i["sid"], i["r"]
	var reply *auth.WAPBBSReplyModel
	if v.Mode != "null-model" {
		reply = &auth.WAPBBSReplyModel{UserID: v.Owner, Content: v.Content}
	}
	c := &bookReRenderFixture{
		f:   f,
		del: &auth.WAPBookReDelState{WAPLoadBodyState: s, ID: i["id"], ReID: i["reid"], Page: i["page"], LPage: i["lpage"], OT: i["ot"], INFO: i["INFO"], ERROR: i["ERROR"], Reply: reply},
		mod: &auth.WAPBookReModState{WAPLoadBodyState: s, ID: i["id"], ReID: i["reid"], Page: i["page"], LPage: i["lpage"], OT: i["ot"], INFO: i["INFO"], ERROR: i["ERROR"], Reply: reply},
		top: &auth.WAPBookReTopState{WAPLoadBodyState: s, ID: i["id"], ReID: i["reid"], Page: i["page"], LPage: i["lpage"], OT: i["ot"], Tops: i["tops"], INFO: i["INFO"], ERROR: i["ERROR"], Reply: reply},
	}
	c.dp = WAPBookReDelRenderSteps{WAPBookLockRenderSteps: f.p, ReplyNumber: func(m *auth.WAPBBSReplyModel, name string) (int64, error) {
		f.events = append(f.events, bookLockRenderEvent{"reply-number", []legacy.Text{legacy.TextFromString(name), legacy.TextFromString(strconv.FormatInt(m.UserID, 10))}})
		return m.UserID, nil
	}}
	c.mp = WAPBookReModRenderSteps{WAPBookLockRenderSteps: f.p, ReplyText: func(m *auth.WAPBBSReplyModel, name string) (legacy.Text, error) {
		f.events = append(f.events, bookLockRenderEvent{"reply-text", []legacy.Text{legacy.TextFromString(name), m.Content}})
		return m.Content, nil
	}}
	c.tp = f.p
	return c
}

func standardBookReRenderCase(ver, info string) bookReRenderCase {
	t := legacy.TextFromString
	return bookReRenderCase{Mode: "own", Owner: 1001, Content: append(t("raw\"<&>[br][sid]"), 0xd800), Input: map[string]legacy.Text{
		"ver": t(ver), "http_start": t("/root/"), "siteid": t("1000"), "classid": t("42"), "userid": t("1001"), "lpage": t("2"), "page": t("3"), "ot": t("ot<&>"), "id": t("101"), "reid": t("201"), "sid": t("SID<&>"), "r": t("_R"), "tops": t("1"), "INFO": t(info), "ERROR": append(t("error<&"), 0xdc00, '>'),
	}}
}

func (c *bookReRenderFixture) render(kind string) (bool, error) {
	switch kind {
	case "del":
		return RenderWAPBookReDel(c.del, c.dp)
	case "mod":
		return RenderWAPBookReMod(c.mod, c.mp)
	default:
		return RenderWAPBookReTop(c.top, c.tp)
	}
}

func checkBookReOriginalRender(t *testing.T, kind, receiptHash, templateHash string, count int) {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_book_re_" + kind + "_render.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != receiptHash {
		t.Fatal("pinned reply receipt changed")
	}
	var data struct {
		Manifest struct {
			Version, Cases int
			Page           string
			Template       string `json:"template_sha256"`
			Audit          struct {
				Verbatim bool `json:"verbatim_inline"`
				Unknown  int  `json:"unknown_calls"`
				Handlers int
				Before   legacy.Text `json:"before_utf16"`
				After    legacy.Text `json:"after_utf16"`
			}
		}
		Cases []bookReRenderCase
	}
	if err = json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	before := legacy.Text{}
	if kind == "top" {
		before = legacy.TextFromString("\r\n")
	}
	if data.Manifest.Version != 1 || data.Manifest.Cases != count || len(data.Cases) != count || data.Manifest.Page != kind || data.Manifest.Template != templateHash || !data.Manifest.Audit.Verbatim || data.Manifest.Audit.Unknown != 0 || data.Manifest.Audit.Handlers != 0 || !reflect.DeepEqual(before, data.Manifest.Audit.Before) || !reflect.DeepEqual(data.Manifest.Audit.After, legacy.TextFromString("\r\n\r\n\r\n")) {
		t.Fatal("whole original inline/literal accounting changed")
	}
	for _, v := range data.Cases {
		t.Run(v.Name, func(t *testing.T) {
			c := newBookReRenderFixture(v)
			ended, err := c.render(kind)
			clr := ""
			if err != nil {
				if typed, ok := err.(interface{ CLRType() string }); ok {
					clr = typed.CLRType()
				} else {
					t.Fatal("unexpected non-CLR render error", err)
				}
			}
			if ended != v.Ended || clr != v.Exception {
				t.Fatal("standalone completion/exception differs", ended, clr, v.Exception)
			}
			if !reflect.DeepEqual(c.f.output, v.Output) {
				for i := 0; i < len(c.f.output) && i < len(v.Output); i++ {
					if c.f.output[i] != v.Output[i] {
						t.Fatalf("first original output difference %d got=%04X want=%04X", i, c.f.output[i], v.Output[i])
					}
				}
				t.Fatalf("output length got=%d want=%d", len(c.f.output), len(v.Output))
			}
			if !reflect.DeepEqual(c.f.events, v.Events) {
				for i := 0; i < len(c.f.events) && i < len(v.Events); i++ {
					if !reflect.DeepEqual(c.f.events[i], v.Events[i]) {
						t.Fatalf("first original event difference %d got=%v want=%v", i, c.f.events[i], v.Events[i])
					}
				}
				t.Fatalf("event count got=%d want=%d", len(c.f.events), len(v.Events))
			}
		})
	}
}

func TestWAPBookReDelRenderOriginalFullInline(t *testing.T) {
	checkBookReOriginalRender(t, "del", "F2C5CCCACA972B613D06B8068F4DD1ED86B89DAF3473B09821BFECDCA5623DB4", "0E3CE9CDD43A6BE44A2714317E48B9FD23E1597188C25102C66EC8ED0EB70FB0", 24)
}

func TestWAPBookReModRenderOriginalFullInline(t *testing.T) {
	checkBookReOriginalRender(t, "mod", "5132F3DEB144799D2E01FA006D10B361912A96006D816D3626A22CB941DA6F43", "5517713E407157262F7FD3FA90F670CC07ADABE23FE7DEDA2650A06268CB11EF", 30)
}

func TestWAPBookReTopRenderOriginalFullInline(t *testing.T) {
	checkBookReOriginalRender(t, "top", "C203382ED31199E0F3D1BD96CA1A86A1DB70F7C5617923F5F645AE7BA074466D", "A49AFE53923BE1BF0D4ADC14B6EF94DD13107D11022C139932F20BE5F0C9C6CC", 30)
}

func TestWAPBookReDelRenderSelfOtherAndLiveGetter(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		c := newBookReRenderFixture(standardBookReRenderCase(ver, ""))
		old := c.dp.ReplyNumber
		c.dp.ReplyNumber = func(m *auth.WAPBBSReplyModel, name string) (int64, error) {
			c.del.UserID = legacy.TextFromString("1002")
			c.del.ReID = legacy.TextFromString("LIVE<&>")
			return old(m, name)
		}
		if _, err := c.render("del"); err != nil {
			t.Fatal(err)
		}
		out := c.f.output.String()
		if strings.Contains(out, "&amp;sub=") || !strings.Contains(out, "action=godel&amp;reid=LIVE<&>&amp;id=101") || !strings.Contains(out, "\u5220\u9664\u81ea\u5df1\u56de\u8d34\u62632\u500d") {
			t.Fatal("left userid was not saved before the live getter, or fields were snapshotted")
		}
		c = newBookReRenderFixture(standardBookReRenderCase(ver, ""))
		c.del.Reply.UserID, c.dp.ReplyNumber = 1002, nil
		if _, err := c.render("del"); err != nil {
			t.Fatal(err)
		}
		out = c.f.output.String()
		p := -1
		for _, sub := range []string{"1", "2", "0"} {
			next := strings.Index(out, "&amp;sub="+sub+"&amp;lpage=2&amp;page=3&amp;ot=ot<&>&amp;sid=SID<&>")
			if next <= p {
				t.Fatal("original sub choices/order changed", sub)
			}
			p = next
		}
	}
}

func TestWAPBookReModRenderRawFormAndLiveGetter(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		c := newBookReRenderFixture(standardBookReRenderCase(ver, "NULL"))
		old := c.mp.ReplyText
		c.mp.ReplyText = func(m *auth.WAPBBSReplyModel, name string) (legacy.Text, error) {
			c.mod.R = legacy.TextFromString("_NEW")
			c.mod.Page = legacy.TextFromString("LIVE<&>")
			c.mod.Reply = &auth.WAPBBSReplyModel{Content: legacy.TextFromString("replacement should not render")}
			return old(m, name)
		}
		if _, err := c.render("mod"); err != nil {
			t.Fatal(err)
		}
		out := c.f.output.String()
		if !strings.Contains(out, "value=\"raw\"<&>[br][sid]") || !slices.Contains(c.f.output, uint16(0xd800)) || strings.Contains(out, "replacement should not render") || strings.Contains(out, "<textarea") || strings.Contains(out, "&lt;") {
			t.Fatal("raw single-line original content/getter identity changed")
		}
		prefix := "<input type=\"hidden\" name=\""
		if ver == "1" {
			prefix = "<postfield name=\""
			if !strings.Contains(out, "name=\"content_R\"") || !strings.Contains(out, "name=\"content\" value=\"$(content_NEW)\"") || !strings.Contains(out, "accept-charset=\"utf-8\"") {
				t.Fatal("original live randomized WML fields changed")
			}
		} else if !strings.Contains(out, "<form name=\"f\" aciont=\"/root/bbs/Book_re_mod.aspx\" method=\"post\">") || !strings.Contains(out, "name=\"g\"") {
			t.Fatal("original HTML typo/path/submit changed")
		}
		p := -1
		for _, name := range []string{"action", "id", "reid", "classid", "siteid", "page", "lpage", "sid"} {
			next := strings.Index(out, prefix+name+"\"")
			if next <= p {
				t.Fatal("original form field order changed", name)
			}
			p = next
		}
		if strings.Contains(out, prefix+"ot\"") || !strings.Contains(out, prefix+"page\" value=\"LIVE<&>\"") || !strings.Contains(out, "&amp;page=LIVE<&>&amp;ot=ot<&>&amp;id=101") {
			t.Fatal("ot is only on the return link, and page must remain live")
		}
	}
}

func TestWAPBookReTopRenderNoModelAndSavedLabels(t *testing.T) {
	c := newBookReRenderFixture(standardBookReRenderCase("1", ""))
	c.top.Reply, c.top.Class, c.top.Site, c.top.User = nil, nil, nil, nil
	old := c.tp.Top
	c.tp.Top = func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
		c.top.Tops, c.top.Ver = legacy.TextFromString("0"), legacy.TextFromString("2")
		return old(v, w)
	}
	if ended, err := c.render("top"); ended || err != nil {
		t.Fatal(ended, err)
	}
	out := c.f.output.String()
	if !strings.HasPrefix(out, "response-prefix:\r\nTOP[") || !strings.Contains(out, "<div class=\"title\">") || !strings.Contains(out, "action=gomod&amp;tops=0&amp;reid=201") || strings.Contains(out, "Cancel") || strings.Contains(out, "\u53d6\u6d88") || !strings.HasSuffix(out, "DOWN\r\n\r\n\r\n") {
		t.Fatal("labels/version/literals/model independence changed")
	}
}

func TestWAPBookReDelRenderResponseBeforeArgumentAndNoCustomFlow(t *testing.T) {
	for _, kind := range []string{"del", "mod", "top"} {
		c := newBookReRenderFixture(standardBookReRenderCase("2", "OK"))
		writer := 1
		var writers []int
		p := c.f.p
		p.Response = func() (func(legacy.Text) error, error) {
			saved := writer
			return func(v legacy.Text) error {
				writers = append(writers, saved)
				c.f.output = append(c.f.output, v...)
				return nil
			}, nil
		}
		old := p.Top
		p.Top = func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) { writer = 2; return old(v, w) }
		p.WEB = func(legacy.Text) (legacy.Text, error) { t.Fatal("no original WEB lookup"); return nil, nil }
		p.Clear = func() error { t.Fatal("no original Clear"); return nil }
		p.End = func() error { t.Fatal("no original End"); return nil }
		p.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) {
			t.Fatal("no original Convert")
			return nil, nil
		}
		c.dp.WAPBookLockRenderSteps, c.mp.WAPBookLockRenderSteps, c.tp = p, p, p
		if ended, err := c.render(kind); ended || err != nil {
			t.Fatal(kind, ended, err)
		}
		start := 1
		if kind == "top" {
			start = 2
		}
		if len(writers) <= start || writers[0] != 1 || writers[start-1] != 1 {
			t.Fatal("Response was captured after Top", kind, writers)
		}
		for _, v := range writers[start:] {
			if v != 2 {
				t.Fatal("later response not read live", kind, writers)
			}
		}
	}
}

func TestWAPBookReDelRenderPendingAndNilReceiverOrder(t *testing.T) {
	for _, kind := range []string{"del", "mod", "top"} {
		for _, missing := range []string{"top", "down", "response"} {
			c := newBookReRenderFixture(standardBookReRenderCase("2", "OK"))
			p := c.f.p
			switch missing {
			case "top":
				p.Top = nil
			case "down":
				p.Down = nil
			case "response":
				p.Response, p.Write = nil, nil
			}
			c.dp.WAPBookLockRenderSteps, c.mp.WAPBookLockRenderSteps, c.tp = p, p, p
			_, err := c.render(kind)
			want := map[string]error{"del": auth.ErrWAPBookReDelPending, "mod": auth.ErrWAPBookReModPending, "top": auth.ErrWAPBookReTopPending}[kind]
			if !errors.Is(err, want) {
				t.Fatal("pending missing helper changed", kind, missing, err)
			}
		}
		c := newBookReRenderFixture(standardBookReRenderCase("2", "OK"))
		p, topCalled := c.f.p, false
		old := p.Top
		p.Top = func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) { topCalled = true; return old(v, w) }
		calls := 0
		p.Response = func() (func(legacy.Text) error, error) {
			calls++
			if kind == "top" && calls == 1 {
				return func(v legacy.Text) error { c.f.output = append(c.f.output, v...); return nil }, nil
			}
			return nil, nil
		}
		c.dp.WAPBookLockRenderSteps, c.mp.WAPBookLockRenderSteps, c.tp = p, p, p
		_, err := c.render(kind)
		var typed *WAPBookReRenderError
		if !errors.As(err, &typed) || typed.Kind != "System.NullReferenceException" || !topCalled {
			t.Fatal("nil receiver must fail only after the Top argument", kind, err, topCalled)
		}
	}
}
