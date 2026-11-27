package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

//go:embed testdata/native-smalltype-current.json
var nativeSmallTypeCurrentFixture []byte

func nativeSmallTypeCapturedDDL(t *testing.T) string {
	t.Helper()
	var fixture struct {
		RawSHA string `json:"raw_sha256"`
		DDL    string `json:"ddl"`
	}
	if err := json.Unmarshal(nativeSmallTypeCurrentFixture, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.RawSHA != "FE59AF305B87C9B3640D82111EC6D2AF6893686E8A25D9BAB027468FF107F1C8" || fmt.Sprintf("%X", sha256.Sum256([]byte(fixture.DDL))) != fixture.RawSHA {
		t.Fatal("complete actual SHOW CREATE bytes changed")
	}
	return fixture.DDL
}

func TestNativeSmallTypeCurrentCapturedCompleteDDL(t *testing.T) {
	ddl := nativeSmallTypeCapturedDDL(t)
	if !nativeSmallTypeCurrentDDLProven(ddl) || !smallTypeListDDLProven(ddl) {
		t.Fatal("actual four-VIP source table rejected")
	}
	if !nativeRelationsExactDDLMatches(nativeSmallTypeCurrentDDL, ddl) {
		t.Fatal("current table must match the complete constant without aliases")
	}
}

func TestNativeSmallTypeCurrentPreservesOriginal200Witness(t *testing.T) {
	ddl := nativeSmallTypeCapturedDDL(t)
	old := strings.Replace(ddl, "`subclassName` varchar(500)", "`subclassName` varchar(200)", 1)
	old = strings.TrimSuffix(old, " ROW_FORMAT=DYNAMIC")
	if !smallTypeListDDLProven(old) || nativeSmallTypeCurrentDDLProven(old) {
		t.Fatal("prior complete witness must remain independent")
	}
}

func TestNativeSmallTypeCurrentExactCharsetAndAllocatorAliases(t *testing.T) {
	ddl := nativeSmallTypeCapturedDDL(t)
	variants := []string{
		strings.ReplaceAll(ddl, "\n", "\r\n"),
		strings.Replace(ddl, "AUTO_INCREMENT=107", "AUTO_INCREMENT=9000", 1),
		strings.Replace(ddl, " AUTO_INCREMENT=107", "", 1),
		strings.Replace(ddl, "varchar(500) COLLATE", "varchar(500) CHARACTER SET utf8mb4 COLLATE", 1),
		strings.Replace(ddl, "varchar(50) COLLATE", "varchar(50) CHARACTER SET utf8mb4 COLLATE", 1),
	}
	for i, candidate := range variants {
		if !nativeSmallTypeCurrentDDLProven(candidate) || !smallTypeListDDLProven(candidate) {
			t.Fatalf("exact current witness alias rejected: %d", i)
		}
	}
}

func TestNativeSmallTypeCurrentRejectsStructuralDrift(t *testing.T) {
	ddl := nativeSmallTypeCapturedDDL(t)
	pairs := [][2]string{
		{"`wap2_smalltype`", "`wap_action`"},
		{"varchar(500)", "varchar(501)"},
		{"varchar(500)", "varchar(200)"},
		{"varchar(50)", "varchar(51)"},
		{"`maker` bigint NOT NULL", "`maker` int NOT NULL"},
		{"`rank` bigint NOT NULL DEFAULT '0'", "`rank` bigint NOT NULL DEFAULT '1'"},
		{"`addtime` datetime(3)", "`addtime` datetime(6)"},
		{"PRIMARY KEY (`id`)", "KEY (`id`)"},
		{"ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT"},
		{" ROW_FORMAT=DYNAMIC", ""},
		{"DEFAULT CHARSET=utf8mb4", "DEFAULT CHARSET=utf8mb3"},
		{"COLLATE utf8mb4_bin NOT NULL,", "COLLATE utf8mb4_general_ci NOT NULL,"},
		{"AUTO_INCREMENT=107", "AUTO_INCREMENT=107 AUTO_INCREMENT=108"},
	}
	for i, pair := range pairs {
		candidate := strings.Replace(ddl, pair[0], pair[1], 1)
		if candidate == ddl || nativeSmallTypeCurrentDDLProven(candidate) || smallTypeListDDLProven(candidate) {
			t.Fatalf("unwitnessed structural drift admitted: %d", i)
		}
	}
	if nativeSmallTypeCurrentDDLProven(ddl+"\n") || smallTypeListDDLProven(ddl+"\n") {
		t.Fatal("extra complete-DDL line admitted")
	}
}

func TestNativeSmallTypeCurrentGuardRechecksSessionAndDDL(t *testing.T) {
	ddl := nativeSmallTypeCapturedDDL(t)
	for _, drift := range []bool{false, true} {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		conn, err := db.Conn(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "db_x", "NONE", 65536))
		observed := ddl
		if drift {
			observed = strings.Replace(ddl, "varchar(500)", "varchar(501)", 1)
		}
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap2_smalltype`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap2_smalltype", observed))
		err = guardSmallTypeListRead(context.Background(), conn)
		if (err == nil) == drift {
			t.Fatal("live complete-DDL validation changed", drift, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
		conn.Close()
		db.Close()
	}
}

func TestNativeSmallTypeCurrentDoesNotBroadenScalarConversion(t *testing.T) {
	if _, err := smallTypeListBox("subclassName", sql.NullString{String: strings.Repeat("a", 201), Valid: true}); err == nil {
		t.Fatal("metadata witness changed the separate original scalar boundary")
	}
	if _, err := smallTypeListBox("systype", sql.NullString{String: "card", Valid: true}); err != nil {
		t.Fatal(err)
	}
}
