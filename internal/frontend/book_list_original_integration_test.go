package frontend

import (
	"bytes"
	"strings"
	"testing"
)

// Fixture data only: no screenshot or production-query acceptance is implied.
func TestNativeBookListOriginalRowsAndTagsKeepProducerOrder(t *testing.T) {
	classes := map[BookListTag]string{
		BookTagPinned: "zhiding", BookTagGlobal: "quanding",
		BookTagHot: "hot", BookTagTopic: "zhuanti",
		BookTagGood: "jinghua", BookTagLocked: "suoding",
		BookTagEnded: "jieshu", BookTagBounty: "xuanshang",
		BookTagVote: "toupiao", BookTagAttachment: "fujian",
		BookTagSunk: "chentie", BookTagGift: "hot", BookTagLottery: "hot",
	}
	for _, lang := range []string{"0", "1", "2"} {
		for _, custom := range []bool{false, true} {
			view := fixtureBookOrdinary(fixtureBookListView())
			view.Lang = lang
			for i := range view.Pinned {
				view.Pinned[i].Sequence = "987654"
			}
			for i := range view.Posts {
				view.Posts[i].Sequence = "987654"
			}
			if custom {
				view.CustomLayout = &NativePageLayout{Template: strings.Replace(fixtureMyFileLayout(), `<body class="kl-native">`, `<body class="kl-native kl-native-reference">`, 1)}
			}
			var output bytes.Buffer
			if err := RenderBookList(&output, view); err != nil {
				t.Fatal(err)
			}
			body := output.String()
			previous := -1
			for _, marker := range []string{
				`data-records="pinned"`, `class="kl-book-row bbsline1" data-post-id="100"`,
				`class="kl-book-row bbsline2" data-post-id="99"`, `data-records="ordinary"`,
				`class="kl-book-row bbsline1" data-post-id="101"`, `class="kl-book-row bbsline2" data-post-id="102"`,
			} {
				position := strings.Index(body, marker)
				if position <= previous {
					t.Fatalf("original groups/independent row alternation changed at %q", marker)
				}
				previous = position
			}
			for tag, class := range classes {
				if !strings.Contains(body, `class="kl-book-tag `+class+`" data-tag="`+string(tag)+`"`) {
					t.Fatalf("original tag hook missing for %s", tag)
				}
			}
			for _, slot := range []string{"header", "body", "footer"} {
				if strings.Count(body, `data-native-slot="`+slot+`"`) != 1 {
					t.Fatalf("protected slot duplicated or lost: %s", slot)
				}
			}
			for _, required := range []string{`class="bt5 kl-book-tools"`, `class="bt2 kl-book-tools"`, `class="biaoti kl-book-title-text"`, `class="right kl-book-date"`, `class="huifu kl-book-replies"`, `class="yue kl-book-views"`, `QA &lt;escaped title&gt;`, `QA &lt;reader&gt;`, "QA target unavailable"} {
				if !strings.Contains(body, required) {
					t.Fatalf("original hook/escaping/pending content missing: %q", required)
				}
			}
			if strings.Contains(body, "987654.") || strings.Contains(body, `class="kl-native-card"`) || strings.Contains(body, "<escaped title>") {
				t.Fatal("ready list added a sequence/card or lost escaping")
			}
			asset := BookListStylesheetPath + "?v=20261116-list-v3-original-rows"
			if strings.Count(body, asset) != 1 || strings.Index(body, asset) >= strings.Index(body, StylesheetPath+"?v="+StylesheetVersion) {
				t.Fatal("list asset binding or known shared stylesheet order changed")
			}
		}
	}
}

func TestNativeBookListOriginalGateKeepsPriorNonReadyPresentation(t *testing.T) {
	for _, custom := range []bool{false, true} {
		view := fixtureBookListView()
		view.Outcome, view.Message = BookListDenied, "QA denied"
		if custom {
			view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
		}
		var output bytes.Buffer
		if err := RenderBookList(&output, view); err != nil {
			t.Fatal(err)
		}
		body := output.String()
		for _, required := range []string{`class="kl-native-card"`, `id="book-list-title"`, `class="kl-native-message" role="alert"`, "QA denied"} {
			if !strings.Contains(body, required) {
				t.Fatalf("original non-ready gate changed: %q", required)
			}
		}
		for _, forbidden := range []string{`kl-book-list-reference`, `<div class="mains">`, "QA-only-SID", "QA forum", `data-post-id="`, `name="page"`} {
			if strings.Contains(body, forbidden) {
				t.Fatalf("non-ready page gained ready skin or private content: %q", forbidden)
			}
		}
	}
}

func TestNativeBookListOriginalWidthBeatsLaterReferenceCSSWithoutDoubleOffset(t *testing.T) {
	data, err := bookListAssets.ReadFile("assets/book-list.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(data)
	for _, rule := range []string{
		"#main.kl-book-list-reference { width: 100%; max-width: 720px; min-width: 0; margin: 0 auto; padding: 0; overflow-wrap: anywhere; }",
		".kl-book-list-reference > .mains { width: 100%; min-width: 0; padding: 0; }",
		".kl-book-list-reference .bt5 > a, .kl-book-list-reference .bt5 > .kl-book-pending { flex: 1 1 20%; width: 20%; min-width: 0; min-height: 32px; }",
		".kl-book-list-reference .bt2 > a, .kl-book-list-reference .bt2 > .kl-book-pending { flex: 1 1 50%; width: 50%; min-width: 0; min-height: 32px; }",
	} {
		if strings.Count(css, rule) != 1 {
			t.Fatalf("original scoped geometry lost its unique rule: %q", rule)
		}
	}
	shared, err := files.ReadFile("assets/frontend.css")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(shared), ".kl-native-reference .kl-native-main { max-width: none; margin: 0; padding: 0; }") {
		t.Fatal("shared reference cascade changed; recheck the protected #main rule")
	}
	for _, forbidden := range []string{"padding-top: 44px", "padding: 44px", "max-width: none", "background-image:", "::before"} {
		if strings.Contains(css, forbidden) {
			t.Fatalf("list geometry duplicated header space or invented a skin/icon: %q", forbidden)
		}
	}
}

func TestNativeBookListOriginalPaginationKeepsGETHiddenAndReturnContext(t *testing.T) {
	view := fixtureBookListView()
	view.PageJump = &BookListFragment{
		Template: `<form action="/bbs/book_list.html" method="get"><input type="hidden" name="siteid" value="{{.Context.SiteID}}"><input type="hidden" name="classid" value="{{.Context.ClassID}}"><input type="hidden" name="sid" value="{{.Context.SID}}"><input type="hidden" name="action" value="search"><input type="hidden" name="type" value="title"><input type="hidden" name="key" value="{{index .Values "key"}}"><input type="hidden" name="getTotal" value="17"><input type="text" name="page" value="2"><button class="kl-native-button" type="submit">Go</button></form>`,
		Values:   map[string]string{"key": `raw & "quoted" <keyword>`},
	}
	var output bytes.Buffer
	if err := RenderBookList(&output, view); err != nil {
		t.Fatal(err)
	}
	body := output.String()
	for _, required := range []string{`action="/bbs/book_list.html" method="get"`, `name="siteid" value="1000"`, `name="classid" value="12"`, `name="sid" value="QA-only-SID"`, `name="action" value="search"`, `name="type" value="title"`, `name="key"`, `name="getTotal" value="17"`, `name="page"`, `%E4%B8%AD%E6%96%87`, `page=3`, `data-tools="mode"`, `data-tools="return"`, `classid=3`, `classid=0`} {
		if !strings.Contains(body, required) {
			t.Fatalf("pagination/search/return context lost: %q", required)
		}
	}
	if strings.Contains(body, `<keyword>`) || strings.Contains(body, `key" value="raw & "quoted"`) {
		t.Fatal("hidden search value escaped its attribute")
	}
	previous := -1
	for _, marker := range []string{`data-records="pinned"`, `data-records="ordinary"`, `class="pgs kl-book-pagination"`, `class="qa-bottom"`, `data-tools="mode"`, `data-tools="return"`, `class="qa-footer"`} {
		position := strings.Index(body, marker)
		if position <= previous {
			t.Fatalf("original lower-page order changed at %q", marker)
		}
		previous = position
	}
}
