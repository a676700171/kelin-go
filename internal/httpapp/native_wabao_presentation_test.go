package httpapp

import (
	"context"
	"html/template"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/repository"
)

type waBaoPresentationReads struct {
	NicknameCalls, ChatCalls int
	IDs                      []int64
	Chat                     []repository.NativeWaBaoChat
}

func (s *waBaoPresentationReads) ReadWaBaoGamesAds(context.Context, int64) (*auth.WAPAdShowModel, error) {
	return &auth.WAPAdShowModel{}, nil
}
func (s *waBaoPresentationReads) ReadWaBaoNicknameIdentities(_ context.Context, _ int64, ids []int64, _ time.Time) ([]repository.NativeWaBaoNicknameIdentity, error) {
	s.NicknameCalls++
	s.IDs = append([]int64{}, ids...)
	return nil, nil
}
func (s *waBaoPresentationReads) ReadWaBaoChat(context.Context, int64, int64) ([]repository.NativeWaBaoChat, error) {
	s.ChatCalls++
	return s.Chat, nil
}

func waBaoPresentationRequest() NativeWaBaoRequest {
	return NativeWaBaoRequest{Context: frontend.PageContext{SiteID: "1000", ClassID: "7", Lang: "0"}, Actor: auth.NativeWaBaoActor{SiteID: 1000}, Version: "2", resolved: &nativeMemberResolvedPage{envelope: NativeMemberRequestEnvelope{Site: &auth.SiteInfo{SiteID: 1000}}}, indexAds: &auth.WAPAdShowModel{}}
}

func TestNativeWaBaoEmptyDisplayUsesARealDefinition(t *testing.T) {
	content := nativeWaBaoEmptyDisplay()
	if content == nil || strings.TrimSpace(content.Template) == "" {
		t.Fatal(content)
	}
	definition, err := template.New("empty").Option("missingkey=error").Parse(content.Template)
	if err != nil {
		t.Fatal(err)
	}
	var body strings.Builder
	if err = definition.Execute(&body, content); err != nil || body.String() != "" {
		t.Fatal(body.String(), err)
	}
}

func TestNativeWaBaoNicknameOriginalNilEmptyAndSlot33BatchBoundary(t *testing.T) {
	for _, kind := range []string{"nil", "empty", "one", "slot33"} {
		t.Run(kind, func(t *testing.T) {
			store := &waBaoPresentationReads{}
			provider := NativeWaBaoMemberPresentation{Store: store}
			p := waBaoPresentationRequest()
			var values []NativeWaBaoNicknameValue
			if kind == "empty" {
				values = []NativeWaBaoNicknameValue{}
			}
			if kind == "one" || kind == "slot33" {
				values = []NativeWaBaoNicknameValue{{UserID: 1002}}
			}
			if kind == "slot33" {
				parts := make([]string, 34)
				parts[33] = "1"
				p.Actor.SiteVersion = strings.Join(parts, "|")
			}
			names, err := provider.WaBaoNicknames(context.Background(), p, values, true)
			if err != nil || len(names) != len(values) {
				t.Fatal(names, err)
			}
			wantCalls := 0
			if kind == "empty" || kind == "one" {
				wantCalls = 1
			}
			if store.NicknameCalls != wantCalls {
				t.Fatal("original null list/slot33 branch changed", kind, store.NicknameCalls)
			}
			if kind == "one" && !reflect.DeepEqual(store.IDs, []int64{1002}) {
				t.Fatal(store.IDs)
			}
			if len(names) > 0 && (names[0] == nil || names[0].Template == "") {
				t.Fatal("empty nickname must remain renderable", names)
			}
		})
	}
}

func TestNativeWaBaoIndexChatReadsAndProjectsInSeparatePhases(t *testing.T) {
	store := &waBaoPresentationReads{Chat: []repository.NativeWaBaoChat{{GameID: "waBao", UserID: 1002, At: time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)}}}
	provider := NativeWaBaoMemberPresentation{Store: store}
	p := waBaoPresentationRequest()
	raw, err := provider.ReadWaBaoIndexSlots(context.Background(), p, 5)
	if err != nil || store.ChatCalls != 1 || raw.Ads != p.indexAds || len(raw.Chat) != 1 {
		t.Fatal(raw, err)
	}
	slots, err := provider.ProjectWaBaoIndexSlots(context.Background(), p, raw)
	if err != nil || store.ChatCalls != 1 || slots.ChatNull || len(slots.ChatRows) != 1 || slots.Content != nil {
		t.Fatal(slots, err)
	}
	if slots.ChatRows[0].Nickname == nil || slots.ChatRows[0].Content == nil || slots.ChatRows[0].Nickname.Template == "" || slots.ChatRows[0].Content.Template == "" {
		t.Fatal(slots.ChatRows)
	}
	raw, err = provider.ReadWaBaoIndexSlots(context.Background(), p, 0)
	if err != nil || store.ChatCalls != 1 || raw.Chat != nil {
		t.Fatal("disabled chat performed read", raw, err)
	}
	raw.Ads = &auth.WAPAdShowModel{}
	if _, err = provider.ProjectWaBaoIndexSlots(context.Background(), p, raw); err == nil {
		t.Fatal("foreign ads frame projected")
	}
}

func TestNativeWaBaoChatGamePathMatchesFrontendValidationDomain(t *testing.T) {
	for _, game := range []string{"waBao", "abc123"} {
		if path, err := nativeWaBaoGamePath(game); err != nil || path != "/games/"+game+"/index.html" {
			t.Fatal(path, err)
		}
	}
	for _, game := range []string{"", "wa_Bao", "../waBao", "waBao.aspx"} {
		if _, err := nativeWaBaoGamePath(game); err == nil {
			t.Fatal(game)
		}
	}
}
