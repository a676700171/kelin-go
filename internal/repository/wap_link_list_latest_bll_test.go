package repository

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPLinkListLatestSavedBLLConstructionOrder(t *testing.T) {
	failure := errors.New("latest new List sentinel")
	connection := &WAPBLLConnection{}
	b := &WAPLinkBLL{connection: connection}
	var stages []string
	x := legacy.TextFromString
	list, err := b.GetListVoLatestWithOptions(context.Background(), 2, 1, x("raw"), x("*"), x("id"), 2, 1, auth.WAPLinkListVoOptions{Query: auth.WAPLinkListQueryOptions{Observe: func(e *auth.WAPLinkListQueryEvent) error { stages = append(stages, e.Stage); return nil }}, NewList: func() (*auth.WAPLinkListBuffer, error) { return nil, failure }})
	if !errors.Is(err, failure) || list != nil || b.connection != connection || !reflect.DeepEqual(stages, []string{"new-builder", "new-list"}) {
		t.Fatal(list, err, stages)
	}
	var null *WAPLinkBLL
	if _, err := null.GetListVoLatest(context.Background(), 2, 1, nil, nil, nil, 2, 1); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}
