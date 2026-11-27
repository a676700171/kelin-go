package httpapp

import (
	"context"
	"errors"

	"kelin-go/internal/frontend"
)

type NativeForumPostTargetSource interface {
	ResolveNativeForumPostTarget(context.Context, frontend.PageContext, string) (string, error)
}

func nativeForumPostEntry(ctx context.Context, targets NativeForumPostTargetSource, page frontend.PageContext, pageNumber string) (frontend.BookListLink, error) {
	link := nativeForumPending("post", "\u53d1\u5e16")
	if targets == nil {
		return link, nil
	}
	target, err := targets.ResolveNativeForumPostTarget(ctx, page, pageNumber)
	if errors.Is(err, ErrNativeForumPublicPending) {
		return link, nil
	}
	if err != nil {
		return frontend.BookListLink{}, err
	}
	if target == "" {
		return link, nil
	}
	if _, err := frontend.NativePageURL(target); err != nil {
		return frontend.BookListLink{}, err
	}
	link.URL, link.PendingReason = target, ""
	return link, nil
}
