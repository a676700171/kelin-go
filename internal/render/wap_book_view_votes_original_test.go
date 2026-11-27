package render

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPBookViewVotesOriginalFourASPXBlocks(t *testing.T) {
	compressed, err := os.ReadFile("testdata/csharp_wap_bbs_votes_render_v1.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	z, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "DD944B15FEBC1C4352A791B6161B19CCC0C599B50E74670D93AF27C52E8E4A21" {
		t.Fatal("original four-block vote evidence changed")
	}
	var fixture struct {
		Version  int
		Template string `json:"template_sha256"`
		Count    int    `json:"case_count"`
		Shape    struct {
			Verbatim bool `json:"verbatim_source"`
			Slices   []struct {
				Start, End int
				WML        bool
			}
		}
		Cases []struct {
			Name  string
			Block int
			WML   bool
			Input struct {
				Mode                                     string
				Builder, SiteID, ClassID, ID, LPage, SID legacy.Text
				HTTPStart                                legacy.Text `json:"http_start"`
				BookNull                                 bool        `json:"book_null"`
				BuilderNull                              bool        `json:"builder_null"`
				IsVote, Current                          int64
				Rows                                     []*struct {
					VID, Click int64
					Title      legacy.Text
				}
			}
			Exception   *string
			Body        legacy.Text `json:"body_utf16"`
			SameBuilder bool        `json:"same_builder"`
			SameBook    bool        `json:"same_book"`
			SameList    bool        `json:"same_list"`
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Version != 1 || fixture.Count != 48 || len(fixture.Cases) != 48 || !fixture.Shape.Verbatim || len(fixture.Shape.Slices) != 4 || fixture.Template != "C19AEB01176B5D65864411CC3B6B651AA98CFC704C36E646DF4382364BD39893" {
		t.Fatal("vote ASPX boundary changed")
	}
	starts, ends := []int{77, 138, 368, 452}, []int{87, 148, 380, 464}
	for i, slice := range fixture.Shape.Slices {
		if slice.Start != starts[i] || slice.End != ends[i] || slice.WML != (i < 2) {
			t.Fatal("vote source slice changed")
		}
	}
	for _, c := range fixture.Cases {
		t.Run(c.Name, func(t *testing.T) {
			in := c.Input
			s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState()}
			s.SiteID, s.ClassID, s.ID, s.LPage, s.SID, s.HTTPStart, s.CurrentPage = in.SiteID, in.ClassID, in.ID, in.LPage, in.SID, in.HTTPStart, in.Current
			if !in.BookNull {
				s.Book = &auth.WAPBBSModel{IsVote: in.IsVote}
			}
			if !in.BuilderNull {
				builder := append(legacy.Text{}, in.Builder...)
				s.HTML = &builder
			}
			var list *auth.WAPBBSVoteList
			if in.Mode != "null" {
				list = &auth.WAPBBSVoteList{}
				for _, row := range in.Rows {
					if row == nil {
						list.Rows = append(list.Rows, nil)
					} else {
						list.Rows = append(list.Rows, &auth.WAPBBSVoteModel{VID: row.VID, VoteClick: row.Click, VoteTitle: row.Title})
					}
				}
			}
			s.VoteList = list
			builder, book := s.HTML, s.Book
			err := AppendWAPBookViewVotes(s, c.WML)
			var gotType, wantType string
			if err != nil {
				var clr interface{ CLRType() string }
				if !errors.As(err, &clr) {
					t.Fatal("non-CLR vote render failure", err)
				}
				gotType = clr.CLRType()
			}
			if c.Exception != nil {
				wantType = *c.Exception
			}
			var body legacy.Text
			if s.HTML != nil {
				body = *s.HTML
			}
			if gotType != wantType || !reflect.DeepEqual(body, c.Body) || (builder == s.HTML) != c.SameBuilder || (book == s.Book) != c.SameBook || (s.VoteList == list) != c.SameList {
				t.Fatalf("original vote block %d differs: type=%s want=%s body_equal=%v", c.Block, gotType, wantType, reflect.DeepEqual(body, c.Body))
			}
		})
	}
}
