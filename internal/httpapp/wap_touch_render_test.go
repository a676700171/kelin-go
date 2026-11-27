package httpapp

import (
	"context"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func TestWAPTouchHTTPBindingsOnlyChangePresentation(t *testing.T) {
	for _, latest := range []bool{false, true} {
		f := runtimeWAPRender(t)
		f.LatestLayoutOnly = latest
		h, _ := bookAdminTransportHTTP()
		s, err := auth.NewWAPMyFileState()
		if err != nil {
			t.Fatal(err)
		}
		s.SID = legacy.TextFromString("member-identity")
		s.Ver = legacy.TextFromString("5")
		p := f.bindMyFileRender(context.Background(), s, h, auth.WAPHomepageSteps{}, render.WAPMyFileRenderSteps{})
		if p.Touch || p.LatestLayoutOnly != latest || s.SID.String() != "member-identity" || s.Ver.String() != "5" {
			t.Fatal("original appearance or independent latest-only session policy changed")
		}
		for head, want := range map[string]string{"1.gif": "/root/bbs/head/1.gif", "album/upload/a.jpg": "/root/album/upload/a.jpg", "https://images.example.test/a.png": "https://images.example.test/a.png"} {
			got, err := p.HeadImage(legacy.TextFromString("/root/"), legacy.TextFromString(head))
			if err != nil || !strings.Contains(got.String(), `src="`+want+`"`) {
				t.Fatal("restored avatar routing", got, err)
			}
		}
		login := &auth.WAPLoginState{WAPLoadBodyState: s.WAPLoadBodyState}
		lp := f.bindLoginRender(context.Background(), login, h, auth.WAPHomepageSteps{})
		if lp.Touch {
			t.Fatal("login enabled the newer package appearance")
		}
	}
}
