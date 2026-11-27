package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPCodeWEBOriginalDatasetAndConcatenation(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_code_web.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "CDE33EE2C125DA03A3046CC7C8F7B74BB66764E33B1272565517C1A45E703545" {
		t.Fatal("original code WEB evidence changed", err)
	}
	type query struct {
		Connection, SQL legacy.Text
		Command         string
	}
	var fixture struct {
		Direct []struct {
			Connection, Instance, ID, Site, Result legacy.Text
			NullWML                                bool `json:"null_wml"`
			Profile                                int
			Exception                              *string
			Queries                                []query
			Remaining                              []int `json:"remaining_rows"`
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Direct) != 1080 {
		t.Fatal("incomplete original code WEB evidence", err)
	}
	for n, c := range fixture.Direct {
		var data *WAPTitleDataset
		queries := []query{}
		queryData := func(sql legacy.Text) (*WAPTitleDataset, error) {
			queries = append(queries, query{c.Connection, sql, "Text"})
			if c.Profile == 7 {
				return nil, errors.New("bounded dataset failure")
			}
			if c.Profile == 3 {
				return nil, nil
			}
			data = &WAPTitleDataset{Tables: [][]map[string]legacy.Text{}}
			if c.Profile == 4 {
				return data, nil
			}
			row := map[string]legacy.Text{"htmlcontent": append(legacy.TextFromString("body<&中"), 0xd800, '$', '2')}
			data.Tables = [][]map[string]legacy.Text{{row}}
			switch c.Profile {
			case 1:
				row["htmlcontent"] = legacy.Text{}
			case 2:
				data.Tables = [][]map[string]legacy.Text{{}, {{"other": legacy.TextFromString("clear witness")}}}
			case 5:
				delete(row, "htmlcontent")
				row["missing"] = legacy.TextFromString("not htmlcontent")
			case 6:
				data.Tables[0] = append(data.Tables[0], map[string]legacy.Text{"htmlcontent": legacy.TextFromString("ignored second row")})
			case 8:
				row["htmlcontent"] = legacy.TextFromString("12.3400")
			}
			return data, nil
		}
		w := &WAPWMLContext{SiteID: c.Site}
		if c.NullWML {
			w = nil
		}
		got, err := GetWAPCodeWEB(c.ID, w, queryData)
		var exception *string
		if err != nil {
			name := "unclassified"
			switch {
			case errors.Is(err, legacy.ErrCLRNullString):
				name = "System.NullReferenceException"
			case errors.Is(err, ErrWAPCodeIndex):
				name = "System.IndexOutOfRangeException"
			case errors.Is(err, ErrWAPCodeColumn):
				name = "System.ArgumentException"
			case c.Profile == 7:
				name = "System.InvalidOperationException"
			}
			exception = &name
		}
		var remaining []int
		if data != nil {
			remaining = []int{}
			for _, table := range data.Tables {
				remaining = append(remaining, len(table))
			}
		}
		if !reflect.DeepEqual(got, c.Result) || !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(queries, c.Queries) || !reflect.DeepEqual(remaining, c.Remaining) {
			t.Fatalf("original GetCode_WEB %d profile=%d differs: output=%v/%v error=%v/%v queries=%v/%v remaining=%v/%v", n, c.Profile, got, c.Result, exception, c.Exception, queries, c.Queries, remaining, c.Remaining)
		}
	}
}
