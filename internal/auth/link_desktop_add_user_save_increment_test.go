package auth

import (
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// These are controlled SOURCE fixtures, not a CLR/control/SQL oracle.
type addUserSaveIncrementModel struct {
	text  map[string]legacy.Text
	longs map[string]int64
	date  legacy.CLRDateTimeValue
}

func addUserSaveIncrementNewModel() *addUserSaveIncrementModel {
	return &addUserSaveIncrementModel{text: map[string]legacy.Text{}, longs: map[string]int64{}}
}

type addUserSaveIncrementFixture struct {
	state                    *LinkDesktopAddUserSaveState
	steps                    LinkDesktopAddUserSaveSteps
	created, loaded, written *addUserSaveIncrementModel
	bll                      *struct{ token int }
	events                   []string
	books                    []legacy.Text
	bookCount, urlCount      int
	categoryCount, trimCount int
	addCount, updateCount    int
	messageCount, showCount  int
	title, editor, userID    legacy.Text
	urls, categories         []legacy.Text
	converted                []legacy.Text
	getID                    int64
	shown                    legacy.Text
}

func newAddUserSaveIncrementFixture() *addUserSaveIncrementFixture {
	f := &addUserSaveIncrementFixture{
		state:   &LinkDesktopAddUserSaveState{InstanceName: legacy.TextFromString("INSTANCE"), Statics: NewLinkDesktopAddUserStatics()},
		created: addUserSaveIncrementNewModel(), loaded: addUserSaveIncrementNewModel(),
		bll: &struct{ token int }{token: 1}, events: []string{},
		title: legacy.TextFromString(" TITLE "), editor: legacy.TextFromString("EDITOR\r\n<b>RAW</b>"), userID: legacy.TextFromString("17"),
		urls:       []legacy.Text{legacy.TextFromString(" URL ONE "), legacy.TextFromString(" URL TWO ")},
		categories: []legacy.Text{legacy.TextFromString(" 7 "), legacy.TextFromString(" 8 ")},
	}
	f.steps = LinkDesktopAddUserSaveSteps{
		NewModel: func() (any, error) { f.events = append(f.events, "new-model"); return f.created, nil },
		NewBLL: func(instance legacy.Text) (any, error) {
			f.events = append(f.events, "new-bll:"+instance.String())
			return f.bll, nil
		},
		ReadBookID: func() (legacy.Text, error) {
			f.bookCount++
			f.events = append(f.events, "bookid")
			if f.books == nil {
				return f.state.Statics.ReadBookID()
			}
			if f.bookCount > len(f.books) {
				return nil, errors.New("SOURCE fixture exhausted static reads")
			}
			return f.books[f.bookCount-1], nil
		},
		GetModel: func(bll any, id int64) (any, error) {
			if bll != f.bll {
				return nil, errors.New("SOURCE saved BLL changed")
			}
			f.events = append(f.events, "get-model")
			f.getID = id
			return f.loaded, nil
		},
		TitleControl: func() (*LinkDesktopAddUserTextControl, error) {
			f.events = append(f.events, "title-control")
			return &LinkDesktopAddUserTextControl{Text: func() (legacy.Text, error) { f.events = append(f.events, "title-text"); return f.title, nil }}, nil
		},
		URLControl: func() (*LinkDesktopAddUserTextControl, error) {
			f.events = append(f.events, "url-control")
			return &LinkDesktopAddUserTextControl{Text: func() (legacy.Text, error) {
				f.events = append(f.events, "url-text")
				index := f.urlCount
				f.urlCount++
				if index >= len(f.urls) {
					return nil, errors.New("SOURCE URL getter exhausted")
				}
				return f.urls[index], nil
			}}, nil
		},
		CategoryControl: func() (*LinkDesktopAddUserCategoryControl, error) {
			f.events = append(f.events, "category-control")
			return &LinkDesktopAddUserCategoryControl{SelectedValue: func() (legacy.Text, error) {
				f.events = append(f.events, "selected")
				index := f.categoryCount
				f.categoryCount++
				if index >= len(f.categories) {
					return nil, errors.New("SOURCE category getter exhausted")
				}
				return f.categories[index], nil
			}}, nil
		},
		EditorControl: func() (*LinkDesktopAddUserTextControl, error) {
			f.events = append(f.events, "editor-control")
			return &LinkDesktopAddUserTextControl{Text: func() (legacy.Text, error) { f.events = append(f.events, "editor-text"); return f.editor, nil }}, nil
		},
		Trim: func(value legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "trim")
			f.trimCount++
			return legacy.TextFromString(strings.Trim(value.String(), " \t\r\n")), nil
		},
		ConvertToInt64: func(value legacy.Text) (int64, error) {
			f.events = append(f.events, "convert")
			f.converted = append(f.converted, cloneLinkDesktopAddUserSaveText(value))
			if value == nil {
				return 0, nil
			}
			return strconv.ParseInt(strings.TrimSpace(value.String()), 10, 64)
		},
		UserName: func() (legacy.Text, error) {
			f.events = append(f.events, "user-name")
			return legacy.TextFromString("CURRENT USER"), nil
		},
		UserID: func() (legacy.Text, error) { f.events = append(f.events, "user-id"); return f.userID, nil },
		Now: func() (legacy.CLRDateTimeValue, error) {
			f.events = append(f.events, "now")
			return legacy.CLRDateTimeValue{Ticks: 123456, Kind: 2}, nil
		},
		SetModelText: func(model any, property string, value legacy.Text) error {
			f.events = append(f.events, "set-"+property)
			model.(*addUserSaveIncrementModel).text[property] = cloneLinkDesktopAddUserSaveText(value)
			return nil
		},
		SetModelInt64: func(model any, property string, value int64) error {
			f.events = append(f.events, "set-"+property)
			model.(*addUserSaveIncrementModel).longs[property] = value
			return nil
		},
		SetModelDate: func(model any, value legacy.CLRDateTimeValue) error {
			f.events = append(f.events, "set-book_date")
			model.(*addUserSaveIncrementModel).date = value
			return nil
		},
		Add: func(bll, model any) (int32, error) {
			if bll != f.bll {
				return 0, errors.New("SOURCE Add BLL changed")
			}
			f.events = append(f.events, "add")
			f.addCount++
			f.written = model.(*addUserSaveIncrementModel)
			return -999, nil
		},
		Update: func(bll, model any) error {
			if bll != f.bll {
				return errors.New("SOURCE Update BLL changed")
			}
			f.events = append(f.events, "update")
			f.updateCount++
			f.written = model.(*addUserSaveIncrementModel)
			return nil
		},
		ExceptionMessage: func(error) (legacy.Text, error) {
			f.events = append(f.events, "message")
			f.messageCount++
			return legacy.TextFromString("CAUGHT SOURCE MESSAGE"), nil
		},
		MessageBox: func(value legacy.Text) error {
			f.events = append(f.events, "show")
			f.showCount++
			f.shown = cloneLinkDesktopAddUserSaveText(value)
			return nil
		},
	}
	return f
}

func TestLinkDesktopAddUserStaticsSaveIncrement(t *testing.T) {
	s, other := NewLinkDesktopAddUserStatics(), NewLinkDesktopAddUserStatics()
	value, err := s.ReadBookID()
	if err != nil || value == nil || len(value) != 0 {
		t.Fatal("original initialized empty bookid differs", value, err)
	}
	input := legacy.Text{0xd800, 'A', 0xdc00}
	if err := s.WriteBookID(input); err != nil {
		t.Fatal(err)
	}
	input[1] = 'X'
	value, _ = s.ReadBookID()
	if !reflect.DeepEqual(value, legacy.Text{0xd800, 'A', 0xdc00}) {
		t.Fatal("saved static aliases supplied CLR string")
	}
	value[1] = 'Y'
	again, _ := s.ReadBookID()
	if again[1] != 'A' {
		t.Fatal("static read exposed mutable backing")
	}
	if err := s.WriteClassID(nil); err != nil {
		t.Fatal(err)
	}
	class, _ := s.ReadClassID()
	otherBook, _ := other.ReadBookID()
	if class != nil || otherBook == nil || len(otherBook) != 0 {
		t.Fatal("null/empty or type-owner isolation lost")
	}
	_, err = (&LinkDesktopAddUserStatics{}).ReadBookID()
	if !errors.Is(err, ErrLinkDesktopAddUserSavePending) {
		t.Fatal("uninitialized owner invented a value", err)
	}
}

func TestLinkDesktopAddUserSaveAddIncrement(t *testing.T) {
	t.Run("exact_getter_setter_write_order", func(t *testing.T) {
		f := newAddUserSaveIncrementFixture()
		value, err := SaveLinkDesktopAddUser(f.state, f.steps)
		expected := []string{
			"new-model", "new-bll:INSTANCE", "bookid", "title-control", "title-text", "trim", "set-book_title",
			"url-control", "url-text", "trim", "url-control", "url-text", "trim", "set-book_pub",
			"user-name", "set-book_author", "category-control", "selected", "trim", "category-control", "selected", "convert", "set-book_classid",
			"editor-control", "editor-text", "set-book_content", "now", "set-book_date", "user-id", "convert", "set-userid", "bookid", "bookid", "add",
		}
		if err != nil || !reflect.DeepEqual(f.events, expected) || !reflect.DeepEqual(value, legacy.TextFromString("\u6210\u529f\u4fdd\u5b58\u6570\u636e\uff01")) {
			t.Fatal("save order/result differs", f.events, value, err)
		}
		book, _ := f.state.Statics.ReadBookID()
		if f.addCount != 1 || f.updateCount != 0 || f.written != f.created || f.created.longs["id"] != 0 || !textEqual(book, "") || f.showCount != 0 {
			t.Fatal("Add return changed id/static or caused page navigation/message")
		}
	})
	t.Run("empty_title_content_not_rejected", func(t *testing.T) {
		f := newAddUserSaveIncrementFixture()
		f.title, f.editor = legacy.TextFromString(" "), legacy.Text{}
		if _, err := SaveLinkDesktopAddUser(f.state, f.steps); err != nil || f.addCount != 1 || !textEqual(f.created.text["book_title"], "") || !textEqual(f.created.text["book_content"], "") {
			t.Fatal("new server-side title/content rule inserted", err)
		}
	})
	t.Run("fresh_url_and_untrimmed_category_read", func(t *testing.T) {
		f := newAddUserSaveIncrementFixture()
		if _, err := SaveLinkDesktopAddUser(f.state, f.steps); err != nil {
			t.Fatal(err)
		}
		if !textEqual(f.created.text["book_pub"], "URL TWO") || f.created.longs["book_classid"] != 8 || f.urlCount != 2 || f.categoryCount != 2 || f.trimCount != 4 || !textEqual(f.converted[0], " 8 ") {
			t.Fatal("condition read was reused or second category value trimmed")
		}
		if !reflect.DeepEqual(f.created.text["book_content"], f.editor) {
			t.Fatal("editor raw content changed")
		}
	})
}

func TestLinkDesktopAddUserSaveEditIncrement(t *testing.T) {
	t.Run("blank_url_category_retain_loaded_values", func(t *testing.T) {
		f := newAddUserSaveIncrementFixture()
		_ = f.state.Statics.WriteBookID(legacy.TextFromString("41"))
		f.urls, f.categories = []legacy.Text{legacy.TextFromString(" ")}, []legacy.Text{legacy.TextFromString(" ")}
		f.loaded.text["book_pub"], f.loaded.longs["book_classid"] = legacy.TextFromString("OLD URL"), 99
		if _, err := SaveLinkDesktopAddUser(f.state, f.steps); err != nil || f.updateCount != 1 || f.addCount != 0 || f.written != f.loaded || f.getID != 41 || f.bookCount != 5 {
			t.Fatal("edit flow differs", f.events, err)
		}
		if !textEqual(f.loaded.text["book_pub"], "OLD URL") || f.loaded.longs["book_classid"] != 99 || f.urlCount != 1 || f.categoryCount != 1 {
			t.Fatal("blank edit values overwrote persisted fields")
		}
	})
	t.Run("current_author_user_date_and_other_fields", func(t *testing.T) {
		f := newAddUserSaveIncrementFixture()
		_ = f.state.Statics.WriteBookID(legacy.TextFromString("41"))
		f.loaded.longs["book_re"], f.loaded.longs["makerid"] = 222, 333
		if _, err := SaveLinkDesktopAddUser(f.state, f.steps); err != nil {
			t.Fatal(err)
		}
		if !textEqual(f.loaded.text["book_author"], "CURRENT USER") || f.loaded.longs["userid"] != 17 || f.loaded.date != (legacy.CLRDateTimeValue{Ticks: 123456, Kind: 2}) || f.loaded.longs["id"] != 41 || f.loaded.longs["book_re"] != 222 || f.loaded.longs["makerid"] != 333 {
			t.Fatal("editing preserved wrong fields or replaced full model")
		}
	})
}

func TestLinkDesktopAddUserSaveStaticDecisionIncrement(t *testing.T) {
	t.Run("lookup_value_and_final_add_are_fresh", func(t *testing.T) {
		f := newAddUserSaveIncrementFixture()
		f.books = []legacy.Text{legacy.TextFromString("comparison only"), legacy.TextFromString("11"), legacy.Text{}, legacy.Text{}}
		f.loaded.longs["id"] = 91
		if _, err := SaveLinkDesktopAddUser(f.state, f.steps); err != nil || f.getID != 11 || f.addCount != 1 || f.updateCount != 0 || f.written != f.loaded || f.loaded.longs["id"] != 91 || f.bookCount != 4 {
			t.Fatal("static state was normalized to one is-edit decision", f.events, err)
		}
	})
	t.Run("null_not_empty_and_convert_null_zero", func(t *testing.T) {
		f := newAddUserSaveIncrementFixture()
		_ = f.state.Statics.WriteBookID(nil)
		f.userID = nil
		if _, err := SaveLinkDesktopAddUser(f.state, f.steps); err != nil || f.getID != 0 || f.updateCount != 1 || f.addCount != 0 || f.loaded.longs["id"] != 0 || f.loaded.longs["userid"] != 0 || f.bookCount != 5 {
			t.Fatal("CLR null/empty or Convert.ToInt64(null) collapsed", f.events, err)
		}
	})
}

func TestLinkDesktopAddUserSaveFailureIncrement(t *testing.T) {
	t.Run("null_loaded_model_after_title_rhs", func(t *testing.T) {
		f := newAddUserSaveIncrementFixture()
		_ = f.state.Statics.WriteBookID(legacy.TextFromString("41"))
		f.steps.GetModel = func(any, int64) (any, error) { f.events = append(f.events, "get-model"); return nil, nil }
		var caught *LinkDesktopAddUserSaveException
		f.steps.ExceptionMessage = func(err error) (legacy.Text, error) {
			errors.As(err, &caught)
			return legacy.TextFromString("NULL SOURCE"), nil
		}
		value, err := SaveLinkDesktopAddUser(f.state, f.steps)
		if err != nil || !textEqual(value, "NULL SOURCE") || caught == nil || caught.Stage != "wap_link_Model.set_book_title" || f.trimCount != 1 || f.addCount != 0 || f.updateCount != 0 {
			t.Fatal("null model failed before original RHS", f.events, err)
		}
	})
	t.Run("typed_null_model_and_null_trim_rhs_precedence", func(t *testing.T) {
		f := newAddUserSaveIncrementFixture()
		_ = f.state.Statics.WriteBookID(legacy.TextFromString("41"))
		f.title = nil
		f.steps.GetModel = func(any, int64) (any, error) { var model *addUserSaveIncrementModel; return model, nil }
		var caught *LinkDesktopAddUserSaveException
		f.steps.ExceptionMessage = func(err error) (legacy.Text, error) {
			errors.As(err, &caught)
			return legacy.TextFromString("TRIM SOURCE"), nil
		}
		if _, err := SaveLinkDesktopAddUser(f.state, f.steps); err != nil || caught == nil || caught.Stage != "String.Trim" || f.trimCount != 0 {
			t.Fatal("RHS null exception lost to model setter", caught, err)
		}
	})
	t.Run("partial_model_writes_are_not_rolled_back", func(t *testing.T) {
		f := newAddUserSaveIncrementFixture()
		_ = f.state.Statics.WriteBookID(legacy.TextFromString("41"))
		f.steps.UserName = func() (legacy.Text, error) {
			return nil, &LinkDesktopAddUserSaveException{TypeName: "System.Exception", Stage: "SOURCE UserName"}
		}
		if _, err := SaveLinkDesktopAddUser(f.state, f.steps); err != nil || !textEqual(f.loaded.text["book_title"], "TITLE") || !textEqual(f.loaded.text["book_pub"], "URL TWO") || f.loaded.text["book_content"] != nil || f.addCount != 0 || f.updateCount != 0 {
			t.Fatal("partial effects were reset or write continued", err)
		}
	})
}

func TestLinkDesktopAddUserSaveClickIncrement(t *testing.T) {
	t.Run("inner_handler_exception_reaches_outer_handler", func(t *testing.T) {
		f := newAddUserSaveIncrementFixture()
		f.steps.Add = func(any, any) (int32, error) {
			return 0, &LinkDesktopAddUserSaveException{TypeName: "System.Exception", Stage: "SOURCE Add"}
		}
		f.steps.ExceptionMessage = func(error) (legacy.Text, error) {
			f.messageCount++
			if f.messageCount == 1 {
				return nil, &LinkDesktopAddUserSaveException{TypeName: "System.Exception", Stage: "SOURCE Message getter"}
			}
			return legacy.TextFromString("OUTER MESSAGE"), nil
		}
		if err := ClickLinkDesktopAddUserSave(f.state, f.steps); err != nil || f.messageCount != 2 || f.showCount != 1 || !textEqual(f.shown, "OUTER MESSAGE") {
			t.Fatal("two catch layers were collapsed", err)
		}
	})
	t.Run("null_inner_message_to_string_is_outer_exception", func(t *testing.T) {
		f := newAddUserSaveIncrementFixture()
		f.steps.Add = func(any, any) (int32, error) {
			return 0, &LinkDesktopAddUserSaveException{TypeName: "System.Exception"}
		}
		f.steps.ExceptionMessage = func(err error) (legacy.Text, error) {
			f.messageCount++
			if f.messageCount == 1 {
				return nil, nil
			}
			var original *LinkDesktopAddUserSaveException
			if !errors.As(err, &original) || original.Stage != "Exception.Message.ToString" {
				t.Fatal("null Message receiver was not retained")
			}
			return legacy.Text{'M', 0xd800}, nil
		}
		if err := ClickLinkDesktopAddUserSave(f.state, f.steps); err != nil || f.showCount != 1 || !reflect.DeepEqual(f.shown, legacy.Text{'M', 0xd800}) {
			t.Fatal("outer message UTF-16 or callback differs", err)
		}
	})
	t.Run("message_box_failure_is_outside_catches", func(t *testing.T) {
		f := newAddUserSaveIncrementFixture()
		failure := &LinkDesktopAddUserSaveException{TypeName: "System.Exception", Stage: "SOURCE Show"}
		f.steps.MessageBox = func(legacy.Text) error { f.showCount++; return failure }
		if err := ClickLinkDesktopAddUserSave(f.state, f.steps); err != failure || f.messageCount != 0 || f.showCount != 1 || f.addCount != 1 {
			t.Fatal("Show was caught, retried, or write undone", err)
		}
	})
	t.Run("unclassified_tool_error_not_native_message", func(t *testing.T) {
		f := newAddUserSaveIncrementFixture()
		failure := errors.New("SOURCE unsupported engine/tool")
		f.steps.Add = func(any, any) (int32, error) { return 0, failure }
		if err := ClickLinkDesktopAddUserSave(f.state, f.steps); err != failure || f.messageCount != 0 || f.showCount != 0 {
			t.Fatal("unknown adapter failure became a native alert", err)
		}
	})
}

func TestLinkDesktopAddUserSavePendingIncrement(t *testing.T) {
	t.Run("missing_convert_stays_pending", func(t *testing.T) {
		f := newAddUserSaveIncrementFixture()
		f.steps.ConvertToInt64 = nil
		if err := ClickLinkDesktopAddUserSave(f.state, f.steps); !errors.Is(err, ErrLinkDesktopAddUserSavePending) || f.showCount != 0 || f.messageCount != 0 {
			t.Fatal("missing CLR conversion became success/message", err)
		}
	})
	t.Run("marked_pending_cause_is_not_swallowed", func(t *testing.T) {
		f := newAddUserSaveIncrementFixture()
		failure := &LinkDesktopAddUserSaveException{TypeName: "System.Exception", Cause: ErrLinkDesktopAddUserSavePending}
		f.steps.Add = func(any, any) (int32, error) { return 0, failure }
		if err := ClickLinkDesktopAddUserSave(f.state, f.steps); err != failure || f.showCount != 0 || f.messageCount != 0 {
			t.Fatal("pending was hidden by native marker", err)
		}
	})
	t.Run("nil_state_stays_pending", func(t *testing.T) {
		if _, err := SaveLinkDesktopAddUser(nil, LinkDesktopAddUserSaveSteps{}); !errors.Is(err, ErrLinkDesktopAddUserSavePending) {
			t.Fatal("missing page was invented", err)
		}
	})
	t.Run("constructor_cannot_supply_typed_nil_model", func(t *testing.T) {
		f := newAddUserSaveIncrementFixture()
		f.steps.NewModel = func() (any, error) { var model *addUserSaveIncrementModel; return model, nil }
		if _, err := SaveLinkDesktopAddUser(f.state, f.steps); !errors.Is(err, ErrLinkDesktopAddUserSavePending) || len(f.events) != 0 {
			t.Fatal("newobj was represented by a nonexistent model", err)
		}
	})
}

func TestLinkDesktopAddUserSaveBackIncrement(t *testing.T) {
	t.Run("response_then_raw_fresh_classid_then_redirect", func(t *testing.T) {
		f := newAddUserSaveIncrementFixture()
		var target legacy.Text
		f.steps.Response = func() (*BasePageInputResponse, error) {
			f.events = append(f.events, "response")
			return &BasePageInputResponse{Redirect: func(value legacy.Text) error { f.events = append(f.events, "redirect"); target = value; return nil }}, nil
		}
		f.steps.ReadClassID = func() (legacy.Text, error) {
			f.events = append(f.events, "classid")
			return legacy.TextFromString("10&raw=1"), nil
		}
		if err := ClickLinkDesktopAddUserBack(f.state, f.steps); err != nil || !reflect.DeepEqual(f.events, []string{"response", "classid", "redirect"}) || !textEqual(target, "userlist.aspx?classid=10&raw=1") {
			t.Fatal("server back event ordering/relative target differs", f.events, err)
		}
	})
	t.Run("null_response_fails_after_classid_rhs", func(t *testing.T) {
		f := newAddUserSaveIncrementFixture()
		f.steps.Response = func() (*BasePageInputResponse, error) { f.events = append(f.events, "response"); return nil, nil }
		f.steps.ReadClassID = func() (legacy.Text, error) { f.events = append(f.events, "classid"); return nil, nil }
		var original *LinkDesktopAddUserSaveException
		err := ClickLinkDesktopAddUserBack(f.state, f.steps)
		if !errors.As(err, &original) || original.Stage != "HttpResponse.Redirect" || !reflect.DeepEqual(f.events, []string{"response", "classid"}) {
			t.Fatal("Response null checked before RHS", f.events, err)
		}
	})
	t.Run("null_classid_concatenates_empty", func(t *testing.T) {
		f := newAddUserSaveIncrementFixture()
		_ = f.state.Statics.WriteClassID(nil)
		var target legacy.Text
		f.steps.Response = func() (*BasePageInputResponse, error) {
			return &BasePageInputResponse{Redirect: func(value legacy.Text) error { target = value; return nil }}, nil
		}
		if err := ClickLinkDesktopAddUserBack(f.state, f.steps); err != nil || !textEqual(target, "userlist.aspx?classid=") {
			t.Fatal("CLR null Concat was replaced with an error/extra path", err)
		}
	})
}
