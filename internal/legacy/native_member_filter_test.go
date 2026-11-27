package legacy

import (
	"errors"
	"testing"
)

func TestNativeMemberInputFilterLatestTransforms(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"&$x$0\"'< >\r\n", "&$x$$0\u201d\u2019&lt; &gt;[br]"},
		{"\u20ac%1A\x02", "\u20ac%1A\x02"},
		{"JAVASCRIPT fromCHARcode CLICK .js .Js .JS .jS", "\uff4aavascript \uff46romCharCode \uff43lick .\uff4a\uff53 .\uff4a\uff53 .\uff4a\uff53 .\uff4a\uff53"},
		{"[sid][sid1] action=login", "[sid2][sid2] *login"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			got, err := (NativeMemberInputFilter{}).ToHtm(TextFromString(tc.input))
			if err != nil || got.String() != tc.want {
				t.Fatalf("ToHtm: %q want %q err=%v", got.String(), tc.want, err)
			}
		})
	}
	got, err := (NativeMemberInputFilter{}).ToHtm(nil)
	if err != nil || got == nil || len(got) != 0 {
		t.Fatal("null/empty is not real empty text")
	}
}

func TestNativeMemberInputFilterManagerChecksAreDistinct(t *testing.T) {
	for _, tc := range []struct {
		m04, m01 bool
	}{
		{false, false},
		{true, false},
		{false, true},
		{true, true},
	} {
		// SiteList3 suppresses bracket tokens before the sid replacement stage.
		filter := NativeMemberInputFilter{HasSite: true, SiteList: 1, KLFilterAll: "=", Manager04: tc.m04, Manager01: tc.m01}
		got, err := filter.ToHtm(TextFromString("[url=x[sid] action=go"))
		want := "\uff3b url*x[sid2] action*go"
		if tc.m04 {
			want = "[url*x[sid] action*go"
		}
		if err != nil || got.String() != want {
			t.Fatalf("distinct managers %t/%t: %q want %q err=%v", tc.m04, tc.m01, got.String(), want, err)
		}
	}
	for _, m04 := range []bool{false, true} {
		for _, m01 := range []bool{false, true} {
			got, err := (NativeMemberInputFilter{Manager04: m04, Manager01: m01}).ToHtm(TextFromString("[sid] ACTION=x"))
			want := "[sid2] *x"
			if m04 {
				want = "[sid] *x"
			}
			if m01 {
				if m04 {
					want = "[sid] ACTION=x"
				} else {
					want = "[sid2] ACTION=x"
				}
			}
			if err != nil || got.String() != want {
				t.Fatalf("04 != 01: %q want %q %v", got.String(), want, err)
			}
		}
	}
}

func TestNativeMemberInputFilterSiteAndPatternOrder(t *testing.T) {
	for _, tc := range []struct {
		siteList int64
		want     string
	}{
		{1, "\uff3b url \uff3b anchor [img [x]"}, {2, "[url [anchor \uff3b img [x]"}, {3, "\uff3burl \uff3banchor \uff3bimg \uff3bx\uff3d"},
	} {
		got, err := (NativeMemberInputFilter{HasSite: true, SiteList: tc.siteList}).ToHtm(TextFromString("[url [anchor [img [x]"))
		if err != nil || got.String() != tc.want {
			t.Fatalf("SiteList%d: %q %v", tc.siteList, got.String(), err)
		}
	}
	got, err := (NativeMemberInputFilter{KLIn: "abc|(", KLFilterAll: "d.e", HasSite: true, SiteFilter: "xyz"}).ToHtm(TextFromString("ABC d.e xyz"))
	if err != nil || got.String() != "* * *" {
		t.Fatalf("pattern order/invalid regex: %q %v", got.String(), err)
	}
	value := Text{0xd800, 'A', 'B', 'C', 0xdc00}
	got, err = (NativeMemberInputFilter{KLIn: "abc"}).ToHtm(value)
	if err != nil || len(got) != 3 || got[0] != 0xd800 || got[1] != '*' || got[2] != 0xdc00 {
		t.Fatal("UTF16 units lost")
	}
}

func TestNativeMemberRequestValueFormFirstAndSignedClassBoundary(t *testing.T) {
	values, err := ParseRequestValues("needpassword=query&logname=query&siteid=1000", []byte("needpassword=form&logname=&siteid=1001"), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"needpassword": "form", "logname": "query", "siteid": "1001", "missing": ""} {
		got, err := NativeMemberRequestValue(values, name, NativeMemberInputFilter{})
		if err != nil || got == nil || got.String() != want {
			t.Fatalf("form-first %s: %q %v", name, got.String(), err)
		}
	}
	values, _ = ParseRequestValues("classid=1,2", nil, "utf-8")
	if _, err := NativeMemberRequestValue(values, "classid", NativeMemberInputFilter{}); !errors.Is(err, ErrNativeMemberSignedClassPending) {
		t.Fatal("signed source branch silently treated as normal list")
	}
	values, _ = ParseRequestValues("siteid=invalid", nil, "utf-8")
	var numeric *ParameterError
	if _, err := NativeMemberRequestValue(values, "siteid", NativeMemberInputFilter{}); !errors.As(err, &numeric) {
		t.Fatal("nonnumeric scope accepted")
	}
}
