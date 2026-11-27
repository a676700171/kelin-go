package httpapp

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"kelin-go/internal/frontend"
)

func TestNativeMemberPageNonceUsesOneOriginalRangeValue(t *testing.T) {
	for _, value := range []int{5000, 54321, 99998} {
		t.Run(strconv.Itoa(value), func(t *testing.T) {
			pages, fixture, _, session := nativePageTestSource(t)
			calls := 0
			pages.Nonce = func() (int, error) {
				calls++
				return value, nil
			}
			request, values := nativePageRequest(t, frontend.MyFilePath, true, "&r=1")
			page, err := pages.resolve(context.Background(), request, values, session, NativeMemberLayoutView)
			if err != nil || page.access != NativeMemberLoginAllowed ||
				page.sourceNonce != strconv.Itoa(value) || calls != 1 || fixture.profileReads != 1 {
				t.Fatalf("page nonce: calls=%d reads=%d nonce=%q err=%v", calls, fixture.profileReads, page.sourceNonce, err)
			}
		})
	}
}

func TestNativeMemberPageNonceFailureDoesNotReadOrWriteMember(t *testing.T) {
	cause := errors.New("page nonce source failed")
	for _, scenario := range []string{"error", "below", "upper"} {
		t.Run(scenario, func(t *testing.T) {
			pages, fixture, _, session := nativePageTestSource(t)
			pages.Nonce = func() (int, error) {
				switch scenario {
				case "error":
					return 54321, cause
				case "below":
					return 4999, nil
				default:
					return 99999, nil
				}
			}
			request, values := nativePageRequest(t, frontend.MyFilePath, true, "")
			page, err := pages.resolve(context.Background(), request, values, session, NativeMemberLayoutView)
			var failure *NativeMemberPageSourceError
			if !errors.As(err, &failure) || failure.Stage != "page nonce" ||
				page.sourceNonce != "" || fixture.profileReads != 0 || len(page.effects.Receipts) != 0 {
				t.Fatalf("nonce failure reached private effects: reads=%d receipts=%d err=%v", fixture.profileReads, len(page.effects.Receipts), err)
			}
			if scenario == "error" && !errors.Is(err, cause) {
				t.Fatal("nonce failure lost its cause")
			}
		})
	}
}

func TestNativeMemberUnboundPageNonceIsNotFabricated(t *testing.T) {
	pages, _, _, session := nativePageTestSource(t)
	request, values := nativePageRequest(t, frontend.MyFilePath, true, "&r=54321")
	page, err := pages.resolve(context.Background(), request, values, session, NativeMemberLayoutView)
	if err != nil || page.sourceNonce != "" {
		t.Fatalf("unbound nonce was accepted from the request: nonce=%q err=%v", page.sourceNonce, err)
	}
}
