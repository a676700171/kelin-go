package repository

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"

	"kelin-go/internal/auth"
)

func nativeMessageCharsetCapturedDDL() string {
	ddl := strings.Replace(nativeMessageCapturedMappedDDL, "AUTO_INCREMENT=0", "AUTO_INCREMENT=104", 1)
	for _, column := range []string{
		"  `nickname` varchar(50)",
		"  `title` longtext",
		"  `content` longtext",
		"  `tonickname` varchar(50)",
	} {
		ddl = strings.Replace(ddl, column+" COLLATE utf8mb4_bin", column+" CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", 1)
	}
	return ddl
}

func nativeMessageCharsetCapturedRepository(t *testing.T) (NativeMemberMessageRepository, sqlmock.Sqlmock, string) {
	t.Helper()
	pool, mock := nativeMessageSchemaUnitPool(t)
	captured := nativeMessageCharsetCapturedDDL()
	for _, name := range nativeMessageTables {
		ddl := "CREATE TABLE `" + name + "` (\n  `unit_metadata_only` int DEFAULT NULL\n) ENGINE=InnoDB"
		if name == "wap_message" {
			ddl = captured
		}
		if name == "wap_banklog" {
			ddl = nativeBankLogDDL
		}
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`" + name + "`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow(name, ddl))
	}
	for _, name := range []string{"wap3_ModelFunc", "wap3_modelfunc", "wap2_mobile_ua"} {
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`" + name + "`")).WillReturnError(&mysql.MySQLError{Number: 1146, Message: "unit optional table absent"})
	}
	store, optional, err := CaptureNativeMemberMessageRepository(context.Background(), pool)
	if err != nil || !store.MessageStorageReady() || store.Schema["wap_message"] != captured || optional.CodeReady || optional.UAReady || !nativeMessageSchemaMissing(optional.CodeError) || !nativeMessageSchemaMissing(optional.UAError) {
		t.Fatal("actual charset capture was not retained by startup", err, optional, store.Schema)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	return store, mock, captured
}

func TestNativeMessageExplicitCharsetCaptureAndReadLeasePreserveRawDDL(t *testing.T) {
	captured := nativeMessageCharsetCapturedDDL()
	// SHA of the actual private 771-byte SHOW CREATE capture, without a newline.
	if len(captured) != 771 || fmt.Sprintf("%X", sha256.Sum256([]byte(captured))) != "6511536E857B9D388A36FA660CD4E6AB4395572EC9C6D037F5CE630450812814" {
		t.Fatal("reconstruction differs from the pinned actual complete capture")
	}
	for _, ddl := range []string{captured, nativeMessageCapturedMappedDDL, nativeMessageStartupCapturedDDL(t), strings.Replace(captured, "AUTO_INCREMENT=104", "AUTO_INCREMENT=999", 1), strings.Replace(captured, " AUTO_INCREMENT=104", "", 1), wapBookReplyMessageMappedDDL} {
		if !nativeMessageDDLProven(ddl) {
			t.Fatal("complete captured schema or existing identity contract rejected", ddl)
		}
	}
	if wapBookReplyMessageDDLProven(captured) || !wapBookReplyMessageDDLProven(wapBookReplyMessageMappedDDL) {
		t.Fatal("native charset spelling changed the shared legacy guard")
	}
	store, mock, raw := nativeMessageCharsetCapturedRepository(t)
	nativeMessageStartupExpectReadBinding(mock, store.Pool)
	current := strings.Replace(raw, "AUTO_INCREMENT=104", "AUTO_INCREMENT=105", 1)
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`wap_message`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap_message", current))
	conn, _, close, err := store.open(context.Background(), false, "wap_message")
	if err != nil || conn == nil {
		t.Fatal("actual charset capture failed repeated read proof", err)
	}
	if err := close(); err != nil {
		t.Fatal(err)
	}
	if store.Schema["wap_message"] != raw {
		t.Fatal("read proof normalized the retained actual capture")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeMessageExplicitCharsetRejectsSemanticAndCapturedDrift(t *testing.T) {
	captured := nativeMessageCharsetCapturedDDL()
	changes := []struct{ name, from, to string }{
		{"charset", "CHARACTER SET utf8mb4", "CHARACTER SET utf8"},
		{"collation", "COLLATE utf8mb4_bin", "COLLATE utf8mb4_general_ci"},
		{"missing-collation", " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", " CHARACTER SET utf8mb4"},
		{"duplicate-charset", "CHARACTER SET utf8mb4", "CHARACTER SET utf8mb4 CHARACTER SET utf8mb4"},
		{"reordered-spelling", "CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", "COLLATE utf8mb4_bin CHARACTER SET utf8mb4"},
		{"varchar-size", "varchar(50)", "varchar(51)"},
		{"text-type", "longtext", "text"},
		{"column-default", "DEFAULT '1'", "DEFAULT '0'"},
		{"datetime-default", "`addtime` datetime DEFAULT NULL", "`addtime` datetime DEFAULT CURRENT_TIMESTAMP"},
		{"datetime-precision", "`addtime` datetime DEFAULT NULL", "`addtime` datetime(3) DEFAULT NULL"},
		{"id-nullable", "`id` bigint NOT NULL", "`id` bigint"},
		{"index-target", "(`touserid`)", "(`userid`)"},
		{"extra-column", "  PRIMARY KEY", "  `extra` int,\n  PRIMARY KEY"},
		{"extra-index", "  PRIMARY KEY", "  KEY `extra` (`userid`),\n  PRIMARY KEY"},
		{"engine", "InnoDB", "MyISAM"},
		{"table-charset", "DEFAULT CHARSET=utf8mb4", "DEFAULT CHARSET=utf8"},
		{"table-collation", "COLLATE=utf8mb4_bin", "COLLATE=utf8mb4_general_ci"},
		{"missing-row-format", " ROW_FORMAT=DYNAMIC", ""},
		{"row-format", "ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT"},
		{"duplicate-identity", "AUTO_INCREMENT=104", "AUTO_INCREMENT=104 AUTO_INCREMENT=105"},
		{"extra-option", "ROW_FORMAT=DYNAMIC", "ROW_FORMAT=DYNAMIC COMMENT='unknown'"},
	}
	for _, change := range changes {
		t.Run(change.name, func(t *testing.T) {
			changed := strings.Replace(captured, change.from, change.to, 1)
			if changed == captured || nativeMessageDDLProven(changed) || wapBookReplyMessageDDLProven(changed) {
				t.Fatal("unwitnessed spelling or semantic drift qualified", changed)
			}
		})
	}
	t.Run("startup-rejects-before-next-table", func(t *testing.T) {
		pool, mock := nativeMessageSchemaUnitPool(t)
		changed := strings.Replace(captured, "CHARACTER SET utf8mb4", "CHARACTER SET utf8", 1)
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`wap_message`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap_message", changed))
		store, _, err := CaptureNativeMemberMessageRepository(context.Background(), pool)
		if !errors.Is(err, auth.ErrNativeMemberMessage) || len(store.Schema) != 0 {
			t.Fatal("startup adopted charset drift", err, store.Schema)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
	for _, test := range []struct {
		name  string
		live  string
		adopt bool
	}{
		{"raw-spelling-recapture", nativeMessageStartupCapturedDDL(t), false},
		{"legacy-recapture", wapBookReplyMessageMappedDDL, false},
		{"charset-recapture", strings.Replace(captured, "CHARACTER SET utf8mb4", "CHARACTER SET utf8", 1), false},
		{"matching-invalid-schema", strings.Replace(captured, "`addtime` datetime DEFAULT NULL", "`addtime` datetime DEFAULT CURRENT_TIMESTAMP", 1), true},
	} {
		t.Run(test.name, func(t *testing.T) {
			store, mock, raw := nativeMessageCharsetCapturedRepository(t)
			if test.adopt {
				store.Schema["wap_message"] = test.live
			}
			expected := store.Schema["wap_message"]
			nativeMessageStartupExpectReadBinding(mock, store.Pool)
			mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `kelin`.`wap_message`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap_message", test.live))
			conn, _, _, err := store.open(context.Background(), false, "wap_message")
			if conn != nil || !errors.Is(err, auth.ErrNativeMemberMessage) || store.Schema["wap_message"] != expected || (!test.adopt && expected != raw) {
				t.Fatal("recapture equality or full DDL guard weakened", err, store.Schema)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
