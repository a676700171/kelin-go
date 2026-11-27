package frontend

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"sort"
	"testing"

	"github.com/gin-gonic/gin"
)

type sharedAssetRegistrationService struct{ calls int }

func (s *sharedAssetRegistrationService) invoked() error {
	s.calls++
	return errors.New("registration must not invoke a page service")
}
func (s *sharedAssetRegistrationService) LoadHomepagePage(context.Context, *http.Request) (HomepageResult, error) {
	return HomepageResult{}, s.invoked()
}
func (s *sharedAssetRegistrationService) LoadLoginPage(context.Context, *http.Request) (LoginResult, error) {
	return LoginResult{}, s.invoked()
}
func (s *sharedAssetRegistrationService) LoadMyFilePage(context.Context, *http.Request) (MyFileResult, error) {
	return MyFileResult{}, s.invoked()
}
func (s *sharedAssetRegistrationService) LoadLogoutPage(context.Context, *http.Request) (LogoutResult, error) {
	return LogoutResult{}, s.invoked()
}
func (s *sharedAssetRegistrationService) LoadMemberMessagePage(context.Context, *http.Request, MemberMessageKind) (MemberMessageResult, error) {
	return MemberMessageResult{}, s.invoked()
}
func (s *sharedAssetRegistrationService) SubmitMemberMessagePage(context.Context, *http.Request, MemberMessageKind) (MemberMessageResult, error) {
	return MemberMessageResult{}, s.invoked()
}
func (s *sharedAssetRegistrationService) LoadMemberAlbumPage(context.Context, *http.Request, MemberAlbumKind) (MemberAlbumResult, error) {
	return MemberAlbumResult{}, s.invoked()
}
func (s *sharedAssetRegistrationService) SubmitMemberAlbumPage(context.Context, *http.Request, MemberAlbumKind) (MemberAlbumResult, error) {
	return MemberAlbumResult{}, s.invoked()
}

func sharedAssetRegistrationStub(*gin.Context) {}

func sharedAssetRegistrationOwners() []nativeRoute {
	return []nativeRoute{
		{http.MethodGet, StylesheetPath, frontendStylesheet},
		{http.MethodGet, HeaderInteractionScriptPath, frontendHeaderInteraction},
		{http.MethodGet, LoginLogoPath, frontendLoginLogo},
		{http.MethodGet, LoginBackgroundPath, frontendLoginBackground},
	}
}

func sharedAssetRegistrationSeed(r *gin.Engine) {
	for _, route := range sharedAssetRegistrationOwners() {
		r.Handle(route.method, route.path, route.handler)
	}
}

type sharedAssetRegistrationFamily struct {
	name       string
	count      int
	routes     []nativeRoute
	register   func(*gin.Engine) error
	standalone func(*gin.Engine) error
}

func sharedAssetRegistrationFamilies(t *testing.T, s *sharedAssetRegistrationService) []sharedAssetRegistrationFamily {
	t.Helper()
	m, err := NewMemberMessageFrontend(s)
	if err != nil {
		t.Fatal(err)
	}
	a, err := NewMemberAlbumFrontend(s)
	if err != nil {
		t.Fatal(err)
	}
	return []sharedAssetRegistrationFamily{
		{"message", 15, m.MemberMessageRoutes(), m.RegisterNativeRoutesWithSharedAssets, m.RegisterNativeRoutes},
		{"album", 30, a.nativeRoutes(), a.RegisterNativeRoutesWithSharedAssets, a.RegisterNativeRoutes},
	}
}

func sharedAssetRegistrationSnapshot(r *gin.Engine) []string {
	var out []string
	for _, route := range r.Routes() {
		var pointer uintptr
		if route.HandlerFunc != nil {
			pointer = reflect.ValueOf(route.HandlerFunc).Pointer()
		}
		out = append(out, fmt.Sprintf("%s %s %x", route.Method, route.Path, pointer))
	}
	sort.Strings(out)
	return out
}

func sharedAssetRegistrationRejectUnchanged(t *testing.T, r *gin.Engine, register func(*gin.Engine) error) {
	t.Helper()
	before := sharedAssetRegistrationSnapshot(r)
	if err := register(r); err == nil {
		t.Fatal("expected registration error")
	}
	if after := sharedAssetRegistrationSnapshot(r); !reflect.DeepEqual(before, after) {
		t.Fatalf("rejected registration mutated routes: before=%v after=%v", before, after)
	}
}

func sharedAssetRegistrationRequireOwners(t *testing.T, r *gin.Engine) {
	t.Helper()
	for _, want := range sharedAssetRegistrationOwners() {
		count := 0
		for _, got := range r.Routes() {
			if got.Path == want.path {
				count++
				if got.Method != http.MethodGet || got.HandlerFunc == nil || reflect.ValueOf(got.HandlerFunc).Pointer() != reflect.ValueOf(want.handler).Pointer() {
					t.Fatalf("shared owner changed: %s %s", got.Method, got.Path)
				}
			}
		}
		if count != 1 {
			t.Fatalf("shared path %s has %d registrations", want.path, count)
		}
	}
}

func TestMemberSharedAssetsSiteCompositionOrders(t *testing.T) {
	for _, order := range [][]int{{0, 1}, {1, 0}} {
		t.Run(fmt.Sprint(order), func(t *testing.T) {
			s := &sharedAssetRegistrationService{}
			f, err := NewSiteFrontend(s, s, s, s, nil)
			if err != nil {
				t.Fatal(err)
			}
			r := gin.New()
			if err := f.RegisterNativeRoutes(r); err != nil {
				t.Fatal(err)
			}
			base := len(r.Routes())
			families := sharedAssetRegistrationFamilies(t, s)
			for _, index := range order {
				family := families[index]
				if err := family.register(r); err != nil {
					t.Fatal(err)
				}
				for _, want := range family.routes {
					count := 0
					for _, got := range r.Routes() {
						if got.Method == want.method && got.Path == want.path {
							count++
							if got.HandlerFunc == nil || reflect.ValueOf(got.HandlerFunc).Pointer() != reflect.ValueOf(want.handler).Pointer() {
								t.Fatal("family terminal handler changed")
							}
						}
					}
					if count != 1 {
						t.Fatalf("family route %s %s count=%d", want.method, want.path, count)
					}
				}
			}
			if len(r.Routes()) != base+45 || s.calls != 0 {
				t.Fatalf("unexpected routes or service calls: routes=%d calls=%d", len(r.Routes()), s.calls)
			}
			sharedAssetRegistrationRequireOwners(t, r)
		})
	}
}

func TestMemberSharedAssetsMissingPublicRoutesAtomic(t *testing.T) {
	s := &sharedAssetRegistrationService{}
	for _, family := range sharedAssetRegistrationFamilies(t, s) {
		for omit := -2; omit < 4; omit++ {
			t.Run(fmt.Sprintf("%s/omit-%d", family.name, omit), func(t *testing.T) {
				r := gin.New()
				for i, route := range sharedAssetRegistrationOwners() {
					if omit == -2 || omit == i || omit == -1 && i != 0 {
						continue
					}
					r.Handle(route.method, route.path, route.handler)
				}
				sharedAssetRegistrationRejectUnchanged(t, r, family.register)
			})
		}
	}
	if s.calls != 0 {
		t.Fatal("registration invoked a service")
	}
}

func TestMemberSharedAssetsForeignOwnerAndMethodAtomic(t *testing.T) {
	s := &sharedAssetRegistrationService{}
	for _, family := range sharedAssetRegistrationFamilies(t, s) {
		for index := range sharedAssetRegistrationOwners() {
			for _, variant := range []string{"foreign", "swapped", "wrapper", "owner-as-middleware", "post-only", "head-only", "get-plus-post", "get-plus-head"} {
				t.Run(fmt.Sprintf("%s/%d/%s", family.name, index, variant), func(t *testing.T) {
					r := gin.New()
					owners := sharedAssetRegistrationOwners()
					for i, route := range owners {
						if i != index {
							r.Handle(route.method, route.path, route.handler)
							continue
						}
						owner := route.handler
						switch variant {
						case "foreign":
							r.GET(route.path, sharedAssetRegistrationStub)
						case "swapped":
							r.GET(route.path, owners[(i+1)%len(owners)].handler)
						case "wrapper":
							r.GET(route.path, func(c *gin.Context) { owner(c) })
						case "owner-as-middleware":
							r.GET(route.path, owner, sharedAssetRegistrationStub)
						case "post-only":
							r.POST(route.path, owner)
						case "head-only":
							r.HEAD(route.path, owner)
						case "get-plus-post":
							r.GET(route.path, owner)
							r.POST(route.path, owner)
						case "get-plus-head":
							r.GET(route.path, owner)
							r.HEAD(route.path, owner)
						}
					}
					sharedAssetRegistrationRejectUnchanged(t, r, family.register)
				})
			}
		}
	}
}

func TestMemberSharedAssetsEveryFamilyConflictAtomic(t *testing.T) {
	s := &sharedAssetRegistrationService{}
	for _, family := range sharedAssetRegistrationFamilies(t, s) {
		for _, conflict := range family.routes {
			t.Run(family.name+"/"+conflict.method+" "+conflict.path, func(t *testing.T) {
				r := gin.New()
				sharedAssetRegistrationSeed(r)
				r.Handle(conflict.method, conflict.path, sharedAssetRegistrationStub)
				sharedAssetRegistrationRejectUnchanged(t, r, family.register)
			})
		}
	}
}

func TestMemberSharedAssetsRepeatedFamilyAtomic(t *testing.T) {
	s := &sharedAssetRegistrationService{}
	for _, family := range sharedAssetRegistrationFamilies(t, s) {
		t.Run(family.name, func(t *testing.T) {
			r := gin.New()
			sharedAssetRegistrationSeed(r)
			if err := family.register(r); err != nil {
				t.Fatal(err)
			}
			if len(r.Routes()) != 4+family.count {
				t.Fatal("wrong family route count")
			}
			sharedAssetRegistrationRejectUnchanged(t, r, family.register)
		})
	}
}

func TestMemberSharedAssetsLateWildcardConflictAtomic(t *testing.T) {
	s := &sharedAssetRegistrationService{}
	message := sharedAssetRegistrationFamilies(t, s)[0]
	r := gin.New()
	sharedAssetRegistrationSeed(r)
	r.GET(MemberMessageAssetPath+"*file", sharedAssetRegistrationStub)
	sharedAssetRegistrationRejectUnchanged(t, r, message.register)
	if s.calls != 0 {
		t.Fatal("registration invoked a service")
	}
}

func TestMemberSharedAssetsMiddlewareOwnerAndLimit(t *testing.T) {
	s := &sharedAssetRegistrationService{}
	for _, family := range sharedAssetRegistrationFamilies(t, s) {
		for _, variant := range []string{"engine", "group", "maximum-valid", "too-many"} {
			t.Run(family.name+"/"+variant, func(t *testing.T) {
				r := gin.New()
				switch variant {
				case "engine":
					r.Use(sharedAssetRegistrationStub)
					sharedAssetRegistrationSeed(r)
				case "group":
					group := r.Group("/", sharedAssetRegistrationStub)
					for _, owner := range sharedAssetRegistrationOwners() {
						group.Handle(owner.method, owner.path, owner.handler)
					}
				default:
					sharedAssetRegistrationSeed(r)
					count := 61
					if variant == "too-many" {
						count = 62
					}
					for i := 0; i < count; i++ {
						r.Use(sharedAssetRegistrationStub)
					}
				}
				if variant == "too-many" {
					sharedAssetRegistrationRejectUnchanged(t, r, family.register)
				} else if err := family.register(r); err != nil {
					t.Fatal(err)
				}
				sharedAssetRegistrationRequireOwners(t, r)
			})
		}
	}
}

func TestMemberSharedAssetsNilInputs(t *testing.T) {
	var typedNil *sharedAssetRegistrationService
	var nilMessage *MemberMessageFrontend
	var nilAlbum *MemberAlbumFrontend
	cases := []struct {
		name string
		fn   func(*gin.Engine) error
	}{
		{"message-nil", nilMessage.RegisterNativeRoutesWithSharedAssets},
		{"message-empty", (&MemberMessageFrontend{}).RegisterNativeRoutesWithSharedAssets},
		{"message-typednil", (&MemberMessageFrontend{Service: typedNil}).RegisterNativeRoutesWithSharedAssets},
		{"album-nil", nilAlbum.RegisterNativeRoutesWithSharedAssets},
		{"album-empty", (&MemberAlbumFrontend{}).RegisterNativeRoutesWithSharedAssets},
		{"album-typednil", (&MemberAlbumFrontend{service: typedNil}).RegisterNativeRoutesWithSharedAssets},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			sharedAssetRegistrationSeed(r)
			sharedAssetRegistrationRejectUnchanged(t, r, tc.fn)
		})
	}
	s := &sharedAssetRegistrationService{}
	for _, family := range sharedAssetRegistrationFamilies(t, s) {
		if err := family.register(nil); err == nil {
			t.Fatal("nil engine accepted")
		}
	}
	if err := registerMemberNativeRoutesWithSharedAssets(nil, nil); err == nil {
		t.Fatal("private helper accepted nil engine")
	}
}

func TestMemberSharedAssetsStandaloneUnchanged(t *testing.T) {
	s := &sharedAssetRegistrationService{}
	for _, family := range sharedAssetRegistrationFamilies(t, s) {
		t.Run(family.name+"/fresh", func(t *testing.T) {
			r := gin.New()
			if err := family.standalone(r); err != nil {
				t.Fatal(err)
			}
			if len(r.Routes()) != family.count+4 {
				t.Fatal("standalone route count changed")
			}
			sharedAssetRegistrationRequireOwners(t, r)
		})
		for _, owner := range sharedAssetRegistrationOwners() {
			t.Run(family.name+"/strict/"+owner.path, func(t *testing.T) {
				r := gin.New()
				r.Handle(owner.method, owner.path, owner.handler)
				sharedAssetRegistrationRejectUnchanged(t, r, family.standalone)
			})
		}
		t.Run(family.name+"/all-shared-strict", func(t *testing.T) {
			r := gin.New()
			sharedAssetRegistrationSeed(r)
			sharedAssetRegistrationRejectUnchanged(t, r, family.standalone)
		})
	}
	if s.calls != 0 {
		t.Fatal("registration invoked a service")
	}
}

func TestMemberSharedAssetsPrivateInvalidBatchAtomic(t *testing.T) {
	valid := nativeRoute{http.MethodGet, "/__shared-registration/new", sharedAssetRegistrationStub}
	cases := []struct {
		name   string
		routes []nativeRoute
	}{
		{"empty-method", []nativeRoute{{"", "/__shared-registration/invalid", sharedAssetRegistrationStub}}},
		{"lowercase-method", []nativeRoute{{"get", "/__shared-registration/invalid", sharedAssetRegistrationStub}}},
		{"method-space", []nativeRoute{{"GET ", "/__shared-registration/invalid", sharedAssetRegistrationStub}}},
		{"method-digit", []nativeRoute{{"G3T", "/__shared-registration/invalid", sharedAssetRegistrationStub}}},
		{"empty-path", []nativeRoute{{http.MethodGet, "", sharedAssetRegistrationStub}}},
		{"relative-path", []nativeRoute{{http.MethodGet, "relative", sharedAssetRegistrationStub}}},
		{"nil-handler", []nativeRoute{{http.MethodGet, "/__shared-registration/invalid", nil}}},
		{"duplicate-batch", []nativeRoute{valid}},
		{"invalid-wildcard", []nativeRoute{{http.MethodGet, "/__shared-registration/:one:two", sharedAssetRegistrationStub}}},
		{"normalized-conflict", []nativeRoute{{http.MethodGet, "/__shared-registration/a/../new", sharedAssetRegistrationStub}}},
		{"internal-wildcard", []nativeRoute{{http.MethodGet, "/__shared-registration/*file", sharedAssetRegistrationStub}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			sharedAssetRegistrationSeed(r)
			batch := append([]nativeRoute{valid}, tc.routes...)
			sharedAssetRegistrationRejectUnchanged(t, r, func(engine *gin.Engine) error {
				return registerMemberNativeRoutesWithSharedAssets(engine, batch)
			})
		})
	}
}

func TestMemberSharedAssetsPrivateCustomMethod(t *testing.T) {
	r := gin.New()
	sharedAssetRegistrationSeed(r)
	if err := registerMemberNativeRoutesWithSharedAssets(r, []nativeRoute{{"PROPFIND", "/__shared-registration/custom", sharedAssetRegistrationStub}}); err != nil {
		t.Fatal(err)
	}
	if len(r.Routes()) != 5 {
		t.Fatal("uppercase custom method was not registered")
	}
}
