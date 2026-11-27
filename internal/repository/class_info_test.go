package repository

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type classInfoFixture struct {
	adminFixture
	SiteID, ClassID int64
}

func classInfoFixtures(t *testing.T) ([]classInfoFixture, string) {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_class_info.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Cases   []classInfoFixture
		ViewSQL string `json:"view_sql"`
	}
	if err = json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Cases) != 188 || f.ViewSQL == "" {
		t.Fatal("original class evidence incomplete")
	}
	return f.Cases, f.ViewSQL
}

func TestClassInfoRecoveredView(t *testing.T) {
	_, view := classInfoFixtures(t)
	s := strings.ToLower(view)
	s = s[strings.Index(s, "select "):]
	s = strings.NewReplacer("dbo.class.", "c.", "dbo.systype.", "s.", "dbo.class", "class c", "dbo.systype", "systype s", "[position]", "position").Replace(s)
	if normalizeUASQL(s) != normalizeUASQL(strings.ReplaceAll(classInfoView, "`", "")) {
		t.Fatal("class view changed beyond aliases/quoting")
	}
}

func TestClassInfoAgainstOriginalDAL(t *testing.T) {
	cases, _ := classInfoFixtures(t)
	failure := errors.New("query failure")
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			if len(c.Row) != 29 || len(c.Result.Events) == 0 {
				t.Fatal("missing class evidence")
			}
			q := c.Result.Events[0]
			if q.Kind != "query" || q.CommandType != "Text" || len(q.Parameters) != 2 {
				t.Fatal("original query boundary changed")
			}
			for i, arg := range []struct {
				name string
				id   int64
			}{{"@siteid", c.SiteID}, {"@classid", c.ClassID}} {
				p := q.Parameters[i]
				if p.Name != arg.name || p.Type != "BigInt" || p.Value == nil || *p.Value != strconv.FormatInt(arg.id, 10) {
					t.Fatal("class parameter boundary changed")
				}
			}
			original := normalizeUASQL(q.SQL)
			original = strings.Replace(original, "select top 1 ", "select ", 1)
			original = strings.Replace(original, "classsystypeview a", "("+normalizeUASQL(strings.ReplaceAll(classInfoView, "`", ""))+") as a", 1)
			original = strings.ReplaceAll(strings.ReplaceAll(original, "@siteid", "?"), "@classid", "?") + " limit 1"
			if original != normalizeUASQL(strings.ReplaceAll(classInfoByID, "`", "")) {
				t.Fatal("class query translation differs")
			}
			repo, mock := testRepo(t)
			expect := mock.ExpectQuery(classInfoByID).WithArgs(c.SiteID, c.ClassID)
			if c.FailQuery {
				expect.WillReturnError(failure)
			} else {
				expect.WillReturnRows(adminRows(t, c.adminFixture))
			}
			model, err := repo.GetClassInfo(context.Background(), c.SiteID, c.ClassID)
			var exception *string
			name := ""
			switch {
			case err == nil:
			case errors.Is(err, failure):
				name = "System.InvalidOperationException"
			case errors.Is(err, legacy.ErrCLRFormat):
				name = "System.FormatException"
			case errors.Is(err, legacy.ErrCLROverflow):
				name = "System.OverflowException"
			default:
				t.Fatalf("unexpected class error %v", err)
			}
			if name != "" {
				exception = &name
			}
			if !reflect.DeepEqual(exception, c.Result.Exception) {
				t.Fatal("original class exception differs", err)
			}
			var got map[string]*string
			if model != nil {
				got = legacyModelValues(*model)
			}
			if !reflect.DeepEqual(got, c.Result.Model) {
				t.Fatalf("class model differs\ngot %#v\nwant %#v", got, c.Result.Model)
			}
		})
	}
}
