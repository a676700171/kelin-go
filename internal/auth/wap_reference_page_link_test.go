package auth

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPReferenceGetPageLinkShowTOPBoundaryLinks(t *testing.T) {
	url := legacy.TextFromString("/list?key=raw")
	for _, version := range []string{"2", "3", "4"} {
		t.Run("ver="+version, func(t *testing.T) {
			for _, total := range []int64{0, 10} {
				got, err := WAPReferenceGetPageLinkShowTOP(legacy.TextFromString(version), legacy.Text{}, total, 10, 1, url)
				if err != nil || got.String() != "" {
					t.Fatalf("single-page top pager = %q, %v; want empty", got.String(), err)
				}
			}

			for _, page := range []int64{1, 3} {
				got, err := WAPReferenceGetPageLinkShowTOP(legacy.TextFromString(version), legacy.Text{}, 30, 10, page, url)
				if err != nil {
					t.Fatal(err)
				}
				value := got.String()
				if !strings.HasPrefix(value, `<div class="btBox"><div class="bt2">`) || !strings.HasSuffix(value, `</div></div>`) || strings.Count(value, `<a href=`) != 2 {
					t.Fatalf("boundary pager structure differs: %q", value)
				}
				for _, want := range []string{`&amp;page=` + strconv.FormatInt(page+1, 10), `&amp;page=` + strconv.FormatInt(page-1, 10)} {
					if !strings.Contains(value, want) {
						t.Errorf("boundary pager %q lacks %q", value, want)
					}
				}
			}
		})
	}

	got, err := WAPReferenceGetPageLinkShowTOP(legacy.TextFromString("1"), legacy.Text{}, 30, 10, 1, url)
	if err != nil {
		t.Fatal(err)
	}
	value := got.String()
	if strings.Contains(value, `class="btBox"`) || !strings.HasSuffix(value, `<br/>`) || strings.Count(value, `<a href=`) != 2 {
		t.Fatalf("ver=1 top pager structure differs: %q", value)
	}
}

func TestWAPReferencePageLinkFrameworkVectors(t *testing.T) {
	raw, err := os.ReadFile("testdata/reference_page_link_20261109.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		Version, Language, URL, Value, Error *string
		Total, Size, Page                    int64
		OK                                   bool
	}
	if err = json.Unmarshal(bytes.TrimPrefix(raw, []byte{239, 187, 191}), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2526 {
		t.Fatalf("missing vectors: %d", len(rows))
	}
	text := func(v *string) legacy.Text {
		if v == nil {
			return nil
		}
		return legacy.TextFromString(*v)
	}
	for i, row := range rows {
		value, err := WAPReferenceGetPageLink(text(row.Version), text(row.Language), row.Total, row.Size, row.Page, text(row.URL))
		if row.OK {
			if err != nil || value.String() != *row.Value {
				t.Fatalf("vector %d: got %q/%v; want %q", i, value.String(), err, *row.Value)
			}
			continue
		}
		kind := ""
		if errors.Is(err, legacy.ErrCLRNullString) {
			kind = "System.NullReferenceException"
		}
		if native, ok := err.(interface{ CLRType() string }); ok {
			kind = native.CLRType()
		}
		if row.Error == nil || kind != *row.Error {
			t.Fatalf("vector %d: got %v/%s; want %v", i, err, kind, row.Error)
		}
	}
}
