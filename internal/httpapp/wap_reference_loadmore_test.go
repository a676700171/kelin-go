package httpapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPReferenceLoadMoreLoginHintUsesRealConvertersOnlyInReferencePages(t *testing.T) {
	f := referenceChromeHTTPFlow(t)
	ctx, x := context.Background(), legacy.TextFromString
	w := wapUBBVIPContext20261108()
	w.Ver, w.UserID = x("3"), x("0")
	s := &auth.WAPLoadBodyState{SIDReadState: &auth.SIDReadState{SiteID: x("1000")}, WML: w}
	base := auth.WAPHomepageSteps{}
	base.Page.Convert = f.wapRendering(ctx).Convert
	bound := f.bindReferenceBookChrome(ctx, s, base)
	source := x("A[login]SECRET[/login]B")
	message, _ := auth.WAPReferenceLoginDeniedMessage(w)
	want := append(append(x("A"), message...), x("B")...)
	got, err := bound.Page.Convert(source, w)
	if err != nil || !slices.Equal(got, want) {
		t.Fatal("final reference converter lost the login hint", got, err)
	}
	old, err := base.Page.Convert(source, w)
	if err != nil || strings.Contains(old.String(), "infoTip") || !strings.Contains(old.String(), "{\u6b64\u5904\u5185\u5bb9") {
		t.Fatal("account/body default converter changed", old, err)
	}
	preparation, err := auth.NewWAPReferenceBookViewPreparation(func(legacy.Text) (legacy.Text, error) { return x("1"), nil })
	if err != nil {
		t.Fatal(err)
	}
	frame := &wapReferenceBookViewFrame{Preparation: preparation}
	page, err := f.bindReferenceBookViewPage(ctx, frame, nil, base, auth.WAPBookViewPageSteps{})
	if err != nil {
		t.Fatal(err)
	}
	got, err = page.Business.Charge.ToWML(source, w)
	if err != nil || !slices.Equal(got, want) {
		t.Fatal("early hidden-content converter lost the same profile", got, err)
	}
	stop := errors.New("custom early converter")
	custom := auth.WAPBookViewPageSteps{}
	custom.Business.Charge.ToWML = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, stop }
	page, err = f.bindReferenceBookViewPage(ctx, frame, nil, base, custom)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := page.Business.Charge.ToWML(source, w); err != stop {
		t.Fatal("explicit converter replaced", err)
	}
}

func TestWAPReferenceLoadMoreBindingPreservesOldAndCustomSteps(t *testing.T) {
	base := auth.WAPBookViewPageSteps{}
	bound := (LegacyFlow{}).bindReferenceBookNavigation(base)
	if base.Business.Content.PrepareContent != nil || base.Business.Content.PageLink != nil ||
		bound.Business.Content.PrepareContent == nil || bound.Business.Content.PageLink == nil {
		t.Fatal("reference content binding modified the old page or omitted a dependency")
	}
	x := legacy.TextFromString
	value, err := bound.Business.Content.PageLink(x("3"), x("0"), 2, 10000, 1, x("/bbs-323.html?lpage=1"))
	if err != nil || !strings.Contains(value.String(), `id="KL_loadmore"`) || strings.Contains(value.String(), `class="showpage"`) {
		t.Fatal("reference binder retained old content pager", value, err)
	}
	stop := errors.New("custom reference preparation")
	calls := 0
	base.Business.Content.PrepareContent = func(*auth.WAPBookViewState, auth.WAPBookViewContentSteps) error { calls++; return stop }
	base.Business.Content.PageLink = func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error) {
		calls++
		return nil, stop
	}
	bound = (LegacyFlow{}).bindReferenceBookNavigation(base)
	if calls != 0 {
		t.Fatal("binding executed presentation eagerly")
	}
	if err := bound.Business.Content.PrepareContent(nil, auth.WAPBookViewContentSteps{}); err != stop {
		t.Fatal(err)
	}
	if _, err := bound.Business.Content.PageLink(nil, nil, 0, 0, 0, nil); err != stop || calls != 2 {
		t.Fatal(err, calls)
	}
}

func TestWAPReferenceLoadMoreOriginalJavaScriptConsumesPreparedContent(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node required for isolated original JavaScript execution")
	}
	js, err := os.ReadFile(filepath.Join("..", "..", "reference", "kelin-cyou-resources-20261108", "NetCSS", "KL_common.js"))
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(js)
	// The source is already an approved public asset; report its full pin for
	// reproducibility instead of replacing it with a mock implementation.
	t.Log("KL_common.js SHA256", hex.EncodeToString(digest[:]))
	x := legacy.TextFromString
	prepare := func(page int64) string {
		s, err := auth.NewWAPBookViewState(func(legacy.Text) (legacy.Text, error) { return x("1"), nil })
		if err != nil {
			t.Fatal(err)
		}
		s.Book.BookContent, s.View, s.ViewLeave = x("FIRST[next]SECOND"), x(""), x("")
		s.ID, s.Ver, s.PageSize, s.CurrentPage = x("323"), x("3"), 10000, page
		p := auth.WAPBookViewContentSteps{
			IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil },
			BuildPageLink: func(frame *auth.WAPBookViewState, _ auth.WAPBookViewContentSteps) (legacy.Text, error) {
				return auth.WAPReferenceGetPageContentLink(frame.Ver, frame.Lang, frame.TotalPage, frame.PageSize, frame.CurrentPage, x("/bbs-323.html?lpage=1"))
			},
		}
		if err := auth.PrepareWAPReferenceBookViewContent(s, p); err != nil {
			t.Fatal(err)
		}
		return s.Content.String() + s.LinkURL.String()
	}
	data, err := json.Marshal(map[string]string{"first": prepare(1), "second": prepare(2)})
	if err != nil {
		t.Fatal(err)
	}
	harness := `
const assert = require('node:assert/strict');
const data = ` + string(data) + `;
const elements = {KL_show_loadimg:{innerHTML:''},KL_show_tip:{innerHTML:''},KL_show_next_list:{innerHTML:'',style:{}}};
const requests = [];
global.document = {getElementById(id) { assert.ok(elements[id],id); return elements[id]; }};
global.XMLHttpRequest = function() {
 this.overrideMimeType = function(type) { assert.equal(type,'text/xml'); };
 this.open = function(method,url,async) { requests.push({method,url,async}); };
 this.send = function(value) {
  assert.equal(value,null); this.readyState=4; this.status=200;
  this.responseText='<header>not body</header>'+data.second+'<!--listS-->not next body<!--listE-->';
  this.onreadystatechange();
 };
};
global.window = {XMLHttpRequest};
const onclick = /id="KL_loadmore"[^>]*onclick="([^"]+)"/.exec(data.first)[1];
assert.ok(data.first.startsWith('<!--listS-->FIRST<!--listE-->'));
eval(onclick);
assert.deepEqual(requests,[{method:'GET',url:'/bbs-323.html?lpage=1&vpage=2',async:true}]);
assert.equal(elements.KL_show_next_list.innerHTML,'SECOND');
assert.equal(elements.KL_show_next_list.style.display,'block');
assert.equal(elements.KL_show_loadimg.innerHTML,'');
assert.equal(elements.KL_show_tip.innerHTML,'\u6ca1\u6709\u66f4\u591a\u4e86');
eval(onclick); assert.equal(requests.length,1);
assert.equal(elements.KL_show_next_list.innerHTML,'SECOND');
KL_now_currpage=2; xmlhttp={readyState:4,status:200,responseText:'<span class="infoTip">denied</span>'};
KL_CallBack();
assert.equal(elements.KL_show_next_list.innerHTML,'SECOND');
assert.equal(elements.KL_show_tip.innerHTML,'\u52a0\u8f7d\u5b8c\u5168\u90e8\u4e86\uff01');
console.log('original AJAX GET, first marker pair, exact append, end and missing-marker behavior PASS');
`
	if out, err := exec.Command(node, "-e", string(js)+harness).CombinedOutput(); err != nil {
		t.Fatalf("original load-more JS failed: %v\n%s", err, out)
	}
}
