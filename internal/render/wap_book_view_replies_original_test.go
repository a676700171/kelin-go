package render

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type wapReplyRenderOriginalInput struct {
	Mode                                                string
	Lang, Builder, Pre, SiteID, ClassID, ID, LPage, SID legacy.Text
	HTTPStart                                           legacy.Text `json:"http_start"`
	R, ReShow                                           legacy.Text
	Faces, Images                                       []legacy.Text
	BookNull                                            bool  `json:"book_null"`
	BuilderNull                                         bool  `json:"builder_null"`
	PreNull                                             bool  `json:"pre_null"`
	BookRe                                              int64 `json:"book_re"`
	K, Current, IsLock                                  int64
	Rows                                                []*wapReplyRenderOriginalRow
}

type wapReplyRenderOriginalRow struct {
	ID, UserID, Money, Reply, IsDown int64
	BookTop                          int64 `json:"book_top"`
	Nickname, Content                legacy.Text
	Ticks                            string
	Kind                             int32
}

func TestWAPBookViewRepliesOriginalASPX(t *testing.T) {
	compressed, err := os.ReadFile("testdata/csharp_wap_bbs_reply_render_v1.json.gz")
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
	hash := sha256.Sum256(raw)
	if hex.EncodeToString(hash[:]) != "1d80619aa411a95d8ef4d870ca937017139389be59b10054439a4c73fc7f691d" {
		t.Fatal("original ASPX reply evidence changed")
	}
	var receipt struct {
		Version      int
		TemplateHash string `json:"template_sha256"`
		CaseCount    int    `json:"case_count"`
		Cases        []struct {
			Name        string
			WML         bool
			Input       wapReplyRenderOriginalInput
			Exception   *string
			Body        legacy.Text `json:"body_utf16"`
			K           int64       `json:"final_k"`
			SameBuilder bool        `json:"same_builder"`
			SameBook    bool        `json:"same_book"`
			SameList    bool        `json:"same_list"`
		}
	}
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.Version != 1 || receipt.CaseCount != 40 || len(receipt.Cases) != 40 || receipt.TemplateHash != "C19AEB01176B5D65864411CC3B6B651AA98CFC704C36E646DF4382364BD39893" {
		t.Fatal("original reply template/count boundary changed")
	}
	for _, c := range receipt.Cases {
		t.Run(c.Name, func(t *testing.T) {
			in := c.Input
			s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState()}
			s.Lang, s.HTTPStart, s.SiteID, s.ClassID, s.ID, s.SID = in.Lang, in.HTTPStart, in.SiteID, in.ClassID, in.ID, in.SID
			s.R, s.ReplyShowInfo, s.LPage, s.K, s.CurrentPage = in.R, in.ReShow, in.LPage, in.K, in.Current
			s.Faces, s.FaceImages = in.Faces, in.Images
			if !in.BuilderNull {
				builder := append(legacy.Text{}, in.Builder...)
				s.HTML = &builder
			}
			if !in.PreNull {
				pre := append(legacy.Text{}, in.Pre...)
				s.PreNextTitle = &pre
			}
			if !in.BookNull {
				s.Book = &auth.WAPBBSModel{BookRe: in.BookRe, IsLock: in.IsLock}
			}
			var list *auth.WAPBBSReplyList
			if in.Mode != "null" {
				list = &auth.WAPBBSReplyList{}
				for _, original := range in.Rows {
					if original == nil {
						list.Rows = append(list.Rows, nil)
						continue
					}
					ticks, err := strconv.ParseInt(original.Ticks, 10, 64)
					if err != nil {
						t.Fatal(err)
					}
					list.Rows = append(list.Rows, &auth.WAPBBSReplyModel{ID: original.ID, UserID: original.UserID, Nickname: original.Nickname, Content: original.Content, BookTop: original.BookTop, MyGetMoney: original.Money, Reply: original.Reply, IsDown: original.IsDown, ReDate: legacy.CLRDateTimeValue{Ticks: ticks, Kind: original.Kind}})
				}
			}
			s.ReplyList = list
			builder, book := s.HTML, s.Book
			err := AppendWAPBookViewReplies(s, c.WML, WAPBookViewReplyRenderSteps{})
			var exception string
			if err != nil {
				var kind interface{ CLRType() string }
				if !errors.As(err, &kind) {
					t.Fatal("unexpected non-CLR rendering failure", err)
				}
				exception = kind.CLRType()
			}
			wantException := ""
			if c.Exception != nil {
				wantException = *c.Exception
			}
			var body legacy.Text
			if s.HTML != nil {
				body = *s.HTML
			}
			if exception != wantException || !reflect.DeepEqual(body, c.Body) || s.K != c.K || (s.HTML == builder) != c.SameBuilder || (s.Book == book) != c.SameBook || (s.ReplyList == list) != c.SameList {
				t.Fatalf("original fragment differs: exception=%q want=%q K=%d want=%d body_equal=%v", exception, wantException, s.K, c.K, reflect.DeepEqual(body, c.Body))
			}
		})
	}
}
