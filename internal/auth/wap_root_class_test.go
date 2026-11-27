package auth

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func TestOriginalWAPRootClass(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_root_class.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Cases []struct {
			ClassID, SID1, SID string
			SiteName           string `json:"site_name"`
			Initial, Result    map[string]string
			SameModel          bool `json:"same_model"`
		}
	}
	if err = json.Unmarshal(raw, &oracle); err != nil {
		t.Fatal(err)
	}
	if len(oracle.Cases) != 72 {
		t.Fatal("original root evidence incomplete")
	}
	for i, c := range oracle.Cases {
		model := &ClassInfo{}
		typ, v := reflect.TypeOf(*model), reflect.ValueOf(model).Elem()
		for n := 0; n < v.NumField(); n++ {
			text, ok := c.Initial[typ.Field(n).Tag.Get("legacy")]
			if !ok {
				t.Fatal("missing original model property")
			}
			field := v.Field(n)
			switch field.Interface().(type) {
			case string:
				field.SetString(text)
			case int64:
				value, err := strconv.ParseInt(text, 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				field.SetInt(value)
			case time.Time:
				value, err := time.ParseInLocation("2006-01-02T15:04:05.9999999", text, legacy.Shanghai())
				if err != nil {
					t.Fatal(err)
				}
				field.Set(reflect.ValueOf(value))
			}
		}
		s := WAPClassContext{Class: model, ClassID: c.ClassID, SID1: c.SID1, SID2: "-5-0-0-0-390"}
		err := ApplyWAPRootClass(&s, &SiteInfo{SiteName: c.SiteName, SitePosition: "right", SiteImg: "site.gif", SiteUpTip: "[br]top", SiteDownTip: "[br]down", SiteRowRemark: "row", SiteListFlag: 2})
		if err != nil || !c.SameModel || s.Class != model || s.SID != c.SID {
			t.Fatalf("root state %d: identity/SID changed %+v, %v", i, s, err)
		}
		got := map[string]string{}
		for n := 0; n < v.NumField(); n++ {
			var text string
			switch f := v.Field(n).Interface().(type) {
			case string:
				text = f
			case int64:
				text = strconv.FormatInt(f, 10)
			case time.Time:
				text = f.Format("2006-01-02T15:04:05.0000000")
			}
			got[typ.Field(n).Tag.Get("legacy")] = text
		}
		if !reflect.DeepEqual(got, c.Result) {
			t.Fatalf("root state %d differs\ngot %#v\nwant %#v", i, got, c.Result)
		}
	}
}

func TestWAPRootClassNullOrder(t *testing.T) {
	s := WAPClassContext{ClassID: "0", SID1: "token", SID2: "-5"}
	if err := ApplyWAPRootClass(&s, &SiteInfo{}); !errors.Is(err, ErrWAPRootClassNull) || s.SID != "token-5" {
		t.Fatal(s, err)
	}
	model := &ClassInfo{ClassID: 42, ParentID: 4, IsModel: 10, Admin: "1000", Name: "old"}
	s.Class = model
	if err := ApplyWAPRootClass(&s, nil); !errors.Is(err, ErrWAPRootClassNull) || model.ClassID != 0 || model.ParentID != 0 || model.Admin != "" || model.Name != "old" {
		t.Fatal(s, err)
	}
}
