package frontend

import (
	"bytes"
	"strings"
	"testing"
)

func fixtureMyFileImagesView() MyFileView {
	v := fixtureMyFileView()
	v.Member.Identity, v.Member.Level, v.Member.Title = "", "", ""
	v.Member.IdentityImage = &MyFileDisplayImage{URL: "/assets/identity-QA.png", Alt: "QA identity <image>"}
	v.Member.LevelImage = &MyFileDisplayImage{URL: "/assets/level-QA.png", Alt: "QA level image"}
	v.Member.TitleImage = &MyFileDisplayImage{URL: "/assets/title-QA.png", Alt: "QA title image"}
	v.MedalMoreLink = &MyFileLink{Key: "medal-more", Label: "QA more medals", URL: "/bbs/medals.html?siteid=1000"}
	return v
}

func TestMyFileImagesRemainInOriginalPositionsAndCustomBody(t *testing.T) {
	for _, lang := range []string{"0", "1", "2"} {
		for _, custom := range []bool{false, true} {
			v := fixtureMyFileImagesView()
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
			for _, name := range []string{"identity", "level", "title"} {
				if strings.Count(b.String(), `data-myfile-display="`+name+`"`) != 1 {
					t.Fatal("image missing or in duplicate position")
				}
			}
			if strings.Count(b.String(), `data-myfile-link="medal-more"`) != 1 || strings.Index(b.String(), `data-myfile-link="medal-more"`) >= strings.Index(b.String(), `data-myfile-link="medal-manage"`) {
				t.Fatal("medal more did not remain in the medal group")
			}
			if !strings.Contains(b.String(), `QA identity &lt;image&gt;`) {
				t.Fatal("image alternative text was not escaped")
			}
			if strings.Count(b.String(), `data-native-slot="body"`) != 1 {
				t.Fatal("custom body was lost")
			}
		}
	}
	if err := ValidateMyFileView(fixtureMyFileView()); err != nil {
		t.Fatal("original plain text model changed:", err)
	}
}

func TestMyFileImagesRejectMissingAmbiguousOrInvalidFields(t *testing.T) {
	for name, change := range map[string]func(*MyFileView){
		"both text and image":    func(v *MyFileView) { v.Member.Identity = "member" },
		"neither text nor image": func(v *MyFileView) { v.Member.LevelImage = nil },
		"empty URL":              func(v *MyFileView) { v.Member.TitleImage.URL = "" },
		"empty alt":              func(v *MyFileView) { v.Member.TitleImage.Alt = "" },
		"legacy image":           func(v *MyFileView) { v.Member.TitleImage.URL = "/images.aspx" },
		"script image":           func(v *MyFileView) { v.Member.IdentityImage.URL = "javascript:alert(1)" },
		"more key":               func(v *MyFileView) { v.MedalMoreLink.Key = "other" },
		"more legacy":            func(v *MyFileView) { v.MedalMoreLink.URL = "/bbs/medals.aspx" },
		"more missing":           func(v *MyFileView) { v.MedalMoreLink.URL = "" },
	} {
		t.Run(name, func(t *testing.T) {
			v := fixtureMyFileImagesView()
			change(&v)
			var b bytes.Buffer
			if err := RenderMyFile(&b, v); err == nil || b.Len() != 0 {
				t.Fatal("invalid images/more emitted page bytes")
			}
		})
	}
	v := fixtureMyFileImagesView()
	v.MedalMoreLink.URL = ""
	v.MedalMoreLink.PendingReason = "Actual target not migrated"
	if err := ValidateMyFileView(v); err != nil {
		t.Fatal(err)
	}
}

func TestMyFileImagesDoNotLeakIntoDeniedOrPasswordViews(t *testing.T) {
	for _, custom := range []bool{false, true} {
		v := fixtureMyFileImagesView()
		v.Outcome = MyFileDenied
		v.Message = "QA denial"
		if custom {
			v.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
		}
		var b bytes.Buffer
		if err := RenderMyFile(&b, v); err != nil {
			t.Fatal(err)
		}
		for _, private := range []string{"identity-QA.png", "level-QA.png", "title-QA.png", "QA more medals", `data-myfile-display=`} {
			if strings.Contains(b.String(), private) {
				t.Fatal("denied image data leaked")
			}
		}
		v.Outcome = MyFilePasswordRequired
		v.PasswordPrompt = fixtureMyFilePasswordView().PasswordPrompt
		b.Reset()
		if err := RenderMyFile(&b, v); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(b.String(), `data-myfile-display=`) || strings.Contains(b.String(), `data-myfile-link="medal-more"`) {
			t.Fatal("private badges leaked into password prompt")
		}
	}
}

func TestMyFileImagesDoNotMutateProducerValues(t *testing.T) {
	v := fixtureMyFileImagesView()
	identity := *v.Member.IdentityImage
	more := *v.MedalMoreLink
	if err := ValidateMyFileView(v); err != nil {
		t.Fatal(err)
	}
	if identity != *v.Member.IdentityImage || more != *v.MedalMoreLink {
		t.Fatal("display mutated actual provider model")
	}
}
