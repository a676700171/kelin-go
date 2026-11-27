package httpapp

import (
	"context"
	"errors"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPDomainCacheHTTPSharedOwnerResetWithoutProviderOrReload(t *testing.T) {
	settings, err := legacy.NewAppSettings(map[string]*string{})
	if err != nil {
		t.Fatal(err)
	}
	statics, err := NewWAPPageStatics(settings)
	if err != nil || statics.DomainCache == nil {
		t.Fatal(statics, err)
	}
	flow := LegacyFlow{WAPStatics: statics}
	copy := flow
	p := auth.WAPPageDomainCacheSteps{
		Config:     func(legacy.Text) (legacy.Text, error) { return nil, nil },
		Connection: func(legacy.Text) (any, error) { return nil, nil },
		ExecuteDataset: func(any, int32, legacy.Text) (*auth.WAPCountDataset, error) {
			return auth.NewWAPCountDataset([]*auth.WAPCountRow{
				{Cells: map[string]any{"id": &auth.WAPCounterInt32{Value: 1}, "domain": &auth.WAPCountString{Value: legacy.TextFromString("ROOT")}}},
				{Cells: map[string]any{"id": &auth.WAPCounterInt32{Value: 2}, "domain": &auth.WAPCountString{Value: legacy.TextFromString("OTHER")}}},
			}), nil
		},
	}
	if err := auth.LoadWAPPageDomainCache(statics.DomainCache, p); err != nil {
		t.Fatal(err)
	}
	if err := copy.loadWAPPageDomainCache(context.Background()); err != nil {
		t.Fatal("cached branch required absent provider", err)
	}
	if err := copy.resetWAPDefaultDomain(); err != nil || flow.WAPStatics.DomainCache.DefaultDomain().String() != "" || flow.WAPStatics.DomainCache.OtherDomains().String() != "other|" {
		t.Fatal("flow copy replaced static owner or cleared aggregate", err)
	}
	if err := copy.loadWAPPageDomainCache(context.Background()); !errors.Is(err, auth.ErrWAPPageDomainCachePending) || statics.DomainCache.OtherDomains().String() != "" {
		t.Fatal("failed lazy dependency did not retain original clear", err)
	}
}

func TestWAPDomainCacheHTTPMissingOwnerIsPendingNotPerRequestCache(t *testing.T) {
	for _, f := range []LegacyFlow{{}, {WAPStatics: &WAPPageStatics{}}} {
		if err := f.resetWAPDefaultDomain(); !errors.Is(err, auth.ErrWAPPageDomainCachePending) {
			t.Fatal(err)
		}
		if err := f.loadWAPPageDomainCache(context.Background()); !errors.Is(err, auth.ErrWAPPageDomainCachePending) {
			t.Fatal(err)
		}
		if f.WAPStatics != nil && f.WAPStatics.DomainCache != nil {
			t.Fatal("missing process owner replaced by per-request cache")
		}
	}
}
