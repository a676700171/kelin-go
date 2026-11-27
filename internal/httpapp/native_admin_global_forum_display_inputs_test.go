package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	nethtml "golang.org/x/net/html"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func TestNativeAdminGlobalForumRawDisplayPreservesActualControlSelection(t *testing.T) {
	for _, test := range []struct {
		name   string
		values legacy.RequestValues
		query  NativeAdminGlobalForumQueryPresentation
	}{
		{"bind-alias-overrides", legacy.RequestValues{Form: globalForumTestValues("TextBox3", " 00042 ", "TextBox1", " 00055 ", "TextBox2", "  rock&roll <x>  "), Query: globalForumTestValues("tositeid", " 0007 ", "classid", " 0009 ")}, NativeAdminGlobalForumQueryPresentation{SiteID: " 0007 ", ClassID: " 0009 ", Keyword: "  rock&roll <x>  "}},
		{"search-does-not-override", legacy.RequestValues{Form: globalForumTestValues("bt_DoSearch", "Search", "TextBox3", " 00042 ", "TextBox1", " 00055 ", "TextBox2", "  &amp;  "), Query: globalForumTestValues("tositeid", " 0007 ", "classid", " 0009 ")}, NativeAdminGlobalForumQueryPresentation{SiteID: " 00042 ", ClassID: " 00055 ", Keyword: "  &amp;  "}},
		{"blank-form-remains-blank", legacy.RequestValues{Form: globalForumTestValues("bt_DoSearch", "Search", "TextBox3", "", "TextBox1", "", "TextBox2", ""), Query: globalForumTestValues("TextBox3", "99", "TextBox1", "88", "q", "keyword")}, NativeAdminGlobalForumQueryPresentation{}},
		{"space-alias-is-not-missing", legacy.RequestValues{Form: globalForumTestValues("TextBox3", "7", "TextBox1", "9"), Query: globalForumTestValues("tositeid", " ", "classid", " ", "q", " raw q ")}, NativeAdminGlobalForumQueryPresentation{SiteID: " ", ClassID: " ", Keyword: " raw q "}},
		{"empty-form-alias-query-fallback", legacy.RequestValues{Form: globalForumTestValues("tositeid", "", "classid", ""), Query: globalForumTestValues("tositeid", " 0007 ", "classid", " 0009 ")}, NativeAdminGlobalForumQueryPresentation{SiteID: " 0007 ", ClassID: " 0009 "}},
	} {
		t.Run(test.name, func(t *testing.T) {
			in := NativeAdminGlobalForumInputs{Values: test.values, ToHTML: (legacy.InputFilter{}).Admin}
			filter, state, query, err := in.parseDisplay()
			if err != nil || query != test.query {
				t.Fatal("selected original TextBox strings changed", query, err)
			}
			oldFilter, oldState, oldErr := in.Parse()
			if oldErr != nil || !reflect.DeepEqual(filter, oldFilter) || state != oldState {
				t.Fatal("display capture changed SQL filter/state", filter, oldFilter, err, oldErr)
			}
			if test.name == "bind-alias-overrides" && (filter.SiteID == nil || *filter.SiteID != 7 || filter.ClassID == nil || *filter.ClassID != 9 || filter.Keyword != "rock&amp;roll &lt;x&gt;") {
				t.Fatal("display-only strings altered existing normalized query", filter)
			}
		})
	}
}

func TestNativeAdminGlobalForumRawDisplayUsesExistingToHTMLOnceAtSelection(t *testing.T) {
	values := legacy.RequestValues{Form: globalForumTestValues("TextBox3", "007", "TextBox1", "009", "TextBox2", " keyword "), Query: globalForumTestValues("tositeid", "0007", "classid", "0009")}
	var events []string
	in := NativeAdminGlobalForumInputs{Values: values, ToHTML: func(value legacy.Text) (legacy.Text, error) {
		events = append(events, value.String())
		return (legacy.InputFilter{}).Admin(value)
	}}
	_, _, _, err := in.parseDisplay()
	if err != nil || !reflect.DeepEqual(events, []string{"0009", "0007", "0009", "0007", "keyword"}) {
		t.Fatal("producer added filtering or changed original alias/filter order", events, err)
	}
}

func TestNativeAdminGlobalForumRawDisplayRejectsFilterFailureWithoutPartialEnvelope(t *testing.T) {
	in := NativeAdminGlobalForumInputs{Values: legacy.RequestValues{Form: globalForumTestValues("bt_DoSearch", "Search", "TextBox3", "007", "TextBox2", "private-fixture-only")}, ToHTML: func(value legacy.Text) (legacy.Text, error) {
		if value.String() == "private-fixture-only" {
			return nil, errors.New("fixture filtering failure")
		}
		return value, nil
	}}
	filter, _, query, err := in.parseDisplay()
	if err == nil || !reflect.DeepEqual(filter, repository.NativeAdminGlobalForumFilter{}) || query != (NativeAdminGlobalForumQueryPresentation{}) {
		t.Fatal("failed parse produced a partial display/filter", err)
	}
}

func TestNativeAdminGlobalForumLoadTimeUsesCivilTicksAndGeneralMilliseconds(t *testing.T) {
	base := time.Date(2026, 11, 17, 9, 0, 0, 0, legacy.Shanghai())
	for _, test := range []struct {
		name       string
		start, end time.Time
		want       string
	}{
		{"zero", base, base, "0"},
		{"one-tick", base, base.Add(100 * time.Nanosecond), "0.0001"},
		{"tick-boundary-not-duration", base.Add(99 * time.Nanosecond), base.Add(100 * time.Nanosecond), "0.0001"},
		{"same-tick", base, base.Add(99 * time.Nanosecond), "0"},
		{"fractional", base, base.Add(15340000 * time.Nanosecond), "15.34"},
		{"seconds", base, base.Add(1250 * time.Millisecond), "1250"},
		{"wall-clock-regression", base, base.Add(-1250 * time.Microsecond), "-1.25"},
		{"whole-range-g15", time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai()), time.Date(9999, 12, 31, 23, 59, 59, 999999900, legacy.Shanghai()), "315537897600000"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := nativeAdminGlobalForumLoadTime(test.start, test.end)
			if err != nil || got != test.want {
				t.Fatal("incorrect request-local TimeSpan/number display", got, err)
			}
		})
	}
}

func TestNativeAdminGlobalForumLoadTimeRejectsInvalidActualClock(t *testing.T) {
	valid := time.Date(2026, 11, 17, 9, 0, 0, 0, legacy.Shanghai())
	invalid := time.Date(10000, 1, 1, 0, 0, 0, 0, legacy.Shanghai())
	for _, pair := range [][2]time.Time{{invalid, valid}, {valid, invalid}} {
		if value, err := nativeAdminGlobalForumLoadTime(pair[0], pair[1]); err == nil || value != "" {
			t.Fatal("invalid actual clock became a ready timing value", value, err)
		}
	}
	calls := 0
	s, reads, _, _, session := globalForumPageTestService(t, "00", globalForumBinderStore(func(_ context.Context, f repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
		calls++
		return globalForumBinderPage(f), nil
	}), func(NativeAdminGlobalForumPresentation) (string, error) { return "fixture-only", nil })
	reads.dependencies.Now = nil
	response, err := s.Handle(context.Background(), nativeAdminReadsRequest("/admin/forum.html", session, true))
	if err == nil || calls != 0 || !reflect.DeepEqual(response, Response{}) {
		t.Fatal("missing request clock became ready or queried", err, calls)
	}
}

func TestNativeAdminGlobalForumRawDisplayGETPublishesActualRequestQueryAndTiming(t *testing.T) {
	base := time.Date(2026, 11, 16, 12, 0, 0, 0, legacy.Shanghai())
	clock := base
	finish := base.Add(15340000 * time.Nanosecond)
	var shown []NativeAdminGlobalForumPresentation
	s, reads, _, _, session := globalForumPageTestService(t, "00", globalForumBinderStore(func(_ context.Context, f repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
		clock = finish
		return globalForumBinderPage(f), nil
	}), func(input NativeAdminGlobalForumPresentation) (string, error) {
		shown = append(shown, input)
		return "fixture-only", nil
	})
	reads.dependencies.Now = func() time.Time { return clock }
	for _, elapsed := range []time.Duration{15340000 * time.Nanosecond, 27000100 * time.Nanosecond} {
		clock = base
		finish = base.Add(elapsed)
		query := url.Values{"TextBox3": {"00042"}, "TextBox1": {"00055"}, "TextBox2": {"  rock&roll  "}, "tositeid": {" 0007 "}, "classid": {" 0009 "}}
		response, err := s.Handle(context.Background(), nativeAdminReadsRequest("/admin/forum.html?"+query.Encode(), session, true))
		if err != nil || response.Status != http.StatusOK {
			t.Fatal("actual GET failed", response.Status, err)
		}
		base = base.Add(time.Minute)
	}
	if len(shown) != 2 || shown[0].LoadTime != "15.34" || shown[1].LoadTime != "27.0001" {
		t.Fatal("timing reused a factory/session constant", len(shown))
	}
	for _, input := range shown {
		if input.Query == nil || *input.Query != (NativeAdminGlobalForumQueryPresentation{SiteID: " 0007 ", ClassID: " 0009 ", Keyword: "  rock&roll  "}) || input.Page.Filter.Keyword != "rock&amp;roll" || input.Page.Filter.SiteID == nil || *input.Page.Filter.SiteID != 7 {
			t.Fatal("actual request display envelope/filter split lost")
		}
	}
}

func TestNativeAdminGlobalForumRawDisplayPOSTSamplesBeforeSearchEventQuery(t *testing.T) {
	base := time.Date(2026, 11, 16, 12, 0, 0, 0, legacy.Shanghai())
	clock, clockReads, calls := base.Add(time.Millisecond), 0, 0
	var shown NativeAdminGlobalForumPresentation
	s, reads, _, _, session := globalForumPageTestService(t, "00", globalForumBinderStore(func(_ context.Context, f repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
		calls++
		clock = base.Add(10 * time.Second)
		return globalForumBinderPage(f), nil
	}), func(input NativeAdminGlobalForumPresentation) (string, error) {
		shown = input
		return "fixture-only", nil
	})
	reads.dependencies.Now = func() time.Time {
		clockReads++
		if clockReads == 1 {
			return base
		}
		return clock
	}
	unlock := session.LockRequest()
	page := &adminPageContext{session: session}
	if err := nativeAdminGlobalForumBindTokens(page); err != nil {
		t.Fatal(err)
	}
	token, err := nativeAdminReadCSRF(page, "NativeAdminForumRead:CSRF")
	if err != nil {
		t.Fatal(err)
	}
	unlock()
	request := globalForumPageTestPOST(session, url.Values{"csrf": {token}, "CommandType": {""}, "bt_DoSearch": {"Search"}, "TextBox3": {" 0007 "}, "TextBox1": {" 0009 "}, "TextBox2": {" raw &amp; "}}, true)
	request.URL.RawQuery = "tositeid=99&classid=88"
	response, err := s.Handle(context.Background(), request)
	if err != nil || response.Status != http.StatusOK || calls != 1 || shown.LoadTime != "1" || shown.Query == nil || shown.Query.SiteID != " 0007 " || shown.Query.ClassID != " 0009 " || shown.Query.Keyword != " raw &amp; " || !shown.Page.Filter.SearchEvent {
		t.Fatal("POST event query changed original selected controls/timing window", response.Status, err, calls, shown.LoadTime)
	}
}

func globalForumDisplayDOMText(node *nethtml.Node) string {
	if node.Type == nethtml.TextNode {
		return node.Data
	}
	var out strings.Builder
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		out.WriteString(globalForumDisplayDOMText(child))
	}
	return out.String()
}

func TestNativeAdminGlobalForumRawDisplayAdapterPassesDOMValuesAndRequestTiming(t *testing.T) {
	filter := repository.NativeAdminGlobalForumFilter{Page: 1, PageSize: 15, OrderField: "id", OrderType: 1}
	query := &NativeAdminGlobalForumQueryPresentation{SiteID: " 0007 ", ClassID: " 0009 ", Keyword: " <x>&amp; \"quote\" "}
	input := NativeAdminGlobalForumPresentation{SiteID: 7, ActorID: 7, Page: globalForumBinderPage(filter), Controls: NativeAdminGlobalForumControlState{Page: 1, PageSize: 15, OrderField: "id", OrderType: 1}, QueryToken: "fixture-query", Query: query, LoadTime: "15.34"}
	present := NewNativeAdminGlobalForumDisplayPresenter(render.NativeAdminGlobalForumDisplayExtras{LoadTime: "fixture-static-must-not-appear"})
	for _, duration := range []string{"15.34", "", "27.0001"} {
		input.LoadTime = duration
		body, err := present(input)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := nethtml.Parse(strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		values := map[string]string{}
		var runtimeLine string
		var visit func(*nethtml.Node)
		visit = func(node *nethtml.Node) {
			if node.Type == nethtml.ElementNode {
				attrs := map[string]string{}
				for _, attr := range node.Attr {
					attrs[attr.Key] = attr.Val
				}
				if node.Data == "input" {
					values[attrs["id"]] = attrs["value"]
				}
				if node.Data == "td" {
					text := globalForumDisplayDOMText(node)
					if strings.HasPrefix(text, "\u9875\u9762\u6267\u884c\u65f6\u95f4\uff1a") {
						runtimeLine = text
					}
				}
			}
			for child := node.FirstChild; child != nil; child = child.NextSibling {
				visit(child)
			}
		}
		visit(doc)
		if values["TextBox3"] != query.SiteID || values["TextBox1"] != query.ClassID || values["TextBox2"] != query.Keyword || runtimeLine != "\u9875\u9762\u6267\u884c\u65f6\u95f4\uff1a"+duration+"\u00a0\u00a0\u6beb\u79d2\uff01" {
			t.Fatal("adapter normalized/unescaped controls or reused factory timing", values, runtimeLine)
		}
	}
}
