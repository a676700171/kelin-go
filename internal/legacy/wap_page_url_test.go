package legacy

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	"kelin-go/internal/clrculture"
)

func TestOriginalWAPPageURL(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_page_url.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Cases []struct{ Path, Query, Form, Result string }
	}
	if err = json.Unmarshal(raw, &oracle); err != nil {
		t.Fatal(err)
	}
	if len(oracle.Cases) != 198 {
		t.Fatal("original page URL evidence incomplete")
	}
	for i, c := range oracle.Cases {
		values, err := ParseRequestValues(c.Query, []byte(c.Form), "utf-8")
		if err != nil {
			t.Fatal(err)
		}
		got, err := WAPPageURL(TextFromString(c.Path), values, TextFromString("1000"))
		if err != nil || got.String() != c.Result {
			t.Fatalf("case %d: err=%v\ngot %q\nwant %q", i, err, got.String(), c.Result)
		}
	}
}

func TestWAPPageURLPendingCultureBoundary(t *testing.T) {
	values, _ := ParseRequestValues("%E2%84%AA=x", nil, "utf-8")
	if _, err := WAPPageURL(TextFromString("/Admin/addClassWAP.aspx"), values, TextFromString("1000")); !errors.Is(err, ErrWAPPageURLSearchPending) {
		t.Fatal(err)
	}
}

func TestOriginalWAPPageURLWithCultureIndexOf(t *testing.T) {
	resource := os.Getenv("KELIN_TEST_NLS_TABLE")
	if resource == "" {
		t.Skip("original NLS resource required")
	}
	engine, err := clrculture.LoadFile(resource)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("testdata/csharp_wap_page_url.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Cases []struct{ Path, Query, Form, Result string }
	}
	if err := json.Unmarshal(raw, &oracle); err != nil || len(oracle.Cases) != 198 {
		t.Fatal("original page URL evidence incomplete", err)
	}
	for i, tc := range oracle.Cases {
		values, err := ParseRequestValues(tc.Query, []byte(tc.Form), "utf-8")
		if err != nil {
			t.Fatal(err)
		}
		got, err := WAPPageURLWithCultureIndexOf(TextFromString(tc.Path), values, TextFromString("1000"), func(source, value Text) (int, error) { return engine.IndexOf(source, value) })
		if err != nil || got.String() != tc.Result {
			t.Fatalf("original culture case %d differs: got=%q err=%v want=%q", i, got.String(), err, tc.Result)
		}
	}
}

func TestWAPPageURLCultureSearchFailureIsPreserved(t *testing.T) {
	values, err := ParseRequestValues("", []byte("g=%E7%99%BB+%E5%BD%95"), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	stop := errors.New("original culture search boundary failed")
	calls := 0
	_, err = WAPPageURLWithCultureIndexOf(TextFromString("/waplogin.aspx"), values, TextFromString("1000"), func(source, value Text) (int, error) {
		calls++
		if source == nil || value.String() != "sid=" {
			t.Fatal("original full-segment search arguments changed")
		}
		return 0, stop
	})
	if err != stop || calls != 1 {
		t.Fatal("culture failure was swallowed or later searches continued", err, calls)
	}
}
