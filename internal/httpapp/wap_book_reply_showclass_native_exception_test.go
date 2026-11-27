package httpapp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type bookReplyShowClassNativeCase struct {
	Name   string      `json:"name"`
	Type   string      `json:"clr_type"`
	Offset int         `json:"operation_offset"`
	Raw    legacy.Text `json:"raw_utf16"`
	Error  legacy.Text `json:"error_utf16"`
	Copies []struct {
		PID   int         `json:"process_id"`
		Raw   legacy.Text `json:"raw_utf16"`
		Error legacy.Text `json:"error_utf16"`
	} `json:"captures"`
}

func readBookReplyShowClassNativeCases(t *testing.T) []bookReplyShowClassNativeCase {
	t.Helper()
	data, err := os.ReadFile("testdata/csharp_wap_book_reply_showclass_native_exception_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	if strings.ToUpper(hex.EncodeToString(sum[:])) != bookReplyShowClassNativeFixtureSHA256 {
		t.Fatal("frozen unchanged-native fixture hash differs")
	}
	var fixture struct {
		Version int `json:"version"`
		Source  struct {
			Hash  string `json:"sha256"`
			Count int    `json:"capture_count"`
		} `json:"source_receipt"`
		Cases []bookReplyShowClassNativeCase `json:"cases"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Version != 1 || fixture.Source.Hash != "260A40C0422AFB121218A8FF7BDAEEF633415AC468EE1FD77F1BADD12DC3BDEB" || fixture.Source.Count != 8 || len(fixture.Cases) != 4 {
		t.Fatal("approved native source/capture accounting differs")
	}
	pids := make(map[int]bool)
	for _, item := range fixture.Cases {
		if len(item.Copies) != 2 {
			t.Fatal("missing two fresh native copies", item.Name)
		}
		for _, copy := range item.Copies {
			if copy.PID == 0 || pids[copy.PID] || !slices.Equal(copy.Raw, item.Raw) || !slices.Equal(copy.Error, item.Error) {
				t.Fatal("native process/raw/error evidence differs", item.Name)
			}
			pids[copy.PID] = true
		}
	}
	return fixture.Cases
}

func TestWAPBookReplyShowClassNativeExceptionCapturedFrames(t *testing.T) {
	for _, item := range readBookReplyShowClassNativeCases(t) {
		t.Run(item.Name, func(t *testing.T) {
			s := newBookReplyShowClassBindingFrame(t)
			s.Site = &auth.WAPUserModel{MaxPerPageDefault: 10}
			s.Book.BookRe, s.Total, s.Index = 3, 99, 7
			s.INFO, s.LinkURL = legacy.TextFromString("initial:INFO"), legacy.TextFromString("initial:linkURL")
			reads, newReplies, observedOffset := 0, 0, 0
			value := "junk"
			switch item.Name {
			case "native-showclass-null-class":
				s.Class = nil
			case "native-showclass-null-site":
				s.Site = nil
			case "native-showclass-page-overflow":
				value = "2147483648"
			}
			p := bindBookReplyShowClassNativeException(auth.WAPBookReplyShowClassSteps{
				RequestValue: func(key legacy.Text) (legacy.Text, error) {
					reads++
					if key.String() != "page" {
						t.Fatal("different request key")
					}
					return legacy.TextFromString(value), nil
				},
				NewReply: func(legacy.Text) (any, error) { newReplies++; return &struct{}{}, nil },
				GetListVo: func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*auth.WAPBBSReplyList, error) {
					t.Fatal("failure reached a query")
					return nil, nil
				},
				ErrorToString: func(raw legacy.Text) (legacy.Text, error) {
					if !slices.Equal(raw, item.Raw) {
						t.Fatal("ShowClass raw differs from unchanged-native UTF16", raw.String())
					}
					return auth.ErrorToWAPString(raw, func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("1"), nil })
				},
				Observe: func(event *auth.WAPBookReplyEvent) error {
					if event.Offset == item.Offset && (event.Stage == "model-getter" || event.Stage == "parse") {
						observedOffset = event.Offset
					}
					return nil
				},
			})
			if err := auth.LoadWAPBookReplyShowClass(s, p); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(s.ERROR, item.Error) || observedOffset != item.Offset || s.CurrentPage != 1 || s.Index != 7 || s.LinkURL.String() != "initial:linkURL" || s.INFO.String() != "initial:INFO" {
				t.Fatal("native failure frame/error state changed")
			}
			if strings.Contains(item.Name, "null-") {
				if reads != 0 || newReplies != 0 || s.Total != 99 {
					t.Fatal("null getter passed NewReply boundary")
				}
			} else if reads != 2 || newReplies != 1 || s.Total != 3 {
				t.Fatal("native two-request/BLL/book ordering changed", reads, newReplies, s.Total)
			}
		})
	}
}

func TestWAPBookReplyShowClassNativeExceptionRejectsUnknownFrames(t *testing.T) {
	valid := auth.WAPBookReplyEvent{Stage: "parse", Name: "Int32", Offset: 0x05a5, Args: []any{legacy.TextFromString("junk")}}
	cases := []auth.WAPBookReplyEvent{
		{Stage: "parse", Name: "Int32", Offset: 0x05a5, Args: []any{legacy.TextFromString("other")}},
		{Stage: "parse", Name: "Int32", Offset: 0x05a5, Args: []any{legacy.TextFromString("9223372036854775808")}},
		{Stage: "parse", Name: "Int32", Offset: 0x05a5, Args: []any{"junk"}},
		{Stage: "parse", Name: "Int64", Offset: 0x05a5, Args: valid.Args},
		{Stage: "parse", Name: "Int32", Offset: 0x073f, Args: valid.Args},
		{Stage: "parse-completed", Name: "Int32", Offset: 0x05a5, Args: valid.Args},
		{Stage: "model-getter", Name: "ismodel", Offset: 0x0140, Args: []any{"class", &auth.WAPClassModel{}}},
		{Stage: "model-getter", Name: "ismodel", Offset: 0x0140, Args: []any{"class", nil}},
		{Stage: "model-getter", Name: "ismodel", Offset: 0x026f, Args: []any{"class", (*auth.WAPClassModel)(nil)}},
		{Stage: "model-getter", Name: "smallimg", Offset: 0x0140, Args: []any{"class", (*auth.WAPClassModel)(nil)}},
		{Stage: "model-getter", Name: "MaxPerPage_Default", Offset: 0x09c3, Args: []any{"site", &auth.WAPUserModel{}}},
		{Stage: "model-getter", Name: "MaxPerPage_Default", Offset: 0x09c3, Args: []any{"site", (*auth.WAPClassModel)(nil)}},
		{Stage: "model-getter", Name: "MaxPerPage_Default", Offset: 0x09c3, Args: []any{"book", nil}},
		{Stage: "model-getter", Name: "MaxPerPage_Default", Offset: 0x09c3},
	}
	for _, event := range cases {
		p := bindBookReplyShowClassNativeException(auth.WAPBookReplyShowClassSteps{})
		if err := p.Observe(&event); err != nil {
			t.Fatal(err)
		}
		if _, err := p.ExceptionString(legacy.ErrCLRFormat); !errors.Is(err, auth.ErrWAPBookReplyPending) {
			t.Fatal("unknown operation acquired a native stack", event, err)
		}
		if _, err := p.ExceptionString(legacy.ErrCLRNullString); !errors.Is(err, auth.ErrWAPBookReplyPending) {
			t.Fatal("unknown getter acquired a native stack", event, err)
		}
	}
	p := bindBookReplyShowClassNativeException(auth.WAPBookReplyShowClassSteps{ParseInt32: func(legacy.Text) (int32, error) { return 0, legacy.ErrCLRFormat }})
	if err := p.Observe(&valid); err != nil {
		t.Fatal(err)
	}
	if _, err := p.ExceptionString(legacy.ErrCLRFormat); !errors.Is(err, auth.ErrWAPBookReplyPending) {
		t.Fatal("override parser acquired a native CLR stack", err)
	}
}

func TestWAPBookReplyShowClassNativeExceptionObserverFailureAndState(t *testing.T) {
	pre := auth.WAPBookReplyEvent{Stage: "parse", Name: "Int32", Offset: 0x05a5, Args: []any{legacy.TextFromString("junk")}}
	completed := pre
	completed.Stage = "parse-completed"
	caught := auth.WAPBookReplyEvent{Stage: "outer-catch", Offset: 0x0a77}
	for _, stage := range []string{"parse", "parse-completed", "outer-catch"} {
		t.Run(stage, func(t *testing.T) {
			p := bindBookReplyShowClassNativeException(auth.WAPBookReplyShowClassSteps{Observe: func(event *auth.WAPBookReplyEvent) error {
				if event.Stage == stage {
					return legacy.ErrCLRFormat
				}
				return nil
			}})
			_ = p.Observe(&pre)
			if stage == "parse-completed" {
				_ = p.Observe(&completed)
			}
			_ = p.Observe(&caught)
			if _, err := p.ExceptionString(legacy.ErrCLRFormat); !errors.Is(err, auth.ErrWAPBookReplyPending) {
				t.Fatal("observer failure forged a native stack", err)
			}
		})
	}
	p := bindBookReplyShowClassNativeException(auth.WAPBookReplyShowClassSteps{})
	_ = p.Observe(&pre)
	_ = p.Observe(&caught)
	if _, err := p.ExceptionString(errors.Join(legacy.ErrCLRFormat, errors.New("different cause"))); !errors.Is(err, auth.ErrWAPBookReplyPending) {
		t.Fatal("wrapped callback error acquired original raw", err)
	}
	raw, err := p.ExceptionString(legacy.ErrCLRFormat)
	if err != nil {
		t.Fatal(err)
	}
	raw[0] = 'x'
	if fresh, err := p.ExceptionString(legacy.ErrCLRFormat); err != nil || fresh.String() != bookReplyShowClassNativeFormat {
		t.Fatal("returned raw exposed mutable state")
	}
	_ = p.Observe(&completed)
	if _, err := p.ExceptionString(legacy.ErrCLRFormat); !errors.Is(err, auth.ErrWAPBookReplyPending) {
		t.Fatal("completed operation retained stale native cause", err)
	}
}

func TestWAPBookReplyShowClassNativeExceptionOverridesPreserved(t *testing.T) {
	calls := 0
	p := bindBookReplyShowClassNativeException(auth.WAPBookReplyShowClassSteps{
		ExceptionString: func(error) (legacy.Text, error) { return legacy.TextFromString("custom exception"), nil },
		Observe:         func(*auth.WAPBookReplyEvent) error { calls++; return nil },
	})
	_ = p.Observe(&auth.WAPBookReplyEvent{Stage: "model-getter", Name: "ismodel", Offset: 0x0140, Args: []any{"class", (*auth.WAPClassModel)(nil)}})
	if raw, err := p.ExceptionString(legacy.ErrCLRNullString); err != nil || raw.String() != "custom exception" || calls != 1 {
		t.Fatal("explicit formatter/observer replaced", raw.String(), err, calls)
	}
	s := newBookReplyShowClassBindingFrame(t)
	s.Class = nil
	formatterCalls := 0
	p = bindBookReplyShowClassNativeException(auth.WAPBookReplyShowClassSteps{ErrorToString: func(legacy.Text) (legacy.Text, error) {
		formatterCalls++
		return nil, legacy.ErrCLRFormat
	}})
	if err := auth.LoadWAPBookReplyShowClass(s, p); err != legacy.ErrCLRFormat || formatterCalls != 1 {
		t.Fatal("override ErrorToString was swallowed or replaced", err, formatterCalls)
	}
	if _, err := p.ExceptionString(legacy.ErrCLRFormat); !errors.Is(err, auth.ErrWAPBookReplyPending) {
		t.Fatal("formatter failure forged a native getter/Parse stack", err)
	}
}
