package frontend

import (
	"net/http"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"
)

func bookRepliesFaceRequireOwnedTwo(t *testing.T, r *gin.Engine) {
	t.Helper()
	want := map[string]gin.HandlerFunc{
		BookRepliesFaceStylesheetPath: bookRepliesFaceStylesheet,
		BookRepliesFaceScriptPath:     bookRepliesFaceScript,
	}
	counts := map[string]int{}
	for _, route := range r.Routes() {
		if owner, ok := want[route.Path]; ok {
			counts[route.Path]++
			if route.Method != http.MethodGet || route.HandlerFunc == nil ||
				reflect.ValueOf(route.HandlerFunc).Pointer() != reflect.ValueOf(owner).Pointer() {
				t.Fatal("face asset method or exact handler changed", route.Method, route.Path)
			}
		}
	}
	if len(counts) != 2 || counts[BookRepliesFaceStylesheetPath] != 1 || counts[BookRepliesFaceScriptPath] != 1 {
		t.Fatal("expected exactly two owned Face GET routes", counts)
	}
}

func TestBookRepliesFaceStandaloneExactTwoAndAtomic(t *testing.T) {
	f := BookRepliesFaceAssetsFrontend{}
	if err := f.RegisterNativeRoutes(nil); err == nil {
		t.Fatal("nil standalone engine admitted")
	}
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	if len(r.Routes()) != 6 {
		t.Fatal("standalone must own two plus four original shared assets")
	}
	sharedAssetRegistrationRequireOwners(t, r)
	bookRepliesFaceRequireOwnedTwo(t, r)
	sharedAssetRegistrationRejectUnchanged(t, r, f.RegisterNativeRoutes)
	for _, conflict := range []string{BookRepliesFaceStylesheetPath, BookRepliesFaceScriptPath, StylesheetPath} {
		t.Run(conflict, func(t *testing.T) {
			engine := gin.New()
			engine.GET(conflict, sharedAssetRegistrationStub)
			sharedAssetRegistrationRejectUnchanged(t, engine, f.RegisterNativeRoutes)
		})
	}
}

func TestBookRepliesFaceSharedExactTwoStrictOwnersAndAtomic(t *testing.T) {
	f := BookRepliesFaceAssetsFrontend{}
	if err := f.RegisterNativeRoutesWithSharedAssets(nil); err == nil {
		t.Fatal("nil shared engine admitted")
	}
	r := gin.New()
	sharedAssetRegistrationSeed(r)
	before := sharedAssetRegistrationSnapshot(r)
	if err := f.RegisterNativeRoutesWithSharedAssets(r); err != nil {
		t.Fatal(err)
	}
	if len(before) != 4 || len(r.Routes()) != 6 {
		t.Fatal("shared registration must add only two Face assets")
	}
	sharedAssetRegistrationRequireOwners(t, r)
	bookRepliesFaceRequireOwnedTwo(t, r)
	sharedAssetRegistrationRejectUnchanged(t, r, f.RegisterNativeRoutesWithSharedAssets)
	for _, conflict := range []string{BookRepliesFaceStylesheetPath, BookRepliesFaceScriptPath} {
		t.Run("owned-conflict/"+conflict, func(t *testing.T) {
			engine := gin.New()
			sharedAssetRegistrationSeed(engine)
			engine.GET(conflict, sharedAssetRegistrationStub)
			sharedAssetRegistrationRejectUnchanged(t, engine, f.RegisterNativeRoutesWithSharedAssets)
		})
	}
	for _, invalid := range []string{"missing", "wrong-owner", "post-only", "get-plus-head"} {
		t.Run(invalid, func(t *testing.T) {
			engine := gin.New()
			for _, route := range sharedAssetRegistrationOwners() {
				if route.path != StylesheetPath {
					engine.Handle(route.method, route.path, route.handler)
					continue
				}
				switch invalid {
				case "missing":
				case "wrong-owner":
					engine.GET(route.path, sharedAssetRegistrationStub)
				case "post-only":
					engine.POST(route.path, route.handler)
				case "get-plus-head":
					engine.GET(route.path, route.handler)
					engine.HEAD(route.path, route.handler)
				}
			}
			sharedAssetRegistrationRejectUnchanged(t, engine, f.RegisterNativeRoutesWithSharedAssets)
		})
	}
}
