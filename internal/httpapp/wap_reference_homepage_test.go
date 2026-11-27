package httpapp

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPReferenceHomepageBindingIsLazyOptInAndKeepsOriginalWML(t *testing.T) {
	x := legacy.TextFromString
	s := auth.NewWAPHomepageState()
	base := auth.WAPHomepageSteps{}
	calls := 0
	base.Page.Top = func(title legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) { calls++; return title, nil }
	base.Page.Down = func(w *auth.WAPWMLContext) (legacy.Text, error) { calls++; return x("old down"), nil }
	base.Page.Convert = func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) { calls++; return v, nil }
	f := LegacyFlow{}
	old := f.bindReferenceHomepage(context.Background(), s, nil, base)
	if old.Completion.ReferenceLayout != nil || old.Defaults.LatestLayoutSelector != nil || old.Page.ReferenceCenter != nil || calls != 0 {
		t.Fatal("disabled profile changed old steps")
	}
	f.ReferencePostTemplate = true
	p := f.bindReferenceHomepage(context.Background(), s, nil, base)
	if p.Completion.ReferenceLayout == nil || p.Defaults.LatestLayoutSelector == nil || p.Page.ReferenceCenter == nil || calls != 0 || base.Completion.ReferenceLayout != nil {
		t.Fatal("eager or shared binding")
	}
	if _, err := p.Page.ReferenceCenter(); !errors.Is(err, auth.ErrWAPReferencePageModePending) {
		t.Fatal("unprepared center was accepted", err)
	}
	s.Ver = x("1")
	if handled, err := p.Page.ReferenceCenter(); handled || err != nil {
		t.Fatal(handled, err)
	}
	if v, err := p.Page.Top(x("old title"), s.WML); err != nil || v.String() != "old title" {
		t.Fatal(v, err)
	}
	if v, err := p.Page.Convert(x("old body"), s.WML); err != nil || v.String() != "old body" {
		t.Fatal(v, err)
	}
	if v, err := p.Page.Down(s.WML); err != nil || v.String() != "old down" || calls != 3 {
		t.Fatal(v, err, calls)
	}
}

func TestWAPReferenceHomepageChromePreservesLayoutNewlinesWithoutChangingBooks(t *testing.T) {
	x := legacy.TextFromString
	for _, ver := range []string{"2", "3", "5"} {
		t.Run(ver, func(t *testing.T) {
			f := referenceChromeHTTPFlow(t)
			s := auth.NewWAPHomepageState()
			s.SiteID = x("1000")
			w := &auth.WAPWMLContext{Site: auth.NewWAPUserModel(), User: auth.NewWAPUserModel(), Class: &auth.WAPClassModel{}, SiteID: x("1000"), Ver: x(ver), GlobalTop: x(""), GlobalDown: x(""), CSS: x("style"), URL: x("wapindex.aspx"), HTTPStart: x("/"), ClassID: x("0"), UserID: x("0"), Lang: x("0"), SID: x("")}
			s.WML = w
			source := x("<style>.probe{\r\ncolor:red;\r\n}</style><script>\r\nvar probe=1;\r\n</script>")
			index := f.bindReferencePageChrome(context.Background(), s, auth.WAPHomepageSteps{}, true)
			got, err := index.Page.Convert(source, w)
			if err != nil || !slices.Equal(got, source) {
				t.Fatal("layout markup changed", got.String(), err)
			}
			book := f.bindReferenceBookChrome(context.Background(), s, auth.WAPHomepageSteps{})
			body, err := book.Page.Convert(source, w)
			if err != nil {
				t.Fatal(err)
			}
			if ver == "3" {
				if !slices.Equal(body, source) {
					t.Fatal("desktop book conversion changed", body)
				}
			} else if !strings.Contains(body.String(), "<br/>") {
				t.Fatal("old book newline policy was replaced", body)
			}
		})
	}
}

func TestWAPReferenceHomepageDisabledPreservesLiveCallbacks(t *testing.T) {
	x := legacy.TextFromString
	s := auth.NewWAPHomepageState()
	w := &auth.WAPWMLContext{}
	argument, result := legacy.Text{'a', 0xd800}, legacy.Text{'r', 0xdfff}
	stop := errors.New("retained callback")
	calls := []string{}
	base := auth.WAPHomepageSteps{}
	base.Page.Top = func(v legacy.Text, got *auth.WAPWMLContext) (legacy.Text, error) {
		if got != w || !slices.Equal(v, argument) {
			t.Fatal("top arguments changed")
		}
		calls = append(calls, "top")
		return result, stop
	}
	base.Page.Convert = func(v legacy.Text, got *auth.WAPWMLContext) (legacy.Text, error) {
		if got != w || !slices.Equal(v, argument) {
			t.Fatal("convert arguments changed")
		}
		calls = append(calls, "convert")
		return result, stop
	}
	base.Page.Down = func(got *auth.WAPWMLContext) (legacy.Text, error) {
		if got != w {
			t.Fatal("down context changed")
		}
		calls = append(calls, "down")
		return nil, stop
	}
	base.Page.ReferenceCenter = func() (bool, error) { calls = append(calls, "center"); return true, stop }
	buffer := &auth.WAPCSSBuffer{Text: x("retained style")}
	base.Body.LookupCSS = func(site, css legacy.Text) (*auth.WAPCSSBuffer, error) {
		if !slices.Equal(site, x("1000")) || css != nil {
			t.Fatal("CSS arguments changed")
		}
		calls = append(calls, "css")
		return buffer, stop
	}
	p := (LegacyFlow{}).bindReferenceHomepage(context.Background(), s, nil, base)
	if len(calls) != 0 {
		t.Fatal("disabled binding was eager")
	}
	if v, err := p.Page.Top(argument, w); err != stop || !slices.Equal(v, result) {
		t.Fatal(v, err)
	}
	if v, err := p.Page.Convert(argument, w); err != stop || !slices.Equal(v, result) {
		t.Fatal(v, err)
	}
	if v, err := p.Page.Down(w); v != nil || err != stop {
		t.Fatal(v, err)
	}
	if handled, err := p.Page.ReferenceCenter(); !handled || err != stop {
		t.Fatal(handled, err)
	}
	if v, err := p.Body.LookupCSS(x("1000"), nil); v != buffer || err != stop {
		t.Fatal(v, err)
	}
	if !slices.Equal(calls, []string{"top", "convert", "down", "center", "css"}) {
		t.Fatal(calls)
	}
}

func TestWAPReferenceHomepageWMLForwardsMissingErrorsAndNullResults(t *testing.T) {
	for _, step := range []string{"top", "convert", "down"} {
		for _, mode := range []string{"missing", "error", "null"} {
			t.Run(step+"/"+mode, func(t *testing.T) {
				s := auth.NewWAPHomepageState()
				s.Ver = legacy.TextFromString("1")
				w := &auth.WAPWMLContext{}
				stop := errors.New("old WML failure")
				var result legacy.Text
				var wanted error
				if mode == "error" {
					result, wanted = legacy.Text{0xdfff}, stop
				} else if mode == "missing" {
					wanted = auth.ErrWAPIndexPending
				}
				calls := 0
				callback := func(v legacy.Text, got *auth.WAPWMLContext) (legacy.Text, error) {
					if v != nil || got != w {
						t.Fatal("old WML arguments replaced")
					}
					calls++
					return result, wanted
				}
				base := auth.WAPHomepageSteps{}
				if mode != "missing" {
					switch step {
					case "top":
						base.Page.Top = callback
					case "convert":
						base.Page.Convert = callback
					case "down":
						base.Page.Down = func(got *auth.WAPWMLContext) (legacy.Text, error) { return callback(nil, got) }
					}
				}
				p := (LegacyFlow{ReferencePostTemplate: true}).bindReferenceHomepage(context.Background(), s, nil, base)
				var got legacy.Text
				var err error
				switch step {
				case "top":
					got, err = p.Page.Top(nil, w)
				case "convert":
					got, err = p.Page.Convert(nil, w)
				case "down":
					got, err = p.Page.Down(w)
				}
				wantedCalls := 1
				if mode == "missing" {
					wantedCalls = 0
				}
				if err != wanted || !reflect.DeepEqual(got, result) || calls != wantedCalls {
					t.Fatal(got, err, calls)
				}
			})
		}
	}
}

func referenceHomepageLifecycleFixture(t *testing.T, ver string, rows []*auth.WAPReferencePageModel) (LegacyFlow, *auth.WAPLoadBodyState, *WAPHomepageHTTP, auth.WAPHomepageSteps, auth.WAPLoadTailSteps) {
	t.Helper()
	x := legacy.TextFromString
	f := referenceChromeHTTPFlow(t)
	f.ReferencePostTemplate = true
	f.WAPReferenceLayout = &wapReferenceLayoutRuntime{}
	if err := f.WAPApplication.Set(x("PM1000"), rows); err != nil {
		t.Fatal(err)
	}
	h := referenceLayoutHTTP(t, "GET", "http://wap.site.test/wapindex.aspx?siteid=1000&classid=0", "")
	h.options.PageURLIndexOf = auth.NewWAPCultureSteps(f.Culture).IndexOf
	s := auth.NewWAPHomepageState()
	s.SiteID, s.ClassID, s.Ver, s.Width, s.Lang = x("1000"), x("0"), x(ver), x("0"), x("0")
	s.HTTPStart = x("/")
	s.GlobalTop, s.GlobalDown, s.NonVIPTop, s.NonVIPDown, s.InOpen = x(""), x(""), x(""), x(""), x("1")
	s.VersionValues = make([]legacy.Text, 60)
	for i := range s.VersionValues {
		s.VersionValues[i] = x("")
	}
	s.Site = auth.NewWAPUserModel()
	site := s.Site.(*auth.WAPUserModel)
	site.Version, site.SiteName, site.SiteVIP = x(strings.Repeat("|", 59)), x("Site"), x("1")
	site.Sex, site.Age = 8, 99
	s.Class.Name = x("Board")
	u := auth.WAPUserModelAccessors()
	base := auth.WAPHomepageSteps{
		Body: auth.WAPLoadBodySteps{User: u, LookupCSS: func(legacy.Text, legacy.Text) (*auth.WAPCSSBuffer, error) {
			return &auth.WAPCSSBuffer{Text: x("style")}, nil
		}},
		Input:      auth.WAPLoadInputSteps{Source: auth.WAPLoadSourceSteps{RequestValue: h.RequestValue}},
		Completion: auth.WAPLoadCompletionSteps{Tail: auth.WAPLoadTailSteps{URL: func() (legacy.Text, error) { return h.PageURL(s.SiteID) }}},
	}
	tail := auth.WAPLoadTailSteps{
		UserText: u.UserText, UserNumber: u.UserNumber, ClassParent: func(v any) (int64, error) { return v.(*auth.WAPClassModel).ParentID, nil },
		URL: base.Completion.Tail.URL, RequestValue: h.RequestValue,
		Session: func() (*auth.WAPLoadTailSession, error) {
			return &auth.WAPLoadTailSession{Get: func(legacy.Text) (*auth.WAPLoadTailObject, error) { return nil, nil }}, nil
		},
		Request: func() (*auth.WAPLoadTailRequest, error) {
			return &auth.WAPLoadTailRequest{Cookies: h.request.Cookies}, nil
		},
		KillNone:   func() (legacy.Text, error) { return x("0"), nil },
		ClassCount: func() error { return nil }, CheckView: func() error { return nil },
		Now: func() (time.Time, error) { return f.Now(), nil },
	}
	return f, s, h, base, tail
}

func TestWAPReferenceHomepageEnabledBinderRunsPrepareTailAndCenter(t *testing.T) {
	x := legacy.TextFromString
	for _, ver := range []string{"2", "3", "4", "5"} {
		t.Run(ver, func(t *testing.T) {
			source := "<style>.probe{\r\ncolor:red;\r\n}</style><script>\r\nvar probe=1;\r\n</script>"
			rows := []*auth.WAPReferencePageModel{
				{Part: x("1"), Ver: x("0"), KeyClassID: x("0"), KeyFunction: x(""), PageName: x(""), HTMLCode: x("<header>[classname]</header>")},
				{Part: x("2"), Ver: x("0"), KeyClassID: x("0"), KeyFunction: x(""), PageName: x(""), HTMLCode: x(source)},
				{Part: x("3"), Ver: x("0"), KeyClassID: x("0"), KeyFunction: x(""), PageName: x(""), HTMLCode: x("<footer>tail</footer>")},
			}
			f, s, h, base, tail := referenceHomepageLifecycleFixture(t, ver, rows)
			beforeSite := *s.Site.(*auth.WAPUserModel)
			w := s.WML
			base.Page.Top = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) {
				t.Fatal("enabled binder used old top")
				return nil, nil
			}
			base.Page.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) {
				t.Fatal("enabled binder used old converter")
				return nil, nil
			}
			base.Page.Down = func(*auth.WAPWMLContext) (legacy.Text, error) {
				t.Fatal("enabled binder used old down")
				return nil, nil
			}
			p := f.bindReferenceHomepage(context.Background(), s, h, base)
			if err := p.Completion.ReferenceLayout.Prepare(s); err != nil {
				t.Fatal(err)
			}
			s.Output = x("unrendered")
			if handled, err := p.Page.ReferenceCenter(); handled || !errors.Is(err, auth.ErrWAPReferencePageModePending) || s.Output.String() != "unrendered" {
				t.Fatal("center ran before tail", handled, err, s.Output)
			}
			counts, views := 0, 0
			tail.ClassCount = func() error { counts++; return nil }
			tail.CheckView = func() error { views++; return nil }
			if err := p.Completion.ReferenceLayout.Tail(s, tail); err != nil {
				t.Fatal(err)
			}
			if got, err := p.Page.Convert(x(source), w); err != nil || !slices.Equal(got, x(source)) {
				t.Fatal("enabled homepage lost layout newlines", got, err)
			}
			if handled, err := p.Page.ReferenceCenter(); !handled || err != nil || !slices.Equal(s.Output, x("<header>Board</header>"+source+"<footer>tail</footer>")) {
				t.Fatal(handled, err, s.Output)
			}
			if counts != 1 || views != 1 || s.WML != w || w.Site != s.Site || w.Class != s.Class || w.User != s.User || !reflect.DeepEqual(beforeSite, *s.Site.(*auth.WAPUserModel)) {
				t.Fatal("lifecycle replayed or model identity changed", counts, views)
			}
			other := *w
			s.WML = &other
			if handled, err := p.Page.ReferenceCenter(); handled || !errors.Is(err, auth.ErrWAPReferencePageModePending) {
				t.Fatal("center accepted another WML", handled, err)
			}
			s.WML = w
		})
	}
}

func TestWAPReferenceHomepageIncompleteLifecycleNeverRendersCenter(t *testing.T) {
	x := legacy.TextFromString
	for _, stage := range []string{"transfer", "tail-error"} {
		t.Run(stage, func(t *testing.T) {
			rows := []*auth.WAPReferencePageModel{{Part: x("2"), Ver: x("0"), KeyClassID: x("0"), KeyFunction: x(""), PageName: x(""), HTMLCode: x("center")}}
			if stage == "transfer" {
				rows = []*auth.WAPReferencePageModel{{Part: x("0"), Ver: x("0"), KeyClassID: x(""), KeyFunction: x(""), PageName: x("/wapindex.aspx"), HTMLCode: x("/bbs/book_view.aspx")}}
			}
			f, s, h, base, tail := referenceHomepageLifecycleFixture(t, "2", rows)
			p := f.bindReferenceHomepage(context.Background(), s, h, base)
			stop := errors.New("tail stopped")
			err := p.Completion.ReferenceLayout.Prepare(s)
			if stage == "transfer" {
				var signal *wapReferenceLayoutTransfer
				if !errors.As(err, &signal) || signal == nil {
					t.Fatal("prepare did not transfer", err)
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				tail.CheckView = func() error { return stop }
				if err := p.Completion.ReferenceLayout.Tail(s, tail); err != stop {
					t.Fatal(err)
				}
			}
			s.Output = x("unchanged")
			if handled, err := p.Page.ReferenceCenter(); handled || !errors.Is(err, auth.ErrWAPReferencePageModePending) || s.Output.String() != "unchanged" {
				t.Fatal(handled, err, s.Output)
			}
			if _, err := p.Page.Convert(x("body"), s.WML); !errors.Is(err, auth.ErrWAPReferencePageModePending) {
				t.Fatal("incomplete lifecycle converted body", err)
			}
		})
	}
}

const referenceHomepageTestCSSPrefix = "<link rel=\"stylesheet\" href=\"/Template/default/default.css\" type=\"text/css\">\r\n" +
	"<script src=\"/Template/default/js/TouchSlide.1.1.js\"></script>\r\n" +
	"<script src=\"/Template/default/js/common.js\" defer></script>\r\n"

func TestWAPReferenceHomepageCSSPrepareTailPreservesStoredStyle(t *testing.T) {
	x := legacy.TextFromString
	f, s, h, base, tail := referenceHomepageLifecycleFixture(t, "2", []*auth.WAPReferencePageModel{})
	suffix := x("<style>\r\n.custom{color:red;}\r\n</style>")
	stored := &auth.WAPCSSBuffer{Text: append(x(referenceHomepageTestCSSPrefix), suffix...)}
	before := slices.Clone(stored.Text)
	calls := 0
	base.Body.LookupCSS = func(site, css legacy.Text) (*auth.WAPCSSBuffer, error) {
		calls++
		if !slices.Equal(site, s.SiteID) || !slices.Equal(css, s.CS) {
			t.Fatal("prepare changed lookup arguments")
		}
		return stored, nil
	}
	p := f.bindReferenceHomepage(context.Background(), s, h, base)
	if calls != 0 {
		t.Fatal("binding read CSS")
	}
	if err := p.Completion.ReferenceLayout.Prepare(s); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || s.CSS == stored || !slices.Equal(s.CSS.Text, suffix) || !slices.Equal(stored.Text, before) {
		t.Fatal("prepare changed stored CSS", calls, s.CSS, stored)
	}
	if err := p.Completion.ReferenceLayout.Tail(s, tail); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(s.WML.CSS, suffix) || !slices.Equal(stored.Text, before) {
		t.Fatal("tail changed CSS suffix or stored object")
	}
	if got, err := p.Page.Convert(suffix, s.WML); err != nil || !slices.Equal(got, suffix) {
		t.Fatal("live homepage converter changed CSS newlines", got, err)
	}
	top, err := p.Page.Top(x("Title"), s.WML)
	if err != nil || strings.Count(top.String(), "/Template/default/default.css") != 1 || strings.Count(top.String(), "/Template/default/js/common.js") != 1 || strings.Contains(top.String(), "TouchSlide") || !strings.Contains(top.String(), suffix.String()) || !slices.Equal(stored.Text, before) {
		t.Fatal("reference head duplicated recovery assets", top, err)
	}
}

func TestWAPReferenceHomepageCSSStripsOnlyExactPrefixAndClonesSuffix(t *testing.T) {
	x := legacy.TextFromString
	suffix := append(x("<style>\r\n.custom{}\r\n</style>"+referenceHomepageTestCSSPrefix), 0xd800)
	prefixed := append(x(referenceHomepageTestCSSPrefix), suffix...)
	for _, tc := range []struct {
		name        string
		input, want legacy.Text
		strip       bool
	}{
		{"null-text", nil, nil, false}, {"empty", x(""), x(""), false},
		{"short", x("<link"), x("<link"), false},
		{"prefix-only", x(referenceHomepageTestCSSPrefix), x(""), true},
		{"dynamic-suffix", prefixed, suffix, true},
		{"LF-not-CRLF", x(strings.ReplaceAll(referenceHomepageTestCSSPrefix, "\r\n", "\n")), x(strings.ReplaceAll(referenceHomepageTestCSSPrefix, "\r\n", "\n")), false},
		{"leading-space", x(" " + referenceHomepageTestCSSPrefix), x(" " + referenceHomepageTestCSSPrefix), false},
		{"middle", x("custom" + referenceHomepageTestCSSPrefix), x("custom" + referenceHomepageTestCSSPrefix), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := &auth.WAPCSSBuffer{Text: slices.Clone(tc.input)}
			before := slices.Clone(input.Text)
			got := referenceHomepageCSS(input)
			if !reflect.DeepEqual(got.Text, tc.want) || (got != input) != tc.strip || !reflect.DeepEqual(input.Text, before) {
				t.Fatal(got, input, tc.strip)
			}
			if tc.strip && len(got.Text) != 0 {
				got.Text[0] = 'X'
				if !reflect.DeepEqual(input.Text, before) {
					t.Fatal("returned suffix aliases original CSS")
				}
				input.Text[len(x(referenceHomepageTestCSSPrefix))+1] = 'Y'
				if got.Text[1] != tc.want[1] {
					t.Fatal("original CSS aliases returned suffix")
				}
			}
		})
	}
	if referenceHomepageCSS(nil) != nil {
		t.Fatal("nil buffer changed")
	}
}

func TestWAPReferenceHomepageCSSBindingRetainsSiteParametersErrorsAndDynamicEdits(t *testing.T) {
	x := legacy.TextFromString
	stop := errors.New("CSS lookup stopped")
	for _, tc := range []struct {
		name                       string
		site                       legacy.Text
		enabled, null, fail, strip bool
	}{
		{"enabled", x("1000"), true, false, false, true},
		{"disabled", x("1000"), false, false, false, false},
		{"other-site", x("1001"), true, false, false, false},
		{"null-site", nil, true, false, false, false},
		{"leading-zero", x("01000"), true, false, false, false},
		{"space", x("1000 "), true, false, false, false},
		{"error-with-buffer", x("1000"), true, false, true, false},
		{"null-buffer", x("1000"), true, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			css := legacy.Text{'c', 0xdfff}
			buffer := &auth.WAPCSSBuffer{Text: x(referenceHomepageTestCSSPrefix + "custom-one\r\n")}
			before := slices.Clone(buffer.Text)
			calls := 0
			base := auth.WAPHomepageSteps{}
			base.Body.LookupCSS = func(site, gotCSS legacy.Text) (*auth.WAPCSSBuffer, error) {
				calls++
				if !reflect.DeepEqual(site, tc.site) || !slices.Equal(gotCSS, css) {
					t.Fatal("lookup parameters changed")
				}
				if tc.null {
					return nil, nil
				}
				if tc.fail {
					return buffer, stop
				}
				return buffer, nil
			}
			p := (LegacyFlow{ReferencePostTemplate: tc.enabled}).bindReferenceHomepage(context.Background(), auth.NewWAPHomepageState(), nil, base)
			if calls != 0 {
				t.Fatal("lookup was eager")
			}
			got, err := p.Body.LookupCSS(tc.site, css)
			if calls != 1 || (err == stop) != tc.fail || err != nil && !tc.fail || !reflect.DeepEqual(buffer.Text, before) {
				t.Fatal(calls, err, buffer)
			}
			if tc.null {
				if got != nil {
					t.Fatal(got)
				}
			} else if tc.strip {
				if got == buffer || !slices.Equal(got.Text, x("custom-one\r\n")) {
					t.Fatal(got)
				}
			} else if got != buffer {
				t.Fatal("passthrough buffer replaced")
			}
			if tc.strip {
				buffer.Text = x(referenceHomepageTestCSSPrefix + "custom-two\r\n")
				second, err := p.Body.LookupCSS(tc.site, css)
				if err != nil || calls != 2 || second == buffer || second == got || !slices.Equal(second.Text, x("custom-two\r\n")) || !slices.Equal(got.Text, x("custom-one\r\n")) {
					t.Fatal(second, err, calls)
				}
				old, err := base.Body.LookupCSS(tc.site, css)
				if err != nil || old != buffer || !slices.Equal(old.Text, x(referenceHomepageTestCSSPrefix+"custom-two\r\n")) {
					t.Fatal("base lookup changed", old, err)
				}
			}
		})
	}
	p := (LegacyFlow{ReferencePostTemplate: true}).bindReferenceHomepage(context.Background(), auth.NewWAPHomepageState(), nil, auth.WAPHomepageSteps{})
	if p.Body.LookupCSS != nil {
		t.Fatal("missing lookup synthesized")
	}
}
