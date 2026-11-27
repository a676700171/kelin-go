package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func TestNativeMemberAlbumDetailTransportSeparatesOnlyKernelEnvelope(t *testing.T) {
	x := legacy.TextFromString
	for _, item := range []struct {
		name string
		in   auth.NativeAlbumContentInput
		want legacy.Text
	}{
		{"plain", auth.NativeAlbumContentInput{Content: x("original body"), PageSize: 50, CurrentPage: 1}, x("original body")},
		{"marker-page", auth.NativeAlbumContentInput{Content: x("one[next]two"), PageSize: 50, CurrentPage: 2}, x("two")},
		{"all", auth.NativeAlbumContentInput{Content: x("one[next]two"), View: x("all"), PageSize: 50, CurrentPage: 1}, x("onetwo")},
		{"empty", auth.NativeAlbumContentInput{Content: x(""), PageSize: 50, CurrentPage: 1}, x("")},
		{"utf16-slice", auth.NativeAlbumContentInput{Content: legacy.Text{0xd83d, 0xde00, 'a'}, PageSize: 1, CurrentPage: 1}, legacy.Text{0xd83d}},
		{"user-comment", auth.NativeAlbumContentInput{Content: x("<!--listS-->business<!--listE-->"), PageSize: 4096, CurrentPage: 1}, x("<!--listS-->business<!--listE-->")},
	} {
		t.Run(item.name, func(t *testing.T) {
			sliced, err := auth.SliceNativeAlbumContent(item.in)
			if err != nil {
				t.Fatal(err)
			}
			before := slices.Clone(sliced.Content)
			body, err := nativeAlbumDetailDisplayBody(sliced.Content, item.in.View.String() == "all")
			if err != nil || !slices.Equal(body, item.want) || !slices.Equal(sliced.Content, before) {
				t.Fatalf("body=%v want=%v kernel=%v error=%v", body, item.want, sliced.Content, err)
			}
			if item.name == "user-comment" {
				if _, err := frontend.RenderBookViewContent(&frontend.BookViewContent{HTML: body.String()}); !errors.Is(err, frontend.ErrBookViewContent) {
					t.Fatal("business comments bypassed the unchanged inert-HTML guard", err)
				}
			}
			if len(body) != 0 {
				body[0] ^= 1
				if !slices.Equal(sliced.Content, before) {
					t.Fatal("display body aliases the original kernel output")
				}
			}
		})
	}
	for _, value := range []string{"raw body", "<!--listS-->body<!--listE-->", "<!--wrong-->body<!--listE-->" + nativeAlbumDetailNextMarker, "<!--listS-->body<!--wrong-->" + nativeAlbumDetailNextMarker, "<!--listS-->body<!--listE-->" + nativeAlbumDetailNextMarker + "trailing"} {
		if body, err := nativeAlbumDetailDisplayBody(x(value), false); !errors.Is(err, auth.ErrNativeMemberAlbum) || body != nil {
			t.Fatalf("malformed transport accepted: %q body=%v error=%v", value, body, err)
		}
	}
	if _, err := nativeAlbumDetailDisplayBody(nil, false); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("nil kernel output was silently accepted", err)
	}
}

func TestNativeMemberAlbumDetailOrdinaryContentKeepsBodyAndVPage(t *testing.T) {
	s, store, _, session := nativeAlbumServiceChainSource(t)
	s.Content = nil
	s, err := NewNativeMemberAlbumService(s)
	if err != nil {
		t.Fatal(err)
	}
	request := nativeAlbumServiceChainRequest(t, frontend.MemberAlbumDetail, http.MethodGet, nil, session)
	result, err := s.LoadMemberAlbumPage(context.Background(), request, frontend.MemberAlbumDetail)
	if err != nil || result.Status != http.StatusOK || result.View.Outcome != frontend.MemberAlbumReady || result.View.Detail == nil {
		t.Fatalf("result=%+v stages=%v error=%v", result, store.stages, err)
	}
	detail := result.View.Detail
	if detail.ContentHTML != "original body"+nativeAlbumDetailNextMarker || detail.ContentPager == nil || detail.ContentPager.Jump == nil || len(detail.ContentPager.Jump.Fields) != 1 || detail.ContentPager.Jump.Fields[0].Name != "vpage" {
		t.Fatalf("original business body, marker or content-page control changed: %+v", detail)
	}
	if !slices.Equal(store.stages, []string{"album-click", "read-photo", "ads", "adjacent", "list-replies", "visit-online"}) {
		t.Fatal("ordinary content changed the original service order", store.stages)
	}
}

func TestNativeMemberAlbumDetailStillRejectsBusinessCommentsWithReadReceipt(t *testing.T) {
	for _, ordinary := range []bool{false, true} {
		name := "fixture-producer"
		if ordinary {
			name = "ordinary-producer"
		}
		t.Run(name, func(t *testing.T) {
			s, store, _, session := nativeAlbumServiceChainSource(t)
			business := "<!--listS-->business<!--listE-->"
			store.book.Content = legacy.TextFromString(business)
			if ordinary {
				s.Content = nil
				var err error
				s, err = NewNativeMemberAlbumService(s)
				if err != nil {
					t.Fatal(err)
				}
			}
			request := nativeAlbumServiceChainRequest(t, frontend.MemberAlbumDetail, http.MethodGet, url.Values{}, session)
			result, err := s.LoadMemberAlbumPage(context.Background(), request, frontend.MemberAlbumDetail)
			var failure *NativeMemberAlbumError
			if !errors.As(err, &failure) || !errors.Is(err, frontend.ErrBookViewContent) || !failure.RetryForbidden || len(failure.Receipts) != 1 || !failure.Receipts[0].Committed || !failure.Receipts[0].ReadBackVerified || result.View.Receipt != nil || store.book.Content.String() != business || store.book.Clicks != 1 {
				t.Fatalf("result=%+v stages=%v failure=%+v error=%v", result, store.stages, failure, err)
			}
		})
	}
}
