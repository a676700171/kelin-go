package auth

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func addUserPageIncrementState() *LinkDesktopAddUserPageState {
	return &LinkDesktopAddUserPageState{
		BasePageState: &BasePageState{},
		LinkDesktopAddUserSaveState: LinkDesktopAddUserSaveState{
			InstanceName: legacy.TextFromString("derived-instance"),
			Statics:      NewLinkDesktopAddUserStatics(),
		},
		Domain: legacy.Text{}, LoadPageTime: legacy.Text{},
	}
}

func addUserPageIncrementTrace(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("operation order\ngot  %v\nwant %v", got, want)
	}
}

func addUserPageIncrementClock(trace *[]string, postback bool) LinkDesktopAddUserPageSteps {
	now := 0
	mark := func(s string) { *trace = append(*trace, s) }
	return LinkDesktopAddUserPageSteps{
		Now:  func() (any, error) { now++; mark(fmt.Sprintf("now%d", now)); return now, nil },
		Page: func() (any, error) { mark("page"); return "page", nil },
		IsPostBack: func(page any) (bool, error) {
			if page != "page" {
				return false, errors.New("wrong saved page")
			}
			mark("postback")
			return postback, nil
		},
		Domain: func() (legacy.Text, error) { mark("domain"); return legacy.Text{'D', 0xD800}, nil },
		SubtractDateTime: func(second, first any) (any, error) {
			if second != 2 || first != 1 {
				return nil, errors.New("wrong Now/subtract order")
			}
			mark("subtract")
			return "span", nil
		},
		TotalMilliseconds: func(span any) (float64, error) {
			if span != "span" {
				return 0, errors.New("wrong span")
			}
			mark("milliseconds")
			return 1.25, nil
		},
		DoubleToString: func(value float64) (legacy.Text, error) {
			if value != 1.25 {
				return nil, errors.New("wrong Double")
			}
			mark("format")
			return legacy.TextFromString("1,25"), nil
		},
	}
}

func TestLinkDesktopAddUserPageConstructorIncrement(t *testing.T) {
	var trace []string
	owner := NewLinkDesktopAddUserStatics()
	if err := owner.WriteBookID(legacy.Text{'B', 0xD800}); err != nil {
		t.Fatal(err)
	}
	if err := owner.WriteClassID(nil); err != nil {
		t.Fatal(err)
	}
	derived := legacy.Text{'I', 0xD800}
	s, err := NewLinkDesktopAddUserPageState(owner, LinkDesktopAddUserPageConstructorSteps{
		Config: func(name legacy.Text) (legacy.Text, error) {
			trace = append(trace, "derived:"+name.String())
			return derived, nil
		},
		Base: BasePageInitSteps{
			Config: func(name legacy.Text) (legacy.Text, error) {
				trace = append(trace, "base:"+name.String())
				return legacy.TextFromString("base-instance"), nil
			},
			Connection: func(instance legacy.Text) (legacy.Text, error) {
				trace = append(trace, "connection:"+instance.String())
				return legacy.TextFromString("connection"), nil
			},
			NewWML:          func() (*WAPWMLContext, error) { trace = append(trace, "wml"); return &WAPWMLContext{}, nil },
			PageConstructor: func() error { trace = append(trace, "base-page"); return nil },
			SubscribeLoad:   func() error { trace = append(trace, "subscribe"); return nil },
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	addUserPageIncrementTrace(t, trace, []string{"derived:InstanceName", "base:InstanceName", "connection:base-instance", "wml", "base-page", "subscribe"})
	derived[0] = 'X'
	if !reflect.DeepEqual(s.InstanceName, legacy.Text{'I', 0xD800}) {
		t.Fatalf("derived config alias/loss: %v", s.InstanceName)
	}
	book, _ := owner.ReadBookID()
	class, _ := owner.ReadClassID()
	if !reflect.DeepEqual(book, legacy.Text{'B', 0xD800}) || class != nil {
		t.Fatalf("constructor reset statics: %v/%v", book, class)
	}
	if s.Domain == nil || s.LoadPageTime == nil || len(s.Domain) != 0 || len(s.LoadPageTime) != 0 {
		t.Fatal("initial domain/time are not nonnull empty")
	}
}

func TestLinkDesktopAddUserPageLifecycleIncrement(t *testing.T) {
	t.Run("initial-fresh-static-selection-and-discarded-result", func(t *testing.T) {
		s := addUserPageIncrementState()
		var trace []string
		p := addUserPageIncrementClock(&trace, false)
		p.CheckManager = func(level legacy.Text) error {
			if level == nil || len(level) != 0 {
				t.Fatal("manager level is not empty")
			}
			trace = append(trace, "manager")
			return nil
		}
		p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
			trace = append(trace, "request:"+name.String())
			return legacy.TextFromString(name.String() + "-initial"), nil
		}
		p.Static = LinkDesktopAddUserPageStaticSteps{
			WriteBookID:  func(v legacy.Text) error { trace = append(trace, "write-book"); return s.Statics.WriteBookID(v) },
			WriteClassID: func(v legacy.Text) error { trace = append(trace, "write-class"); return s.Statics.WriteClassID(v) },
			ReadBookID:   func() (legacy.Text, error) { trace = append(trace, "read-book"); return s.Statics.ReadBookID() },
			ReadClassID:  func() (legacy.Text, error) { trace = append(trace, "read-class"); return s.Statics.ReadClassID() },
		}
		p.LoadTypes = func(state *LinkDesktopAddUserPageState) error {
			if state != s {
				t.Fatal("wrong type state")
			}
			trace = append(trace, "types")
			return nil
		}
		p.LoadExisting = func(state *LinkDesktopAddUserPageState) (legacy.Text, error) {
			if state != s {
				t.Fatal("wrong existing state")
			}
			trace = append(trace, "existing")
			return legacy.TextFromString("ignored error message"), nil
		}
		p.Controls = LinkDesktopAddUserPageControls{
			Dropdown: func() (any, error) { trace = append(trace, "dropdown"); return "ddl", nil },
			Items: func(receiver any) (any, error) {
				if receiver != "ddl" {
					t.Fatal("wrong dropdown")
				}
				trace = append(trace, "items")
				if err := s.Statics.WriteClassID(legacy.Text{'L', 0xD800}); err != nil {
					t.Fatal(err)
				}
				return "items", nil
			},
			FindByValue: func(items any, value legacy.Text) (any, error) {
				if items != "items" || !reflect.DeepEqual(value, legacy.Text{'L', 0xD800}) {
					t.Fatalf("cached/lossy classid %v/%v", items, value)
				}
				trace = append(trace, "find")
				return "item", nil
			},
			SetSelected: func(item any, selected bool) error {
				if item != "item" || !selected {
					t.Fatal("wrong selection")
				}
				trace = append(trace, "selected")
				return nil
			},
		}
		if err := LoadLinkDesktopAddUserPage(s, p); err != nil {
			t.Fatal(err)
		}
		addUserPageIncrementTrace(t, trace, []string{"now1", "page", "postback", "manager", "request:bookid", "write-book", "request:classid", "write-class", "types", "read-book", "existing", "read-class", "dropdown", "items", "read-class", "find", "selected", "domain", "now2", "subtract", "milliseconds", "format"})
		if !reflect.DeepEqual(s.Domain, legacy.Text{'D', 0xD800}) || s.LoadPageTime.String() != "1,25" {
			t.Fatal("timer/domain were normalized")
		}
	})
	t.Run("postback-skips-local-first-load-operations", func(t *testing.T) {
		s := addUserPageIncrementState()
		var trace []string
		p := addUserPageIncrementClock(&trace, true)
		if err := s.Statics.WriteBookID(nil); err != nil {
			t.Fatal(err)
		}
		if err := LoadLinkDesktopAddUserPage(s, p); err != nil {
			t.Fatal(err)
		}
		book, _ := s.Statics.ReadBookID()
		if book != nil {
			t.Fatal("postback refreshed static")
		}
		addUserPageIncrementTrace(t, trace, []string{"now1", "page", "postback", "domain", "now2", "subtract", "milliseconds", "format"})
	})
	t.Run("timer-failure-preserves-old-time-after-domain-assignment", func(t *testing.T) {
		s := addUserPageIncrementState()
		s.LoadPageTime = legacy.TextFromString("old")
		var trace []string
		p := addUserPageIncrementClock(&trace, true)
		failure := errors.New("formatter failed")
		p.DoubleToString = func(float64) (legacy.Text, error) { return nil, failure }
		if err := LoadLinkDesktopAddUserPage(s, p); err != failure {
			t.Fatalf("error: %v", err)
		}
		if s.LoadPageTime.String() != "old" || !reflect.DeepEqual(s.Domain, legacy.Text{'D', 0xD800}) {
			t.Fatal("partial state rolled back/overwritten")
		}
	})
	t.Run("null-page-is-native-fault-after-now", func(t *testing.T) {
		s := addUserPageIncrementState()
		var trace []string
		p := addUserPageIncrementClock(&trace, true)
		p.Page = func() (any, error) { trace = append(trace, "null-page"); var page *int; return page, nil }
		var native *LinkDesktopAddUserSaveException
		if err := LoadLinkDesktopAddUserPage(s, p); !errors.As(err, &native) || native.Stage != "Page.IsPostBack" {
			t.Fatalf("fault: %v", err)
		}
		addUserPageIncrementTrace(t, trace, []string{"now1", "null-page"})
	})
}

func addUserPageIncrementTypeSteps(t *testing.T, trace *[]string, count int32) LinkDesktopAddUserLoadTypeSteps {
	t.Helper()
	mark := func(v string) { *trace = append(*trace, v) }
	tables, dropdowns := 0, 0
	c := LinkDesktopAddUserPageControls{
		Dropdown: func() (any, error) { dropdowns++; v := fmt.Sprintf("ddl%d", dropdowns); mark(v); return v, nil },
		Items:    func(v any) (any, error) { mark("items:" + v.(string)); return "items", nil },
		NewListItem: func(label, value legacy.Text) (any, error) {
			if !textEqual(label, "\u8fd8\u6ca1\u6709\u6211\u7684\u680f\u76ee") || value == nil || len(value) != 0 {
				t.Fatal("wrong empty-category ListItem")
			}
			mark("new-item")
			return "new-item", nil
		},
		InsertItem: func(receiver any, index int32, item any) error {
			if receiver != "items" || index != 0 || item != "new-item" {
				t.Fatal("wrong Insert")
			}
			mark("insert")
			return nil
		},
		SetSelectedIndex: func(receiver any, index int32) error {
			if receiver != "ddl2" || index != 0 {
				t.Fatal("SelectedIndex receiver was reused")
			}
			mark("index0")
			return nil
		},
		SetDataSource: func(receiver, table any) error {
			if receiver != "ddl1" || table != "table2" {
				t.Fatalf("DataSource %v/%v", receiver, table)
			}
			mark("source")
			return nil
		},
		SetDataTextField: func(receiver any, value legacy.Text) error {
			if receiver != "ddl2" || value.String() != "native-link" {
				t.Fatal("DataTextField hardcoded/cached")
			}
			mark("text-field")
			return nil
		},
		SetDataValueField: func(receiver any, value legacy.Text) error {
			if receiver != "ddl3" || value.String() != "native-classid" {
				t.Fatal("DataValueField hardcoded/cached")
			}
			mark("value-field")
			return nil
		},
		DataBind: func(receiver any) error {
			if receiver != "ddl4" {
				t.Fatal("DataBind receiver cached")
			}
			mark("bind")
			return nil
		},
	}
	return LinkDesktopAddUserLoadTypeSteps{
		UserID: func() (legacy.Text, error) { mark("userid"); return legacy.TextFromString("owner"), nil },
		NewBLL: func(instance legacy.Text) (any, error) {
			if instance.String() != "derived-instance" {
				t.Fatal("wrong type BLL configuration")
			}
			mark("type-bll")
			return "bll", nil
		},
		GetListBySQL: func(bll any, sql legacy.Text) (any, error) {
			want := "select b.classid,b.classname,Cast(b.classid as nvarchar(32))+'_'+b.classname as link from [systype] a,[class] b where a.typeid=b.typeid and b.userid='owner' and (a.typepath='link/index.asp' or a.typepath='link/index.aspx') order by b.rank asc"
			if bll != "bll" || sql.String() != want {
				t.Fatalf("query changed %v/%s", bll, sql.String())
			}
			mark("query")
			return "dataset", nil
		},
		Tables: func(data any) (any, error) {
			if data != "dataset" {
				t.Fatal("wrong dataset")
			}
			mark("tables")
			return "tables", nil
		},
		TableAt: func(collection any, index int32) (any, error) {
			if collection != "tables" || index != 0 {
				t.Fatal("wrong Tables[0]")
			}
			tables++
			v := fmt.Sprintf("table%d", tables)
			mark(v)
			return v, nil
		},
		Rows: func(table any) (any, error) {
			if table != "table1" {
				t.Fatal("wrong initial table")
			}
			mark("rows")
			return "rows", nil
		},
		RowCount: func(rows any) (int32, error) {
			if rows != "rows" {
				t.Fatal("wrong rows")
			}
			mark("count")
			return count, nil
		},
		Columns: func(table any) (any, error) { mark("columns:" + table.(string)); return "columns", nil },
		ColumnAt: func(columns any, name legacy.Text) (any, error) {
			if columns != "columns" {
				t.Fatal("wrong columns")
			}
			mark("column:" + name.String())
			return name.String(), nil
		},
		ColumnToString: func(column any) (legacy.Text, error) {
			mark("column-string:" + column.(string))
			return legacy.TextFromString("native-" + column.(string)), nil
		},
		Controls: c,
	}
}

func TestLinkDesktopAddUserLoadTypesIncrement(t *testing.T) {
	t.Run("fresh-tables-columns-and-controls", func(t *testing.T) {
		var trace []string
		p := addUserPageIncrementTypeSteps(t, &trace, 1)
		if err := LoadLinkDesktopAddUserTypes(addUserPageIncrementState(), p); err != nil {
			t.Fatal(err)
		}
		addUserPageIncrementTrace(t, trace, []string{"userid", "type-bll", "query", "tables", "table1", "rows", "count", "ddl1", "tables", "table2", "source", "ddl2", "tables", "table3", "columns:table3", "column:link", "column-string:link", "text-field", "ddl3", "tables", "table4", "columns:table4", "column:classid", "column-string:classid", "value-field", "ddl4", "bind"})
	})
	t.Run("empty-inserts-without-clearing-and-fresh-index-receiver", func(t *testing.T) {
		var trace []string
		p := addUserPageIncrementTypeSteps(t, &trace, 0)
		if err := LoadLinkDesktopAddUserTypes(addUserPageIncrementState(), p); err != nil {
			t.Fatal(err)
		}
		addUserPageIncrementTrace(t, trace, []string{"userid", "type-bll", "query", "tables", "table1", "rows", "count", "ddl1", "items:ddl1", "new-item", "insert", "ddl2", "index0"})
	})
	t.Run("null-setter-receiver-evaluates-table-rhs-first", func(t *testing.T) {
		var trace []string
		p := addUserPageIncrementTypeSteps(t, &trace, 1)
		p.Controls.Dropdown = func() (any, error) { trace = append(trace, "null-ddl"); var ddl *int; return ddl, nil }
		var native *LinkDesktopAddUserSaveException
		if err := LoadLinkDesktopAddUserTypes(addUserPageIncrementState(), p); !errors.As(err, &native) || native.Stage != "DropDownList.DataSource" {
			t.Fatalf("fault: %v", err)
		}
		addUserPageIncrementTrace(t, trace, []string{"userid", "type-bll", "query", "tables", "table1", "rows", "count", "null-ddl", "tables", "table2"})
	})
}

func addUserPageIncrementExistingSteps(t *testing.T, trace *[]string, count int32) LinkDesktopAddUserExistingSteps {
	t.Helper()
	mark := func(s string) { *trace = append(*trace, s) }
	classReads := int64(0)
	return LinkDesktopAddUserExistingSteps{
		NewBLL: func(instance legacy.Text) (any, error) { mark("link-bll"); return "bll", nil },
		ConvertToInt64: func(value legacy.Text) (int64, error) {
			if value.String() != "fetch-id" {
				t.Fatalf("cached id %v", value)
			}
			mark("convert")
			return 42, nil
		},
		GetModel: func(bll any, id int64) (any, error) {
			if bll != "bll" || id != 42 {
				t.Fatal("wrong fetch")
			}
			mark("fetch")
			return "model", nil
		},
		Static: LinkDesktopAddUserPageStaticSteps{ReadBookID: func() (legacy.Text, error) {
			mark("read-id")
			return legacy.TextFromString("fetch-id"), nil
		}},
		GetModelText: func(model any, property string) (legacy.Text, error) {
			if model != "model" {
				t.Fatal("wrong model")
			}
			mark("get:" + property)
			return legacy.Text{'T', 0xD800}, nil
		},
		GetModelInt64: func(model any, property string) (int64, error) {
			if model != "model" || property != "book_classid" {
				t.Fatal("wrong model class")
			}
			classReads++
			mark(fmt.Sprintf("class%d", classReads))
			return classReads, nil
		},
		Int64ToString: func(value int64) (legacy.Text, error) {
			mark(fmt.Sprintf("int-string%d", value))
			return legacy.TextFromString(fmt.Sprint(value)), nil
		},
		ExceptionMessage: func(err error) (legacy.Text, error) {
			mark("message")
			return legacy.TextFromString("native-message"), nil
		},
		Controls: LinkDesktopAddUserPageControls{
			Title:  func() (any, error) { mark("title-control"); return "title", nil },
			URL:    func() (any, error) { mark("url-control"); return "url", nil },
			Editor: func() (any, error) { mark("editor-control"); return "editor", nil },
			SetText: func(receiver any, value legacy.Text) error {
				if !reflect.DeepEqual(value, legacy.Text{'T', 0xD800}) {
					t.Fatalf("lossy text %v", value)
				}
				mark("set:" + receiver.(string))
				return nil
			},
			Dropdown: func() (any, error) { mark("ddl"); return "ddl", nil },
			Items: func(receiver any) (any, error) {
				if receiver != "ddl" {
					t.Fatal("wrong Items receiver")
				}
				mark("items")
				return "items", nil
			},
			ItemCount: func(receiver any) (int32, error) {
				if receiver != "items" {
					t.Fatal("wrong count receiver")
				}
				mark("items-count")
				return count, nil
			},
			SetSelectedValue: func(receiver any, value legacy.Text) error {
				if receiver != "ddl" || value.String() != "2" {
					t.Fatal("cached classid")
				}
				mark("selected-value")
				return nil
			},
			NewListItem: func(label, value legacy.Text) (any, error) {
				if !textEqual(label, "\u8bf7\u9009\u62e9") || value == nil || len(value) != 0 {
					t.Fatal("wrong placeholder")
				}
				mark("new-placeholder")
				return "placeholder", nil
			},
			InsertItem: func(receiver any, index int32, item any) error {
				if receiver != "items" || index != 0 || item != "placeholder" {
					t.Fatal("wrong placeholder insert")
				}
				mark("insert-placeholder")
				return nil
			},
			SetSelectedIndex: func(any, int32) error { t.Fatal("b must not set SelectedIndex"); return nil },
		},
	}
}

func TestLinkDesktopAddUserExistingIncrement(t *testing.T) {
	t.Run("partial-controls-and-fresh-model-class-values", func(t *testing.T) {
		var trace []string
		p := addUserPageIncrementExistingSteps(t, &trace, 1)
		value, err := LoadLinkDesktopAddUserExisting(addUserPageIncrementState(), p)
		if err != nil || value == nil || len(value) != 0 {
			t.Fatalf("b result %v/%v", value, err)
		}
		addUserPageIncrementTrace(t, trace, []string{"link-bll", "read-id", "read-id", "convert", "fetch", "title-control", "get:book_title", "set:title", "url-control", "get:book_pub", "set:url", "ddl", "items", "items-count", "class1", "int-string1", "ddl", "class2", "int-string2", "selected-value", "editor-control", "get:book_content", "set:editor"})
	})
	t.Run("zero-items-inserts-without-index-or-class-getter", func(t *testing.T) {
		var trace []string
		p := addUserPageIncrementExistingSteps(t, &trace, 0)
		if _, err := LoadLinkDesktopAddUserExisting(addUserPageIncrementState(), p); err != nil {
			t.Fatal(err)
		}
		addUserPageIncrementTrace(t, trace, []string{"link-bll", "read-id", "read-id", "convert", "fetch", "title-control", "get:book_title", "set:title", "url-control", "get:book_pub", "set:url", "ddl", "items", "items-count", "ddl", "items", "new-placeholder", "insert-placeholder", "editor-control", "get:book_content", "set:editor"})
	})
	t.Run("empty-id-still-constructs-bll", func(t *testing.T) {
		var trace []string
		p := addUserPageIncrementExistingSteps(t, &trace, 1)
		p.Static.ReadBookID = func() (legacy.Text, error) { trace = append(trace, "empty-id"); return legacy.Text{}, nil }
		if _, err := LoadLinkDesktopAddUserExisting(addUserPageIncrementState(), p); err != nil {
			t.Fatal(err)
		}
		addUserPageIncrementTrace(t, trace, []string{"link-bll", "empty-id"})
	})
	t.Run("missing-model-diagnostic-rereads-static", func(t *testing.T) {
		var trace []string
		p := addUserPageIncrementExistingSteps(t, &trace, 1)
		reads := 0
		p.Static.ReadBookID = func() (legacy.Text, error) {
			reads++
			if reads == 3 {
				return legacy.Text{'M', 0xD800}, nil
			}
			return legacy.TextFromString("fetch-id"), nil
		}
		p.GetModel = func(any, int64) (any, error) { var model *int; return model, nil }
		value, err := LoadLinkDesktopAddUserExisting(addUserPageIncrementState(), p)
		want := append(legacy.TextFromString("\u83b7\u53d6\u4e0d\u5230\u884c\u6807\u8bc6\u4e3a"), 'M', 0xD800)
		want = append(want, legacy.TextFromString("\u7684\u6570\u636e!")...)
		if err != nil || reads != 3 || !reflect.DeepEqual(value, want) {
			t.Fatalf("diagnostic %v/%v reads=%d", value, err, reads)
		}
	})
	t.Run("null-id-is-not-empty-and-convert-gets-null", func(t *testing.T) {
		var trace []string
		p := addUserPageIncrementExistingSteps(t, &trace, 1)
		p.Static.ReadBookID = func() (legacy.Text, error) { return nil, nil }
		p.ConvertToInt64 = func(value legacy.Text) (int64, error) {
			if value != nil {
				t.Fatal("null normalized")
			}
			return 0, nil
		}
		p.GetModel = func(bll any, id int64) (any, error) {
			if id != 0 {
				t.Fatal("Convert null must be passed through")
			}
			return nil, nil
		}
		value, err := LoadLinkDesktopAddUserExisting(addUserPageIncrementState(), p)
		if err != nil || !textEqual(value, "\u83b7\u53d6\u4e0d\u5230\u884c\u6807\u8bc6\u4e3a\u7684\u6570\u636e!") {
			t.Fatalf("null diagnostic %v/%v", value, err)
		}
	})
}

func TestLinkDesktopAddUserExistingFailuresIncrement(t *testing.T) {
	t.Run("native-selection-failure-keeps-title-url-not-editor", func(t *testing.T) {
		var trace []string
		p := addUserPageIncrementExistingSteps(t, &trace, 1)
		p.Controls.SetSelectedValue = func(any, legacy.Text) error {
			trace = append(trace, "selection-fault")
			return &LinkDesktopAddUserSaveException{TypeName: "System.ArgumentOutOfRangeException", Stage: "selected"}
		}
		value, err := LoadLinkDesktopAddUserExisting(addUserPageIncrementState(), p)
		if err != nil || value.String() != "native-message" {
			t.Fatalf("catch %v/%v", value, err)
		}
		addUserPageIncrementTrace(t, trace, []string{"link-bll", "read-id", "read-id", "convert", "fetch", "title-control", "get:book_title", "set:title", "url-control", "get:book_pub", "set:url", "ddl", "items", "items-count", "class1", "int-string1", "ddl", "class2", "int-string2", "selection-fault", "message"})
	})
	t.Run("null-title-evaluates-model-rhs-before-native-catch", func(t *testing.T) {
		var trace []string
		p := addUserPageIncrementExistingSteps(t, &trace, 1)
		p.Controls.Title = func() (any, error) { trace = append(trace, "null-title"); return nil, nil }
		value, err := LoadLinkDesktopAddUserExisting(addUserPageIncrementState(), p)
		if err != nil || value.String() != "native-message" {
			t.Fatalf("catch %v/%v", value, err)
		}
		addUserPageIncrementTrace(t, trace, []string{"link-bll", "read-id", "read-id", "convert", "fetch", "null-title", "get:book_title", "message"})
	})
	t.Run("pending-and-go-error-are-not-native-messages", func(t *testing.T) {
		for _, failure := range []error{errors.New("tool failure"), &LinkDesktopAddUserSaveException{TypeName: "System.Exception", Cause: ErrLinkDesktopAddUserPagePending}} {
			var trace []string
			p := addUserPageIncrementExistingSteps(t, &trace, 1)
			p.GetModel = func(any, int64) (any, error) { return nil, failure }
			if _, err := LoadLinkDesktopAddUserExisting(addUserPageIncrementState(), p); err != failure {
				t.Fatalf("swallowed failure %v", err)
			}
			for _, event := range trace {
				if event == "message" {
					t.Fatal("fabricated native message")
				}
			}
		}
	})
	t.Run("null-exception-message-fault-escapes-b-catch", func(t *testing.T) {
		var trace []string
		p := addUserPageIncrementExistingSteps(t, &trace, 1)
		p.NewBLL = func(legacy.Text) (any, error) {
			return nil, &LinkDesktopAddUserSaveException{TypeName: "System.Exception"}
		}
		p.ExceptionMessage = func(error) (legacy.Text, error) { return nil, nil }
		var native *LinkDesktopAddUserSaveException
		if _, err := LoadLinkDesktopAddUserExisting(addUserPageIncrementState(), p); !errors.As(err, &native) || native.Stage != "Exception.Message.ToString" {
			t.Fatalf("catch-handler fault %v", err)
		}
	})
}

func TestLinkDesktopAddUserPageFailureStateIncrement(t *testing.T) {
	t.Run("class-request-failure-retains-prior-book-assignment", func(t *testing.T) {
		s := addUserPageIncrementState()
		if err := s.Statics.WriteClassID(legacy.TextFromString("old-class")); err != nil {
			t.Fatal(err)
		}
		var trace []string
		p := addUserPageIncrementClock(&trace, false)
		p.CheckManager = func(legacy.Text) error { return nil }
		failure := errors.New("class request failed")
		p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
			if name.String() == "bookid" {
				return legacy.TextFromString("new-book"), nil
			}
			return nil, failure
		}
		if err := LoadLinkDesktopAddUserPage(s, p); err != failure {
			t.Fatalf("error: %v", err)
		}
		book, _ := s.Statics.ReadBookID()
		class, _ := s.Statics.ReadClassID()
		if book.String() != "new-book" || class.String() != "old-class" {
			t.Fatal("partial static assignment was rolled back")
		}
	})
	t.Run("unmatched-class-selection-is-not-caught-or-ignored", func(t *testing.T) {
		s := addUserPageIncrementState()
		s.Domain, s.LoadPageTime = legacy.TextFromString("old-domain"), legacy.TextFromString("old-time")
		var trace []string
		p := addUserPageIncrementClock(&trace, false)
		p.CheckManager = func(legacy.Text) error { return nil }
		p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
			if name.String() == "bookid" {
				return legacy.Text{}, nil
			}
			return legacy.TextFromString("unmatched"), nil
		}
		p.LoadTypes = func(*LinkDesktopAddUserPageState) error { return nil }
		p.Controls = LinkDesktopAddUserPageControls{
			Dropdown:    func() (any, error) { return "ddl", nil },
			Items:       func(any) (any, error) { return "items", nil },
			FindByValue: func(any, legacy.Text) (any, error) { var item *int; return item, nil },
			SetSelected: func(any, bool) error { t.Fatal("null item setter invoked"); return nil },
		}
		var native *LinkDesktopAddUserSaveException
		if err := LoadLinkDesktopAddUserPage(s, p); !errors.As(err, &native) || native.Stage != "ListItem.Selected" {
			t.Fatalf("fault: %v", err)
		}
		if s.Domain.String() != "old-domain" || s.LoadPageTime.String() != "old-time" {
			t.Fatal("page continued after uncaught selection fault")
		}
		addUserPageIncrementTrace(t, trace, []string{"now1", "page", "postback"})
	})
}

func TestLinkDesktopAddUserPageDefaultMethodsIncrement(t *testing.T) {
	s := addUserPageIncrementState()
	var trace []string
	p := addUserPageIncrementClock(&trace, false)
	p.CheckManager = func(legacy.Text) error { trace = append(trace, "manager"); return nil }
	p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
		if name.String() == "bookid" {
			return legacy.TextFromString("fetch-id"), nil
		}
		return legacy.Text{}, nil
	}
	p.Types = addUserPageIncrementTypeSteps(t, &trace, 1)
	p.Existing = addUserPageIncrementExistingSteps(t, &trace, 1)
	p.Existing.Static = LinkDesktopAddUserPageStaticSteps{}
	if err := LoadLinkDesktopAddUserPage(s, p); err != nil {
		t.Fatal(err)
	}
	if s.LoadPageTime.String() != "1,25" {
		t.Fatal("default method chain did not reach timer")
	}
	bind, fetch, editor, domain := -1, -1, -1, -1
	for i, event := range trace {
		switch event {
		case "bind":
			bind = i
		case "fetch":
			fetch = i
		case "set:editor":
			editor = i
		case "domain":
			domain = i
		}
	}
	if !(bind >= 0 && fetch > bind && editor > fetch && domain > editor) {
		t.Fatalf("default LoadType/b order: %v", trace)
	}
}
