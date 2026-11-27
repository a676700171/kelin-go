package frontend

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func fixtureMyFileContentView() MyFileView {
	v := fixtureMyFileView()
	v.Member.Level, v.Member.Title = "", ""
	v.Member.LevelContent = &MyFileDisplayContent{Parts: []MyFileDisplayPart{
		{Text: "QA prefix <b>&\""},
		{Image: &MyFileDisplayImage{URL: "/assets/level-one-QA.png", Alt: "QA level one"}},
		{Text: " \u4e2d\u6587 "},
		{Image: &MyFileDisplayImage{URL: "/assets/level-two-QA.png", Alt: "QA level <two>"}},
		{Text: "QA suffix"},
	}}
	v.Member.TitleContent = &MyFileDisplayContent{Parts: []MyFileDisplayPart{
		{Image: &MyFileDisplayImage{URL: "/assets/title-one-QA.png", Alt: "QA title one"}},
		{Image: &MyFileDisplayImage{URL: "/assets/title-two-QA.png", Alt: "QA title two"}},
	}}
	return v
}

func TestMyFileDisplayContentOrderedCompleteAndCustom(t *testing.T) {
	for _, lang := range []string{"0", "1", "2"} {
		for _, custom := range []bool{false, true} {
			v := fixtureMyFileContentView()
			v.Lang = lang
			if custom {
				v.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
			}
			var b bytes.Buffer
			if err := RenderMyFile(&b, v); err != nil {
				t.Fatal(err)
			}
			if err := ValidateMyFileView(v); err != nil {
				t.Fatal(err)
			}
			position := -1
			for _, value := range []string{`data-myfile-content="level"`, "QA prefix &lt;b&gt;&amp;&#34;", "level-one-QA.png", " \u4e2d\u6587 ", "level-two-QA.png", "QA suffix", `data-myfile-content="title"`, "title-one-QA.png", "title-two-QA.png"} {
				next := strings.Index(b.String(), value)
				if next <= position {
					t.Fatalf("ordered display missing or reordered: %s", value)
				}
				position = next
			}
			if strings.Count(b.String(), `data-myfile-part="image"`) != 4 || strings.Count(b.String(), `data-myfile-content=`) != 2 {
				t.Fatal("content omitted or duplicated images")
			}
		}
	}
	for _, v := range []MyFileView{fixtureMyFileView(), fixtureMyFileImagesView()} {
		if err := ValidateMyFileView(v); err != nil {
			t.Fatal("original text/single-image display changed:", err)
		}
	}
}

func TestMyFileDisplayContentRejectsMalformedBeforeOutput(t *testing.T) {
	for name, change := range map[string]func(*MyFileView){
		"text plus content":  func(v *MyFileView) { v.Member.Level = "extra" },
		"image plus content": func(v *MyFileView) { v.Member.TitleImage = &MyFileDisplayImage{URL: "/assets/x.png", Alt: "x"} },
		"empty content":      func(v *MyFileView) { v.Member.LevelContent.Parts = nil },
		"empty part":         func(v *MyFileView) { v.Member.LevelContent.Parts[0] = MyFileDisplayPart{} },
		"ambiguous part":     func(v *MyFileView) { v.Member.LevelContent.Parts[1].Text = "extra" },
		"invalid text":       func(v *MyFileView) { v.Member.LevelContent.Parts[0].Text = string([]byte{0xff}) },
		"whitespace only":    func(v *MyFileView) { v.Member.LevelContent.Parts = []MyFileDisplayPart{{Text: " \t\n"}} },
		"empty image alt":    func(v *MyFileView) { v.Member.LevelContent.Parts[1].Image.Alt = "" },
		"script image":       func(v *MyFileView) { v.Member.TitleContent.Parts[1].Image.URL = "javascript:alert(1)" },
		"legacy image":       func(v *MyFileView) { v.Member.TitleContent.Parts[1].Image.URL = "/level.aspx" },
		"nested legacy":      func(v *MyFileView) { v.Member.TitleContent.Parts[1].Image.URL = "/assets/x.png?back=%252flevel.aspx" },
	} {
		t.Run(name, func(t *testing.T) {
			v := fixtureMyFileContentView()
			change(&v)
			var b bytes.Buffer
			if err := RenderMyFile(&b, v); err == nil || b.Len() != 0 {
				t.Fatal("invalid content emitted page bytes")
			}
		})
	}
}

func TestMyFileDisplayContentHiddenForDeniedAndPassword(t *testing.T) {
	for _, outcome := range []MyFileOutcome{MyFileDenied, MyFilePasswordRequired, MyFilePasswordRejected} {
		for _, custom := range []bool{false, true} {
			v := fixtureMyFileContentView()
			v.Outcome, v.Message = outcome, "QA denial"
			if outcome != MyFileDenied {
				v.PasswordPrompt = fixtureMyFilePasswordView().PasswordPrompt
			}
			if custom {
				v.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
			}
			var b bytes.Buffer
			if err := RenderMyFile(&b, v); err != nil {
				t.Fatal(err)
			}
			for _, private := range []string{"level-one-QA.png", "title-one-QA.png", "QA prefix", "QA suffix", "data-myfile-content", "data-myfile-part"} {
				if strings.Contains(b.String(), private) {
					t.Fatal("private content leaked:", private)
				}
			}
		}
	}
}

func TestMyFileDisplayContentCloneAndRenderDoNotMutate(t *testing.T) {
	v := fixtureMyFileContentView()
	before := CloneMyFileDisplayContent(v.Member.LevelContent)
	var b bytes.Buffer
	if err := RenderMyFile(&b, v); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, v.Member.LevelContent) {
		t.Fatal("render mutated actual producer values")
	}
	copy := CloneMyFileDisplayContent(before)
	originalText, originalURL := before.Parts[0].Text, before.Parts[1].Image.URL
	copy.Parts[0].Text = "changed"
	copy.Parts[1].Image.URL = "/changed.png"
	if before.Parts[0].Text != originalText || before.Parts[1].Image.URL != originalURL || !reflect.DeepEqual(before, v.Member.LevelContent) || CloneMyFileDisplayContent(nil) != nil {
		t.Fatal("nested images/parts shared writable storage")
	}
}

func TestMyFileDisplayContentPreservesWhitespaceAndLongText(t *testing.T) {
	v := fixtureMyFileContentView()
	text := "  " + strings.Repeat("<QA>&", 800) + "  "
	v.Member.LevelContent.Parts = []MyFileDisplayPart{{Text: " "}, {Text: text}, {Image: &MyFileDisplayImage{URL: "/assets/a.png", Alt: "."}}, {Text: " "}}
	var b bytes.Buffer
	if err := RenderMyFile(&b, v); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "  "+strings.Repeat("&lt;QA&gt;&amp;", 800)+"  ") || strings.Count(b.String(), `<span data-myfile-part="text"> </span>`) != 2 {
		t.Fatal("display content was trimmed, truncated, or interpreted as markup")
	}
}
