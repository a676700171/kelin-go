package httpapp

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func favoritesCapturedFormatError(t *testing.T) legacy.Text {
	t.Helper()
	data, err := os.ReadFile("../auth/testdata/favorites_exception_clr_20261110.json")
	if err != nil {
		t.Fatal(err)
	}
	var capture struct {
		Complete bool `json:"complete"`
		Cases    []struct {
			ID    string      `json:"id"`
			Error legacy.Text `json:"error_utf16"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(data, &capture); err != nil || !capture.Complete || len(capture.Cases) != 8 {
		t.Fatal("invalid original CLR fixture", err)
	}
	for _, c := range capture.Cases {
		if c.ID == "total_format" {
			return c.Error
		}
	}
	t.Fatal("missing total_format observation")
	return nil
}

// This composes the actual Go binder, page and renderer with controlled chrome
// and transport callbacks. It is not an original HTTP or native SQL capture.
func TestWAPFavoritesListExceptionBindingAndRender(t *testing.T) {
	want := favoritesCapturedFormatError(t)
	for _, mode := range []string{"html", "wml", "custom-web"} {
		t.Run(mode, func(t *testing.T) {
			x := legacy.TextFromString
			s := auth.NewWAPFavoritesListState(x("saved"))
			s.SiteID, s.UserID, s.ClassID, s.SID = x("1000"), x("42"), x("0"), x("")
			s.HTTPStart, s.Ver, s.Lang, s.Site = x("http://fixture.invalid/"), x("2"), x("1"), &struct{}{}
			if mode == "wml" {
				s.Ver = x("1")
			}
			h := favoritesBindingHTTP("key=x&getTotal=junk&page=1", "")
			logins := 0
			p := (LegacyFlow{}).bindFavoritesListPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPFavoritesListPageSteps{
				WAPMyFavoritesPageSteps: auth.WAPMyFavoritesPageSteps{
					IsLogin:    func(legacy.Text, legacy.Text) error { logins++; return nil },
					NewDetails: func(legacy.Text) (any, error) { return "saved-details", nil },
					ErrorToString: func(legacy.Text) (legacy.Text, error) {
						t.Fatal("FavList must not apply ErrorToString")
						return nil, nil
					},
				},
				SiteNumber: func(any, string) (int64, error) { return 10, nil },
				Count:      func(any, legacy.Text) (int32, error) { t.Fatal("supplied total must bypass SQL"); return 0, nil },
			})
			if err := auth.LoadWAPFavoritesListPage(s, p); err != nil || logins != 1 || !slices.Equal(s.ERROR, want) || s.Total != 0 || s.List != nil {
				t.Fatalf("default binder lost original catch: %v / %d / %q", err, logins, s.ERROR.String())
			}
			writes := []legacy.Text{}
			clears, ends, downs := 0, 0, 0
			r := render.WAPFavoritesListRenderSteps{
				WAPBookLockRenderSteps: render.WAPBookLockRenderSteps{
					Top:  func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return x("<top>"), nil },
					Down: func(*auth.WAPWMLContext) (legacy.Text, error) { downs++; return x("<down>"), nil },
					WEB: func(legacy.Text) (legacy.Text, error) {
						if mode == "custom-web" {
							return x("<custom>[view]</custom>"), nil
						}
						return x(""), nil
					},
					Convert: func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) { return v, nil },
					Write:   func(v legacy.Text) error { writes = append(writes, slices.Clone(v)); return nil },
					Clear:   func() error { clears++; writes = nil; return nil },
					End:     func() error { ends++; return nil },
				},
				URLEncode: favoritesURLEncode,
				GetVS:     func(*auth.WAPWMLContext) (legacy.Text, error) { return x(""), nil },
			}
			ended, err := render.RenderWAPFavoritesList(s, r)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "custom-web" {
				if !ended || clears != 1 || ends != 1 || downs != 0 || len(writes) != 1 || strings.Contains(writes[0].String(), want.String()) || !strings.HasPrefix(writes[0].String(), "<custom>") {
					t.Fatal("custom WEB must Clear/End without ERROR or footer", ended, clears, ends, downs, writes)
				}
			} else {
				if ended || clears != 0 || ends != 0 || downs != 1 || len(writes) != 6 || !slices.Equal(writes[3], want) || writes[4].String() != "<down>" || strings.Contains(writes[2].String(), want.String()) {
					t.Fatal("ERROR must be a separate raw write after body and before footer", ended, clears, ends, downs, writes)
				}
			}
		})
	}
}

func TestWAPFavoritesListExceptionBindingScope(t *testing.T) {
	x := legacy.TextFromString
	s := auth.NewWAPFavoritesListState(x("saved"))
	s.SiteID, s.UserID, s.FavoriteTypeID = x("1000"), x("42"), x("0")
	h := favoritesBindingHTTP("key=x", "")
	f, base := LegacyFlow{}, auth.WAPHomepageSteps{}
	var caught error
	p := f.bindFavoritesListPage(context.Background(), s, h, base, auth.WAPFavoritesListPageSteps{
		WAPMyFavoritesPageSteps: auth.WAPMyFavoritesPageSteps{
			ExceptionText: func(err error) (legacy.Text, error) { caught = err; return x("caller override"), nil },
		},
	})
	if err := auth.ShowWAPFavoritesList(s, p); err != nil || !errors.Is(caught, legacy.ErrCLRNullString) || s.ERROR.String() != "caller override" {
		t.Fatal("supplied formatter or wrapped cause was lost", err, caught, s.ERROR)
	}
	formatters := map[string]func(error) (legacy.Text, error){
		"myfav":     f.bindMyFavoritesPage(context.Background(), s.WAPMyFavoritesState, h, base, auth.WAPMyFavoritesPageSteps{}).ExceptionText,
		"add":       f.bindFavoritesAddPage(context.Background(), auth.NewWAPFavoritesAddState(x("")), h, base, auth.WAPFavoritesAddPageSteps{}).ExceptionText,
		"change":    f.bindFavoritesChangePage(context.Background(), auth.NewWAPFavoritesChangeState(x("")), h, base, auth.WAPFavoritesChangePageSteps{}).ExceptionText,
		"delete":    f.bindFavoritesDeletePage(context.Background(), auth.NewWAPFavoritesDeleteState(x("")), h, base, auth.WAPFavoritesDeletePageSteps{}).ExceptionText,
		"admin":     f.bindFavoritesAdminPage(context.Background(), auth.NewWAPFavoritesAdminState(x("")), h, base, auth.WAPFavoritesAdminPageSteps{}).ExceptionText,
		"admin-mod": f.bindFavoritesAdminModPage(context.Background(), auth.NewWAPFavoritesAdminModState(x("")), h, base, auth.WAPFavoritesAdminModPageSteps{}).ExceptionText,
	}
	for name, format := range formatters {
		t.Run(name, func(t *testing.T) {
			if text, err := format(caught); text != nil || !errors.Is(err, auth.ErrWAPFavoritesPending) || !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatal("another favorites page adopted FavList stack", text, err)
			}
		})
	}
}
