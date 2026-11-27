package httpapp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapTitleRenderQuery struct {
	Connection, SQL legacy.Text
	Command         string
	Dataset         *auth.WAPTitleDataset
	Number          *int `json:"sql_number"`
}

type wapTitleRenderCase struct {
	wapCodeRenderCase
	TitleProfile int `json:"title_profile"`
	Queries      []wapTitleRenderQuery
}

type wapTitleConnection func(context.Context, legacy.Text) (*auth.WAPTitleDataset, error)

func (f wapTitleConnection) QueryTitle(ctx context.Context, sql legacy.Text) (*auth.WAPTitleDataset, error) {
	return f(ctx, sql)
}

func (f wapTitleConnection) QueryCodeWEB(context.Context, legacy.Text) (*auth.WAPTitleDataset, error) {
	return nil, auth.ErrWAPToWMLPending
}

func TestWAPTitleRenderOriginalCombination(t *testing.T) {
	f := runtimeWAPRender(t)
	raw, err := os.ReadFile("testdata/csharp_wap_title_render.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "86EA70D111DFBDBE8886D169272D1D58B912E2ACDB554C16464C3A65E737E372" {
		t.Fatal("original title combination evidence changed", err)
	}
	var fixture struct{ Cases []wapTitleRenderCase }
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 630 {
		t.Fatal("incomplete original title combination evidence", err)
	}
	matched, pending := 0, 0
	for _, c := range fixture.Cases {
		calls := []legacy.Text{}
		if err := f.WAPCache.SetConnectionHandle(wapTitleConnection(func(_ context.Context, sql legacy.Text) (*auth.WAPTitleDataset, error) {
			at := len(calls)
			calls = append(calls, sql)
			if at >= len(c.Queries) || !reflect.DeepEqual(c.Queries[at].SQL, sql) {
				t.Fatal("title SQL/query order differs from original", sql, c.Queries)
			}
			if c.TitleProfile == 7 {
				return nil, errors.New("bounded title query failure")
			}
			return c.Queries[at].Dataset, nil
		})); err != nil {
			t.Fatal(err)
		}
		got := observeRenderCase(t, f, c.wapCodeRenderCase)
		if errors.Is(got.Err, auth.ErrWAPMidPending) && c.TitleProfile == 6 && strings.Contains(got.Err.Error(), "noncanonical SQL datetime cell") {
			if got.Text != nil {
				t.Fatal("unverified date adapter leaked original partial-catch text as success")
			}
			pending++
			continue
		}
		checkRenderCase(t, c.wapCodeRenderCase, got)
		if len(calls) != len(c.Queries) {
			t.Fatal("query count changed", len(calls), len(c.Queries))
		}
		matched++
	}
	if matched != 612 || pending != 18 {
		t.Fatal("original title corpus was silently narrowed", matched, pending)
	}
	t.Logf("%d original complete typed-dataset combinations matched; %d noncanonical date states explicitly pending, not counted as equivalent", matched, pending)
}
