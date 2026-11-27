package auth

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type latestGourlFixture struct {
	steps     WAPLinkReturnLatestSteps
	session   map[string]legacy.Text
	link      *WAPLinkReturnLatestRecord
	class     *WAPLinkReturnLatestClass
	events    []string
	counter   int
	counts    []WAPLinkReturnLatestCount
	cookies   map[string]legacy.Text
	redirects []legacy.Text
	failAt    string
}

func newLatestGourlFixture() *latestGourlFixture {
	x := legacy.TextFromString
	f := &latestGourlFixture{
		session: map[string]legacy.Text{},
		link:    &WAPLinkReturnLatestRecord{ID: 42, ClassID: 8, Title: x("Link title"), RedirectURL: x("https://external.test/a?x=1&amp;y=2")},
		class:   &WAPLinkReturnLatestClass{ID: 8, SmallImage: x("slot-image")},
		cookies: map[string]legacy.Text{"GUID": x("existing-guid"), "sidexample": x("live-session"), "sid": x("other")},
	}
	owner := new(int)
	f.steps = WAPLinkReturnLatestSteps{
		Targets: &WAPLinkReturnLatestTargets{list: x("/link/book_list.html"), home: x("/")},
		QueryGet: func(key legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "query:"+key.String())
			if key.String() != "id" {
				return nil, ErrWAPLinkPending
			}
			return x("1000_42"), nil
		},
		ServerVariable: func(key legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "server:"+key.String())
			switch key.String() {
			case "REMOTE_ADDR":
				return x("198.51.100.7"), nil
			case "HTTP_HOST":
				return x("example.test:8080"), nil
			case "x-up-calling-line-id":
				return x("mobile-7"), nil
			case "HTTP_REFERER":
				return x("https://ref.test/path"), nil
			case "HTTP_USER_AGENT":
				return x("fixture-agent"), nil
			default:
				return nil, ErrWAPLinkPending
			}
		},
		IsNumeric: func(value legacy.Text) (bool, error) { return legacy.CLRIsNumericZhCN(value) },
		Int64Text: func(value int64) (legacy.Text, error) { return x(strconv.FormatInt(value, 10)), nil },
		SessionGet: func(key legacy.Text) (legacy.Text, bool, error) {
			f.events = append(f.events, "session:get:"+key.String())
			value, ok := f.session[key.String()]
			return value, ok, nil
		},
		SessionSet: func(key, value legacy.Text) error {
			f.events = append(f.events, "session:set:"+key.String()+"="+value.String())
			f.session[key.String()] = append(legacy.Text(nil), value...)
			return nil
		},
		CounterConnection: func(instance legacy.Text) (any, error) {
			f.events = append(f.events, "counter-owner")
			if instance.String() != "site-db" {
				return nil, errors.New("wrong counter instance")
			}
			return owner, nil
		},
		Increment: func(got any, id int64) (int64, error) {
			f.events = append(f.events, "book-re")
			if got != owner || id != 42 {
				return 0, errors.New("wrong counter target")
			}
			f.counter++
			if f.failAt == "after-counter" {
				return 0, errors.New("after counter")
			}
			return 1, nil
		},
		NewLink: func(instance legacy.Text) (any, error) {
			f.events = append(f.events, "new-link")
			return owner, nil
		},
		GetModel: func(got any, id int64) (*WAPLinkReturnLatestRecord, error) {
			f.events = append(f.events, "get-model")
			if got != owner || id != 42 {
				return nil, errors.New("wrong record lookup")
			}
			if f.failAt == "get-model" {
				return nil, errors.New("get model failed")
			}
			return f.link, nil
		},
		NowText: func() (legacy.Text, error) { f.events = append(f.events, "now-text"); return x("now-start"), nil },
		GUIDCookie: func() (legacy.Text, bool, error) {
			f.events = append(f.events, "guid-cookie")
			value, ok := f.cookies["GUID"]
			return value, ok, nil
		},
		Left: func(value legacy.Text, n int32) (legacy.Text, error) {
			f.events = append(f.events, "left:"+strconv.FormatInt(int64(n), 10))
			return append(legacy.Text{}, value[:min(len(value), int(n))]...), nil
		},
		NewGUID: func() (legacy.Text, error) {
			f.events = append(f.events, "new-guid")
			return x("12345678-90ab-cdef"), nil
		},
		GUIDStamp:         func() (legacy.Text, error) { f.events = append(f.events, "guid-stamp"); return x("25123456"), nil },
		ExpireGUIDOneYear: func() error { f.events = append(f.events, "guid-expiry-year"); return nil },
		SetGUIDValue: func(value legacy.Text) error {
			f.events = append(f.events, "guid-set:"+value.String())
			f.cookies["GUID"] = append(legacy.Text(nil), value...)
			return nil
		},
		MapRoot: func() (legacy.Text, error) { f.events = append(f.events, "map-root"); return x("D:/site"), nil },
		CityMapPath: func(root legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "city-map")
			return x(root.String() + "/visiteCount/QQWry.Dat"), nil
		},
		LocateCity: func(path, ip legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "city")
			if path.String() != "D:/site/visiteCount/QQWry.Dat" || ip.String() != "198.51.100.7" {
				return nil, errors.New("wrong city lookup inputs")
			}
			return x("fixture-city"), nil
		},
		RequestURL: func() (legacy.Text, error) {
			f.events = append(f.events, "request-url")
			return x("http://example.test/link/gourl.html?id=1000_42"), nil
		},
		SaveCount: func(count WAPLinkReturnLatestCount) error {
			f.events = append(f.events, "save-count")
			f.counts = append(f.counts, count)
			if f.failAt == "count" {
				return errors.New("count failed")
			}
			return nil
		},
		ClassConnection: func(legacy.Text) (any, error) { f.events = append(f.events, "class-owner"); return owner, nil },
		ReadClass: func(got any, id int64) (*WAPLinkReturnLatestClass, error) {
			f.events = append(f.events, "class-row")
			if got != owner || id != f.link.ClassID {
				return nil, errors.New("wrong class lookup")
			}
			return f.class, nil
		},
		SiteDefault: func(value legacy.Text, slot int64) (legacy.Text, error) {
			f.events = append(f.events, "site-default")
			if slot != 5 {
				return nil, errors.New("wrong smallimg slot")
			}
			if value.String() == "slot-on" {
				return x("1"), nil
			}
			return x("0"), nil
		},
		ClearCookie: func(name legacy.Text) error {
			f.events = append(f.events, "clear-cookie:"+name.String())
			f.cookies[name.String()] = x("")
			return nil
		},
		StartsWith: func(source, prefix legacy.Text) (bool, error) {
			return strings.HasPrefix(source.String(), prefix.String()), nil
		},
		Redirect: func(target legacy.Text) error {
			f.events = append(f.events, "redirect:"+target.String())
			f.redirects = append(f.redirects, append(legacy.Text(nil), target...))
			return nil
		},
	}
	return f
}

func runLatestGourl(f *latestGourlFixture) error {
	s := NewWAPLinkReturnLatestState(legacy.TextFromString("site-db"))
	return LoadWAPLinkReturnLatest(s, f.steps)
}

func TestWAPLinkReturnLatestWholeOrderAndRedirectURL(t *testing.T) {
	f := newLatestGourlFixture()
	err := runLatestGourl(f)
	if !errors.Is(err, ErrWAPLinkReturnLatestRedirected) || f.counter != 1 || len(f.redirects) != 1 {
		t.Fatal("latest gourl did not execute complete flow", err, f.counter, f.redirects)
	}
	if got, want := f.redirects[0].String(), "https://external.test/a?x=1&y=2"; got != want {
		t.Fatalf("redirectURL priority/replace got %q want %q", got, want)
	}
	if !slices.Equal(f.events, []string{
		"query:id", "session:set:KL_FROM_LINKID=42", "server:REMOTE_ADDR", "counter-owner", "book-re", "new-link", "get-model",
		"session:get:userStartTime_link", "now-text", "session:set:userStartTime_link=now-start", "server:x-up-calling-line-id", "server:x-up-calling-line-id",
		"guid-cookie", "guid-cookie", "left:16", "map-root", "city-map", "city", "request-url", "left:300",
		"server:HTTP_REFERER", "left:300", "server:HTTP_USER_AGENT", "left:100", "map-root", "server:HTTP_HOST",
		"save-count", "class-owner", "class-row", "site-default", "server:HTTP_HOST", "clear-cookie:sidexample",
		"redirect:https://external.test/a?x=1&y=2",
	}) {
		t.Fatal("latest business order changed", f.events)
	}
	if got := f.session["KL_FROM_LINKID"].String(); got != "42" {
		t.Fatal("link id session value", got)
	}
	count := f.counts[0]
	if count.SiteID != 1000 || count.LinkID != 42 || count.MemberID != 0 || count.Elapsed != 0 ||
		count.URL.String() != "http://example.test/link/gourl.html?id=1000_42" || count.Referer.String() != "https://ref.test/path" ||
		count.UA.String() != "fixture-agent" || count.IP.String() != "198.51.100.7" || count.UserStartTime.String() != "" ||
		count.Root.String() != "D:/site" || count.Host.String() != "example.test:8080" || count.Platform.String() != "wap" ||
		count.Mobile.String() != "mobile-7" || count.GUID.String() != "existing-guid" || count.City.String() != "fixture-city" ||
		count.ClassID.String() != "8" || count.Title.String() != "Link title" {
		t.Fatal("Count.SaveCount 17-argument payload changed", count)
	}
	if f.cookies["sidexample"].String() != "" || f.cookies["sid"].String() != "other" {
		t.Fatal("gourl did not clear only host-prefixed SID", f.cookies)
	}
}

func TestWAPLinkReturnLatestRedirectPrefixAndFallbackPriority(t *testing.T) {
	for _, tc := range []struct {
		name, redirectURL, smallimg, want string
	}{
		{"site-relative", "/go/path?a=1&amp;b=2", "slot-on", "/go/path?a=1&b=2"},
		{"http-case-sensitive", "https://external.test/x", "slot-on", "https://external.test/x"},
		{"unsupported-prefix-falls-to-class", "ftp://external.test/x", "slot-on", "/link/book_list.html?siteid=1000&classid=8"},
		{"empty-smallimg-default-home", "", "slot-off", "/?siteid=1000"},
		{"unsupported-prefix-falls-to-home", "custom:target", "slot-off", "/?siteid=1000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newLatestGourlFixture()
			f.link.RedirectURL, f.class.SmallImage = legacy.TextFromString(tc.redirectURL), legacy.TextFromString(tc.smallimg)
			err := runLatestGourl(f)
			if !errors.Is(err, ErrWAPLinkReturnLatestRedirected) || len(f.redirects) != 1 || f.redirects[0].String() != tc.want {
				t.Fatal("wrong redirect fallback", err, f.redirects)
			}
		})
	}
}

func TestWAPLinkReturnLatestRepeatedGETAlwaysIncrementsAndDoesNotUseOldMarker(t *testing.T) {
	f := newLatestGourlFixture()
	for i := 0; i < 2; i++ {
		if err := runLatestGourl(f); !errors.Is(err, ErrWAPLinkReturnLatestRedirected) {
			t.Fatal("redirect result", i, err)
		}
	}
	if f.counter != 2 || len(f.counts) != 2 || len(f.redirects) != 2 {
		t.Fatal("repeat GET was incorrectly LINKBACK-throttled", f.counter, len(f.counts), len(f.redirects))
	}
	if slices.Contains(f.events, "get-flag") || slices.Contains(f.events, "write-fcount-flag") {
		t.Fatal("latest gourl reused the retired/current-Go LINKBACK gate", f.events)
	}
}

func TestWAPLinkReturnLatestPreservesCommittedCounterOnLaterFailure(t *testing.T) {
	for _, stage := range []string{"after-counter", "get-model", "count"} {
		t.Run(stage, func(t *testing.T) {
			f := newLatestGourlFixture()
			f.failAt = stage
			f.steps.QueryGet = func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("2000_42"), nil }
			state := NewWAPLinkReturnLatestState(legacy.TextFromString("site-db"))
			err := LoadWAPLinkReturnLatest(state, f.steps)
			if f.counter != 1 {
				t.Fatal("unconditional counter not committed", stage, f.counter)
			}
			if state.SiteID.String() != "1000" {
				t.Fatal("original catch did not fall back to site 1000", stage, state.SiteID)
			}
			if stage == "get-model" || stage == "after-counter" {
				if err == nil || errors.Is(err, ErrWAPLinkReturnLatestRedirected) || len(f.counts) != 0 || len(f.redirects) != 0 {
					t.Fatal("missing record manufactured successful fallback", err, f.events, f.redirects)
				}
				return
			}
			if !errors.Is(err, ErrWAPLinkReturnLatestRedirected) || f.session["KL_FROM_LINKID"].String() != "42" || len(f.redirects) != 1 {
				t.Fatal("caught error did not retain old site fallback", stage, err, f.events)
			}
			if stage == "count" && (len(f.counts) != 1 || f.redirects[0].String() != "https://external.test/a?x=1&y=2") {
				t.Fatal("Count failure did not preserve loaded redirect priority", f.counts, f.redirects)
			}
		})
	}
}

func TestWAPLinkReturnLatestTargetsAreNativeAndExplicit(t *testing.T) {
	for _, tc := range []struct {
		list, home string
		valid      bool
	}{
		{"/link/list.html", "/", true},
		{"link/list.html", "/", false},
		{"/link/list.aspx", "/", false},
		{"/link/list.html?action=admin", "/", false},
		{"/link/list.html", "https://example.test/", false},
	} {
		targets, err := NewWAPLinkReturnLatestTargets(tc.list, tc.home)
		if tc.valid && (err != nil || targets == nil) || !tc.valid && (err == nil || targets != nil) {
			t.Fatal("native target validation", tc, targets, err)
		}
	}
	if _, err := NewWAPLinkReturnLatestTargets("/link/list.html", ""); err == nil {
		t.Fatal("empty home route fabricated a native target")
	}
}

func TestWAPLinkReturnLatestRequiresFullCountAndRedirectOwners(t *testing.T) {
	f := newLatestGourlFixture()
	f.steps.SaveCount = nil
	if err := runLatestGourl(f); !errors.Is(err, ErrWAPLinkPending) || f.counter != 1 || len(f.redirects) != 0 {
		t.Fatal("missing real Count.SaveCount became redirect success", err, f.counter, f.redirects)
	}
	f = newLatestGourlFixture()
	f.steps.Redirect = nil
	if err := runLatestGourl(f); !errors.Is(err, ErrWAPLinkPending) || f.counter != 1 || len(f.counts) != 1 {
		t.Fatal("missing response redirect capability fabricated success", err)
	}
	if !reflect.DeepEqual(f.counts[0].ClassID, legacy.TextFromString("8")) {
		t.Fatal("full count record payload absent", f.counts)
	}
}

func TestWAPLinkReturnLatestNewGUIDAndSessionStartAreRealOrderedSteps(t *testing.T) {
	f := newLatestGourlFixture()
	delete(f.cookies, "GUID")
	if err := runLatestGourl(f); !errors.Is(err, ErrWAPLinkReturnLatestRedirected) {
		t.Fatal(err)
	}
	want := []string{"left:16", "new-guid", "left:8", "guid-stamp", "guid-expiry-year", "guid-set:1234567825123456", "map-root"}
	start := slices.Index(f.events, "left:16")
	if start < 0 || start+len(want) > len(f.events) || !slices.Equal(f.events[start:start+len(want)], want) || f.cookies["GUID"].String() != "1234567825123456" {
		t.Fatal("GUID creation/expiry/value order changed", f.events, f.cookies)
	}
	if f.counts[0].UserStartTime.String() != "" || f.session["userStartTime_link"].String() != "now-start" {
		t.Fatal("first Count call must retain original empty local start time", f.counts, f.session)
	}
	if err := runLatestGourl(f); !errors.Is(err, ErrWAPLinkReturnLatestRedirected) || f.counts[1].UserStartTime.String() != "now-start" {
		t.Fatal("existing session start was not read for next request", err, f.counts)
	}
}

func TestWAPLinkReturnLatestMissingModelRedirectStopsBeforeCountAndSIDClear(t *testing.T) {
	f := newLatestGourlFixture()
	f.link = nil
	err := runLatestGourl(f)
	if !errors.Is(err, ErrWAPLinkReturnLatestRedirected) || f.counter != 1 || len(f.counts) != 0 || len(f.redirects) != 1 ||
		f.redirects[0].String() != "/?siteid=1000" || slices.Contains(f.events, "clear-cookie:sidexample") {
		t.Fatal("null-model early redirect did not terminate", err, f.events)
	}
}

func TestWAPLinkReturnLatestPendingAndOuterErrorsNeverFabricateSuccess(t *testing.T) {
	for _, stage := range []string{"query", "counter", "city", "count", "class", "sid", "redirect"} {
		t.Run(stage, func(t *testing.T) {
			f := newLatestGourlFixture()
			switch stage {
			case "query":
				f.steps.QueryGet = nil
			case "counter":
				f.steps.Increment = nil
			case "city":
				f.steps.LocateCity = nil
			case "count":
				f.steps.SaveCount = nil
			case "class":
				f.steps.ReadClass = nil
			case "sid":
				f.steps.ClearCookie = nil
			case "redirect":
				f.steps.Redirect = nil
			}
			if err := runLatestGourl(f); !errors.Is(err, ErrWAPLinkPending) || len(f.redirects) != 0 {
				t.Fatal("incomplete capability turned into success", stage, err, f.redirects)
			}
		})
	}
	f := newLatestGourlFixture()
	f.steps.Redirect = func(legacy.Text) error { return errors.New("response failed") }
	if err := runLatestGourl(f); err == nil || errors.Is(err, ErrWAPLinkReturnLatestRedirected) || f.counter != 1 || len(f.counts) != 1 {
		t.Fatal("failed actual redirect manufactured success or rolled back earlier work", err)
	}
}
