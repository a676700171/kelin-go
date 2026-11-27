package repository

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPToGroupBuyStorageNativeDateSelectEvidence(t *testing.T) {
	raw, err := os.ReadFile("../legacy/testdata/sql_group_buy_date.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "A06FC8471FDB1A005CDFF2C31C91B028934B5D93E0D7754929299605F3851BA7" {
		t.Fatal("closed native membership date evidence changed", err)
	}
	var f struct {
		Complete   bool
		SelectOnly bool `json:"select_only"`
		Writes     int
		Values     int
		Commands   []string
		Before     json.RawMessage `json:"source_before"`
		After      json.RawMessage `json:"source_after"`
		Session    counterSQLDataset
		Cases      []struct {
			Text, Mode string
			Dataset    *counterSQLDataset
			Exception  *struct {
				Type   string
				Number int `json:"sql_number"`
			}
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if !f.Complete || !f.SelectOnly || f.Writes != 0 || f.Values != 68 || len(f.Cases) != 204 || len(f.Commands) != 411 || !reflect.DeepEqual(f.Before, f.After) {
		t.Fatal("native SELECT scope/source protection differs")
	}
	for _, command := range f.Commands {
		if !strings.HasPrefix(command, "SELECT ") {
			t.Fatal("non-SELECT in closed native evidence")
		}
	}
	if len(f.Session.Tables) != 1 || len(f.Session.Tables[0].Rows) != 1 {
		t.Fatal("native session missing")
	}
	session := f.Session.Tables[0].Rows[0]
	if len(session) != 4 || session[0].Text.String() != "us_english" || session[1].Number != "1" || session[2].Number != "0" || session[3].Number != "0" {
		t.Fatal("native session options differ")
	}
	matched, pending, zero, failures := 0, 0, 0, 0
	for _, c := range f.Cases {
		if c.Mode == "zero" {
			zero++
			if c.Exception != nil || c.Dataset == nil || len(c.Dataset.Tables) != 1 || len(c.Dataset.Tables[0].Rows) != 0 {
				t.Fatal("original zero-row date conversion evaluated", c.Text)
			}
			continue
		}
		if c.Mode != "scalar" && c.Mode != "derived" {
			t.Fatal("unknown native conversion mode")
		}
		if c.Exception != nil {
			failures++
			if c.Exception.Type != "System.Data.SqlClient.SqlException" || (c.Exception.Number != 241 && c.Exception.Number != 242) {
				t.Fatal("native error evidence differs", c.Text)
			}
		}
		source := strings.Replace(groupBuyUpdate, "2100/2/28 23:59:59", c.Text, 1)
		plan, err := planWAPToGroupBuyWrite(legacy.TextFromString(source))
		if err != nil {
			pending++
			if !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
				t.Fatal("unsupported SQL domain fabricated a native error", err)
			}
			continue
		}
		matched++
		if c.Exception != nil || c.Dataset == nil || len(c.Dataset.Tables) != 1 || len(c.Dataset.Tables[0].Rows) != 1 || len(c.Dataset.Tables[0].Rows[0]) != 1 {
			t.Fatal("candidate accepted native failure", c.Text)
		}
		cell := c.Dataset.Tables[0].Rows[0][0]
		date, err := time.Parse("2006-01-02 15:04:05", plan.args[3].(string))
		if err != nil || cell.Kind != "System.DateTime" || cell.DateKind != "Unspecified" || (date.Unix()+62135596800)*10000000 != cell.Ticks {
			t.Fatal("candidate civil SQL date differs", c.Text, err)
		}
	}
	if matched != 114 || pending != 22 || zero != 68 || failures != 14 {
		t.Fatal("native date domain inventory differs", matched, pending, zero, failures)
	}
}
