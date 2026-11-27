package repository

import (
	"context"
	"errors"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestBookListBindingRetainsIndependentConstructorsAndProviders(t *testing.T) {
	a, b := &WAPBLLConnection{}, &WAPBLLConnection{}
	calls := 0
	r := &WAPBLLRuntime{Resolve: func(name legacy.Text) (*WAPBLLConnection, error) {
		calls++
		if name.String() == "forum-owner" {
			return a, nil
		}
		if name.String() == "ad-owner" {
			return b, nil
		}
		return nil, errors.New("provider failure")
	}}
	p := r.BindBookListNew(context.Background(), auth.WAPBookListNewSteps{})
	if calls != 0 {
		t.Fatal("binding opened a provider")
	}
	forum, err := p.NewBBS(legacy.TextFromString("forum-owner"))
	if err != nil {
		t.Fatal(err)
	}
	ad, err := p.NewAd(legacy.TextFromString("ad-owner"))
	if err != nil {
		t.Fatal(err)
	}
	if forum.(*WAPBBSListBLL).dal.connection != a || ad.(*WAPAdShowBLL).dal.connection != b {
		t.Fatal("derived BLLs lost their independent saved providers")
	}
	if r.LastBBSListInstance().String() != "forum-owner" || r.LastAdShowInstance().String() != "ad-owner" || r.LastInstance().String() != "" {
		t.Fatal("forum/ad constructors overwrote an unrelated static")
	}
	_, err = p.NewAd(legacy.TextFromString("failure"))
	if err == nil || r.LastAdShowInstance().String() != "failure" || ad.(*WAPAdShowBLL).dal.connection != b {
		t.Fatal("failed constructor replaced an existing BLL provider")
	}
	if _, err := p.Count(ad, legacy.Text{}); err == nil {
		t.Fatal("ad owner accepted by forum count")
	}
	if _, err := p.AdModel(forum, legacy.Text{}); err == nil {
		t.Fatal("forum owner accepted by ad query")
	}
}
