package httpapp

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/repository"
)

func TestNativeWaBaoOriginalSlotsDoNotRunFragmentOrUBB(t *testing.T) {
	ads := &auth.WAPAdShowModel{}
	p := NativeWaBaoRequest{Context: frontend.PageContext{SiteID: "1000", ClassID: "882"}, indexAds: ads, originalBody: &nativeWaBaoOriginalBody{Page: frontend.WaBaoIndex}}
	raw := NativeWaBaoIndexRead{Ads: ads, Show: 5, Chat: []repository.NativeWaBaoChat{{GameID: "waBao", GameName: "game", UserID: 42, Nickname: "[b]native[/b]", Content: "\uff3dimg\uff3dliteral\uff3d/img\uff3d"}}}
	service := NativeWaBaoService{}
	slots, err := service.originalIndexSlots(context.Background(), p, raw)
	if err != nil || len(slots.ChatRows) != 1 || p.originalBody.Index == nil || slots.Top != nil || slots.Down != nil || slots.ChatRows[0].Nickname.Values["original"] != "[b]native[/b]" || slots.ChatRows[0].Content.Values["original"] != raw.Chat[0].Content {
		t.Fatal(slots, err)
	}
	if _, err := service.originalIndexSlots(context.Background(), p, raw); err == nil {
		t.Fatal("original index read reused")
	}
}

func TestNativeWaBaoOriginalDOMKeepsOnlyActuallyInstalledNativeForm(t *testing.T) {
	engine := gin.New()
	engine.GET("/games/waBao/book_list.html", func(*gin.Context) {})
	controls := nativeWaBaoOriginalControls{Bindings: NativeWaBaoBindings{Engine: engine}}
	if !controls.OriginalGamesControlInstalled(http.MethodGet, "/games/waBao/book_list.html") || controls.OriginalGamesControlInstalled(http.MethodPost, "/games/chat/book_re.html") {
		t.Fatal("uninstalled method promoted")
	}
	d := nativeHomepageDefinition{content: &frontend.HomepageContent{Values: map[string]string{}, Lists: map[string][]frontend.HomepageItem{}}, ctx: context.Background(), convertedControls: controls}
	body, err := d.convertedFragment(`<form action="/games/waBao/book_list.html" method="get"><fieldset><input name="toyears" value="2026"/></fieldset></form><form method="post"><fieldset disabled><textarea name="content"></textarea></fieldset></form>`, map[string]string{})
	if err != nil || !strings.Contains(body, "<form") || !strings.Contains(body, "<fieldset") || !strings.Contains(body, ` disabled="`) || strings.Contains(body, "native-module-pending") {
		t.Fatal(body, err)
	}
	d.convertedControls = nil
	if _, err := d.convertedFragment(`<fieldset><input name="x"/></fieldset>`, map[string]string{}); err == nil {
		t.Fatal("stored non-games DOM gained a new control capability")
	}
}
