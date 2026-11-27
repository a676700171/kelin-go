package httpapp

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type layoutCountConnection struct {
	auth.WAPToolConnection
	read func(context.Context, legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
}

func (c *layoutCountConnection) QueryTitleCount(ctx context.Context, module, class, site legacy.Text) (legacy.Text, error) {
	return c.read(ctx, module, class, site)
}

func TestWAPLayoutExtensionsComposeWithOldRenderer(t *testing.T) {
	for _, member := range []bool{false, true} {
		t.Run(map[bool]string{false: "guest", true: "member"}[member], func(t *testing.T) {
			f := runtimeWAPRender(t)
			text := legacy.TextFromString
			w := wapUBBVIPContext20261108()
			w.UserID, w.User = text("0"), nil
			if member {
				user := auth.NewWAPUserModel()
				user.UserID, user.Nickname, user.Sex, user.HeadImg = 7, text("reader"), 0, text("7.gif")
				w.UserID, w.User = text("7"), user
			}
			ctx := context.Background()
			calls := []string{}
			owner := &layoutCountConnection{read: func(actual context.Context, module, class, site legacy.Text) (legacy.Text, error) {
				if actual != ctx || class.String() != "879" || site.String() != "1000" {
					t.Fatal("count lost request/site/class scope", class, site)
				}
				calls = append(calls, module.String())
				if module.String() == "bbs" {
					return text("64"), nil
				}
				if module.String() != "bbsre" {
					t.Fatal("unexpected count module", module)
				}
				return text("9"), nil
			}}
			if err := f.WAPCache.SetConnectionHandle(owner); err != nil {
				t.Fatal(err)
			}
			source := "[div=layout][nologins]guest[/nologins][logins]<span>[ui]18[/ui]</span>[ui]0[/ui]/[ui]2[/ui][/logins][bbs=879_100_0_0_0]/[bbsre=879_100_0_0_0][/div]"
			got, err := f.wapRendering(ctx).Convert(text(source), w)
			body := "guest"
			if member {
				body = `<span><img src="http://site.test/bbs/head/7.gif" alt="` + "\u5934\u50cf" + `"/></span>7/` + "\u5973"
			}
			want := `<div class="layout">` + body + "64/9</div>"
			if err != nil || got.String() != want || !reflect.DeepEqual(calls, []string{"bbs", "bbsre"}) {
				t.Fatal("extension/order/login wrapper composition differs", got.String(), err, calls, want)
			}
			// A new request reflects a changed backing read, not a static count.
			owner.read = func(context.Context, legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error) {
				return text("11"), nil
			}
			got, err = f.wapRendering(ctx).Convert(text("[bbsre=879_100_0_0_0]"), w)
			if err != nil || got.String() != "11" {
				t.Fatal("count was detached from the saved live connection", got.String(), err)
			}
		})
	}
}

func TestWAPLayoutExtensionsMissingReadersRemainPending(t *testing.T) {
	f := runtimeWAPRender(t)
	w := wapUBBVIPContext20261108()
	for _, source := range []string{"[bbsre=879_100_0_0_0]", "[bbsre=879_101_0_0_0]", "[ui]23[/ui]"} {
		got, err := f.wapRendering(context.Background()).Convert(legacy.TextFromString(source), w)
		if got != nil || (!errors.Is(err, auth.ErrWAPMidPending) && !errors.Is(err, auth.ErrWAPLayoutUIPending)) {
			t.Fatal("missing extension became fake content", source, got, err)
		}
	}
}

func TestWAPLayoutHTMLSourcePreservesNewlinesWithoutChangingPostText(t *testing.T) {
	f := runtimeWAPRender(t)
	text := legacy.TextFromString
	w := wapUBBVIPContext20261108()
	w.Ver = text("5")
	render := f.wapRendering(context.Background())
	layout := render.ForLayout()
	source := text("<style>\r\n.x{color:red}\r\n</style><script>\r\nvar n=1;\r\n</script><ul>\r\n<li>[ui]0[/ui]</li>\r\n</ul>[br]")
	got, err := layout.Convert(source, w)
	want := strings.ReplaceAll(source.String(), "[ui]0[/ui]", "7")
	want = strings.ReplaceAll(want, "[br]", "<br/>")
	if err != nil || got.String() != want {
		t.Fatal("layout source was converted into line breaks", got.String(), err)
	}
	post, err := render.Convert(text("first\r\nsecond"), w)
	if err != nil || post.String() != "first<br/>second" {
		t.Fatal("old post newline semantics changed", post, err)
	}
	w.GlobalTop = text("[div=sysad]<header>\r\nlogo</header><main><section>[/div]")
	w.GlobalDown = text("[div=sysad]</section></main><aside>[logins][ui]0[/ui][/logins]</aside>[/div]")
	top, err := layout.Top(text("page"), w)
	if err != nil || !strings.Contains(top.String(), "<header>\r\nlogo</header><main><section>") || strings.Contains(top.String(), "sysad") {
		t.Fatal("global header closed the main wrapper", top.String(), err)
	}
	down, err := layout.Down(w)
	if err != nil || !strings.Contains(down.String(), "</section></main><aside>7</aside>") || strings.Contains(down.String(), "sysad") {
		t.Fatal("global footer added a mismatched wrapper", down.String(), err)
	}
	if w.Ver.String() != "5" || w.UserID.String() != "7" || !strings.HasPrefix(w.GlobalTop.String(), "[div=sysad]") {
		t.Fatal("layout adapter mutated the request or saved templates")
	}
}
