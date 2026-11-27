package repository

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// Full unnormalized actual SHOW CREATE bytes, not a reconstructed reduced DDL.
//
//go:embed testdata/native-wap-action-show-create.utf8.sql
var nativeActionRemoteCapture string

func TestNativeActionCharsetFullActualCapture(t *testing.T) {
	if got := fmt.Sprintf("%X", sha256.Sum256([]byte(nativeActionRemoteCapture))); got != "3DAA26027B734EBADC136CA9A6BBE5EA7AF6F9AE7939E14C353CEF8709A59601" {
		t.Fatal("complete original capture bytes changed", got)
	}
	if strings.Count(nativeActionRemoteCapture, "CHARACTER SET utf8mb4") != 2 || strings.HasPrefix(nativeActionRemoteCapture, "\ufeff") || strings.Contains(nativeActionRemoteCapture, "\r") {
		t.Fatal("actual two-column UTF-8/LF/no-BOM evidence changed")
	}
	if nativeRelationsExactDDLMatches(nativeRelationsActionDDL, nativeActionRemoteCapture) {
		t.Fatal("shared action/lock matcher was broadened to normalize charset")
	}
	if !nativeRelationsActionDDLMatches(nativeActionRemoteCapture) {
		t.Fatal("exact captured action text-column aliases rejected")
	}
}

func TestNativeActionCharsetIndependentWitnessAndObserved(t *testing.T) {
	variants := []string{nativeRelationsActionDDL, nativeActionRemoteCapture,
		strings.ReplaceAll(nativeActionRemoteCapture, "\n", "\r\n"),
		strings.Replace(nativeActionRemoteCapture, "ENGINE=InnoDB", "ENGINE=InnoDB AUTO_INCREMENT=999999", 1),
		strings.Replace(nativeActionRemoteCapture, "`actionName` varchar(50) CHARACTER SET utf8mb4", "`actionName` varchar(50)", 1)}
	for i, witness := range variants {
		for j, observed := range variants {
			if !nativeRelationsDDL("wap_action", observed, NativeMemberRelationsSchema{ActionDDL: witness}) {
				t.Fatalf("valid independent witness/observation rejected: %d %d", i, j)
			}
		}
	}
	if nativeRelationsDDL("wap_action", nativeActionRemoteCapture, NativeMemberRelationsSchema{}) {
		t.Fatal("observed charset alias bypassed missing trusted witness")
	}
}

func TestNativeActionCharsetRejectsAllStructuralDrift(t *testing.T) {
	actual := nativeActionRemoteCapture
	drifts := []string{
		strings.Replace(actual, "`wap_action`", "`user_lock`", 1),
		strings.Replace(actual, "`actionName` varchar(50)", "`actionName` varchar(51)", 1),
		strings.Replace(actual, "`actionPath` varchar(200)", "`actionPath` varchar(201)", 1),
		strings.Replace(actual, "CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", "CHARACTER SET utf8mb3 COLLATE utf8mb4_bin", 1),
		strings.Replace(actual, "COLLATE utf8mb4_bin NOT NULL", "COLLATE utf8mb4_general_ci NOT NULL", 1),
		strings.Replace(actual, "COLLATE utf8mb4_bin NOT NULL", "COLLATE utf8mb4_bin DEFAULT NULL", 1),
		strings.Replace(actual, "COLLATE utf8mb4_bin NOT NULL", "COLLATE utf8mb4_bin NOT NULL DEFAULT ''", 1),
		strings.Replace(actual, "`userid` bigint NOT NULL", "`userid` int NOT NULL", 1),
		strings.Replace(actual, "`addtime` datetime(3)", "`addtime` datetime(6)", 1),
		strings.Replace(actual, "UNIQUE KEY `PK_ID`", "PRIMARY KEY", 1),
		strings.Replace(actual, "  KEY `PK_siteid` (`siteid`)\n", "", 1),
		strings.Replace(actual, "DEFAULT CHARSET=utf8mb4", "DEFAULT CHARSET=utf8mb3", 1),
		strings.Replace(actual, "ENGINE=InnoDB", "ENGINE=MyISAM", 1),
		strings.Replace(actual, "ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT", 1),
		strings.Replace(actual, "ENGINE=InnoDB", "ENGINE=InnoDB AUTO_INCREMENT=1 AUTO_INCREMENT=2", 1),
		strings.Replace(actual, "  `num` int NOT NULL,", "  `num` int NOT NULL CHARACTER SET utf8mb4,", 1),
		strings.Replace(actual, "`actionName` varchar(50) CHARACTER SET", "`actionName`  varchar(50) CHARACTER SET", 1),
		strings.Replace(actual, "COLLATE utf8mb4_bin NOT NULL,", "COLLATE utf8mb4_bin NOT NULL, -- unproven spelling", 1),
		actual + "\n",
	}
	for i, bad := range drifts {
		if bad == actual {
			t.Fatalf("negative fixture %d did not mutate capture", i)
		}
		if nativeRelationsActionDDLMatches(bad) ||
			nativeRelationsDDL("wap_action", bad, NativeMemberRelationsSchema{ActionDDL: actual}) ||
			nativeRelationsDDL("wap_action", actual, NativeMemberRelationsSchema{ActionDDL: bad}) ||
			nativeRelationsDDL("wap_action", bad, NativeMemberRelationsSchema{ActionDDL: bad}) {
			t.Fatalf("structural drift or forged witness admitted: %d", i)
		}
	}
}

func TestNativeActionCharsetDoesNotWidenUserLock(t *testing.T) {
	schema := NativeMemberRelationsWitnessSchema()
	if !nativeRelationsDDL("user_lock", nativeRelationsLockDDL, schema) || nativeRelationsActionDDLMatches(nativeRelationsLockDDL) {
		t.Fatal("separate unchanged lock matcher lost its scope")
	}
	bad := strings.Replace(nativeRelationsLockDDL, "  `lockuserid` bigint NOT NULL,", "  `actionName` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,", 1)
	schema.LockDDL = bad
	if nativeRelationsDDL("user_lock", bad, schema) || nativeRelationsDDL("user_lock", nativeActionRemoteCapture, schema) {
		t.Fatal("action-only normalization admitted caller-chosen lock schema")
	}
}

func TestNativeActionCharsetRuntimeRechecksFullLiveDDL(t *testing.T) {
	for _, drift := range []bool{false, true} {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		conn, err := db.Conn(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		observed := nativeActionRemoteCapture
		if drift {
			observed = strings.Replace(observed, "`actionPath` varchar(200)", "`actionPath` varchar(201)", 1)
		}
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_action`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_action", observed))
		r := NativeMemberRelationsRepository{Schema: NativeMemberRelationsSchema{ActionDDL: nativeActionRemoteCapture}}
		err = r.guard(context.Background(), conn, "wap_action", "")
		if (err == nil) == drift {
			t.Fatal("live DDL drift/readback proof changed", drift, err)
		}
		if err = mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
		conn.Close()
		db.Close()
	}
}

func TestNativeActionCharsetStillRequiresExactWriteGrant(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_action`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_action", nativeActionRemoteCapture))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT @@session.max_allowed_packet,@@session.auto_increment_increment,@@session.auto_increment_offset")).WillReturnRows(sqlmock.NewRows([]string{"packet", "increment", "offset"}).AddRow(67108864, 1, 1))
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT SELECT, TRIGGER ON `db_x`.`wap_action` TO `actor`@`%`"))
	r := NativeMemberRelationsRepository{Schema: NativeMemberRelationsSchema{ActionDDL: nativeActionRemoteCapture}}
	r.Pool.Binding.Schema = "db_x"
	if err = r.guard(context.Background(), conn, "wap_action", "UPDATE"); err == nil {
		t.Fatal("charset alias bypassed original UPDATE grant requirement")
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
