package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func TestNativeForumReplyFaceProducerKeepsLatestRawPairsAndDuplicates(t *testing.T) {
	options, err := nativeReplyFaceOptions(" first |second|third| blank image _one.gif|one.gif| padded.gif |")
	want := []frontend.BookRepliesFaceOption{
		{Value: "one.gif", Label: " first ", ImageURL: "/bbs/face/one.gif", InsertText: "/ first  "},
		{Value: "one.gif", Label: "second", ImageURL: "/bbs/face/one.gif", InsertText: "/second "},
		{Value: " padded.gif ", Label: "third", ImageURL: "/bbs/face/ padded.gif ", InsertText: "/third "},
		{Value: "", Label: " blank image ", ImageURL: "/bbs/face/", InsertText: "/ blank image  "},
	}
	if err != nil || !reflect.DeepEqual(options, want) {
		t.Fatal(options, err)
	}
	options, err = nativeReplyFaceOptions("same|same_a.gif|b.gif")
	if err != nil || len(options) != 2 || options[0].Label != options[1].Label || options[0].Value == options[1].Value {
		t.Fatal("names or images were deduplicated", options, err)
	}
}

func TestNativeForumReplyFaceProducerOnlyNameTrimControlsInclusion(t *testing.T) {
	for _, configuration := range []string{"missing separator", "_", " \t|\u00a0|\u3000_bad.gif||also.gif"} {
		options, err := nativeReplyFaceOptions(configuration)
		if err != nil || len(options) != 0 {
			t.Fatal(configuration, options, err)
		}
	}
	options, err := nativeReplyFaceOptions("\u200b| raw\"' name _|nested/a.gif_extra segment ignored")
	if err != nil || len(options) != 2 || options[0].Label != "\u200b" || options[0].InsertText != "/\u200b " ||
		options[1].Label != " raw\"' name " || options[1].InsertText != "/ raw\"' name  " || options[1].ImageURL != "/bbs/face/nested/a.gif" {
		t.Fatal(options, err)
	}
}

func TestNativeForumReplyFaceProducerPreservesOriginalArrayIndexFailure(t *testing.T) {
	for _, configuration := range []string{"name_a.gif|b.gif", " |_a.gif|b.gif|c.gif"} {
		options, err := nativeReplyFaceOptions(configuration)
		if !errors.Is(err, auth.ErrNativeForumReply) || options != nil {
			t.Fatal("partial list hid original array-index failure", configuration, options, err)
		}
	}
	options, err := nativeReplyFaceOptions("one|extra_a.gif")
	if err != nil || len(options) != 1 || options[0].Label != "one" {
		t.Fatal("unused trailing name changed original image loop", options, err)
	}
}

func TestNativeForumReplyFaceProducerValidatesImageBoundaryWithoutRewriting(t *testing.T) {
	for _, image := range []string{"../outside.gif", "%2e%2e/outside.gif", "%252e%252e%252foutside.gif", "a\\b.gif", "a.gif?x=1", "a.gif#fragment", "a%3fb.gif", "a%00b.gif", "a%5cb.gif", "bad%escape.gif"} {
		options, err := nativeReplyFaceOptions("good|bad_good.gif|" + image)
		if !errors.Is(err, auth.ErrNativeForumReply) || options != nil {
			t.Fatal("unsafe image produced a partial or rewritten list", image, options, err)
		}
	}
	for _, image := range []string{"", " one.gif ", "nested/a.gif", "one%20two.gif", "a%2fb.gif", "/double.gif", "a...gif"} {
		options, err := nativeReplyFaceOptions("raw_" + image)
		if err != nil || len(options) != 1 || options[0].Value != image || options[0].ImageURL != "/bbs/face/"+image {
			t.Fatal("admitted original URL was rewritten", image, options, err)
		}
	}
}

func TestNativeForumReplyFaceProducerRealFormAndQuickPreparationShareRawOptions(t *testing.T) {
	s, p, store, _ := replyNextFixture(t)
	s.RoutesInstalled = true
	p.page.class.BBSFace = " raw name |second|empty_ raw.gif | raw.gif |"
	ordinary, err := s.form(context.Background(), p, false)
	if err != nil || ordinary == nil {
		t.Fatal(ordinary, err)
	}
	r := httptest.NewRequest(http.MethodGet, "http://localhost"+frontend.BookViewPath+"?siteid=7&classid=9&id=10&lpage=3&return="+url.QueryEscape(p.backURL), nil)
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	view := &frontend.BookViewView{PageContext: p.page.context, ID: "10"}
	quick, err := s.PrepareQuickBookRepliesForm(context.Background(), r, values, p.session, p.page, p.post, view)
	if err != nil || quick == nil || !reflect.DeepEqual(ordinary.FaceOptions, quick.FaceOptions) || len(quick.FaceOptions) != 3 ||
		ordinary.Hidden["csrf"] != quick.Hidden["csrf"] || len(store.log) != 0 {
		t.Fatal("quick preparation diverged or read/wrote another backend lifecycle", ordinary, quick, store.log, err)
	}
	if quick.FaceOptions[0].InsertText != "/ raw name  " || quick.FaceOptions[0].ImageURL != "/bbs/face/ raw.gif " || quick.FaceOptions[2].ImageURL != "/bbs/face/" {
		t.Fatal(quick.FaceOptions)
	}
}

func TestNativeForumReplyFaceProducerRealRedisplayKeepsRawSelectedFaceWithoutEffects(t *testing.T) {
	s, p, store, _ := replyNextFixture(t)
	p.page.class.BBSFace = "one|two_ raw.gif | raw.gif "
	replyNextFormSet(t, &p, "face", " raw.gif ")
	form, err := s.form(context.Background(), p, true)
	if err != nil || form == nil || form.Face != " raw.gif " || len(form.FaceOptions) != 2 || form.Content != "fresh reply" || len(store.log) != 0 {
		t.Fatal(form, store.log, err)
	}
	p.page.class.BBSFace = "one|bad_good.gif|../bad.gif"
	form, err = s.form(context.Background(), p, true)
	if !errors.Is(err, auth.ErrNativeForumReply) || form != nil || len(store.log) != 0 || p.progress.SessionContentWritten {
		t.Fatal("invalid presentation reached an effect or partial form", form, store.log, err)
	}
}
