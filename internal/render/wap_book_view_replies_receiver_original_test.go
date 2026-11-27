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
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type replyReceiverEvent struct {
	Stage                   string
	Argument, Before, After legacy.Text
}

type replyReceiverProbeError struct{ Kind string }

func (e *replyReceiverProbeError) Error() string   { return e.Kind }
func (e *replyReceiverProbeError) CLRType() string { return e.Kind }

func TestWAPBookViewRepliesOriginalAppendReceiverBeforeCallback(t *testing.T) {
	compressed, err := os.ReadFile("testdata/csharp_wap_bbs_reply_receiver_v1.json.gz")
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
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "F125CDDE15230C847D011EEC10263FFF0C94FFCC5B09049E0575914536D48EF0" {
		t.Fatal("original receiver evidence changed")
	}
	var fixture struct {
		Version  int
		Template string `json:"template_sha256"`
		Count    int    `json:"case_count"`
		Shape    struct {
			Verbatim   bool `json:"verbatim_source"`
			WMLStart   int  `json:"wml_start_line"`
			WMLEnd     int  `json:"wml_end_line"`
			HTMLStart  int  `json:"html_start_line"`
			HTMLEnd    int  `json:"html_end_line"`
			Boundaries []json.RawMessage
		}
		Cases []struct {
			Name, Mode         string
			WML                bool
			Exception          *string
			Original           legacy.Text `json:"original_utf16"`
			Replacement        legacy.Text `json:"replacement_utf16"`
			Current            legacy.Text `json:"current_utf16"`
			Events             []replyReceiverEvent
			K                  int64 `json:"final_k"`
			CurrentOriginal    bool  `json:"current_is_original"`
			CurrentReplacement bool  `json:"current_is_replacement"`
			SameBook           bool  `json:"same_book"`
			SameList           bool  `json:"same_list"`
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Version != 1 || fixture.Count != 22 || len(fixture.Cases) != 22 || fixture.Template != "C19AEB01176B5D65864411CC3B6B651AA98CFC704C36E646DF4382364BD39893" || !fixture.Shape.Verbatim || fixture.Shape.WMLStart != 177 || fixture.Shape.WMLEnd != 269 || fixture.Shape.HTMLStart != 494 || fixture.Shape.HTMLEnd != 583 || len(fixture.Shape.Boundaries) != 4 {
		t.Fatal("original reply receiver source/callback boundary changed")
	}
	for _, c := range fixture.Cases {
		t.Run(c.Name, func(t *testing.T) {
			txt := legacy.TextFromString
			s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState()}
			original, pre := txt("original:"), txt("NAV")
			s.HTML, s.PreNextTitle = &original, &pre
			s.SiteID, s.ClassID, s.ID, s.LPage, s.SID, s.HTTPStart, s.R, s.ReplyShowInfo, s.Lang = txt("1000"), txt("42"), txt("101"), txt("2"), txt("SID"), txt("/root/"), txt("321"), txt("REPLY"), txt("0")
			s.CurrentPage = 3
			book := &auth.WAPBBSModel{BookRe: 3}
			if strings.HasPrefix(c.Mode, "date-") {
				book.IsLock = 1
			}
			s.Book = book
			list := &auth.WAPBBSReplyList{Rows: []*auth.WAPBBSReplyModel{{ID: 101, UserID: 42, Nickname: txt("NICK"), Content: txt("RAW"), ReDate: legacy.CLRDateTimeValue{Ticks: 638448479990000000}}}}
			s.ReplyList = list
			var replacement *legacy.Text
			events := []replyReceiverEvent{}
			var callbackFailure error
			call := func(stage string, argument legacy.Text) (legacy.Text, error) {
				before := s.HTML
				target := strings.HasPrefix(c.Mode, stage+"-")
				if target && (strings.HasSuffix(c.Mode, "-replace") || strings.HasSuffix(c.Mode, "-fail")) {
					value := txt("replacement:")
					replacement = &value
					s.HTML = replacement
				}
				if target && c.Mode == stage+"-null" {
					s.HTML = nil
				}
				if target && strings.HasSuffix(c.Mode, "-append") {
					*before = append(*before, txt("|callback|")...)
				}
				var old, current legacy.Text
				if before != nil {
					old = append(legacy.Text{}, (*before)...)
				}
				if s.HTML != nil {
					current = append(legacy.Text{}, (*s.HTML)...)
				}
				events = append(events, replyReceiverEvent{Stage: stage, Argument: argument, Before: old, After: current})
				if target && strings.HasSuffix(c.Mode, "-fail") {
					callbackFailure = &replyReceiverProbeError{"System.InvalidOperationException"}
					return nil, callbackFailure
				}
				if target && strings.HasSuffix(c.Mode, "-result-null") {
					return nil, nil
				}
				if stage == "lang" {
					return txt("<LANG>"), nil
				}
				return txt("<DATE>"), nil
			}
			p := WAPBookViewReplyRenderSteps{
				GetLang: func(value legacy.Text) (legacy.Text, error) { return call("lang", value) },
				FormatDate: func(value legacy.CLRDateTimeValue) (legacy.Text, error) {
					if value.Ticks != 638448479990000000 || value.Kind != 0 {
						t.Fatal("original boxed date changed")
					}
					return call("date", txt("{0:MM-dd HH:mm}"))
				},
			}
			err := AppendWAPBookViewReplies(s, c.WML, p)
			var gotType, wantType string
			if err != nil {
				var clr interface{ CLRType() string }
				if !errors.As(err, &clr) {
					t.Fatal("unexpected non-CLR receiver error", err)
				}
				gotType = clr.CLRType()
			}
			if c.Exception != nil {
				wantType = *c.Exception
			}
			var current, replaced legacy.Text
			if s.HTML != nil {
				current = *s.HTML
			}
			if replacement != nil {
				replaced = *replacement
			}
			if gotType != wantType || !reflect.DeepEqual(original, c.Original) || !reflect.DeepEqual(replaced, c.Replacement) || !reflect.DeepEqual(current, c.Current) || !reflect.DeepEqual(events, c.Events) || s.K != c.K || (s.HTML == &original) != c.CurrentOriginal || (replacement != nil && s.HTML == replacement) != c.CurrentReplacement || (s.Book == book) != c.SameBook || (s.ReplyList == list) != c.SameList {
				t.Fatalf("original Append receiver differs: type=%s want=%s old=%v replacement=%v current=%v events=%v K=%d want=%d", gotType, wantType, reflect.DeepEqual(original, c.Original), reflect.DeepEqual(replaced, c.Replacement), reflect.DeepEqual(current, c.Current), reflect.DeepEqual(events, c.Events), s.K, c.K)
			}
			if callbackFailure != nil && err != callbackFailure {
				t.Fatal("callback error identity replaced")
			}
		})
	}
}
