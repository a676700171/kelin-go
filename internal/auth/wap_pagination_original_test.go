package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type wapPaginationOriginalError struct {
	Exception *string  `json:"exception"`
	Chain     []string `json:"chain"`
}

type wapPaginationOriginalCase struct {
	Version      legacy.Text                `json:"ver"`
	Language     legacy.Text                `json:"lang"`
	Total        string                     `json:"total"`
	Size         string                     `json:"size"`
	Page         string                     `json:"page"`
	URL          legacy.Text                `json:"url"`
	Current      *string                    `json:"current"`
	CurrentError wapPaginationOriginalError `json:"current_error"`
	Top          legacy.Text                `json:"top"`
	TopError     wapPaginationOriginalError `json:"top_error"`
	Link         legacy.Text                `json:"link"`
	LinkError    wapPaginationOriginalError `json:"link_error"`
}

func wapPaginationErrorSnapshot(err error) wapPaginationOriginalError {
	result := wapPaginationOriginalError{Chain: []string{}}
	for current := err; current != nil; current = errors.Unwrap(current) {
		name := fmt.Sprintf("unmapped:%T", current)
		if current == legacy.ErrCLRNullString {
			name = "System.NullReferenceException"
		} else if clr, ok := current.(interface{ CLRType() string }); ok {
			name = clr.CLRType()
		}
		if result.Exception == nil {
			result.Exception = &name
		}
		result.Chain = append(result.Chain, name)
	}
	return result
}

func TestWAPPaginationOriginalRetainedIL(t *testing.T) {
	data, err := os.ReadFile("testdata/csharp_wap_pagination.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Version      int                         `json:"version"`
		SourceSHA256 string                      `json:"source_sha256"`
		Cases        []wapPaginationOriginalCase `json:"cases"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Version != 1 || fixture.SourceSHA256 != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || len(fixture.Cases) != 3844 {
		t.Fatal("pagination original fixture identity/coverage differs")
	}
	for index, want := range fixture.Cases {
		t.Run(strconv.Itoa(index), func(t *testing.T) {
			parse := func(text string) int64 {
				value, err := strconv.ParseInt(text, 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				return value
			}
			total, size, page := parse(want.Total), parse(want.Size), parse(want.Page)
			current, currentErr := WAPCheckCurrentPage(total, size, page)
			top, topErr := WAPGetPageLinkShowTOP(want.Version, want.Language, total, size, page, want.URL)
			link, linkErr := WAPGetPageLink(want.Version, want.Language, total, size, page, want.URL)
			got := want
			got.Current = nil
			if currentErr == nil {
				text := strconv.FormatInt(current, 10)
				got.Current = &text
			}
			got.CurrentError = wapPaginationErrorSnapshot(currentErr)
			got.Top, got.TopError = top, wapPaginationErrorSnapshot(topErr)
			got.Link, got.LinkError = link, wapPaginationErrorSnapshot(linkErr)
			if !reflect.DeepEqual(got, want) {
				g, _ := json.Marshal(got)
				w, _ := json.Marshal(want)
				t.Errorf("pagination original full UTF16/errors mismatch\ngot: %s\nwant: %s", g, w)
			}
		})
	}
}
