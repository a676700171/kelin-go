package httpapp

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/frontend"
)

func TestNativeMyFileRankContentKeepsEveryPartInOrder(t *testing.T) {
	value := "  first[img]NetImages/one.png[/img] between [img]https://assets.test/two.gif[/img]last  "
	display, err := nativeMyFileRankPresentation(value, "Member.Title")
	if err != nil || display.Text != "" || display.Image != nil || display.Content == nil {
		t.Fatalf("mixed display missing: %#v %v", display, err)
	}
	want := []frontend.MyFileDisplayPart{
		{Text: "  first"}, {Image: &frontend.MyFileDisplayImage{URL: "/NetImages/one.png", Alt: "."}},
		{Text: " between "}, {Image: &frontend.MyFileDisplayImage{URL: "https://assets.test/two.gif", Alt: "."}}, {Text: "last  "},
	}
	if !reflect.DeepEqual(display.Content.Parts, want) {
		t.Fatalf("source parts reordered/trimmed/truncated: %#v", display.Content.Parts)
	}
}

func TestNativeMyFileRankContentRetainsOldTextSingleAndRegexNoMatch(t *testing.T) {
	for _, value := range []string{"rank", "[IMG]/a.png[/IMG]", "prefix[/img]", "[img][/img]", "[img]\n/a.png[/img]"} {
		display, err := nativeMyFileRankPresentation(value, "Member.Level")
		if err != nil || display.Text != value || display.Image != nil || display.Content != nil {
			t.Fatalf("source regex no-match changed literal text %q: %#v %v", value, display, err)
		}
	}
	display, err := nativeMyFileRankPresentation("[img]/single.png[/img]", "Member.Level")
	if err != nil || display.Image == nil || display.Image.URL != "/single.png" || display.Text != "" || display.Content != nil {
		t.Fatalf("single image compatibility changed: %#v %v", display, err)
	}
	for _, value := range []string{"", "  ", "[img]javascript:alert(1)[/img]", "prefix[img]data:image/png,x[/img]suffix", "[img]/bad\\file.png[/img]"} {
		if _, err := nativeMyFileRankPresentation(value, "Member.Level"); !errors.Is(err, ErrNativeMyFilePresentationPending) {
			t.Fatalf("empty/unsafe rank accepted %q: %v", value, err)
		}
	}
}

func TestNativeMyFileRankContentFromActualThresholdView(t *testing.T) {
	producer, page, counts, _ := nativePresentationFixture(t, "02")
	page.Site.LvlNumer = "-1_title[img]/title.png[/img]tail_[img]/level-a.png[/img] [img]/level-b.png[/img]"
	view, err := producer.PrepareNativeMyFileView(context.Background(), page, counts)
	if err != nil || view.Member.LevelContent == nil || view.Member.TitleContent == nil ||
		view.Member.Level != "" || view.Member.Title != "" || view.Member.LevelImage != nil || view.Member.TitleImage != nil {
		t.Fatalf("actual producer did not select exclusive content slots: %#v %v", view.Member, err)
	}
	if len(view.Member.TitleContent.Parts) != 3 || len(view.Member.LevelContent.Parts) != 3 {
		t.Fatalf("actual config parts missing: %#v", view.Member)
	}
	if err := frontend.ValidateMyFileView(view); err != nil {
		t.Fatalf("shared full preflight: %v", err)
	}
}

func TestNativeMyFileRankContentDeepCloneFreezesNestedImages(t *testing.T) {
	view := frontend.MyFileView{Member: frontend.MyFileMember{
		LevelContent: &frontend.MyFileDisplayContent{Parts: []frontend.MyFileDisplayPart{{Text: "before"}, {Image: &frontend.MyFileDisplayImage{URL: "/level.png", Alt: "."}}}},
		TitleContent: &frontend.MyFileDisplayContent{Parts: []frontend.MyFileDisplayPart{{Image: &frontend.MyFileDisplayImage{URL: "/title.png", Alt: "."}}, {Text: "after"}}},
	}}
	clone := cloneNativeMyFileView(view)
	clone.Member.LevelContent.Parts[0].Text = "changed"
	clone.Member.LevelContent.Parts[1].Image.URL = "/changed"
	clone.Member.TitleContent.Parts[0].Image.Alt = "changed"
	clone.Member.TitleContent.Parts[1].Text = "changed"
	if view.Member.LevelContent.Parts[0].Text != "before" || view.Member.LevelContent.Parts[1].Image.URL != "/level.png" ||
		view.Member.TitleContent.Parts[0].Image.Alt != "." || view.Member.TitleContent.Parts[1].Text != "after" {
		t.Fatal("prepared content shares nested producer memory")
	}
}
