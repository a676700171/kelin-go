package repository

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type userVisitClockCase struct {
	Start         string
	ClockInput    string `json:"clock_input"`
	StartType     string `json:"start_type"`
	RawClockType  string `json:"raw_clock_type"`
	CastClockType string `json:"cast_clock_type"`
	Seconds       int
	Microseconds  int
	Dataset       counterSQLDataset
}

func readUserVisitClockFixture(t *testing.T) []userVisitClockCase {
	t.Helper()
	raw, err := os.ReadFile("../legacy/testdata/sql_wap_user_visit_clock.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "BAFDEB538F95AA08874F33E7A0B4E8F185F62570400076040631EF3EB4DD4BB9" {
		t.Fatal("original user visit microsecond clock fixture changed", err)
	}
	var f struct {
		ClassHash    string          `json:"class_sha256"`
		BackupHash   string          `json:"backup_sha256"`
		SourceBefore json.RawMessage `json:"source_before"`
		SourceAfter  json.RawMessage `json:"source_after"`
		SchemaBefore json.RawMessage `json:"schema_before"`
		SchemaAfter  json.RawMessage `json:"schema_after"`
		DDLBefore    json.RawMessage `json:"ddl_before"`
		DDLAfter     json.RawMessage `json:"ddl_after"`
		Cases        []userVisitClockCase
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Cases) != 28 || f.ClassHash != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || f.BackupHash != "5B7B8AEEC349654772314F9B2EDF1F80543587E60FACCB354335FA42A143EF35" || !slices.Equal(f.SourceBefore, f.SourceAfter) || !slices.Equal(f.SchemaBefore, f.SchemaAfter) || !slices.Equal(f.DDLBefore, f.DDLAfter) {
		t.Fatal("original clock source/DDL/identity changed")
	}
	for _, c := range f.Cases {
		row := userVisitSQLOriginalRow(t, &c.Dataset, "lastLogintime", "ftime", "clock_input", "clock_datetime", "n", "ss")
		if c.StartType != "smalldatetime" || c.RawClockType != "datetime2(7)" || c.CastClockType != "datetime" || row[4].Kind != "System.Int32" || row[5].Kind != "System.Int32" {
			t.Fatal("original clock typed projection changed")
		}
	}
	return f.Cases
}

func TestOriginalWAPUserVisitMicrosecondClockIdentity(t *testing.T) {
	_ = readUserVisitClockFixture(t)
}

func TestMySQLWAPUserVisitMicrosecondClock(t *testing.T) {
	db := openUserVisitReplay(t, false)
	cases := readUserVisitClockFixture(t)
	dateClock := visitDateTimeClockSQL("wall")
	query := "SELECT DATE_FORMAT(" + dateClock + ",'%Y-%m-%d %H:%i:%s.%f'),TIMESTAMPDIFF(MINUTE,start_time," + visitMinuteClockSQL("wall") + "),TIMESTAMPDIFF(SECOND,start_time,DATE_FORMAT(" + dateClock + ",'%Y-%m-%d %H:%i:%s')) FROM (SELECT CAST(? AS DATETIME(6)) AS start_time,CAST(? AS DATETIME(6)) AS wall) c"
	for i, c := range cases {
		row := c.Dataset.Tables[0].Rows[0]
		var clock string
		var n, ss int64
		if err := db.QueryRow(query, userVisitOriginalDate(t, row[0]), userVisitOriginalDate(t, row[2])).Scan(&clock, &n, &ss); err != nil || clock != userVisitOriginalDate(t, row[3]) || strconv.FormatInt(n, 10) != row[4].Number || strconv.FormatInt(ss, 10) != row[5].Number {
			t.Fatal("original database datetime2->datetime double-round clock differs", i, clock, n, ss, err)
		}
	}
	t.Log("28 original double-round microsecond clocks and 56 n/ss outcomes match real MySQL; 998334/998499 do not carry, 998500 does; cross-day and negative differences preserved")
}

func TestMySQLWAPUserVisitTemporaryMicrosecondClock(t *testing.T) {
	s := newUserVisitTemporary(t)
	cases := readUserVisitClockFixture(t)
	bll := &WAPUserBLL{dal: &wapUserDAL{connection: &WAPBLLConnection{CommandDB: s.db}}}
	for i, c := range cases {
		row := c.Dataset.Tables[0].Rows[0]
		s.replace(t, "127.0.0.1", userVisitOriginalDate(t, row[0]))
		clock := userVisitWallTime(t, userVisitOriginalDate(t, row[2]).(string))
		conn := s.acquire(t)
		if _, err := conn.ExecContext(context.Background(), "SET timestamp=CAST(? AS DECIMAL(20,6))", fmt.Sprintf("%d.%06d", clock.Unix(), clock.Nanosecond()/1000)); err != nil {
			conn.Close()
			t.Fatal(err)
		}
		var wall string
		if err := conn.QueryRowContext(context.Background(), "SELECT DATE_FORMAT(CURRENT_TIMESTAMP(6),'%Y-%m-%d %H:%i:%s.%f')").Scan(&wall); err != nil || wall != clock.Format("2006-01-02 15:04:05.000000") {
			conn.Close()
			t.Fatal("native microsecond session clock not exact", i, wall, err)
		}
		conn.Close()
		for j, unit := range []string{"n", "ss"} {
			got, err := bll.UserActionTime(context.Background(), legacy.TextFromString("7"), legacy.TextFromString("8"), legacy.TextFromString("127.0.0.1"), legacy.TextFromString(unit))
			if err != nil || strconv.FormatInt(got, 10) != row[4+j].Number {
				t.Fatal("native microsecond elapsed differs from original", i, unit, got, err)
			}
		}
	}
	t.Log("56 native BLL/saved DAL/typed MySQL microsecond outcomes exactly match original; temporary copies and session clock removed; original complete rows and DDL unchanged")
}
