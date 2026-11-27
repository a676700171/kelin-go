package httpapp

import (
	"context"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func nativeReplyContentFixture(value string) NativeForumDetailContentInput {
	return NativeForumDetailContentInput{Content: legacy.TextFromString(value), PostID: 9, Page: 1, Size: 60001, View: "all"}
}

func TestNativeForumReplyToolbarFilters(t *testing.T) {
	for _, tc := range []struct {
		name, filter, want string
	}{
		{name: "unfiltered"},
		{name: "zero is a real filter", filter: "0", want: "0"},
		{name: "numeric filter", filter: "1001", want: "1001"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, order := range []string{"0", "1"} {
				for _, target := range []string{"sort", "landlord", "refresh"} {
					params := nativeReplyToolbarParams(3, order, tc.filter)
					got, present := params["mainuserid"]
					if tc.want == "" && present || tc.want != "" && (len(got) != 1 || got[0] != tc.want) {
						t.Fatalf("target=%s order=%s filter=%q params=%v", target, order, tc.filter, params)
					}
				}
			}
		})
	}
}

func TestNativeReplyContentPreservesOriginalQuoteAndFace(t *testing.T) {
	source := auth.NativeForumReplyQuote("[b]old[/b]", "name", 7, 8, 3) + `<img src="/bbs/face/a.gif" alt="face">new`
	result, err := (NativeForumReplyContentProducer{}).ProduceReply(context.Background(), nativeReplyContentFixture(source), 7)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{`class="huifu"`, `<a href="/bbs/userinfo.html?siteid=7&amp;touserid=8">name</a>`, `<b>old</b>`, `class="right">#3</span>`, `/bbs/face/a.gif`, `new`} {
		if !strings.Contains(result.Body.HTML, part) {
			t.Fatalf("lost original part %q: %s", part, result.Body.HTML)
		}
	}
	if result.Page != 1 || result.Pages != 1 {
		t.Fatal(result)
	}
}

func TestNativeReplyContentPreservesNativeMentionWithoutQuote(t *testing.T) {
	input := nativeReplyContentFixture(`@[url=/bbs/userinfo.html?siteid=7&touserid=8]name[/url] hello`)
	result, err := (NativeForumReplyContentProducer{}).ProduceReply(context.Background(), input, 7)
	if err != nil || !strings.Contains(result.Body.HTML, `@<a href="/bbs/userinfo.html?siteid=7&amp;touserid=8">name</a>`) {
		t.Fatal(result, err)
	}
}

func TestNativeReplyContentRejectsWrongSiteAndExpandedProfile(t *testing.T) {
	for _, target := range []string{
		"/bbs/userinfo.html?siteid=9&touserid=8", "/bbs/userinfo.html?siteid=7&touserid=8&sid=secret",
		"/bbs/userinfo.html?siteid=7&touserid=8&siteid=7", "/bbs/userinfo.html?siteid=7&touserid=0",
		"https://example.test/bbs/userinfo.html?siteid=7&touserid=8", "/bbs/userinfo.html?siteid=7&touserid=8#private",
	} {
		result, err := (NativeForumReplyContentProducer{}).ProduceReply(context.Background(), nativeReplyContentFixture(`<a href="`+target+`">name</a>`), 7)
		if err == nil || result.Body.HTML != "" {
			t.Fatalf("accepted %q: %+v %v", target, result, err)
		}
	}
}

func TestNativeReplyContentRejectsExpandedOriginalQuote(t *testing.T) {
	original := auth.NativeForumReplyQuote("old", "name", 7, 8, 3)
	for _, source := range []string{
		strings.Replace(original, "#3", "#0", 1), strings.Replace(original, "#3", "#-3", 1),
		strings.Replace(original, `class="right"`, `class="right extra"`, 1),
		strings.Replace(original, `>name</a>`, `><b>name</b></a>`, 1),
		strings.Replace(original, `class="huifu"`, `class="huifu" title="extra"`, 1),
		`<span class="right">#3</span>`,
	} {
		result, err := (NativeForumReplyContentProducer{}).ProduceReply(context.Background(), nativeReplyContentFixture(source), 7)
		if err == nil || result.Body.HTML != "" {
			t.Fatalf("accepted %q: %+v %v", source, result, err)
		}
	}
}

func TestNativeReplyContentDoesNotBroadenSharedDetailProducer(t *testing.T) {
	source := auth.NativeForumReplyQuote("old", "name", 7, 8, 3)
	result, err := (NativeForumDetailContentProducer{}).Produce(context.Background(), nativeReplyContentFixture(source))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(result.Body.HTML, "userinfo.html") || strings.Contains(result.Body.HTML, `class="huifu"`) {
		t.Fatal(result)
	}
	reply, err := (NativeForumReplyContentProducer{}).ProduceReply(context.Background(), nativeReplyContentFixture(`<div class="old-user-class">text</div>`), 7)
	if err != nil || strings.Contains(reply.Body.HTML, "old-user-class") || !strings.Contains(reply.Body.HTML, "text") {
		t.Fatal(reply, err)
	}
}

func TestNativeReplyContentRequiresAdmittedContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	input := nativeReplyContentFixture("hello")
	for _, check := range []struct {
		ctx  context.Context
		site int64
	}{{nil, 7}, {context.Background(), 0}, {ctx, 7}} {
		result, err := (NativeForumReplyContentProducer{}).ProduceReply(check.ctx, input, check.site)
		if err == nil || result.Body.HTML != "" {
			t.Fatal(result, err)
		}
	}
}
