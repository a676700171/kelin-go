package auth

import (
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func referenceNavigationFixture() (*WAPWMLContext, WAPReferenceNavigationSteps, *WAPClassModel, *WAPClassModel, *[]string) {
	x := legacy.TextFromString
	w := &WAPWMLContext{Ver: x("3"), ClassID: x("31"), SiteID: x("1000"), HTTPStart: x("/"), SID: x("must-not-appear"), Lang: x("0")}
	current := &WAPClassModel{ClassID: 31, ParentID: 30, Name: x("C<&"), TypePath: x("bbs/")}
	parent := &WAPClassModel{ClassID: 30, ParentID: 0, Name: x("P"), TypePath: x("parent-not-used/")}
	var calls []string
	admin := x("admin")
	p := WAPReferenceNavigationSteps{
		AdminPath: func() (legacy.Text, error) { calls = append(calls, "admin:get"); return admin, nil },
		SetAdminPath: func(value legacy.Text) error {
			calls = append(calls, "admin:set:"+value.String())
			admin = value
			return nil
		},
		Rewrite: func() (legacy.Text, error) { calls = append(calls, "rewrite"); return x("0"), nil },
		GetLang: func(value, lang legacy.Text) (legacy.Text, error) {
			calls = append(calls, "lang:"+lang.String())
			return GetWAPLang(value, lang)
		},
		WAPNavigationSteps: WAPNavigationSteps{Lookup: func(site, column legacy.Text) (*WAPClassModel, error) {
			calls = append(calls, "lookup:"+site.String()+":"+column.String())
			switch column.String() {
			case "31":
				return current, nil
			case "30":
				return parent, nil
			default:
				return nil, nil
			}
		}},
	}
	return w, p, current, parent, &calls
}

func TestWAPReferenceNavigationExactHTMLAndSourceCurrentPath(t *testing.T) {
	w, p, _, _, calls := referenceNavigationFixture()
	got, err := GetWAPReferenceNavigation(w, p)
	want := `<div class='breadcrumb'><span class='crust'><a href="/wapindex.aspx?siteid=1000&amp;classid=0">` + "\u9996\u9875" + `</a><font class='arrow'><span></span></font></span><span class='crust'><a href="/wapindex.aspx?siteid=1000&amp;classid=30&amp;path=bbs/">P</a><font class='arrow'><span></span></font></span><span class='crust'><a href="/wapindex.aspx?siteid=1000&amp;classid=31&amp;path=bbs/">C<&</a><font class='arrow'><span></span></font></span></div>`
	wantCalls := []string{"admin:get", "lookup:1000:31", "rewrite", "lookup:1000:30", "rewrite", "lookup:1000:0", "rewrite", "lang:0"}
	if err != nil || got.String() != want || !reflect.DeepEqual(*calls, wantCalls) {
		t.Fatal("reference HTML/getter order changed", got.String(), want, *calls, err)
	}
	if strings.Contains(got.String(), "?sid=") || strings.Contains(got.String(), "&sid=") || strings.Contains(got.String(), "&amp;sid=") || strings.Contains(got.String(), "&gt;&gt;") || strings.Contains(got.String(), "<br/>") || strings.Contains(got.String(), "parent-not-used") {
		t.Fatal("retained navigation behavior leaked into reference HTML")
	}
}

func TestWAPReferenceNavigationWMLAndRewriteProfiles(t *testing.T) {
	for _, version := range []string{"1", "3", "0"} {
		for _, rewrite := range []string{"0", "1"} {
			t.Run(version+"/"+rewrite, func(t *testing.T) {
				w, p, _, _, _ := referenceNavigationFixture()
				w.Ver, w.Lang = legacy.TextFromString(version), legacy.TextFromString("2")
				p.AdminPath = func() (legacy.Text, error) { return legacy.TextFromString("custom-admin"), nil }
				p.Rewrite = func() (legacy.Text, error) { return legacy.TextFromString(rewrite), nil }
				got, err := GetWAPReferenceNavigation(w, p)
				page := "wapindex"
				if version == "0" {
					page = "custom-admin/wapindexedit"
				}
				link := func(id, name string) string {
					url := "/" + page + ".aspx?siteid=1000&amp;classid=" + id
					if id != "0" {
						url += "&amp;path=bbs/"
					}
					if rewrite == "1" && version != "0" {
						url = "/" + page + "-1000-" + id + ".html"
					}
					return `<a href="` + url + `">` + name + `</a>`
				}
				arrow := "<font class='arrow'><span></span></font></span>"
				want := "<div class='breadcrumb'><span class='crust'>" + link("0", "Index") + arrow + "<span class='crust'>" + link("30", "P") + arrow + "<span class='crust'>" + link("31", "C<&") + arrow + "</div>"
				if version == "1" {
					want = link("0", "Index") + " \u3009" + link("30", "P") + " \u3009" + link("31", "C<&") + "<br/>"
				}
				if err != nil || got.String() != want {
					t.Fatal("reference version/rewrite changed", got.String(), want, err)
				}
			})
		}
	}
}

func TestWAPReferenceNavigationNativeTargetsOnlyForPublicPages(t *testing.T) {
	for _, version := range []string{"0", "1", "3"} {
		t.Run(version, func(t *testing.T) {
			x := legacy.TextFromString
			w, p, _, _, _ := referenceNavigationFixture()
			w.Ver = x(version)
			p.Rewrite = func() (legacy.Text, error) { return x("1"), nil }
			var seen []string
			p.NativePageURL = func(site, class legacy.Text) (legacy.Text, error) {
				seen = append(seen, site.String()+":"+class.String())
				return x("/wapindex.html?siteid=" + site.String() + "&amp;classid=" + class.String()), nil
			}
			html, err := GetWAPReferenceNavigation(w, p)
			if err != nil {
				t.Fatal(err)
			}
			if version == "0" {
				if len(seen) != 0 || !strings.Contains(html.String(), "/admin/wapindexedit.aspx?") {
					t.Fatal("public target changed admin rendering", seen, html.String())
				}
				return
			}
			if !reflect.DeepEqual(seen, []string{"1000:31", "1000:30", "1000:0"}) ||
				strings.Count(html.String(), "/wapindex.html?") != 3 ||
				strings.Contains(html.String(), "?sid=") || strings.Contains(html.String(), "&amp;sid=") ||
				strings.Contains(html.String(), "&sid=") || strings.Contains(html.String(), "path=") {
				t.Fatal("incorrect native breadcrumb targets", seen, html.String())
			}
		})
	}
}

func TestWAPReferenceNavigationStaticNormalizationBeforeEmptyAndNull(t *testing.T) {
	for _, column := range []string{"", "0"} {
		w, p, _, _, _ := referenceNavigationFixture()
		w.ClassID = legacy.TextFromString(column)
		admin, gets, sets := legacy.Text{}, 0, 0
		p.AdminPath = func() (legacy.Text, error) { gets++; return admin, nil }
		p.SetAdminPath = func(value legacy.Text) error { sets++; admin = value; return nil }
		p.Lookup, p.Rewrite, p.GetLang = nil, nil, nil
		got, err := GetWAPReferenceNavigation(w, p)
		if err != nil || got == nil || len(got) != 0 || gets != 1 || sets != 1 || admin.String() != "admin" {
			t.Fatal("empty class skipped static normalization or reached later callbacks", got, err, gets, sets)
		}
	}
	admin, sets := legacy.Text{}, 0
	p := WAPReferenceNavigationSteps{AdminPath: func() (legacy.Text, error) { return admin, nil }, SetAdminPath: func(value legacy.Text) error { sets++; admin = value; return nil }}
	if got, err := GetWAPReferenceNavigation(nil, p); got != nil || !errors.Is(err, legacy.ErrCLRNullString) || sets != 1 || admin.String() != "admin" {
		t.Fatal("null receiver overtook source static setter", got, err, sets)
	}
	if got, err := GetWAPReferenceNavigation(nil, WAPReferenceNavigationSteps{}); got != nil || !errors.Is(err, ErrWAPNavigationPending) {
		t.Fatal("missing static dependency invented success", got, err)
	}
}

func TestWAPReferenceNavigationNullCurrentKeepsSourceHomeMarkup(t *testing.T) {
	for _, version := range []string{"1", "2"} {
		w, p, _, _, calls := referenceNavigationFixture()
		w.Ver = legacy.TextFromString(version)
		p.Lookup = func(site, column legacy.Text) (*WAPClassModel, error) {
			*calls = append(*calls, "null-current")
			return nil, nil
		}
		got, err := GetWAPReferenceNavigation(w, p)
		home := `<a href="/wapindex.aspx?siteid=1000&amp;classid=0">` + "\u9996\u9875" + `</a>`
		want := "<div class='breadcrumb'><span class='crust'>" + home + "</div>"
		if version == "1" {
			want = home + " \u3009<br/>"
		}
		if err != nil || got.String() != want || !reflect.DeepEqual(*calls, []string{"admin:get", "null-current", "rewrite", "lang:0"}) {
			t.Fatal("null current row fabricated a closed span or parent lookup", got.String(), want, *calls, err)
		}
	}
}

func TestWAPReferenceNavigationFiveLookupBoundAndCycles(t *testing.T) {
	for _, cycle := range []bool{false, true} {
		w, p, _, _, _ := referenceNavigationFixture()
		w.ClassID = legacy.TextFromString("9223372036854775807")
		var ids []string
		p.Lookup = func(site, column legacy.Text) (*WAPClassModel, error) {
			ids = append(ids, column.String())
			n, err := strconv.ParseInt(column.String(), 10, 64)
			if err != nil {
				return nil, err
			}
			parent := n - 1
			if cycle {
				parent = n
			}
			return &WAPClassModel{ClassID: n, ParentID: parent, Name: legacy.TextFromString(column.String()), TypePath: legacy.TextFromString("root")}, nil
		}
		got, err := GetWAPReferenceNavigation(w, p)
		if err != nil || len(ids) != 5 || strings.Count(got.String(), "<a href=") != 6 {
			t.Fatal("ancestor limit/cycle dedup changed", cycle, ids, got.String(), err)
		}
		if cycle {
			for _, id := range ids {
				if id != "9223372036854775807" {
					t.Fatal("cyclic lookup changed", ids)
				}
			}
		} else {
			for i, id := range ids {
				if id != strconv.FormatInt(9223372036854775807-int64(i), 10) {
					t.Fatal("Int64 ancestor id narrowed", ids)
				}
			}
		}
	}
}

func TestWAPReferenceNavigationDynamicReadsUseCapturedValues(t *testing.T) {
	w, p, current, _, _ := referenceNavigationFixture()
	pathReads := 0
	p.ObserveRead = func(owner any, name string, value any) error {
		if owner == current && name == "typePath" {
			pathReads++
			current.TypePath = legacy.TextFromString("later-path")
		}
		if name == "sid" {
			t.Fatal("reference navigation reads unused sid")
		}
		return nil
	}
	got, err := GetWAPReferenceNavigation(w, p)
	if err != nil || pathReads != 2 || !strings.Contains(got.String(), `classid=31&amp;path=bbs/`) || !strings.Contains(got.String(), `classid=30&amp;path=later-path`) {
		t.Fatal("current path read was memoized or reread prematurely", got.String(), pathReads, err)
	}
	rewrites := 0
	w, p, _, _, _ = referenceNavigationFixture()
	p.Rewrite = func() (legacy.Text, error) {
		rewrites++
		if rewrites == 2 {
			return legacy.TextFromString("1"), nil
		}
		return legacy.TextFromString("0"), nil
	}
	got, err = GetWAPReferenceNavigation(w, p)
	if err != nil || rewrites != 3 || !strings.Contains(got.String(), `/wapindex-1000-30.html`) || !strings.Contains(got.String(), `classid=31&amp;path=bbs/`) || !strings.Contains(got.String(), `classid=0`) {
		t.Fatal("rewrite getter was cached across links", got.String(), rewrites, err)
	}
}

func TestWAPReferenceNavigationReachedFailuresEscapeWithoutFallback(t *testing.T) {
	stop := errors.New("source navigation failure")
	for _, stage := range []string{"admin", "setter", "lookup", "parent", "rewrite", "language"} {
		t.Run(stage, func(t *testing.T) {
			w, p, _, _, _ := referenceNavigationFixture()
			switch stage {
			case "admin":
				p.AdminPath = func() (legacy.Text, error) { return nil, stop }
			case "setter":
				p.AdminPath = func() (legacy.Text, error) { return legacy.Text{}, nil }
				p.SetAdminPath = func(legacy.Text) error { return stop }
			case "lookup":
				p.Lookup = func(legacy.Text, legacy.Text) (*WAPClassModel, error) { return nil, stop }
			case "parent":
				old := p.Lookup
				p.Lookup = func(site, column legacy.Text) (*WAPClassModel, error) {
					if column.String() == "30" {
						return nil, stop
					}
					return old(site, column)
				}
			case "rewrite":
				p.Rewrite = func() (legacy.Text, error) { return nil, stop }
			case "language":
				p.GetLang = func(legacy.Text, legacy.Text) (legacy.Text, error) { return nil, stop }
			}
			if got, err := GetWAPReferenceNavigation(w, p); got != nil || !errors.Is(err, stop) {
				t.Fatal("source failure swallowed/partial navigation returned", got, err)
			}
		})
	}
	w, p, _, _, _ := referenceNavigationFixture()
	p.Rewrite = nil
	if got, err := GetWAPReferenceNavigation(w, p); got != nil || !errors.Is(err, ErrWAPNavigationPending) {
		t.Fatal("missing reached rewrite succeeded", got, err)
	}
}

func TestWAPReferenceNavigationDoesNotChangeRetainedLeaf(t *testing.T) {
	w, p, _, _, _ := referenceNavigationFixture()
	old, err := GetWAPNavigation(w, p.WAPNavigationSteps)
	if err != nil || !strings.Contains(old.String(), "&gt;&gt;") || !strings.Contains(old.String(), "sid=must-not-appear") || !strings.HasSuffix(old.String(), "<br/>") || strings.Contains(old.String(), "breadcrumb") {
		t.Fatal("reference implementation changed retained navigation", old.String(), err)
	}
}
