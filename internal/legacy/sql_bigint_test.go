package legacy

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"
)

func TestSQLBigIntAgainstOriginalDALAttachment(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_sql_bigint.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "A2972208E0F115BEC0254F310A41E837E7C1A3A51623287AB9AAF9FF67314278" {
		t.Fatal("original SQL parameter evidence missing or changed", err)
	}
	var e struct {
		DALAttachment bool `json:"dal_attachment"`
		Cases         []struct {
			Input            Text
			Result, Type     *string
			Errors, Messages []string
		}
	}
	if err := json.Unmarshal(raw, &e); err != nil || !e.DALAttachment || len(e.Cases) != 118 {
		t.Fatal("incomplete original parameter evidence", err)
	}
	for i, c := range e.Cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			value, err := CoerceSQLBigInt(c.Input)
			if c.Input == nil {
				if err != nil || value != nil || c.Type == nil || *c.Type != "System.DBNull" || len(c.Errors) != 0 {
					t.Fatal("original null-to-DBNull attachment differs", err)
				}
				return
			}
			if len(c.Errors) != 0 {
				var conversion *SQLBigIntConversionError
				if !errors.As(err, &conversion) || value != nil || !reflect.DeepEqual(c.Errors, []string{conversion.CLRType(), conversion.CLRType()}) || !reflect.DeepEqual(c.Messages, []string{conversion.Error(), conversion.InnerMessage()}) {
					t.Fatal("original SqlClient conversion exception differs", err)
				}
				return
			}
			if err != nil || value == nil || c.Type == nil || *c.Type != "System.Int64" || c.Result == nil || strconv.FormatInt(*value, 10) != *c.Result {
				t.Fatal("original BigInt conversion differs", err)
			}
		})
	}
}
