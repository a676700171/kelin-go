package frontend

import (
	"bytes"
	"strings"
	"testing"
)

func TestNativeHomepageOriginalQRAvatarContentBox(t *testing.T) {
	css, err := homepageAssets.ReadFile("assets/homepage.css")
	if err != nil {
		t.Fatal(err)
	}
	rule := ".kl-homepage-content .comiis_tg_tximg img { box-sizing: content-box; }"
	if strings.Count(string(css), rule) != 1 {
		t.Fatal("original QR avatar content-box fix is missing or not scoped")
	}
	if HomepageStylesheetVersion == "20261117-home-v10-search-button" {
		t.Fatal("changed homepage stylesheet kept the old cache key")
	}
	view := homepageTestView()
	view.Content = &HomepageContent{Template: `<div class="comiis_tg_tximg bg_f"><img src="{{.Values.avatar}}" class="vm"></div>`,
		Values: map[string]string{"avatar": "/UploadFiles/1000/2025/09/24/1000_2324490.jpeg"}}
	var body bytes.Buffer
	if err := RenderHomepage(&body, view); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body.String(), HomepageStylesheetPath+"?v="+HomepageStylesheetVersion) ||
		!strings.Contains(body.String(), `class="comiis_tg_tximg bg_f"`) {
		t.Fatal("native homepage dropped the scoped stylesheet or original avatar")
	}
}
