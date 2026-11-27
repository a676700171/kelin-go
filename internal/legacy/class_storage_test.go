package legacy

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestClassStorageAgainstOriginalSQLServer(t *testing.T) {
	raw, err := os.ReadFile("../render/testdata/csharp_add_class.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Literals []struct{ Input, Result string }
		Lengths  []struct {
			Input  string
			Result *string
			Error  *int `json:"error_number"`
		}
		Dates []struct {
			Input  string
			Result *string
			Error  *int `json:"error_number"`
		}
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	for _, c := range v.Literals {
		got, err := ClassSQLText(TextFromString(c.Input), 0)
		if err != nil || got != c.Result {
			t.Fatalf("non-N literal %q: %q, %v", c.Input, got, err)
		}
	}
	for _, c := range v.Lengths {
		got, err := ClassSQLText(TextFromString(c.Input), 50)
		if (err != nil) != (c.Error != nil) || c.Result != nil && got != *c.Result {
			t.Fatal("original nvarchar assignment differs", c.Input, got, err)
		}
	}
	for _, c := range v.Dates {
		at, err := time.ParseInLocation("2006-01-02T15:04:05", c.Input, Shanghai())
		if err != nil {
			t.Fatal(err)
		}
		got, err := ClassCreatedTime(at)
		if (err != nil) != (c.Error != nil) || c.Result != nil && got.Format("2006-01-02 15:04:05.000") != *c.Result {
			t.Fatal("original getdate/smalldatetime assignment differs", c.Input, got, err)
		}
	}
}
