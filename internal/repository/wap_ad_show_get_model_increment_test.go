package repository

import (
	"context"
	"errors"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPAdShowGetModelBLLIncrement(t *testing.T) {
	t.Run("dal-receiver-saved-before-model-constructor", func(t *testing.T) {
		saved := &WAPBLLConnection{}
		b := &WAPAdShowBLL{ctx: context.Background(), dal: &wapAdShowDAL{connection: saved}}
		_, err := b.getModel(1000, nil, &wapAdShowGetModelHooks{
			Observe: func(string, *auth.WAPAdShowModel) { b.dal = nil },
			Query: func(_ context.Context, c *WAPBLLConnection, _ int64, _ legacy.Text) (*auth.WAPAdShowDataset, error) {
				if c != saved {
					t.Fatal("original DAL receiver was replaced", c)
				}
				return auth.NewWAPCounterDataset(nil), nil
			},
		})
		if err != nil {
			t.Fatal(err)
		}
	})
	t.Run("saved-dal-and-two-parameters", func(t *testing.T) {
		saved := &WAPBLLConnection{}
		b := &WAPAdShowBLL{ctx: context.Background(), dal: &wapAdShowDAL{connection: saved}}
		constructed := false
		m, err := b.getModel(1000, legacy.TextFromString("link"), &wapAdShowGetModelHooks{
			Observe: func(stage string, model *auth.WAPAdShowModel) {
				if stage != "new-model-before-query" || model == nil {
					t.Fatal(stage, model)
				}
				constructed = true
			},
			Query: func(ctx context.Context, c *WAPBLLConnection, site int64, systype legacy.Text) (*auth.WAPAdShowDataset, error) {
				if !constructed || ctx != b.ctx || c != saved || site != 1000 || systype.String() != "link" {
					t.Fatal(constructed, c, site, systype)
				}
				return auth.NewWAPCounterDataset(nil), nil
			},
		})
		if err != nil || m != nil {
			t.Fatal(m, err)
		}
	})
	t.Run("null-parameter-is-not-empty-string", func(t *testing.T) {
		b := &WAPAdShowBLL{ctx: context.Background(), dal: &wapAdShowDAL{}}
		_, err := b.getModel(-1, nil, &wapAdShowGetModelHooks{Query: func(_ context.Context, _ *WAPBLLConnection, site int64, systype legacy.Text) (*auth.WAPAdShowDataset, error) {
			if site != -1 || systype != nil {
				t.Fatal(site, systype)
			}
			return auth.NewWAPCounterDataset(nil), nil
		}})
		if err != nil {
			t.Fatal(err)
		}
	})
	t.Run("query-error-remains-outside-mapper", func(t *testing.T) {
		probe := errors.New("query failed")
		b := &WAPAdShowBLL{ctx: context.Background(), dal: &wapAdShowDAL{}}
		_, err := b.getModel(1, nil, &wapAdShowGetModelHooks{Query: func(context.Context, *WAPBLLConnection, int64, legacy.Text) (*auth.WAPAdShowDataset, error) {
			return nil, probe
		}})
		if !errors.Is(err, probe) {
			t.Fatal(err)
		}
	})
	t.Run("nil-bll-receiver", func(t *testing.T) {
		var b *WAPAdShowBLL
		if _, err := b.GetModel(1, nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	})
	t.Run("nil-saved-dal", func(t *testing.T) {
		if _, err := (&WAPAdShowBLL{}).GetModel(1, nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	})
	t.Run("nil-saved-provider-remains-pending", func(t *testing.T) {
		b := &WAPAdShowBLL{ctx: context.Background(), dal: &wapAdShowDAL{}}
		if _, err := b.GetModel(1, nil); !errors.Is(err, ErrWAPAdShowStoragePending) {
			t.Fatal(err)
		}
	})
}
