package auth

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func albumListLayoutFixture() (*WAPWMLContext, WAPAlbumListLayoutSteps) {
	x := legacy.TextFromString
	return &WAPWMLContext{Ver: x("2"), SID: x("sid"), SiteID: x("1000")}, WAPAlbumListLayoutSteps{
		IsNumeric: WAPAlbumListReferenceIsNumeric,
		IndexOf:   func(s, v legacy.Text) (int, error) { return strings.Index(s.String(), v.String()), nil },
	}
}

func TestWAPAlbumBookListLayoutOriginalFixedHTML(t *testing.T) {
	x := legacy.TextFromString
	w, p := albumListLayoutFixture()
	items := []*WAPListLayoutItem{{Title: x("photo"), ImageURL: x("http://host/photo.jpg"), LinkURL: x("/album-3.html")}}
	got, err := RenderWAPAlbumListLayout(items, x("6*130*0"), w, x("album"), p)
	want := `<div class="list6"><ul><li><a href="/album-3.html"><img src="http://host/photo.jpg" width="130"  alt="photo"/><p style="width:130px">photo</p></a></li></ul></div><div style="clear:both; margin:0; padding:0; border:none; "></div>`
	if err != nil || got.String() != want {
		t.Fatal(got, err)
	}
	for _, items := range [][]*WAPListLayoutItem{nil, {}} {
		got, err := RenderWAPAlbumListLayout(items, x("6*130*0"), w, x("album"), p)
		if err != nil || got.String() != `<div class="list6"><ul></ul></div><div style="clear:both; margin:0; padding:0; border:none; "></div>` {
			t.Fatal(got, err)
		}
	}
}

func TestWAPAlbumBookListLayoutDimensionsAndWML(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct{ layout, width, height string }{{"6", "111", "140"}, {"6*0*0", "130", ""}, {"6*90*120", "90", "120"}, {"6*bad*-1", "111", "140"}, {"6*80", "111", "140"}} {
		t.Run(tc.layout, func(t *testing.T) {
			w, p := albumListLayoutFixture()
			items := []*WAPListLayoutItem{{ImageURL: x("a.jpg")}}
			got, err := RenderWAPAlbumListLayout(items, x(tc.layout), w, x("album"), p)
			if err != nil || !strings.Contains(got.String(), `width="`+tc.width+`" `) {
				t.Fatal(got, err)
			}
			if (tc.height != "") != strings.Contains(got.String(), `height="`+tc.height+`"`) {
				t.Fatal(got)
			}
		})
	}
	w, p := albumListLayoutFixture()
	w.Ver = x("1")
	p.IndexOf = nil
	items := []*WAPListLayoutItem{{Title: x("<raw>"), ImageURL: x("[getwml=7]"), LinkURL: x("/view")}}
	got, err := RenderWAPAlbumListLayout(items, x("6*130*0"), w, x("album"), p)
	if err != nil || got.String() != `<a href="/view"><img src="[getwml=7]" alt="<raw>"/></a><br/><a href="/view"><raw></a><br/>--------<br/>` || items[0].ImageURL.String() != "[getwml=7]" {
		t.Fatal(got, err)
	}
	got, err = RenderWAPAlbumListLayout(nil, x("6"), w, x("album"), p)
	if err != nil || got == nil || len(got) != 0 {
		t.Fatal(got, err)
	}
}

func TestWAPAlbumBookListLayoutGetWMLMutationAndCutoff(t *testing.T) {
	x := legacy.TextFromString
	for _, ref := range []string{"[getwml=7]", "prefix[getwml=7]suffix"} {
		t.Run(ref, func(t *testing.T) {
			w, p := albumListLayoutFixture()
			log := []string{}
			old := p.IndexOf
			p.IndexOf = func(s, v legacy.Text) (int, error) { log = append(log, "index:"+v.String()); return old(s, v) }
			items := []*WAPListLayoutItem{{ImageURL: x(ref), Title: x("first")}}
			p.GetWMLContent = func(ver, id, sid, site legacy.Text) (legacy.Text, error) {
				log = append(log, "content")
				if ver.String() != "2" || id.String() != "7" || sid.String() != "sid" || site.String() != "1000" {
					t.Fatal(ver, id, sid, site)
				}
				items[0].Title = x("late")
				return x("image.jpg"), nil
			}
			got, err := RenderWAPAlbumListLayout(items, x("6*130*0"), w, x("album"), p)
			wantImage := strings.ReplaceAll(ref, "[getwml=7]", "image.jpg")
			if err != nil || items[0].ImageURL.String() != wantImage || !strings.Contains(got.String(), `alt="late"`) {
				t.Fatal(got, err, items[0])
			}
			if !reflect.DeepEqual(log, []string{"index:getwml=", "index:getwml=", "index:]", "content", "index:."}) {
				t.Fatal(log)
			}
		})
	}
	w, p := albumListLayoutFixture()
	boom := errors.New("content failure")
	calls := 0
	p.GetWMLContent = func(_, _, _, _ legacy.Text) (legacy.Text, error) {
		calls++
		if calls == 2 {
			return nil, boom
		}
		return x("one.jpg"), nil
	}
	items := []*WAPListLayoutItem{{ImageURL: x("[getwml=1]")}, {ImageURL: x("[getwml=2]")}}
	_, err := RenderWAPAlbumListLayout(items, x("6*130*0"), w, x("album"), p)
	if !errors.Is(err, boom) || items[0].ImageURL.String() != "one.jpg" || items[1].ImageURL.String() != "[getwml=2]" {
		t.Fatal(err, items)
	}
}

func TestWAPAlbumBookListLayoutNullFallbackAndErrors(t *testing.T) {
	x := legacy.TextFromString
	for _, v := range []string{"", " ", "plain", "getwml=7", ".jpg"} {
		t.Run(fmt.Sprintf("image:%q", v), func(t *testing.T) {
			w, p := albumListLayoutFixture()
			items := []*WAPListLayoutItem{{ImageURL: x(v)}}
			got, err := RenderWAPAlbumListLayout(items, x("6*130*0"), w, x("album"), p)
			want := "/NetImages/null.gif"
			if v == ".jpg" {
				want = v
			}
			if err != nil || items[0].ImageURL.String() != want || !strings.Contains(got.String(), want) {
				t.Fatal(got, err)
			}
		})
	}
	for _, tc := range []struct {
		name   string
		items  []*WAPListLayoutItem
		layout legacy.Text
		nilWML bool
		want   error
	}{
		{"nil-item", []*WAPListLayoutItem{nil}, x("6"), false, legacy.ErrCLRNullString},
		{"nil-image", []*WAPListLayoutItem{{}}, x("6"), false, legacy.ErrCLRNullString},
		{"nil-layout", nil, nil, false, legacy.ErrCLRNullString},
		{"nil-wml", nil, x("6"), true, legacy.ErrCLRNullString},
		{"overflow", nil, x("6*2147483648*0"), false, legacy.ErrCLROverflow},
		{"other-layout", nil, x("7"), false, ErrWAPAlbumBookListPending},
		{"missing-content", []*WAPListLayoutItem{{ImageURL: x("[getwml=7]")}}, x("6"), false, ErrWAPAlbumBookListPending},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, p := albumListLayoutFixture()
			if tc.nilWML {
				w = nil
			}
			_, err := RenderWAPAlbumListLayout(tc.items, tc.layout, w, x("album"), p)
			if !errors.Is(err, tc.want) {
				t.Fatal(err)
			}
		})
	}
	w, p := albumListLayoutFixture()
	_, err := RenderWAPAlbumListLayout([]*WAPListLayoutItem{{ImageURL: x("[getwml=7")}}, x("6"), w, x("album"), p)
	var bounds *WAPBookViewContentError
	if !errors.As(err, &bounds) || bounds.Parameter != "length" {
		t.Fatal(err)
	}
}
