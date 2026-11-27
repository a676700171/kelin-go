package restoredassets

import "testing"

func TestOriginalShopStyleNewExactAllowlist(t *testing.T) {
	original := assetRecord{
		Path: "shop/css/shoporderlistWEB.css", Bytes: 19121,
		SHA256: "65EF7BDF7FC65B139908669B140BF7F0167B6C049CF0019864B6F531B5287E73", ContentType: "text/css",
	}
	if !permittedStorage(original) {
		t.Fatal("audited original stylesheet rejected")
	}
	mutations := []func(*assetRecord){
		func(a *assetRecord) { a.Path = "shop/css/other.css" },
		func(a *assetRecord) { a.Path = "shop/upload/shoporderlistWEB.css" },
		func(a *assetRecord) { a.Bytes++ },
		func(a *assetRecord) { a.SHA256 = "0000000000000000000000000000000000000000000000000000000000000000" },
		func(a *assetRecord) { a.ContentType = "text/html" },
		func(a *assetRecord) { a.LayoutImage = true },
		func(a *assetRecord) { a.UserAvatar = true },
		func(a *assetRecord) { a.AlbumImage = true },
	}
	for i, mutate := range mutations {
		entry := original
		mutate(&entry)
		if permittedStorage(entry) {
			t.Fatalf("mutation %d admitted", i)
		}
	}
}
