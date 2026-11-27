package render

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type myAlbumRenderFixture struct {
	*bookLockRenderFixture
	s *auth.WAPMyAlbumState
	p WAPMyAlbumRenderSteps
}

func newMyAlbumRenderFixture(ver, web string, reference bool) *myAlbumRenderFixture {
	t := legacy.TextFromString
	b := newBookLockRenderFixture(ver, "", "", web)
	s := auth.NewWAPMyAlbumState(t("instance"))
	s.WAPLoadBodyState = b.s.WAPLoadBodyState
	s.HTTPStart, s.SiteID, s.ClassID, s.SID = t("/root/"), t("1000"), t("42"), t("S&<")
	s.UserID, s.ToUserID, s.ToNickname = t("55"), t("55"), t("nick<&>")
	s.BackURL, s.ERROR, s.Index, s.KK = t("back?x=1&amp;y=2"), t("ERROR<&>"), 7, 2
	s.List = []*auth.WAPMyAlbumPhoto{
		{ID: 3, ClassID: 99, Image: t("upload/one.jpg"), Title: t("title<&>")},
		{ID: 2, ClassID: 98, Image: t("upload/two.jpg"), Title: t("other")},
	}
	s.Subjects = []*auth.WAPMyAlbumSubject{{ID: 23, Name: t("category<&>")}}
	f := &myAlbumRenderFixture{bookLockRenderFixture: b, s: s}
	f.p = WAPMyAlbumRenderSteps{
		WAPBookLockRenderSteps: b.p,
		ReferenceTemplate:      reference,
		URLEncode: func(v legacy.Text) (legacy.Text, error) {
			b.events = append(b.events, bookLockRenderEvent{"encode", []legacy.Text{slices.Clone(v)}})
			return bookReplyRenderConcat(t("ENC["), v, t("]")), nil
		},
		GetVS: func(wml *auth.WAPWMLContext) (legacy.Text, error) {
			var value legacy.Text
			if wml != nil {
				value = t("wml")
			}
			b.events = append(b.events, bookLockRenderEvent{"vs", []legacy.Text{value}})
			return t("VS"), nil
		},
	}
	return f
}

func myAlbumRenderStages(events []bookLockRenderEvent) []string {
	stages := make([]string, len(events))
	for i, event := range events {
		stages[i] = event.Stage
	}
	return stages
}

// These expectations retain the two ASPX bodies, including raw fields,
// unnumbered images, the page classid and the distinct SID/footer policies.
func myAlbumExpectedBody(reference, wml, owner, custom bool, listKind string) string {
	sid := "&amp;sid=S&<"
	if reference {
		sid = ""
	}
	back := "<a href=\"/root/back?x=1&amp;y=2" + sid + "\">[\u8fd4\u56de\u6e90\u6765\u9875]</a><br/>"
	allCategories := "<a href=\"/root/album/albumlist.aspx?siteid=1000&amp;classid=42&amp;smalltypeid=0&amp;touserid=55&amp;backurl=ENC[back?x=1&amp;y=2]" + sid + "\">\u9ed8\u8ba4\u5206\u7c7b\u6240\u6709</a><br/>"
	latest, categories := "", allCategories
	if listKind == "rows" {
		latest = "<a href=\"/root/album/book_view.aspx?siteid=1000&amp;classid=42&amp;id=3" + sid + "\"><img src=\"/root/album/upload/one.jpg\" alt=\"title<&>\"/></a> " +
			"<a href=\"/root/album/book_view.aspx?siteid=1000&amp;classid=42&amp;id=2" + sid + "\"><img src=\"/root/album/upload/two.jpg\" alt=\"other\"/></a> <br/>"
		categories += "<a href=\"/root/album/albumlist.aspx?siteid=1000&amp;classid=42&amp;smalltypeid=23&amp;touserid=55&amp;backurl=ENC[back?x=1&amp;y=2]" + sid + "\">category<&></a><br/>"
	} else if listKind == "nil" {
		latest = "\u6ca1\u6709\u8bb0\u5f55<br/>"
		categories += "\u8fd8\u6ca1\u6709\u5efa\u5206\u7c7b\u3002<br/>"
	}
	add := ""
	if owner {
		add = "<a href=\"/root/album/admin_WAPadd.aspx?siteid=1000&amp;classid=42" + sid + "\">\u4e0a\u4f20\u76f8\u7247</a> " +
			"<a href=\"/root/album/myalbum_admin.aspx?siteid=1000&amp;classid=42" + sid + "\">\u6dfb\u52a0\u5206\u7c7b</a><br/>"
	}
	all := "<a href=\"/root/album/book_list.aspx?siteid=1000&amp;classid=0" + sid + "\">\u67e5\u770b\u6240\u6709</a> "
	home := "<a href=\"/root/wapindex.aspx?siteid=1000&amp;classid=0" + sid + "\">\u8fd4\u56de\u9996\u9875</a>VS"
	if wml {
		return "<p align=\"left\">" + back + "--\u6700\u65b0\u4e0a\u4f20--<br/>" + latest +
			"--\u76f8\u518c\u5206\u7c7b--<br/>" + categories + "----------<br/>" + add + all + home + "</p>"
	}
	body := "<div class=\"title\">L[nick<&>\u7684\u76f8\u518c|\u7684\u76f8\u518c|My ablum]</div>"
	if reference {
		body += "<div class=\"subtitle\">\u6700\u65b0\u4e0a\u4f20</div><div class=\"content\">" + latest +
			"</div><div class=\"subtitle\">\u76f8\u518c\u5206\u7c7b</div><div class=\"content\">" + categories +
			"</div><div class=\"btBox\"><div class=\"bt1\">" + add + all +
			"<a href=\"/root/back?x=1&amp;y=2\">\u8fd4\u56de\u6e90\u6765\u9875</a><br/></div></div>"
	} else {
		body += "<div class=\"subtitle\">" + back + "</div><div class=\"title\">\u6700\u65b0\u4e0a\u4f20</div><div class=\"content\">" + latest +
			"</div><div class=\"title\">\u76f8\u518c\u5206\u7c7b</div><div class=\"content\">" + categories +
			"</div><div class=\"mylink\">" + add + all
		if !custom {
			body += home
		}
		body += "</div>"
	}
	return body
}

func TestWAPMyAlbumRenderBothTemplatesFullBody(t *testing.T) {
	for _, template := range []struct {
		name      string
		reference bool
	}{{"first", false}, {"reference", true}} {
		for _, ver := range []string{"1", "2", "5"} {
			for _, listKind := range []string{"rows", "nil", "empty"} {
				for _, ownerKind := range []string{"owner", "other"} {
					t.Run(template.name+"/"+ver+"/"+listKind+"/"+ownerKind, func(t *testing.T) {
						f := newMyAlbumRenderFixture(ver, "", template.reference)
						if listKind == "nil" {
							f.s.List, f.s.Subjects = nil, nil
						} else if listKind == "empty" {
							f.s.List, f.s.Subjects = []*auth.WAPMyAlbumPhoto{}, []*auth.WAPMyAlbumSubject{}
						}
						if ownerKind == "other" {
							f.s.UserID = legacy.TextFromString("56")
						}
						ended, err := RenderWAPMyAlbum(f.s, f.p)
						if ended || err != nil {
							t.Fatal(ended, err)
						}
						want := "response-prefix:TOP[L[nick<&>\u7684\u76f8\u518c|\u7684\u76f8\u518c|My ablum]]" +
							myAlbumExpectedBody(template.reference, ver == "1", ownerKind == "owner", false, listKind) + "ERROR<&>DOWN\r\n\r\n\r\n"
						if !slices.Equal(f.output, legacy.TextFromString(want)) {
							t.Fatalf("full output differs\ngot %q\nwant %q", f.output.String(), want)
						}
						wantIndex := int64(7)
						if listKind == "rows" {
							wantIndex = 11
						}
						if f.s.Index != wantIndex || f.s.KK != 2 {
							t.Fatal("unnumbered image index mutation", f.s.Index, f.s.KK)
						}
						stages := []string{"response", "lang", "top", "write"}
						if ver != "1" {
							stages = append(stages, "lang")
						}
						stages = append(stages, "encode")
						if listKind == "rows" {
							stages = append(stages, "encode")
						}
						if ver != "1" {
							stages = append(stages, "web")
						}
						if ver == "1" || !template.reference {
							stages = append(stages, "vs")
						}
						stages = append(stages, "response", "write", "response", "write", "response", "down", "write", "response", "write")
						if !reflect.DeepEqual(myAlbumRenderStages(f.events), stages) {
							t.Fatal("callback/response order", myAlbumRenderStages(f.events), stages)
						}
					})
				}
			}
		}
	}
}

func TestWAPMyAlbumRenderCustomWEBConvertsBeforeReplacing(t *testing.T) {
	for _, reference := range []bool{false, true} {
		for _, tc := range []struct {
			name, web, converted string
		}{
			{"generated-slot", "no-original-slot", "A[view]B[view]Z"},
			{"existing-slots", "A[view]B[view]Z", "C[A[view]B[view]Z]"},
			{"no-slot", "none", "C[none]"},
		} {
			t.Run(tc.name+"/"+map[bool]string{false: "first", true: "reference"}[reference], func(t *testing.T) {
				f := newMyAlbumRenderFixture("2", tc.web, reference)
				f.p.GetVS, f.p.Down = nil, nil
				f.p.Convert = func(v legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) {
					if v.String() != tc.web || wml != f.s.WML || len(f.output) != 0 {
						t.Fatal("must Clear and convert only WEB before inserting body")
					}
					f.events = append(f.events, bookLockRenderEvent{"convert", []legacy.Text{slices.Clone(v)}})
					return legacy.TextFromString(tc.converted), nil
				}
				ended, err := RenderWAPMyAlbum(f.s, f.p)
				if !ended || err != nil {
					t.Fatal(ended, err)
				}
				body := myAlbumExpectedBody(reference, false, true, true, "rows")
				want := strings.ReplaceAll(tc.converted, "[view]", body)
				if !slices.Equal(f.output, legacy.TextFromString(want)) {
					t.Fatalf("custom output got %q want %q", f.output.String(), want)
				}
				if strings.Contains(f.output.String(), "ERROR") || strings.Contains(f.output.String(), "DOWN") || strings.Contains(f.output.String(), "TOP[") {
					t.Fatal("Clear/End must omit prior top and later ERROR/Down")
				}
				stages := []string{"response", "lang", "top", "write", "lang", "encode", "encode", "web", "response", "clear", "response", "convert", "write", "response", "end"}
				if !reflect.DeepEqual(myAlbumRenderStages(f.events), stages) {
					t.Fatal("custom callback order", myAlbumRenderStages(f.events))
				}
			})
		}
	}
}

func TestWAPMyAlbumRenderNilAndEmptyListsAreIndependent(t *testing.T) {
	for _, reference := range []bool{false, true} {
		for _, ver := range []string{"1", "2"} {
			for _, photoNil := range []bool{false, true} {
				f := newMyAlbumRenderFixture(ver, "", reference)
				f.s.List, f.s.Subjects = nil, []*auth.WAPMyAlbumSubject{}
				if !photoNil {
					f.s.List, f.s.Subjects = []*auth.WAPMyAlbumPhoto{}, nil
				}
				if ended, err := RenderWAPMyAlbum(f.s, f.p); ended || err != nil {
					t.Fatal(ended, err)
				}
				if strings.Contains(f.output.String(), "\u6ca1\u6709\u8bb0\u5f55") != photoNil ||
					strings.Contains(f.output.String(), "\u8fd8\u6ca1\u6709\u5efa\u5206\u7c7b") == photoNil {
					t.Fatal("nil and empty lists must not be collapsed", f.output.String())
				}
			}
		}
	}
}

func TestWAPMyAlbumRenderOwnerIsExactStringEquality(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name         string
		user, target legacy.Text
		owner        bool
	}{
		{"same", x("55"), x("55"), true},
		{"leading-zero", x("055"), x("55"), false},
		{"case", x("A"), x("a"), false},
		{"both-null", nil, nil, true},
		{"null-empty", nil, x(""), false},
		{"both-empty", x(""), x(""), true},
	} {
		for _, reference := range []bool{false, true} {
			for _, ver := range []string{"1", "2"} {
				f := newMyAlbumRenderFixture(ver, "", reference)
				f.s.UserID, f.s.ToUserID = tc.user, tc.target
				if ended, err := RenderWAPMyAlbum(f.s, f.p); ended || err != nil {
					t.Fatal(tc.name, ended, err)
				}
				if strings.Contains(f.output.String(), "album/admin_WAPadd.aspx") != tc.owner ||
					strings.Contains(f.output.String(), "album/myalbum_admin.aspx") != tc.owner {
					t.Fatal(tc.name, "owner links", f.output.String())
				}
			}
		}
	}
}

func TestWAPMyAlbumRenderEncodedBackURLOnlyInCategoryLinks(t *testing.T) {
	const encoded = "back%3fx%3d1%26amp%3by%3d2"
	for _, reference := range []bool{false, true} {
		for _, ver := range []string{"1", "2"} {
			f := newMyAlbumRenderFixture(ver, "", reference)
			calls := 0
			f.p.URLEncode = func(v legacy.Text) (legacy.Text, error) {
				calls++
				if v.String() != "back?x=1&amp;y=2" {
					t.Fatal("encoder must receive the unmodified page backurl")
				}
				return legacy.TextFromString(encoded), nil
			}
			if ended, err := RenderWAPMyAlbum(f.s, f.p); ended || err != nil {
				t.Fatal(ended, err)
			}
			if calls != 2 || strings.Count(f.output.String(), "&amp;backurl="+encoded) != 2 ||
				!strings.Contains(f.output.String(), "href=\"/root/back?x=1&amp;y=2") ||
				f.s.BackURL.String() != "back?x=1&amp;y=2" {
				t.Fatal("category encoding versus source link", calls, f.output.String())
			}
		}
	}
}

func TestWAPMyAlbumRenderRawUTF16AndInsertedViewMarker(t *testing.T) {
	x := legacy.TextFromString
	for _, reference := range []bool{false, true} {
		f := newMyAlbumRenderFixture("2", "raw-template", reference)
		raw := legacy.Text{0xd800, '<', '&', 0xdc00}
		f.s.List[0].Title = bookReplyRenderConcat(raw, x("[view]"))
		f.s.Subjects[0].Name = raw
		f.p.Convert = func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
			if v.String() != "raw-template" {
				t.Fatal("raw body must not enter Convert")
			}
			return bookReplyRenderConcat(legacy.Text{0xd800}, x("[view]/[view]"), legacy.Text{0xdc00}), nil
		}
		ended, err := RenderWAPMyAlbum(f.s, f.p)
		if !ended || err != nil {
			t.Fatal(ended, err)
		}
		half := (len(f.output) - 3) / 2
		body := slices.Clone(f.output[1 : 1+half])
		want := bookReplyRenderConcat(legacy.Text{0xd800}, body, x("/"), body, legacy.Text{0xdc00})
		if !slices.Equal(f.output, want) || !myAlbumContainsText(body, raw) ||
			strings.Count(body.String(), "[view]") != 1 {
			t.Fatal("raw UTF16 and inserted body markers must survive without recursive replacement")
		}
	}
}

func myAlbumContainsText(source, pattern legacy.Text) bool {
	for i := 0; i+len(pattern) <= len(source); i++ {
		if slices.Equal(source[i:i+len(pattern)], pattern) {
			return true
		}
	}
	return false
}

func TestWAPMyAlbumRenderNullRowsAndReachedDependencies(t *testing.T) {
	for _, tc := range []struct {
		name  string
		alter func(*myAlbumRenderFixture)
		index int64
		null  bool
	}{
		{"photo", func(f *myAlbumRenderFixture) { f.s.List = []*auth.WAPMyAlbumPhoto{nil} }, 9, true},
		{"subject", func(f *myAlbumRenderFixture) { f.s.Subjects = []*auth.WAPMyAlbumSubject{nil} }, 11, true},
		{"encode", func(f *myAlbumRenderFixture) { f.p.URLEncode = nil }, 11, false},
		{"WEB", func(f *myAlbumRenderFixture) { f.p.WEB = nil }, 11, false},
		{"VS", func(f *myAlbumRenderFixture) { f.p.GetVS = nil }, 11, false},
		{"Down", func(f *myAlbumRenderFixture) { f.p.Down = nil }, 11, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newMyAlbumRenderFixture("2", "", false)
			tc.alter(f)
			ended, err := RenderWAPMyAlbum(f.s, f.p)
			if ended || err == nil || f.s.Index != tc.index {
				t.Fatal("failure and index boundary", ended, err, f.s.Index)
			}
			if tc.null {
				var e *WAPPersonalRenderError
				if !errors.As(err, &e) || e.Kind != "System.NullReferenceException" {
					t.Fatal("null row must report the original CLR boundary", err)
				}
			} else if !errors.Is(err, auth.ErrWAPMyAlbumPending) {
				t.Fatal("unbound dependency must remain pending", err)
			}
		})
	}
	for _, reference := range []bool{false, true} {
		for _, ver := range []string{"1", "2"} {
			f := newMyAlbumRenderFixture(ver, "", reference)
			f.p.Convert, f.p.Clear, f.p.End = nil, nil, nil
			if ver == "1" {
				f.p.WEB = nil
			} else if reference {
				f.p.GetVS = nil
			}
			if ended, err := RenderWAPMyAlbum(f.s, f.p); ended || err != nil {
				t.Fatal("unreached helpers must not become extra requirements", ended, err)
			}
		}
	}
}

func TestWAPMyAlbumRenderNullStateStringsAndWEB(t *testing.T) {
	for _, frame := range []*auth.WAPMyAlbumState{nil, {}, {WAPLoadBodyState: &auth.WAPLoadBodyState{}}} {
		if ended, err := RenderWAPMyAlbum(frame, WAPMyAlbumRenderSteps{}); ended || err == nil {
			t.Fatal("nil state", ended, err)
		}
	}
	for _, reference := range []bool{false, true} {
		f := newMyAlbumRenderFixture("1", "", reference)
		f.s.HTTPStart, f.s.SID, f.s.BackURL, f.s.ERROR, f.s.ToNickname = nil, nil, nil, nil, nil
		f.s.List[0].Image, f.s.List[0].Title, f.s.Subjects[0].Name = nil, nil, nil
		if ended, err := RenderWAPMyAlbum(f.s, f.p); ended || err != nil {
			t.Fatal("String.Concat/Append(null) must remain valid", ended, err)
		}
		f = newMyAlbumRenderFixture("2", "", reference)
		f.web = nil
		f.p.Convert = func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
			if v != nil {
				t.Fatal("null WEB is not empty WEB")
			}
			return nil, nil
		}
		if ended, err := RenderWAPMyAlbum(f.s, f.p); ended || err == nil || len(f.output) != 0 {
			t.Fatal("null WEB must Clear then fail on converted null Replace", ended, err, f.output)
		}
	}
}

func TestWAPMyAlbumRenderEndErrorSkipsERRORAndDown(t *testing.T) {
	sentinel := errors.New("end")
	for _, reference := range []bool{false, true} {
		f := newMyAlbumRenderFixture("2", "[view]", reference)
		f.p.End = func() error { return sentinel }
		ended, err := RenderWAPMyAlbum(f.s, f.p)
		if !ended || !errors.Is(err, sentinel) || strings.Contains(f.output.String(), "ERROR") || strings.Contains(f.output.String(), "DOWN") {
			t.Fatal("End error boundary", ended, err, f.output.String())
		}
	}
}

func TestWAPMyAlbumRenderSubjectNameIsReadAfterEncoding(t *testing.T) {
	for _, reference := range []bool{false, true} {
		f := newMyAlbumRenderFixture("2", "", reference)
		encode, calls := f.p.URLEncode, 0
		f.p.URLEncode = func(v legacy.Text) (legacy.Text, error) {
			calls++
			if calls == 2 {
				f.s.Subjects[0] = &auth.WAPMyAlbumSubject{ID: 99, Name: legacy.TextFromString("new-name")}
				f.s.ToUserID, f.s.HTTPStart, f.s.SID = legacy.TextFromString("66"), legacy.TextFromString("/changed/"), legacy.TextFromString("NEXT")
			}
			return encode(v)
		}
		ended, err := RenderWAPMyAlbum(f.s, f.p)
		if ended || err != nil || calls != 2 ||
			!strings.Contains(f.output.String(), "href=\"/root/album/albumlist.aspx?siteid=1000&amp;classid=42&amp;smalltypeid=23&amp;touserid=55&amp;backurl=") ||
			strings.Contains(f.output.String(), "&amp;smalltypeid=99") ||
			!strings.Contains(f.output.String(), "\">new-name</a>") {
			t.Fatal("URL prefix precedes encoding, name follows it", ended, err, f.output.String())
		}
		if !reference && !strings.Contains(f.output.String(), "&amp;sid=NEXT\">new-name</a>") {
			t.Fatal("SID must be read after encoding", f.output.String())
		}
	}
}
