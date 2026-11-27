package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"testing"

	"kelin-go/internal/frontend"
)

func TestNativeMemberAlbumDetailQualifiedServiceKeepsOriginalSuccess(t *testing.T) {
	for _, avatar := range []bool{false, true} {
		name := "read"
		if avatar {
			name = "avatar"
		}
		t.Run(name, func(t *testing.T) {
			s, store, _, session := nativeAlbumServiceChainSource(t)
			extra := url.Values{}
			want := frontend.MemberAlbumReady
			if avatar {
				store.book.UserID = 2000
				extra.Set("action", "addhead")
				want = frontend.MemberAlbumSuccess
			}
			var observed NativeMemberAlbumObservation
			s.Observe = func(value NativeMemberAlbumObservation) { observed = value }
			request := nativeAlbumServiceChainRequest(t, frontend.MemberAlbumDetail, http.MethodGet, extra, session)
			result, err := s.LoadMemberAlbumPage(context.Background(), request, frontend.MemberAlbumDetail)
			if err != nil {
				var failure *NativeMemberAlbumError
				if errors.As(err, &failure) {
					t.Fatalf("detail must succeed: stage=%q cause=%T:%v observed-cause=%T:%v stages=%v", failure.Stage, failure.Cause, failure.Cause, observed.Cause, observed.Cause, store.stages)
				}
				t.Fatalf("detail must succeed: error=%T:%v stages=%v", err, err, store.stages)
			}
			if result.Status != http.StatusOK || result.View.Outcome != want || result.View.Detail == nil {
				t.Fatalf("result=%+v stages=%v", result, store.stages)
			}
		})
	}
}
