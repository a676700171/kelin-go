package repository

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestMySQLWAPChildListAgainstOriginalSQL(t *testing.T) {
	r := openVisitReplay(t, false)
	raw, err := os.ReadFile(filepath.Join("..", "..", ".tools", "legacy-db", "wap-child-list-live-roots-20261030.json"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if !bytes.EqualFold([]byte(hex.EncodeToString(sum[:])), []byte("2E324816B984402CAD75660F23259C33635C011602C3581C681A816169DDD37F")) {
		t.Fatal("live original child-list capture changed")
	}
	var evidence struct {
		ReadOnly       bool   `json:"read_only"`
		AssemblySHA256 string `json:"assembly_sha256"`
		Cases          []struct {
			wapChildCase
			RawRows [][9]legacy.Text `json:"raw_rows"`
		}
	}
	if err = json.Unmarshal(raw, &evidence); err != nil || !evidence.ReadOnly || len(evidence.Cases) != 1 || evidence.AssemblySHA256 != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" {
		t.Fatal("live original child query evidence incomplete", err)
	}
	matched, nonempty, pending := 0, 0, 0
	for _, c := range evidence.Cases {
		// Verify actual stored cells independently of the mapper/order guard.
		rows, err := r.DB.QueryContext(context.Background(), wapChildListQuery, c.Site, c.Column)
		if err != nil {
			t.Fatal(err)
		}
		var observed [][9]legacy.Text
		for rows.Next() {
			var cells [9]sql.NullString
			dest := make([]any, len(cells))
			for i := range cells {
				dest[i] = &cells[i]
			}
			if err := rows.Scan(dest...); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			var values [9]legacy.Text
			for i, cell := range cells {
				if cell.Valid {
					values[i] = legacy.TextFromString(cell.String)
				}
			}
			observed = append(observed, values)
		}
		err = rows.Err()
		rows.Close()
		if err != nil || len(observed) != len(c.RawRows) {
			t.Fatal("current stored child rows differ from captured original; do not rewrite expected", c.Site, c.Column, err)
		}
		for i, row := range observed {
			if !reflect.DeepEqual(row, c.RawRows[i]) {
				t.Fatal("stored child row/order differs (values suppressed)", c.Site, c.Column, i)
			}
		}
		models, err := r.GetWAPChildList(context.Background(), c.Site, c.Column)
		if errors.Is(err, ErrWAPChildRankTie) {
			if models != nil {
				t.Fatal("pending child ordering leaked a partial result")
			}
			pending++
			continue
		}
		if err != nil || c.Exception != nil || len(models) != len(c.Models) || (models == nil) != (c.Models == nil) {
			t.Fatal("live original child list result differs", err)
		}
		for i, model := range models {
			assertWAPChildModel(t, model, c.Models[i])
		}
		matched++
		if len(models) > 0 {
			nonempty++
		}
	}
	t.Logf("Original read-only SQL vs real MySQL: %d scopes matched, %d nonempty, %d ordering pending. Current original/development class tables are empty; this is not nonempty stored-menu proof. No business writes.", matched, nonempty, pending)
}
