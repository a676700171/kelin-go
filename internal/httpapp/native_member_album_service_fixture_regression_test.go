package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func TestNativeMemberAlbumRawIDStillUsesOriginalNumericRequestGuard(t *testing.T) {
	for _, kind := range []frontend.MemberAlbumKind{frontend.MemberAlbumMove, frontend.MemberAlbumResize} {
		t.Run(string(kind), func(t *testing.T) {
			s, store, _, session := nativeAlbumServiceChainSource(t)
			store.book = nil
			request := nativeAlbumServiceChainRequest(t, kind, http.MethodGet, url.Values{"id": {"not-a-number"}, "path": {"images/original.png"}}, session)
			result, err := s.LoadMemberAlbumPage(context.Background(), request, kind)
			var failure *NativeMemberAlbumError
			var parameter *legacy.ParameterError
			if !errors.As(err, &failure) || !errors.As(err, &parameter) || parameter.Name != "id" || parameter.Value.String() != "not-a-number" || len(store.stages) != 0 || result.View.Receipt != nil {
				t.Fatalf("result=%+v stages=%v failure=%+v parameter=%+v error=%v", result, store.stages, failure, parameter, err)
			}
		})
	}
}

func TestNativeMemberAlbumDefaultDetailCountOffKeepsReplyOnlineOnly(t *testing.T) {
	s, store, _, session := nativeAlbumServiceChainSource(t)
	request := nativeAlbumServiceChainRequest(t, frontend.MemberAlbumReplies, http.MethodPost, url.Values{"action": {"add"}, "content": {"default detail count stays off"}}, session)
	result, err := nativeAlbumChainRun(t, s, request, frontend.MemberAlbumReplies)
	want := []string{"album-reply-counter", "album-reply-insert", "visit-online", "count-replies", "list-replies"}
	if err != nil || result.View.Outcome != frontend.MemberAlbumSuccess || store.reply == nil || store.reply.Content.String() != "default detail count stays off" || !slices.Equal(store.stages, want) {
		t.Fatalf("result=%+v stages=%v error=%v", result, store.stages, err)
	}
}
