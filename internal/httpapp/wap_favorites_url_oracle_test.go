package httpapp

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

//go:embed testdata/favorites_url_clr.json
var favoritesURLOriginalCLR []byte

func favoritesURLOracleText(t *testing.T, hex *string) legacy.Text {
	t.Helper()
	if hex == nil {
		return nil
	}
	if len(*hex)%4 != 0 {
		t.Fatal("invalid UTF-16 oracle hex length", len(*hex))
	}
	text := make(legacy.Text, len(*hex)/4)
	for i := range text {
		unit, err := strconv.ParseUint((*hex)[i*4:i*4+4], 16, 16)
		if err != nil {
			t.Fatal("invalid UTF-16 oracle unit", i, err)
		}
		text[i] = uint16(unit)
	}
	return text
}

func TestWAPFavoritesURLOriginalCLR(t *testing.T) {
	const needleHex = "0068007400740070003A002F002F"
	if fmt.Sprintf("%X", sha256.Sum256(favoritesURLOriginalCLR)) != "EF298CDEEB9A9898171EDF446D1C03A33075B099AD6629B8FE1AF7E4C3542B97" {
		t.Fatal("original favorites URL oracle changed")
	}
	var oracle struct {
		Scope       string `json:"scope"`
		Framework   string `json:"framework"`
		Culture     string `json:"culture"`
		SortVersion int    `json:"sort_version"`
		SortID      string `json:"sort_id"`
		API         string `json:"api"`
		Needle      string `json:"needle"`
		Cases       []struct {
			Source    *string `json:"source"`
			Value     string  `json:"value"`
			Index     *int    `json:"index"`
			External  *bool   `json:"external"`
			Exception *string `json:"exception"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(favoritesURLOriginalCLR, &oracle); err != nil {
		t.Fatal(err)
	}
	if oracle.Scope != "First FavList.aspx exact String.IndexOf(String) fixed-needle capture; not SQL LIKE or full page execution" ||
		oracle.Framework != "4.0.30319.42000" || oracle.Culture != "zh-CN" || oracle.SortVersion != 393989 ||
		oracle.SortID != "0000003a-57ee-1e5c-00b4-d0000bb1e11e" || oracle.API != "System.String.IndexOf(System.String)" ||
		oracle.Needle != needleHex || len(oracle.Cases) != 163 {
		t.Fatal("original favorites URL oracle metadata differs")
	}
	seen := make(map[string]bool, len(oracle.Cases))
	nullSources, emptySources := 0, 0
	for i, c := range oracle.Cases {
		key := "null"
		if c.Source == nil {
			nullSources++
			if c.Exception == nil || *c.Exception != "System.NullReferenceException" || c.Index != nil || c.External != nil {
				t.Fatal("null receiver oracle shape differs", i)
			}
		} else {
			key = *c.Source
			if key == "" {
				emptySources++
			}
			if c.Exception != nil || c.Index == nil || c.External == nil || *c.External != (*c.Index >= 0) {
				t.Fatal("non-null receiver oracle shape differs", i)
			}
		}
		if c.Value != needleHex || seen[key] {
			t.Fatal("fixed needle or unique case identity differs", i)
		}
		seen[key] = true
	}
	if nullSources != 1 || emptySources != 1 {
		t.Fatal("null and empty oracle receivers not distinct", nullSources, emptySources)
	}
	path := os.Getenv("KELIN_TEST_NLS_TABLE")
	if path == "" {
		t.Skip("requires explicit original NLS table for favorites URL callback")
	}
	engine, err := clrculture.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	// Hooks capture the real renderer binding only, not original page execution.
	flow := LegacyFlow{Culture: engine, WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
	state := auth.NewWAPFavoritesListState(legacy.TextFromString("saved-instance"))
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "http://wap.site.test/bbs/FavList.aspx?siteid=1000", nil)
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	loads, renders := 0, 0
	var indexOf auth.WAPCultureIndexOf
	err = flow.loadFavoritesListHTTP(h, state, &wapFavoritesHTTPHooks[*auth.WAPFavoritesListState, auth.WAPFavoritesListPageSteps, render.WAPFavoritesListRenderSteps]{
		Load: func(current *auth.WAPFavoritesListState, _ auth.WAPHomepageSteps, _ auth.WAPFavoritesListPageSteps) error {
			loads++
			if current != state {
				t.Fatal("URL callback setup replaced original state")
			}
			return nil
		},
		Render: func(current *auth.WAPFavoritesListState, steps render.WAPFavoritesListRenderSteps) (bool, error) {
			renders++
			if current != state {
				t.Fatal("URL callback setup replaced render state")
			}
			indexOf = steps.IndexOf
			return false, nil
		},
	})
	if err != nil || loads != 1 || renders != 1 || indexOf == nil {
		t.Fatal("favorites URL callback binding unavailable", err, loads, renders)
	}
	for i, c := range oracle.Cases {
		t.Run(fmt.Sprintf("%03d", i), func(t *testing.T) {
			source := favoritesURLOracleText(t, c.Source)
			value := favoritesURLOracleText(t, &c.Value)
			index, err := indexOf(source, value)
			if c.Exception != nil {
				if source != nil || !errors.Is(err, legacy.ErrCLRNullString) {
					t.Fatal("original null receiver exception differs", index, err)
				}
				return
			}
			if err != nil || index != *c.Index || (index >= 0) != *c.External {
				t.Fatalf("original UTF-16 source=%s index=%d external=%t; got index=%d err=%v", *c.Source, *c.Index, *c.External, index, err)
			}
		})
	}
}
