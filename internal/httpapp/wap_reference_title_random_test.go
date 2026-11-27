package httpapp

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPReferenceTitleRandomConvertAndCacheStayProfileLocal(t *testing.T) {
	f := runtimeWAPRender(t)
	ctx := context.Background()
	x := legacy.TextFromString
	queries := []int{}
	owner := &layoutTitleConnection{read: func(actual context.Context, sql legacy.Text) (*auth.WAPTitleDataset, error) {
		if actual != ctx {
			t.Fatal("request context changed")
		}
		pool := 50
		if strings.Contains(sql.String(), "select top 100 ") {
			pool = 100
		}
		want := fmt.Sprintf(" select top 2 * from (select top %d userid,book_classid,id,book_title from wap_bbs where ischeck=0 and userid=1000 and  book_classid=873 order by id desc) t order by newid() ", pool)
		if sql.String() != want {
			t.Fatal("full random SQL changed", sql.String())
		}
		queries = append(queries, pool)
		return layoutTitleRows("1000", ""), nil
	}}
	if err := f.WAPCache.SetConnectionHandle(owner); err != nil {
		t.Fatal(err)
	}
	if err := f.WAPCache.Fields().SetText("enabled", x("1")); err != nil {
		t.Fatal(err)
	}
	plain := f.wapRendering(ctx)
	ref := plain.ForReferenceBBSTitles(func() (legacy.Text, error) { return x("1"), nil })
	if plain.Title.ReferenceBBSRandomPool || plain.ForLayout().Title.ReferenceBBSRandomPool || !ref.Title.ReferenceBBSRandomPool {
		t.Fatal("reference random flag leaked into original profiles")
	}
	profiles := []auth.WAPRenderSteps{ref, plain.ForLayout(), plain, ref, plain.ForLayout(), plain}
	for i, p := range profiles {
		got, err := p.Convert(x("[bbs=873_2_5_20_0]"), wapUBBVIPContext20261108())
		want := ` <a href="http://site.test/bbs-9.html">first</a><br/><a href="http://site.test/bbs-8.html">second</a>`
		if !p.Title.ReferenceBBSRandomPool {
			want = " " + layoutTitleLink("4", "1000", "9", true) + "first</a><br/>" + layoutTitleLink("4", "1000", "8", true) + "second</a>"
		}
		if err != nil || got.String() != want {
			t.Fatal("reference/old conversion or cache output differs", i, got.String(), want, err)
		}
	}
	if !reflect.DeepEqual(queries, []int{100, 50, 50}) {
		t.Fatal("profile cache hit reselected or shared incompatible output", queries)
	}
}
