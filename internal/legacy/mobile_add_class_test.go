package legacy

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"testing"
)

func TestOriginalMobileAddClassState(t *testing.T) {
	raw, err := os.ReadFile("../render/testdata/csharp_mobile_add_class.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Pages []struct {
			Query, Failure, Error string
			Identity              *int64
			Fields                map[string]string
			Events                []string
			TemplateCount         int `json:"template_count"`
		}
	}
	if err := json.Unmarshal(raw, &oracle); err != nil {
		t.Fatal(err)
	}
	if len(oracle.Pages) != 17 {
		t.Fatal("mobile Page_Load oracle incomplete")
	}
	for i, c := range oracle.Pages {
		values, err := ParseRequestValues(c.Query, nil, "utf-8")
		if err != nil {
			t.Fatal(err)
		}
		var events []string
		s, err := PrepareMobileAddClass(values, InputFilter{}, func() error {
			events = append(events, "gate:1000:00:")
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		failure := errors.New("probe:" + c.Failure)
		err = s.Save(func() (*int64, error) {
			// Only the test records the original T-SQL text. Production storage
			// must translate the structured fields, not execute this literal.
			v := func(key string) string { return s.Values[key].String() }
			sql := "insert into [class](childid,userid,classname,typeid,siteimg,adminusername,ismodel,ishidden,password,siterowremark,needmoney,submoney,allowuser)values(0,1000,'" + v("classname") + "'," + v("typeid") + ",'NetImages/no.gif','" + v("adminusername") + "'," + v("ismodel") + "," + v("ishidden") + ",'" + v("password") + "','" + v("siterowremark") + "','" + v("needMoney") + "','" + v("subMoney") + "','" + v("allowUser") + "');select @@IDENTITY"
			events = append(events, sql)
			if c.Failure == "insert" {
				return nil, failure
			}
			return c.Identity, nil
		}, func(rank string, id int64) error {
			events = append(events, "update [class] set rank="+rank+" where classid="+strconv.FormatInt(id, 10))
			if c.Failure == "rank" {
				return failure
			}
			return nil
		})
		if (c.Failure != "") != errors.Is(err, failure) {
			t.Fatalf("case %d callback failure propagation differs: %v", i, err)
		}
		if s.NeedsTemplates() {
			events = append(events, "templates")
		}
		// The real manager implementation is not stubbed into an HTTP route.
		if !reflect.DeepEqual(events, c.Events) {
			t.Fatalf("case %d state sequence differs: %q vs %q", i, events, c.Events)
		}
		fields := map[string]string{"action": s.Action, "INFO": s.Info}
		for key, value := range s.Values {
			fields[key] = value.String()
		}
		if !reflect.DeepEqual(fields, c.Fields) {
			t.Fatalf("case %d fields differ: %#v vs %#v", i, fields, c.Fields)
		}
		if s.NeedsTemplates() != (c.TemplateCount > 0) {
			t.Fatalf("case %d template branch differs", i)
		}
		if (c.Error != "") != (err != nil) {
			t.Fatalf("case %d original error branch differs", i)
		}
	}
}

func TestMobileAddClassUsesWAPFilterAndInternalStatus(t *testing.T) {
	values, err := ParseRequestValues("action=gomod&classname=%E2%82%AC%5Bsid%5D&typeid=4&ismodel=10&ishidden=0&INFO=OK", nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	s, err := PrepareMobileAddClass(values, InputFilter{Manager: false}, func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if s.Info != "" || s.Values["classname"].String() != "*[sid2]" {
		t.Fatal("request INFO accepted or Admin filter incorrectly used")
	}
}

func TestMobileAddClassGatePrecedesFormAndSave(t *testing.T) {
	values, err := ParseRequestValues("action=gomod&classname=valid&typeid=4&ismodel=10&ishidden=0", nil, "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	denied := errors.New("manager gate ended response")
	s, err := PrepareMobileAddClass(values, InputFilter{}, func() error { return denied })
	if !errors.Is(err, denied) || s.Action != "gomod" || len(s.Values) != 0 {
		t.Fatal("manager termination did not precede form/default preparation")
	}
	called := false
	if err := s.Save(func() (*int64, error) {
		called = true
		return nil, nil
	}, func(string, int64) error {
		called = true
		return nil
	}); err != nil || called {
		t.Fatal("terminated preparation reached a storage callback")
	}
}
