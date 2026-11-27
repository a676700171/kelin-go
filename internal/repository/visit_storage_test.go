package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"kelin-go/internal/legacy"
)

func TestOriginalVisitCounterAndLevel(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_visit_storage.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Counts []struct {
			Row       []struct{ Field, Type, Value string }
			NoRows    bool `json:"no_rows"`
			FailQuery bool `json:"fail_query"`
			Result    map[string]*string
			Exception *string
		}
		Levels []struct {
			Value  string
			Key    int
			Result int64
		}
	}
	if err = json.Unmarshal(raw, &oracle); err != nil || len(oracle.Counts) != 122 || len(oracle.Levels) != 40 {
		t.Fatal("original visit storage evidence incomplete", err)
	}
	for _, c := range oracle.Levels {
		if got := legacy.LevelRegular(c.Value, c.Key); got != c.Result {
			t.Fatalf("original level key %d differs: %d != %d", c.Key, got, c.Result)
		}
	}
	fieldNames := strings.Split("StartCount,VID,VToday,VYesterday,VTotal,VStartTime,VDate,VTotal1,VIP,VMonth,VNowMonth,VPreMonth,VYear,VNowYear,VWeek,VWeekNum,VUser,VPass,VEmail,VTitle,VURL,VContent,VBanzhu,VRegTime,HangBiaoShi", ",")
	for i, c := range oracle.Counts {
		if c.NoRows || c.FailQuery {
			continue // Separate query tests cover missing rows and errors.
		}
		var cells [25]sql.NullString
		for n, cell := range c.Row {
			value := cell.Value
			if cell.Type == "datetime" {
				value = strings.ReplaceAll(value, "T", " ")
			}
			cells[n] = sql.NullString{String: value, Valid: cell.Type != "null"}
		}
		model, err := decodeVisiteCount(cells)
		if c.Exception != nil {
			if err == nil {
				t.Fatalf("counter state %d expected original %s", i, *c.Exception)
			}
			continue
		}
		if err != nil {
			t.Fatalf("counter state %d: %v", i, err)
		}
		v := reflect.ValueOf(*model)
		for n, name := range fieldNames {
			var got string
			switch value := v.FieldByName(name).Interface().(type) {
			case int64:
				got = strconv.FormatInt(value, 10)
			case string:
				got = value
			case time.Time:
				got = value.Format("2006-01-02T15:04:05.0000000")
			}
			expected := c.Result[c.Row[n].Field]
			if expected == nil || got != *expected {
				t.Fatalf("counter state %d, %s: got %q original %v", i, name, got, expected)
			}
		}
	}
}

func TestTranslateAllOriginalVisitStatements(t *testing.T) {
	raw, err := os.ReadFile("../legacy/testdata/csharp_wap_visit.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct{ Cases []struct{ Events []string } }
	if err = json.Unmarshal(raw, &oracle); err != nil || len(oracle.Cases) != 896 {
		t.Fatal("original visit sequence evidence incomplete", err)
	}
	count := 0
	for i, c := range oracle.Cases {
		for _, event := range c.Events {
			if !strings.HasPrefix(event, "sql:") {
				continue
			}
			query, _, err := parseVisitSQL(strings.TrimPrefix(event, "sql:"))
			if err != nil || query == "" || strings.Contains(query, "getdate()") || strings.Contains(query, "[user]") {
				t.Fatalf("original visit statement %d: %q %v", i, query, err)
			}
			count++
		}
	}
	if count != 1667 {
		t.Fatal("original statement coverage incomplete", count)
	}
}

func TestOriginalVisitOnlineAndElapsedQueries(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_visit_storage.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Users []struct {
			Online    bool
			Unit      string
			Value     *string
			NoRows    bool `json:"no_rows"`
			FailQuery bool `json:"fail_query"`
			Result    json.RawMessage
			Exception *string
		}
	}
	if err = json.Unmarshal(raw, &oracle); err != nil || len(oracle.Users) != 224 {
		t.Fatal("original user DAL evidence incomplete", err)
	}
	for i, c := range oracle.Users {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		r := Users{DB: db, Timeout: time.Second}
		queries := c.Online || c.Unit == "n" || c.Unit == "ss"
		if queries {
			query := "SELECT fid FROM fcount WHERE fip=? AND fuserid=? AND userid=? LIMIT 1"
			column := "fid"
			if !c.Online {
				column = "n"
				if c.Unit == "n" {
					query = "SELECT TIMESTAMPDIFF(MINUTE,lastlogintime," + visitMinuteClockSQL("CURRENT_TIMESTAMP(6)") + ") FROM `user` WHERE siteid=? AND userid=?"
				} else {
					query = "SELECT TIMESTAMPDIFF(SECOND,ftime,DATE_FORMAT(" + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ",'%Y-%m-%d %H:%i:%s')) FROM fcount WHERE fip=? AND fuserid=? AND userid=? LIMIT 1"
				}
			}
			expect := mock.ExpectQuery(regexp.QuoteMeta(query))
			if !c.Online && c.Unit == "n" {
				expect.WithArgs(int64(1000), int64(1000))
			} else {
				expect.WithArgs("ip-probe", int64(1000), int64(1000))
			}
			if c.FailQuery {
				expect.WillReturnError(errors.New("probe database failure"))
			} else {
				rows := sqlmock.NewRows([]string{column})
				if !c.NoRows {
					if c.Value == nil {
						rows.AddRow(nil)
					} else {
						rows.AddRow(*c.Value)
					}
				}
				expect.WillReturnRows(rows)
			}
		}
		var result any
		if c.Online {
			result, err = r.VisitOnline(context.Background(), "1000", "1000", "ip-probe")
		} else {
			result, err = r.VisitActionTime(context.Background(), "1000", "1000", "ip-probe", c.Unit)
		}
		if (err != nil) != (c.Exception != nil) {
			t.Fatalf("user DAL state %d error differs: %v, original %v", i, err, c.Exception)
		}
		if err == nil {
			got, _ := json.Marshal(result)
			if string(got) != string(c.Result) {
				t.Fatalf("user DAL state %d result %s != %s", i, got, c.Result)
			}
		}
		if err = mock.ExpectationsWereMet(); err != nil {
			t.Fatal(i, err)
		}
		db.Close()
	}
}

func TestVisitSQLDoesNotChangeUnsupportedExpressionsIntoData(t *testing.T) {
	for _, source := range []string{
		"update [user] set LoginTimes=LoginTimes+1*2 where userid=1000",
		"update fcount set classname='unclosed where userid=1000",
		"update [user] set LastLoginIP='x';update [user] set expR=999 where userid=1000",
		"update [user] set LoginTimes=LoginTimes+1 where userid=1000\x00",
	} {
		if _, _, err := parseVisitSQL(source); err == nil {
			t.Fatalf("unsupported original SQL was silently accepted: %q", source)
		}
	}
	query, args, err := parseVisitSQL("update fcount set userid=1000,nickname='O''Hara',classid=7,classname='中文😀',ftime=getdate() where fip='ip' and fuserid=1000 and userid=1000")
	if err != nil || !strings.Contains(query, "`nickname`=?") || args[1] != "O'Hara" {
		t.Fatal("original doubled quote semantics differ", query, args, err)
	}
	converted, err := legacy.ClassSQLText(legacy.TextFromString("中文😀"), 0)
	if err != nil || args[3] != converted {
		t.Fatal("non-N literal CP936 was skipped", args, err)
	}
}

func TestVisitSQLRequiresReplayedStatementShapes(t *testing.T) {
	for _, source := range []string{
		"insert into fcount (fuser) values ('owner')",
		"insert into wap_log (siteid,oper_userid) values (1000,1000)",
		"update [user] set LastLoginIP='ip',LoginTimes=LoginTimes+100,LastLoginTime=getdate() where userid=1000 and userid=1000",
		"update [user] set LoginTimes=LoginTimes+100,LastLoginIP='ip',LastLoginTime=getdate() where userid=1000",
		"update fcount set userid=1000,nickname='name',classid=0,classname='action',ftime=getdate() where userid=1000 and fuserid=1000 and fip='ip'",
		"update vcount set vtoday=vtoday+1,vtotal=vtotal+1,vnowyear=vnowyear+1,vweek=vweek+1 where vuser='owner'",
		"update vcount set vtoday=vtoday+1,vtotal=vtotal+1,vnowmonth=vnowmonth+1,vnowyear=vnowyear+1,vweek=vweek+1,vstarttime=getdate(),vstarttime=getdate() where vuser='owner'",
	} {
		if _, _, err := parseVisitSQL(source); !errors.Is(err, ErrVisitSQLPending) {
			t.Fatalf("unreplayed visit shape was accepted: %q: %v", source, err)
		}
	}
}
