package httpapp

import (
	"errors"
	"testing"

	"kelin-go/internal/legacy"
)

func globalForumTestValues(values ...string) legacy.Values {
	out := make(legacy.Values, 0, len(values)/2)
	for i := 0; i < len(values); i += 2 {
		out = append(out, legacy.Parameter{Name: legacy.TextFromString(values[i]), Value: legacy.TextFromString(values[i+1])})
	}
	return out
}

func globalForumIdentityHTML(text legacy.Text) (legacy.Text, error) {
	return append(legacy.Text{}, text...), nil
}

func TestNativeAdminGlobalForumInputsDefaultsKeepAllStatuses(t *testing.T) {
	filter, state, err := (NativeAdminGlobalForumInputs{ToHTML: globalForumIdentityHTML}).Parse()
	if err != nil || filter.Check != nil || filter.ClassID != nil || filter.SiteID != nil || filter.Page != 1 || filter.PageSize != 15 || filter.OrderField != "id" || filter.OrderType != 1 || state.PageSize != 15 {
		t.Fatalf("unexpected default: %+v %v", filter, err)
	}
}

func TestNativeAdminGlobalForumInputsAliasesControlPrecedence(t *testing.T) {
	in := NativeAdminGlobalForumInputs{ToHTML: globalForumIdentityHTML, Values: legacy.RequestValues{
		Form:  globalForumTestValues("TextBox1", "9", "TextBox3", "8", "classid", "", "tositeid", "-7", "TextBox2", "foo_%", "DropDownList1", "0"),
		Query: globalForumTestValues("classid", "0", "tositeid", "1000"),
	}}
	filter, _, err := in.Parse()
	if err != nil || filter.ClassID == nil || *filter.ClassID != 0 || filter.SiteID == nil || *filter.SiteID != -7 || filter.Check == nil || *filter.Check != 0 || filter.Keyword != "foo_%" {
		t.Fatalf("wrong alias precedence: %+v %v", filter, err)
	}
}

func TestNativeAdminGlobalForumInputsSearchVersusReviewPredicate(t *testing.T) {
	for _, command := range []string{"", "Check", "UnCheck"} {
		form := globalForumTestValues("bt_DoSearch", "Search", "TextBox2", " q ")
		if command != "" {
			form = append(form, globalForumTestValues("CommandType", command)...)
		}
		filter, _, err := (NativeAdminGlobalForumInputs{Values: legacy.RequestValues{Form: form}, ToHTML: globalForumIdentityHTML}).Parse()
		if err != nil || filter.Keyword != "q" || filter.SearchEvent != (command == "") {
			t.Fatalf("predicate mode %q: %+v %v", command, filter, err)
		}
	}
}

func TestNativeAdminGlobalForumInputsSortRetainsDirectionAndToggles(t *testing.T) {
	for _, test := range []struct {
		field, direction string
		want             int
	}{{"book_re", "", 1}, {"book_date", "", 0}, {"book_re", "0", 0}} {
		query := globalForumTestValues("sort", test.field)
		if test.direction != "" {
			query = append(query, globalForumTestValues("direction", test.direction)...)
		}
		in := NativeAdminGlobalForumInputs{Values: legacy.RequestValues{Query: query}, ToHTML: globalForumIdentityHTML, State: NativeAdminGlobalForumControlState{PageSize: 25, OrderField: "book_re", OrderType: 0}}
		filter, _, err := in.Parse()
		if err != nil || filter.OrderField != test.field || filter.OrderType != test.want {
			t.Fatalf("sort: %+v %v", filter, err)
		}
	}
}

func TestNativeAdminGlobalForumInputsPagingNoInventedHundredLimit(t *testing.T) {
	query := globalForumTestValues("page", "3", "pagesize", "500")
	form := globalForumTestValues("bt_go", "Go", "tb_page", " 2 ", "tb_pagecount", " 200 ")
	filter, state, err := (NativeAdminGlobalForumInputs{Values: legacy.RequestValues{Form: form, Query: query}, ToHTML: globalForumIdentityHTML}).Parse()
	if err != nil || filter.Page != 2 || filter.PageSize != 200 || state.PageSize != 200 {
		t.Fatalf("paging: %+v %v", filter, err)
	}
}

func TestNativeAdminGlobalForumInputsReviewKeepsPagerAndSearchIgnoresAliases(t *testing.T) {
	form := globalForumTestValues("CommandType", "Check", "tb_page", "2", "tb_pagecount", "200")
	filter, _, err := (NativeAdminGlobalForumInputs{Values: legacy.RequestValues{Form: form}, State: NativeAdminGlobalForumControlState{Page: 3, PageSize: 25}, ToHTML: globalForumIdentityHTML}).Parse()
	if err != nil || filter.Page != 3 || filter.PageSize != 25 {
		t.Fatalf("review changed untouched pager: %+v %v", filter, err)
	}
	form = globalForumTestValues("bt_DoSearch", "Search", "TextBox1", "9", "TextBox3", "8", "classid", "3", "tositeid", "4")
	filter, _, err = (NativeAdminGlobalForumInputs{Values: legacy.RequestValues{Form: form}, ToHTML: globalForumIdentityHTML}).Parse()
	if err != nil || filter.ClassID == nil || *filter.ClassID != 9 || filter.SiteID == nil || *filter.SiteID != 8 {
		t.Fatalf("search acquired bindData alias overrides: %+v %v", filter, err)
	}
}

func TestNativeAdminGlobalForumInputsRejectMalformedAndFilterFailure(t *testing.T) {
	for _, values := range [][]string{{"sort", "book_title"}, {"direction", "2"}, {"page", "0"}, {"pagesize", "-1"}, {"classid", "1 OR 1=1"}, {"status", "deleted"}, {"page", "2147483648"}} {
		_, _, err := (NativeAdminGlobalForumInputs{Values: legacy.RequestValues{Query: globalForumTestValues(values...)}, ToHTML: globalForumIdentityHTML}).Parse()
		if !errors.Is(err, ErrNativeAdminGlobalForumInput) {
			t.Fatalf("accepted %v", values)
		}
	}
	_, _, err := (NativeAdminGlobalForumInputs{ToHTML: func(legacy.Text) (legacy.Text, error) { return nil, errors.New("filter unavailable") }}).Parse()
	if !errors.Is(err, ErrNativeAdminGlobalForumInput) {
		t.Fatal("missing filter accepted")
	}
}
