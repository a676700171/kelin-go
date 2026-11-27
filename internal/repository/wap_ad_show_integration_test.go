package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/legacy"
)

const adShowTemporaryDDL = "CREATE TEMPORARY TABLE `sys_ad_show` (`id` BIGINT NOT NULL AUTO_INCREMENT,`siteid` BIGINT NOT NULL,`systype` VARCHAR(20) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,`secondShowTop` LONGTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NULL,`secondShowDown` LONGTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NULL,`threeShowTop` LONGTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NULL,`threeShowDown` LONGTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NULL,`makerID` BIGINT NULL,`HangBiaoShi` INT NULL,KEY `PK_siteid` (`siteid`,`systype`),UNIQUE KEY `PK_id` (`id`)) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin"

func adShowPersistentAbsent(t *testing.T, db *sql.DB) {
	t.Helper()
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE() AND BINARY table_name='sys_ad_show'").Scan(&count); err != nil || count != 0 {
		t.Fatal("requires unchanged absent persistent advertisement table", count, err)
	}
}

func adShowTemporaryWitness(t *testing.T, db *sql.DB) string {
	t.Helper()
	var name, ddl string
	if err := db.QueryRow("SHOW CREATE TABLE `sys_ad_show`").Scan(&name, &ddl); err != nil || name != "sys_ad_show" || !strings.HasPrefix(ddl, "CREATE TEMPORARY TABLE `sys_ad_show` (") {
		t.Fatal("actual temporary advertisement table required before fixture DML", err)
	}
	rows, err := db.Query("SELECT * FROM `sys_ad_show` ORDER BY `id`")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var values [][]sql.NullString
	for rows.Next() {
		cells := make([]sql.NullString, len(columns))
		dest := make([]any, len(cells))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			t.Fatal(err)
		}
		values = append(values, cells)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal([]any{columns, ddl, values})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func TestMySQLWAPAdShowOriginalTemporaryReplay(t *testing.T) {
	if os.Getenv("KELIN_TEST_AD_SHOW_FIXTURES") != "1" {
		t.Skip("requires authorized connection-local advertisement fixtures")
	}
	db := openUserVisitWriteReplay(t)
	var inner driver.Connector
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.Raw(func(actual any) error {
		pinned, ok := actual.(*userVisitWritePinnedConn)
		if !ok {
			return errors.New("advertisement fixture connection must be pinned")
		}
		inner = pinned.owner.inner
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	witness := sql.OpenDB(inner)
	witness.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = witness.Close() })
	adShowPersistentAbsent(t, witness)
	t.Cleanup(func() {
		adShowPersistentAbsent(t, witness)
		var count int
		err := db.QueryRow("SELECT COUNT(*) FROM `sys_ad_show`").Scan(&count)
		var native *mysql.MySQLError
		if !errors.As(err, &native) || native.Number != 1146 {
			t.Error("temporary advertisement DROP not proven", err)
		} else {
			t.Log("temporary advertisement DROP independently confirmed; persistent original table still absent")
		}
	})
	provider := &WAPBLLConnection{CommandDB: db}
	if _, err := provider.QueryWAPAdShowDataset(context.Background(), adShowTestSource("1000")); !errors.Is(err, ErrWAPAdShowStoragePending) {
		t.Fatal("absent original advertisement table must not become successful empty ads", err)
	}
	if _, err := db.Exec(adShowTemporaryDDL); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec("DROP TEMPORARY TABLE `sys_ad_show`"); err != nil {
			t.Error("temporary advertisement DROP failed", err)
		}
	})
	raw, err := os.ReadFile("testdata/sql_wap_ad_show_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			Name      string      `json:"name"`
			Value     legacy.Text `json:"value"`
			Match     bool        `json:"expected_match"`
			Supported bool        `json:"comparison_supported"`
			Null      bool        `json:"diagnostic"`
		} `json:"comparisons"`
		Commands []struct {
			Source string `json:"command"`
		} `json:"commands"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 213 || len(fixture.Commands) != 6 {
		t.Fatal("original advertisement fixture accounting", err)
	}
	b := &WAPAdShowBLL{dal: &wapAdShowDAL{connection: provider}, ctx: context.Background()}
	matched, pending, diagnostic := 0, 0, 0
	var receipts []map[string]any
	for _, tc := range fixture.Cases {
		if tc.Null {
			diagnostic++
			continue // The original systype column is NOT NULL.
		}
		adShowTemporaryWitness(t, db)
		if _, err := db.Exec("DELETE FROM `sys_ad_show`"); err != nil {
			t.Fatal(err)
		}
		adShowTemporaryWitness(t, db)
		if _, err := db.Exec("INSERT INTO `sys_ad_show` (`id`,`siteid`,`systype`,`secondShowTop`,`secondShowDown`,`threeShowTop`,`threeShowDown`,`makerID`,`HangBiaoShi`) VALUES(1,1000,?,'<b>fixture</b>',NULL,'third','',731,-2147483648)", tc.Value.String()); err != nil {
			t.Fatal(err)
		}
		before := adShowTemporaryWitness(t, db)
		model, err := b.GetModelBySQL(legacy.TextFromString(" and systype='bbs' and siteid=1000"))
		if !tc.Supported {
			if !errors.Is(err, ErrWAPAdShowStoragePending) {
				t.Fatal("outside original comparison domain", tc.Name, err)
			}
			pending++
		} else {
			if err != nil || model == nil || model.MakerID != 0 {
				t.Fatal("original advertisement mapper result", tc.Name, model, err)
			}
			if tc.Match {
				if model.ID != 1 || model.SiteID != 1000 || !slices.Equal(model.SysType, tc.Value) || model.HangBiaoShi != -2147483648 || model.SecondShowTop.String() != "<b>fixture</b>" || model.SecondShowDown == nil || len(model.SecondShowDown) != 0 || model.ThreeShowTop.String() != "third" || model.ThreeShowDown == nil || len(model.ThreeShowDown) != 0 {
					t.Fatal("original matched advertisement fields/defaults", tc.Name, model)
				}
			} else if model.ID != 0 || model.SiteID != 0 || model.HangBiaoShi != 0 || model.SysType == nil || model.SecondShowTop == nil || model.SecondShowDown == nil || model.ThreeShowTop == nil || model.ThreeShowDown == nil || len(model.SysType)+len(model.SecondShowTop)+len(model.SecondShowDown)+len(model.ThreeShowTop)+len(model.ThreeShowDown) != 0 {
				t.Fatal("original no-match complete empty model", tc.Name, model)
			}
			matched++
		}
		if adShowTemporaryWitness(t, db) != before {
			t.Fatal("advertisement SELECT changed full fixture rows/NULL/DDL", tc.Name)
		}
		adShowPersistentAbsent(t, witness)
		receipts = append(receipts, map[string]any{"name": tc.Name, "matched": tc.Supported, "original_type_match": tc.Match, "pending": !tc.Supported, "model": model})
	}
	adShowTemporaryWitness(t, db)
	if _, err := db.Exec("DELETE FROM `sys_ad_show`"); err != nil {
		t.Fatal(err)
	}
	for _, command := range fixture.Commands {
		before := adShowTemporaryWitness(t, db)
		data, err := provider.QueryWAPAdShowDataset(context.Background(), legacy.TextFromString(command.Source))
		if err != nil || len(data.Tables.Values[0].Rows.Values) != 0 || adShowTemporaryWitness(t, db) != before {
			t.Fatal("original empty source command", command.Source, err)
		}
	}
	adShowTemporaryWitness(t, db)
	if _, err := db.Exec("INSERT INTO `sys_ad_show` (`id`,`siteid`,`systype`) VALUES(1,1000,'bbs'),(2,1000,'BBS ')"); err != nil {
		t.Fatal("original site/type index must remain non-unique", err)
	}
	before := adShowTemporaryWitness(t, db)
	if _, err := b.GetModelBySQL(legacy.TextFromString(" and systype='bbs' and siteid=1000")); !errors.Is(err, ErrWAPAdShowStoragePending) || adShowTemporaryWitness(t, db) != before {
		t.Fatal("unordered multiple-match advertisement remains pending without mutation", err)
	}
	if matched != 204 || pending != 8 || diagnostic != 1 {
		t.Fatal("native advertisement accounting", matched, pending, diagnostic)
	}
	adShowPersistentAbsent(t, witness)
	if path := os.Getenv("KELIN_TEST_AD_SHOW_REPORT"); path != "" {
		raw, err := json.MarshalIndent(map[string]any{"purpose": "temporary advertisement query/mapper replay; not original HTTP or persistent import", "matched_cases": matched, "pending_cases": pending, "null_diagnostics_not_seeded": diagnostic, "source_empty_commands": len(fixture.Commands), "unordered_top_pending": true, "persistent_table_absent": true, "receipts": receipts}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("actual MySQL advertisement: %d matched original comparison/model cases, %d explicit pending, %d NULL diagnostic not seeded; 6 empty source command shapes and unordered non-unique index guard passed", matched, pending, diagnostic)
}
