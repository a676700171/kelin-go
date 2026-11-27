package httpapp

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPBookReplyAddNativeExceptionOriginal(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "auth", "testdata", "csharp_wap_book_reply_native_exception_v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(data)) != "BE9EA0A26F7E2825B7AF64393F09232FF940C1150704395179F82A009D71FDD2" {
		t.Fatal("native capture fixture identity changed")
	}
	var fixture struct {
		Version int
		Cases   []struct {
			Name   string
			Offset int         `json:"add_operation_offset"`
			Raw    legacy.Text `json:"raw_utf16"`
			Error  legacy.Text `json:"error_utf16"`
			Frame  struct {
				Fields struct {
					SiteID, UserID, ClassID, ID string
					NeedPassword                string `json:"needpwFlag"`
					IP                          string `json:"KL_CheckIPTime"`
				}
				Prepared struct {
					SmallImg  string `json:"class_smallimg"`
					Version   string `json:"site_version"`
					BookID    int64  `json:"book_id"`
					BookClass int64  `json:"book_classid"`
					IsCheck   int64  `json:"book_ischeck"`
					IsLock    int64  `json:"book_islock"`
				}
				SessionContent *string `json:"session_content"`
			}
		}
	}
	if err := json.Unmarshal(data, &fixture); err != nil || fixture.Version != 1 || len(fixture.Cases) != 3 {
		t.Fatal("native fixture shape", err)
	}
	for _, c := range fixture.Cases {
		t.Run(c.Name, func(t *testing.T) {
			text := legacy.TextFromString
			s, err := auth.NewWAPBookReplyState(func(legacy.Text) (legacy.Text, error) { return text("0"), nil })
			if err != nil {
				t.Fatal(err)
			}
			s.SiteID, s.UserID, s.ClassID, s.ID = text(c.Frame.Fields.SiteID), text(c.Frame.Fields.UserID), text(c.Frame.Fields.ClassID), text(c.Frame.Fields.ID)
			s.NeedPasswordFlag, s.CheckIPTime = text(c.Frame.Fields.NeedPassword), text(c.Frame.Fields.IP)
			s.Site = &auth.WAPUserModel{Version: text(c.Frame.Prepared.Version)}
			s.User = &auth.WAPUserModel{}
			s.Book = &auth.WAPBBSModel{ID: c.Frame.Prepared.BookID, BookClassID: c.Frame.Prepared.BookClass, IsCheck: c.Frame.Prepared.IsCheck, IsLock: c.Frame.Prepared.IsLock}
			s.Class = nil
			if c.Name != "native-null-class" {
				s.Class = auth.NewWAPClassModel()
				s.Class.SmallImg = text(c.Frame.Prepared.SmallImg)
			}
			if c.Frame.SessionContent != nil {
				t.Fatal("capture initial session content changed")
			}
			session := new(int)
			request := map[string]string{"content": "reply", "backurl": "", "face": "", "reply": "0"}
			var events []*auth.WAPBookReplyEvent
			p := bindBookReplyNativeException(auth.WAPBookReplyAddSteps{
				RequestValue: func(key legacy.Text) (legacy.Text, error) { return text(request[key.String()]), nil },
				IndexOf: func(value, find legacy.Text) (int, error) {
					return strings.Index(value.String(), find.String()), nil
				},
				Session:    func() (any, error) { return session, nil },
				SessionGet: func(any, legacy.Text) (any, error) { return nil, nil },
				SessionSet: func(any, legacy.Text, legacy.Text) error {
					t.Fatal("native pre-write failure changed session")
					return nil
				},
				IPTime: func(int64) (bool, error) { t.Fatal("failed native Parse invoked IP helper"); return false, nil },
				Add: func(any, *auth.WAPBBSReplyModel) (int64, error) {
					t.Fatal("native failure reached INSERT")
					return 0, nil
				},
				ErrorToString: func(value legacy.Text) (legacy.Text, error) {
					return auth.ErrorToWAPString(value, func(legacy.Text) (legacy.Text, error) { return text("1"), nil })
				},
				Observe: func(event *auth.WAPBookReplyEvent) error { events = append(events, event); return nil },
			})
			format := p.ExceptionString
			var raw legacy.Text
			p.ExceptionString = func(cause error) (legacy.Text, error) {
				var err error
				raw, err = format(cause)
				return raw, err
			}
			if err := auth.LoadWAPBookReplyAdd(s, p); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(raw, c.Raw) || !slices.Equal(s.ERROR, c.Error) || s.INFO.String() != "" || s.BLL != nil || s.BBSBLL != nil {
				t.Fatalf("native catch/UTF16/state differ: raw=%q ERROR=%q", raw.String(), s.ERROR.String())
			}
			caught := false
			for i, event := range events {
				if event.Stage == "outer-catch" {
					if i == 0 || events[i-1].Offset != c.Offset || strings.HasSuffix(events[i-1].Stage, "-completed") {
						t.Fatal("different native failure position")
					}
					caught = true
				}
			}
			if !caught {
				t.Fatal("native failure escaped original catch")
			}
		})
	}
}

func TestWAPBookReplyAddNativeExceptionNarrowBoundary(t *testing.T) {
	parse := func(offset int, value string) *auth.WAPBookReplyEvent {
		return &auth.WAPBookReplyEvent{Stage: "parse", Offset: offset, Args: []any{legacy.TextFromString(value)}}
	}
	for _, event := range []*auth.WAPBookReplyEvent{
		parse(0x1692, "junk"), parse(0x073f, "other invalid input"),
		{Stage: "getter", Name: "smallimg", Offset: 0x02c1, Args: []any{"class", (*auth.WAPClassModel)(nil)}},
		{Stage: "getter", Name: "smallimg", Offset: 0x026f, Args: []any{"class", auth.NewWAPClassModel()}},
	} {
		p := bindBookReplyNativeException(auth.WAPBookReplyAddSteps{})
		if err := p.Observe(event); err != nil {
			t.Fatal(err)
		}
		for _, cause := range []error{legacy.ErrCLRNullString, legacy.ErrCLRFormat, legacy.ErrCLROverflow} {
			if _, err := p.ExceptionString(cause); !errors.Is(err, auth.ErrWAPBookReplyPending) {
				t.Fatal("unknown location/input supplied a captured stack", event, cause, err)
			}
		}
	}
	p := bindBookReplyNativeException(auth.WAPBookReplyAddSteps{ParseInt64: func(legacy.Text) (int64, error) { return 0, legacy.ErrCLRFormat }})
	_ = p.Observe(parse(0x073f, "junk"))
	if _, err := p.ExceptionString(legacy.ErrCLRFormat); !errors.Is(err, auth.ErrWAPBookReplyPending) {
		t.Fatal("custom Parse received native stack", err)
	}
	p = bindBookReplyNativeException(auth.WAPBookReplyAddSteps{})
	_ = p.Observe(parse(0x073f, "junk"))
	if _, err := p.ExceptionString(fmt.Errorf("custom wrapper: %w", legacy.ErrCLRFormat)); !errors.Is(err, auth.ErrWAPBookReplyPending) {
		t.Fatal("wrapped/custom failure received native stack", err)
	}
	_ = p.Observe(&auth.WAPBookReplyEvent{Stage: "parse-completed", Offset: 0x073f})
	if _, err := p.ExceptionString(legacy.ErrCLRFormat); !errors.Is(err, auth.ErrWAPBookReplyPending) {
		t.Fatal("successful Parse retained stale failure", err)
	}
}

func TestWAPBookReplyAddNativeExceptionPreservesObserverAndOverride(t *testing.T) {
	for _, stage := range []string{"parse", "parse-completed"} {
		calls := 0
		p := bindBookReplyNativeException(auth.WAPBookReplyAddSteps{Observe: func(event *auth.WAPBookReplyEvent) error {
			calls++
			if event.Stage == stage {
				return legacy.ErrCLRFormat
			}
			return nil
		}})
		start := &auth.WAPBookReplyEvent{Stage: "parse", Offset: 0x073f, Args: []any{legacy.TextFromString("junk")}}
		err := p.Observe(start)
		if stage == "parse-completed" {
			if err != nil {
				t.Fatal(err)
			}
			err = p.Observe(&auth.WAPBookReplyEvent{Stage: stage, Offset: 0x073f})
		}
		if err != legacy.ErrCLRFormat || calls == 0 {
			t.Fatal("observer error changed", calls, err)
		}
		if _, err := p.ExceptionString(legacy.ErrCLRFormat); !errors.Is(err, auth.ErrWAPBookReplyPending) {
			t.Fatal("observer exception forged a native stack", stage, err)
		}
	}
	observerCalls, formatterCalls := 0, 0
	p := bindBookReplyNativeException(auth.WAPBookReplyAddSteps{
		Observe: func(*auth.WAPBookReplyEvent) error { observerCalls++; return nil },
		ExceptionString: func(error) (legacy.Text, error) {
			formatterCalls++
			return legacy.TextFromString("custom original boundary"), nil
		},
	})
	_ = p.Observe(nil)
	value, err := p.ExceptionString(errors.New("custom"))
	if err != nil || value.String() != "custom original boundary" || observerCalls != 1 || formatterCalls != 1 {
		t.Fatal("custom callbacks replaced", value, err)
	}
}
