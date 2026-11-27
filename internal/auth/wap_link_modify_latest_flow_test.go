package auth

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type latestModifyFixture struct {
	state  *WAPLinkModifyState
	steps  WAPLinkModifyLatestSteps
	values map[string]legacy.Text
	loaded *WAPLinkModel
	saved  *WAPLinkModel
	events []string
}

func newLatestModifyFixture() *latestModifyFixture {
	x := legacy.TextFromString
	f := &latestModifyFixture{}
	f.state = NewWAPLinkModifyState(x("latest"))
	f.state.SiteID, f.state.ClassID, f.state.UserID = x("1000"), x("8"), x("9")
	f.state.Class = &WAPClassModel{Admin: x("column-admin")}
	f.loaded = &WAPLinkModel{ID: 73, UserID: 1000, ClassID: 8, MakerID: 2,
		Title: x("old title"), Author: x("old author"), Pub: x("old pub"), Content: x("old content"),
		Image: x("upload/original.png"), File: x("original-a.png|original-b.png"), RedirectURL: x("old redirect"),
		Re: 11, Click: 12, Good: 1, Top: 2, Hidden: 3, SmallType: 4, HangBiaoShi: 5, ClassName: x("class name")}
	f.values = map[string]legacy.Text{"action": x("gomod"), "id": x("73"), "page": x("3"),
		"book_title": x(" new title "), "book_author": x(""), "book_pub": x("raw pub"), "book_content": x(" body "),
		"redirectURL": x("raw redirect"), "book_img": x("forged.png"), "book_file": x("forged-file.png")}
	owner := new(int)
	f.steps = WAPLinkModifyLatestSteps{
		WAPLinkModifySteps: WAPLinkModifySteps{
			RequestValue: func(key legacy.Text) (legacy.Text, error) {
				f.events = append(f.events, "request:"+key.String())
				return f.values[key.String()], nil
			},
			Query: func() (legacy.Text, error) { f.events = append(f.events, "query"); return x("back"), nil },
			Manager: func(level, admin, back legacy.Text) error {
				f.events = append(f.events, "manager")
				if level.String() != "03" || admin.String() != "column-admin" || back.String() != "back" {
					return errors.New("wrong manager arguments")
				}
				return nil
			},
			NewLink: func(instance legacy.Text) (any, error) {
				f.events = append(f.events, "new")
				if instance.String() != "latest" {
					return nil, errors.New("wrong instance")
				}
				return owner, nil
			},
			GetModel: func(receiver any, id int64) (*WAPLinkModel, error) {
				f.events = append(f.events, "model")
				if receiver != owner || id != 73 {
					return nil, errors.New("wrong model owner/id")
				}
				return f.loaded, nil
			},
			Int64Text: func(value int64) (legacy.Text, error) {
				f.events = append(f.events, "identity:"+strconv.FormatInt(value, 10))
				return x(strconv.FormatInt(value, 10)), nil
			},
			Trim: func(value legacy.Text) (legacy.Text, error) {
				f.events = append(f.events, "trim:"+value.String())
				return TrimWAPLinkListText(value)
			},
			End:     func() error { f.events = append(f.events, "end"); return nil },
			ShowTip: func(legacy.Text, legacy.Text) error { f.events = append(f.events, "tip"); return nil },
			Update: func(receiver any, model *WAPLinkModel) (int64, error) {
				f.events = append(f.events, "update")
				if receiver != owner {
					return 0, errors.New("wrong Update owner")
				}
				f.saved = model
				return 0, nil
			},
			ExceptionString: func(err error) (legacy.Text, error) {
				f.events = append(f.events, "catch")
				return x("error:" + err.Error()), nil
			},
		},
		URLtoWAP: func(value legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "urltowap:"+value.String())
			return x("converted:" + value.String()), nil
		},
	}
	return f
}

func TestWAPLinkModifyLatestPageWholeFiveFieldFlow(t *testing.T) {
	f := newLatestModifyFixture()
	before := cloneWAPLinkModifyLatestModel(f.loaded)
	if err := LoadWAPLinkModifyLatestPage(f.state, f.steps); err != nil {
		t.Fatal(err)
	}
	if f.saved == nil || f.saved == f.loaded || f.state.Book != f.saved || f.state.INFO.String() != "OK" || f.state.ERROR.String() != "" {
		t.Fatal("latest update not completed", f.state.INFO, f.state.ERROR)
	}
	want := cloneWAPLinkModifyLatestModel(before)
	want.Title, want.Author, want.Pub, want.Content = f.values["book_title"], f.values["book_author"], f.values["book_pub"], f.values["book_content"]
	want.RedirectURL, want.MakerID = legacy.TextFromString("converted:raw redirect"), 9
	if !reflect.DeepEqual(f.saved, want) || !reflect.DeepEqual(f.loaded, before) {
		t.Fatal("latest update lost original record or modified non-editor columns", f.saved, f.loaded)
	}
	wantEvents := []string{"request:action", "request:id", "request:page", "query", "manager", "new", "model", "identity:1000", "identity:8",
		"request:book_title", "request:book_author", "request:book_pub", "request:book_content", "request:redirectURL", "urltowap:raw redirect", "trim: new title ", "trim: body ", "update"}
	if !slices.Equal(f.events, wantEvents) {
		t.Fatal("latest control flow changed", f.events)
	}
	f.saved.Image[0], f.saved.File[0] = 'x', 'y'
	if !reflect.DeepEqual(f.loaded, before) {
		t.Fatal("saved model still aliases loaded image/file arrays")
	}
}

func TestWAPLinkModifyLatestPageReadAndIdentityFailuresNeverWrite(t *testing.T) {
	for _, name := range []string{"manager", "query", "new", "model", "missing", "site", "class", "id", "missing-image", "missing-file", "missing-redirect"} {
		t.Run(name, func(t *testing.T) {
			f := newLatestModifyFixture()
			fault := errors.New("read denied")
			switch name {
			case "manager":
				f.steps.Manager = func(legacy.Text, legacy.Text, legacy.Text) error { return fault }
			case "query":
				f.steps.Query = func() (legacy.Text, error) { return nil, fault }
			case "new":
				f.steps.NewLink = func(legacy.Text) (any, error) { return nil, fault }
			case "model":
				f.steps.GetModel = func(any, int64) (*WAPLinkModel, error) { return nil, fault }
			case "missing":
				f.steps.GetModel = func(any, int64) (*WAPLinkModel, error) { return nil, nil }
			case "site":
				f.loaded.UserID++
			case "class":
				f.loaded.ClassID++
			case "id":
				f.loaded.ID++
			case "missing-image":
				f.loaded.Image = nil
			case "missing-file":
				f.loaded.File = nil
			case "missing-redirect":
				f.loaded.RedirectURL = nil
			}
			before := cloneWAPLinkModifyLatestModel(f.loaded)
			_ = LoadWAPLinkModifyLatestPage(f.state, f.steps)
			if f.saved != nil || slices.Contains(f.events, "request:book_title") || f.state.INFO.String() == "OK" || !reflect.DeepEqual(f.loaded, before) {
				t.Fatal("failed read/admission entered editor or mutation", f.events, f.state.INFO)
			}
		})
	}
}

func TestWAPLinkModifyLatestPageStagedValidationAndErrorsPreserveRecord(t *testing.T) {
	for _, name := range []string{"empty-title", "empty-content", "request", "urltowap", "urltowap-pending", "trim", "maker", "update", "missing-update"} {
		t.Run(name, func(t *testing.T) {
			f := newLatestModifyFixture()
			fault := errors.New("write stage failure")
			switch name {
			case "empty-title":
				f.values["book_title"] = legacy.TextFromString(" \t")
			case "empty-content":
				f.values["book_content"] = legacy.TextFromString("\r\n")
			case "request":
				request := f.steps.RequestValue
				f.steps.RequestValue = func(key legacy.Text) (legacy.Text, error) {
					if key.String() == "book_pub" {
						return nil, fault
					}
					return request(key)
				}
			case "urltowap":
				f.steps.URLtoWAP = func(legacy.Text) (legacy.Text, error) { return nil, fault }
			case "urltowap-pending":
				f.steps.URLtoWAP = nil
			case "trim":
				f.steps.Trim = func(legacy.Text) (legacy.Text, error) { return nil, fault }
			case "maker":
				f.state.UserID = legacy.TextFromString("not-an-integer")
			case "update":
				f.steps.Update = func(_ any, model *WAPLinkModel) (int64, error) {
					model.Image[0] = 'x'
					return 0, fault
				}
			case "missing-update":
				f.steps.Update = nil
			}
			before := cloneWAPLinkModifyLatestModel(f.loaded)
			err := LoadWAPLinkModifyLatestPage(f.state, f.steps)
			if f.saved != nil || f.state.Book != f.loaded || f.state.INFO.String() == "OK" || !reflect.DeepEqual(f.loaded, before) {
				t.Fatal("invalid/failed editor mutated loaded record", f.events)
			}
			if strings.HasPrefix(name, "empty-") {
				if err != nil || f.state.INFO.String() != "NULL" || f.state.ERROR.String() != "" {
					t.Fatal("original empty-field result changed", err, f.state.INFO, f.state.ERROR)
				}
			} else if name == "missing-update" || name == "urltowap-pending" {
				if !errors.Is(err, ErrWAPLinkPending) {
					t.Fatal("missing capability was swallowed", err)
				}
			} else if err != nil || f.state.ERROR.String() == "" {
				t.Fatal("ordinary exception not classified", err, f.state.ERROR)
			}
		})
	}
}

func TestWAPLinkModifyLatestPageReadOnlyAndTerminalClassification(t *testing.T) {
	for _, action := range []string{"", "view", "GOMOD", "gomod "} {
		f := newLatestModifyFixture()
		f.values["action"] = legacy.TextFromString(action)
		if err := LoadWAPLinkModifyLatestPage(f.state, f.steps); err != nil || f.saved != nil || f.state.Book != f.loaded || slices.Contains(f.events, "request:book_title") {
			t.Fatal("read-only action mutated record", action, err)
		}
	}
	for _, kind := range []string{"terminal", "pending"} {
		f := newLatestModifyFixture()
		fault := errors.New(kind)
		f.steps.Manager = func(legacy.Text, legacy.Text, legacy.Text) error { return fault }
		if kind == "terminal" {
			f.steps.IsTerminal = func(err error) bool { return err == fault }
		} else {
			f.steps.IsPending = func(err error) bool { return err == fault }
		}
		if err := LoadWAPLinkModifyLatestPage(f.state, f.steps); err != fault || f.state.ERROR.String() != "" || f.saved != nil {
			t.Fatal("terminal/pending error was caught or written", kind, err)
		}
	}
}

func TestWAPLinkModifyLatestPageInitialReadFailuresAndEmptyImageValues(t *testing.T) {
	for _, key := range []string{"action", "id", "page"} {
		t.Run(key, func(t *testing.T) {
			f := newLatestModifyFixture()
			fault := errors.New("initial request failure")
			request := f.steps.RequestValue
			f.steps.RequestValue = func(name legacy.Text) (legacy.Text, error) {
				if name.String() == key {
					return nil, fault
				}
				return request(name)
			}
			if err := LoadWAPLinkModifyLatestPage(f.state, f.steps); err != fault || f.saved != nil || f.state.ERROR.String() != "" || slices.Contains(f.events, "manager") {
				t.Fatal("request prefix entered catch or admission", err, f.events)
			}
		})
	}
	f := newLatestModifyFixture()
	f.loaded.Image, f.loaded.File, f.loaded.RedirectURL = legacy.Text{}, legacy.Text{}, legacy.Text{}
	if err := LoadWAPLinkModifyLatestPage(f.state, f.steps); err != nil || f.saved == nil || f.saved.Image == nil || f.saved.File == nil || len(f.saved.Image) != 0 || len(f.saved.File) != 0 {
		t.Fatal("explicit empty image/file values treated as missing data", err)
	}
	for _, state := range []*WAPLinkModifyState{nil, {}, {WAPLoadBodyState: &WAPLoadBodyState{}}} {
		if err := LoadWAPLinkModifyLatestPage(state, WAPLinkModifyLatestSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("incomplete state became success", err)
		}
	}
}

func TestWAPLinkModifyLatestLifecycleStopsBeforeAdmission(t *testing.T) {
	f := newLatestModifyFixture()
	var events []string
	base := WAPHomepageSteps{
		Bootstrap: WAPBootstrapSteps{CloseTip: func() (legacy.Text, error) {
			events = append(events, "closed")
			return legacy.TextFromString("closed"), nil
		}},
		Body: WAPLoadBodySteps{Response: func() (*WAPPageResponse, error) {
			events = append(events, "response")
			return &WAPPageResponse{
				Set:   func(WAPResponseProperty) error { events = append(events, "set"); return nil },
				Write: func(legacy.Text) error { events = append(events, "write"); return nil },
				End:   func() error { events = append(events, "end"); return nil },
			}, nil
		}},
	}
	f.steps.RequestValue = func(legacy.Text) (legacy.Text, error) {
		t.Fatal("closed lifecycle reached modify request/business")
		return nil, nil
	}
	if err := LoadWAPLinkModifyLatest(f.state, base, f.steps); err != nil || !slices.Equal(events, []string{"closed", "response", "set", "response", "closed", "write", "response", "end"}) || f.saved != nil {
		t.Fatal("lifecycle close did not block admission", events, err)
	}
}
