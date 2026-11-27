package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

// First captures are executed and pinned by the main thread. These are not the
// original-backup fixtures and must never replace their failing alignment gate.
const wapAdminCurrentRowReviewSHA256 = "37CF329FF8A955EEF02B3C16E457AB8525B4E7E72BF378F9E362271B1D3AFC67"
const wapAdminCurrentRowOracleSHA256 = "D155775B22F25E0AF300FD339BADD2F61D53A90D0FF6CB7C4CBEA5E1A79160B9"

type wapAdminCurrentRowReview struct {
	FormatVersion                        int    `json:"format_version"`
	CurrentRow                           bool   `json:"current_row"`
	ReviewOnly                           bool   `json:"review_only"`
	OriginalSchemaSHA256                 string `json:"original_schema_sha256"`
	Table, Host, Database, User, Version string
	KeyColumn                            string `json:"key_column"`
	KeyValue                             string `json:"key_value"`
	Port                                 int
	BeforeAfterEqual                     bool `json:"before_after_equal"`
	Columns                              []struct {
		Name            string
		OriginalSQLType string `json:"original_sql_type"`
		Encoding        string
		MySQLSQLType    string  `json:"mysql_sql_type"`
		MySQLCharset    *string `json:"mysql_charset"`
		MySQLCollation  *string `json:"mysql_collation"`
	}
	Rows [][]*string
}

func wapAdminCurrentRowUTF16Hex(text legacy.Text) string {
	var out strings.Builder
	for _, unit := range text {
		fmt.Fprintf(&out, "%04X", unit)
	}
	return out.String()
}

func readWAPAdminCurrentRowReview(t *testing.T, repo Users, review wapAdminCurrentRowReview) [][]*string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), repo.Timeout)
	defer cancel()
	var version, user, name string
	var port int
	if err := repo.DB.QueryRowContext(ctx, "SELECT VERSION(),CURRENT_USER(),DATABASE(),@@port").Scan(&version, &user, &name, &port); err != nil || version != review.Version || user != review.User || name != review.Database || port != review.Port {
		t.Fatal("managed current-row MySQL identity differs", err)
	}
	names := strings.Split(auth.WAPAdminDomainColumns, ",")
	lower := make([]string, len(names))
	for i, name := range names {
		lower[i] = "'" + strings.ToLower(name) + "'"
	}
	rows, err := repo.DB.QueryContext(ctx, "SELECT COLUMN_NAME,DATA_TYPE,CHARACTER_SET_NAME,COLLATION_NAME FROM information_schema.columns WHERE TABLE_SCHEMA='kelin' AND TABLE_NAME='domainname' AND COLUMN_NAME IN ("+strings.Join(lower, ",")+") ORDER BY FIELD(LOWER(COLUMN_NAME),"+strings.Join(lower, ",")+")")
	if err != nil {
		t.Fatal(err)
	}
	i := 0
	for rows.Next() {
		var column, sqlType string
		var charset, collation sql.NullString
		if err := rows.Scan(&column, &sqlType, &charset, &collation); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		if i >= len(review.Columns) {
			rows.Close()
			t.Fatal("current-row column count increased")
		}
		want := review.Columns[i]
		optionalEqual := func(actual sql.NullString, expected *string) bool {
			return actual.Valid == (expected != nil) && (!actual.Valid || actual.String == *expected)
		}
		if !strings.EqualFold(column, want.Name) || sqlType != want.MySQLSQLType || !optionalEqual(charset, want.MySQLCharset) || !optionalEqual(collation, want.MySQLCollation) {
			rows.Close()
			t.Fatal("current-row column metadata changed", want.Name)
		}
		i++
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		t.Fatal(err)
	}
	rows.Close()
	if i != 22 {
		t.Fatal("current-row full original-query metadata is missing")
	}
	var cells [22]sql.NullString
	dest := make([]any, 22)
	for i := range cells {
		dest[i] = &cells[i]
	}
	err = repo.DB.QueryRowContext(ctx, wapAdminDomainQuery, int64(1)).Scan(dest...)
	if errors.Is(err, sql.ErrNoRows) {
		return [][]*string{}
	}
	if err != nil {
		t.Fatal(err)
	}
	captured := make([]*string, 22)
	for i, cell := range cells {
		if !cell.Valid {
			continue
		}
		value := cell.String
		if review.Columns[i].Encoding == "utf16be-hex" {
			value = wapAdminCurrentRowUTF16Hex(legacy.TextFromString(value))
		} else {
			number, err := legacy.ParseInt64(value)
			if err != nil || strconv.FormatInt(number, 10) != value {
				t.Fatal("current numeric cell is no longer canonical", names[i])
			}
		}
		captured[i] = &value
	}
	return [][]*string{captured}
}

func TestMySQLWAPCheckSiteAdminAgainstCurrentRowReview(t *testing.T) {
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" {
		t.Skip("requires managed MySQL and independent CURRENT-ROW review/original-mapper artifacts")
	}
	root := filepath.Dir(filepath.Dir(path))
	reviewPath := os.Getenv("KELIN_WAP_CHECK_SITE_ADMIN_CURRENT_ROW")
	if reviewPath == "" {
		reviewPath = filepath.Join(root, ".tools", "legacy-db", "wap-check-site-admin-current-row.review.json")
	}
	oraclePath := os.Getenv("KELIN_WAP_CHECK_SITE_ADMIN_CURRENT_ORACLE")
	if oraclePath == "" {
		oraclePath = filepath.Join(root, ".tools", "oracle-wap-check-site-admin", "current-row-output.review.json")
	}
	readPinned := func(path, want string) []byte {
		t.Helper()
		if want == "PENDING_FIRST_GENERATION" {
			t.Fatal("CURRENT-ROW first capture hash has not been pinned by the main thread")
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if fmt.Sprintf("%X", sha256.Sum256(raw)) != want {
			t.Fatal("pinned CURRENT-ROW evidence changed", path)
		}
		return raw
	}
	var review wapAdminCurrentRowReview
	if err := json.Unmarshal(readPinned(reviewPath, wapAdminCurrentRowReviewSHA256), &review); err != nil {
		t.Fatal(err)
	}
	if review.FormatVersion != 1 || !review.CurrentRow || !review.ReviewOnly || !review.BeforeAfterEqual || review.OriginalSchemaSHA256 != "BEAA03D88BA0EC1B77171D4AC0B6D4B5F2178EC1D8E0CA34D2DF41204A9F2CD7" || review.Table != "DomainName" || review.KeyColumn != "ID" || review.KeyValue != "1" || review.Host != "127.0.0.1" || review.Port != 13306 || review.Database != "kelin" || review.User != "kelin@localhost" || review.Version != "8.4.7" || len(review.Columns) != 22 || len(review.Rows) > 1 {
		t.Fatal("CURRENT-ROW artifact identity/shape differs; original-backup evidence cannot be substituted")
	}
	names := strings.Split(auth.WAPAdminDomainColumns, ",")
	for i, column := range review.Columns {
		if column.Name != names[i] || (column.Encoding != "utf16be-hex" && column.Encoding != "canonical-decimal") {
			t.Fatal("CURRENT-ROW column encoding/order differs")
		}
	}
	var oracle struct {
		CurrentRow          bool   `json:"current_row"`
		ReviewOnly          bool   `json:"review_only"`
		CurrentRowSHA256    string `json:"current_row_sha256"`
		OriginalClassSHA256 string `json:"original_class_sha256"`
		Columns             []string
		Cases               []struct {
			Name        string
			Kind        *string
			Empty, Fail bool
			Result      struct {
				Text, Error *string
				Events      []struct {
					Kind, Field string
					Value       *string
				}
			}
		}
	}
	if err := json.Unmarshal(readPinned(oraclePath, wapAdminCurrentRowOracleSHA256), &oracle); err != nil {
		t.Fatal(err)
	}
	if !oracle.CurrentRow || !oracle.ReviewOnly || oracle.CurrentRowSHA256 != wapAdminCurrentRowReviewSHA256 || oracle.OriginalClassSHA256 != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || !reflect.DeepEqual(oracle.Columns, names) || len(oracle.Cases) != 8 {
		t.Fatal("CURRENT-ROW original-mapper evidence identity differs")
	}
	cfg, err := config.Load(path)
	if err != nil || cfg.MySQL.Host != review.Host || cfg.MySQL.Port != review.Port || cfg.MySQL.Database != review.Database {
		t.Fatal("not the managed CURRENT-ROW development database", err)
	}
	db, err := database.Open(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	repo := Users{DB: db, Timeout: cfg.MySQL.QueryTimeout}
	if !reflect.DeepEqual(readWAPAdminCurrentRowReview(t, repo, review), review.Rows) {
		t.Fatal("live current row differs from exported CURRENT-ROW review before verification; no implicit data repair")
	}
	defer func() {
		if !reflect.DeepEqual(readWAPAdminCurrentRowReview(t, repo, review), review.Rows) {
			t.Error("live current row changed during CURRENT-ROW verification")
		}
	}()
	decode := func(value *string) legacy.Text {
		if value == nil {
			return nil
		}
		bytes, err := hex.DecodeString(*value)
		if err != nil || len(bytes)%2 != 0 {
			t.Fatal("invalid original CURRENT-ROW UTF-16 encoding", err)
		}
		text := make(legacy.Text, len(bytes)/2)
		for i := range text {
			text[i] = uint16(bytes[2*i])<<8 | uint16(bytes[2*i+1])
		}
		return text
	}
	for i, c := range oracle.Cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			if !strings.HasPrefix(c.Name, "current-row kind ") || c.Fail || c.Empty != (len(review.Rows) == 0) {
				t.Fatal("CURRENT-ROW case was replaced by a synthetic/original-backup row")
			}
			var actual *auth.WAPAdminDomainModel
			value, err := auth.GetWAPAdminSuperInfo(decode(c.Kind), func(id int64) (*auth.WAPAdminDomainModel, error) {
				model, lookupErr := repo.GetWAPAdminDomain(context.Background(), id)
				actual = model
				return model, lookupErr
			})
			if c.Result.Error == nil {
				if err != nil {
					t.Fatal(err)
				}
			} else if *c.Result.Error != "System.NullReferenceException" || !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatal("CURRENT-ROW original/Go error differs", err)
			}
			if !reflect.DeepEqual(value, decode(c.Result.Text)) {
				t.Fatal("CURRENT-ROW exact original helper output differs")
			}
			if c.Empty {
				if actual != nil {
					t.Fatal("CURRENT-ROW no-row semantics differ")
				}
				return
			}
			want := map[string]string{"ID": "0", "length": "0", "isJump": "0", "siteid": "0", "sitespace": "0", "isUseDNS": "0", "siteDates": "0", "isCheck": "0", "isclose": "0", "HangBiaoShi": "0"}
			for _, event := range c.Result.Events {
				if event.Kind == "set" && event.Value != nil {
					want[event.Field] = *event.Value
				}
			}
			if len(want) != 23 || !reflect.DeepEqual(wapAdminDomainValues(actual), want) {
				t.Fatal("CURRENT-ROW full 23-property original/Go mapper differs")
			}
		})
	}
	if !t.Failed() {
		t.Log("8 CURRENT-ROW helper outputs and 23 original mapper properties match the unchanged exported/live MySQL row; original-backup alignment gate remains separate and unchanged")
	}
}
