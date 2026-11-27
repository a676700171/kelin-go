package auth

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type viewAttachmentRowInput struct {
	ID, Click                       int64
	Title, Ext, Size, File, Content *string
}
type viewAttachmentInput struct {
	viewChargeOriginalInput
	Attachments      []*viewAttachmentRowInput
	SavePath, PageID legacy.Text
}
type viewAttachmentCase struct {
	Name  string
	Input viewAttachmentInput
	Error struct {
		Cause    string `json:"cause_exception"`
		Terminal string `json:"terminal_stage"`
	}
	Events []viewChargeOriginalEvent
	State  viewChargeOriginalState
}

func readViewAttachmentOriginal(t *testing.T) []viewAttachmentCase {
	t.Helper()
	file, err := os.Open("testdata/csharp_wap_bbs_view_attachment_v1.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	gz, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer gz.Close()
	raw, err := io.ReadAll(gz)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if fmt.Sprintf("%X", sum) != "E7866211D9207295C4144DE50B860200301CC3320D628F66E4A18FD1736D81EC" {
		t.Fatal("independent attachment receipt changed")
	}
	var receipt struct {
		Cases []viewAttachmentCase
		Audit viewChargeOriginalAudit
	}
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	if len(receipt.Cases) != 43 || receipt.Audit.Entry != 0x2559 || receipt.Audit.Writes != 1 || receipt.Audit.Stores[0].Offset != 0x3ebc {
		t.Fatal("original attachment frame identity")
	}
	return receipt.Cases
}

func TestWAPBookViewAttachmentOriginalFrames(t *testing.T) {
	culture := testRuntimeWAPCulture(t)
	for _, c := range readViewAttachmentOriginal(t) {
		t.Run(c.Name, func(t *testing.T) {
			s, main := viewChargeGatePrepare(t, c.Input.viewChargeOriginalInput)
			s.ID = c.Input.PageID
			s.Site.(*WAPUserModel).SaveUpFilesPath = c.Input.SavePath
			viewPreludeEqual(t, viewChargeGateSnapshot(t, s, c.State, main), c.Events[0].State, "original prepared attachment frame")
			var seen []viewChargeOriginalEvent
			failures := 0
			emit := func(stage string, details any) error {
				seen = append(seen, viewChargeOriginalEvent{Stage: stage, Details: viewPreludeJSON(t, details), State: viewChargeGateSnapshot(t, s, c.State, main)})
				if stage == c.Input.Failure.String() {
					failures++
					if failures == c.Input.FailureOrdinal {
						return &viewChargeGateProbeError{Stage: stage}
					}
				}
				return nil
			}
			p := WAPBookViewChargeSteps{
				Observe: func(e *WAPBookViewEvent) error {
					if e.Stage == "attachment-constructor" {
						return emit(e.Stage, map[string]any{"instance": e.Args[0]})
					}
					if e.Stage == "attachment-list" {
						return emit(e.Stage, map[string]any{"owner_same": true, "where": e.Args[1]})
					}
					stage, details, keep := viewChargeGateOperation(t, e, false)
					if keep {
						return emit(stage, details)
					}
					return nil
				},
				AfterOperation: func(e *WAPBookViewEvent) error {
					if e.Stage == "attachment-constructor" {
						return emit(e.Stage+"-completed", map[string]any{"same": true})
					}
					if e.Stage == "attachment-list" {
						return emit(e.Stage+"-completed", map[string]any{"count": len(c.Input.Attachments)})
					}
					stage, details, keep := viewChargeGateOperation(t, e, true)
					if keep {
						return emit(stage, details)
					}
					return nil
				},
				AfterStore: func(_ *WAPBookViewState, name string, value any, offset int) error {
					return emit("store", map[string]any{"name": name, "original_offset": offset, "value": viewChargeGateValue(t, value)})
				},
			}
			owner := &struct{}{}
			var list *WAPAttachmentList
			asText := func(value *string) legacy.Text {
				if value == nil {
					return nil
				}
				return legacy.TextFromString(*value)
			}
			if c.Input.Attachments != nil {
				list = &WAPAttachmentList{Rows: []*WAPAttachmentModel{}}
				for _, row := range c.Input.Attachments {
					if row == nil {
						list.Rows = append(list.Rows, nil)
						continue
					}
					list.Rows = append(list.Rows, &WAPAttachmentModel{ID: row.ID, BookClick: row.Click, BookTitle: asText(row.Title), BookExt: asText(row.Ext), BookSize: asText(row.Size), BookFile: asText(row.File), BookContent: asText(row.Content)})
				}
			}
			lower := func(value legacy.Text) (legacy.Text, error) { return legacy.CLRLowerZhCN(value) }
			index := culture.IndexOf
			p.IndexOf = index
			continuation := func(*WAPBookViewState, any, any) error {
				if err := emit("attachment-common-terminal", map[string]any{"original_offset": 0x2e41}); err != nil {
					return err
				}
				return &viewChargeGateProbeError{Stage: "attachment-common", Terminal: true}
			}
			ap := WAPBookViewAttachmentSteps{Intrinsics: p, Lower: lower, Construct: func(legacy.Text) (any, error) { return owner, nil }, GetList: func(any, legacy.Text) (*WAPAttachmentList, error) { return list, nil }, Continue: continuation}
			err := func() (err error) {
				defer func() {
					if value := recover(); value != nil {
						if failure, ok := value.(wapBookViewFailure); ok {
							err = failure.err
						} else {
							panic(value)
						}
					}
				}()
				r := wapBookViewChargeRun{s: s, p: p}
				if r.bookNumber("isdown") > 0 {
					return LoadWAPBookViewAttachment(s, s.User, nil, ap)
				}
				return continuation(s, s.User, nil)
			}()
			var probe *viewChargeGateProbeError
			typ := viewContentErrorType(err)
			if errors.As(err, &probe) {
				if probe.Terminal {
					typ = "LegacyWapBBSViewAttachmentOracle+Terminal"
				} else {
					typ = "System.InvalidOperationException"
				}
			}
			if typ != c.Error.Cause {
				t.Fatalf("exception %v [%s], original %s", err, typ, c.Error.Cause)
			}
			expected := c.Events[:len(c.Events)-1]
			if len(seen) != len(expected) {
				t.Fatalf("event count %d, original %d", len(seen), len(expected))
			}
			for i, event := range seen {
				if event.Stage != expected[i].Stage {
					t.Fatalf("event %d stage %s, original %s", i, event.Stage, expected[i].Stage)
				}
				viewPreludeEqual(t, event.State, expected[i].State, "attachment callback/partial state "+strconv.Itoa(i))
				if event.Stage != "attachment-list-completed" {
					viewPreludeEqual(t, event.Details, expected[i].Details, "attachment operation "+strconv.Itoa(i))
				}
			}
			viewPreludeEqual(t, viewChargeGateSnapshot(t, s, c.State, main), c.State, "attachment final state")
		})
	}
}

func TestWAPBookViewAttachmentURLCallbackOrder(t *testing.T) {
	input := viewChargeOriginalInput{IsDown: "1", ViewType: "0", ViewMoney: "0", Money: "0", Expr: "0", RMB: legacy.TextFromString("0"), Pub: legacy.TextFromString("0"), Content: legacy.TextFromString("body"), Cap: legacy.TextFromString("1000")}
	s, _ := viewChargeGatePrepare(t, input)
	s.Site.(*WAPUserModel).SaveUpFilesPath = legacy.TextFromString("P")
	row := &WAPAttachmentModel{ID: 7, BookTitle: legacy.TextFromString("before"), BookExt: legacy.TextFromString(".zip"), BookFile: legacy.TextFromString("old.bin")}
	var encoded legacy.Text
	p := WAPBookViewAttachmentSteps{
		Construct: func(legacy.Text) (any, error) { return &struct{}{}, nil },
		GetList: func(any, legacy.Text) (*WAPAttachmentList, error) {
			return &WAPAttachmentList{Rows: []*WAPAttachmentModel{row}}, nil
		},
		Lower: legacy.CLRLowerZhCN,
		Intrinsics: WAPBookViewChargeSteps{IndexOf: func(legacy.Text, legacy.Text) (int, error) { return -1, nil }, URLEncode: func(value legacy.Text) (legacy.Text, error) {
			encoded = value
			s.HTTPStart = legacy.TextFromString("/changed/")
			s.SID = legacy.TextFromString("new-sid")
			row.BookExt = legacy.TextFromString(".rar")
			return legacy.TextFromString("ENC"), nil
		}},
		Continue: func(*WAPBookViewState, any, any) error { return nil },
	}
	if err := LoadWAPBookViewAttachment(s, nil, nil, p); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(encoded, legacy.TextFromString("before")) || !strings.Contains(s.Content.String(), "/fixture/bbs/download.aspx") || !strings.Contains(s.Content.String(), "sid=fixture-sid") || !strings.Contains(s.Content.String(), "n=ENC..rar") {
		t.Fatal("URL callback evaluated prefix/suffix out of CLR order", s.Content.String())
	}
}
