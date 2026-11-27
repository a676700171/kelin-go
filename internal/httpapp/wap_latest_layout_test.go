package httpapp

import (
	"context"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPLatestLayoutHTTPBindings(t *testing.T) {
	for _, latest := range []bool{false, true} {
		f := runtimeWAPRender(t)
		f.LatestLayoutOnly = latest
		p := f.bindHomepageVersion(auth.WAPHomepageSteps{})
		s := &auth.WAPLoadBodyState{SIDReadState: &auth.SIDReadState{
			SiteID: legacy.TextFromString("0"), Ver: legacy.TextFromString("1"),
			SID1: legacy.TextFromString("identity"), CS: legacy.TextFromString("266"),
		}}
		if err := auth.LoadWAPDefaults(s, p.Defaults); err != nil {
			t.Fatal(err)
		}
		wantVer := "1"
		if latest {
			wantVer = "5"
		}
		if s.Ver.String() != wantVer || s.SID1.String() != "identity" || s.CS.String() != "266" {
			t.Fatal("display binding changed identity/CSS or lost version policy", s.SIDReadState)
		}
		render := f.wapRendering(context.Background())
		w := wapUBBVIPContext20261108()
		w.Ver = legacy.TextFromString("5")
		source := legacy.TextFromString(`A<a href="/wapindex.aspx?sid=-4-0-0-0-320">` + "\u7701\u6d41\u7248" + `</a>B`)
		layout, err := render.ForLayout().Convert(source, w)
		want := source.String()
		if latest {
			want = "AB"
		}
		if err != nil || layout.String() != want {
			t.Fatal("layout-only policy was not bound", latest, layout, err)
		}
		post, err := render.Convert(source, w)
		if err != nil || post.String() != source.String() {
			t.Fatal("post body link was filtered", latest, post, err)
		}
		w.ShowLink = legacy.TextFromString("2")
		w.URL = legacy.TextFromString("wapindex.aspx?siteid=1000")
		w.ManagerLevel = legacy.TextFromString("02")
		vs, err := render.Extend.VS(w)
		if err != nil || strings.Contains(vs.String(), "wapstyle/skin.aspx") == latest {
			t.Fatal("version menu binding differs", latest, vs, err)
		}
	}
}
