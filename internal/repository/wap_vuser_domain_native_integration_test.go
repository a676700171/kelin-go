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
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func vuserDomainOriginalCase(t *testing.T, id string) vcountVisitWriteOriginalCase {
	t.Helper()
	for _, c := range readVcountVisitWriteOriginalCases(t) {
		if c.ID == id {
			return c
		}
	}
	t.Fatal("frozen original vcount domain case absent", id)
	return vcountVisitWriteOriginalCase{}
}

func vuserDomainSavedBLLs(t *testing.T, db *sql.DB) (*WAPUserBLL, *WAPCounterBLL) {
	t.Helper()
	identity := legacy.TextFromString("kelinkWAP_Check")
	connection := &WAPBLLConnection{CommandDB: db, Identity: identity, userVisitWriteFoundRows: true}
	resolved := 0
	runtime := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
		if !slices.Equal(instance, identity) {
			t.Fatal("domain fixture changed original named provider")
		}
		resolved++
		return connection, nil
	}}
	user, err := runtime.NewUserBLL(identity)
	if err != nil {
		t.Fatal(err)
	}
	counter, err := runtime.NewCounterBLL(context.Background(), identity)
	if err != nil || resolved != 2 {
		t.Fatal("domain fixture failed native saved BLL construction", resolved, err)
	}
	runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
		t.Fatal("native operation refreshed the saved provider")
		return nil, auth.ErrWAPBootstrapPending
	}
	return user, counter
}

func vuserDomainSQLMode(t *testing.T, s userVisitTemporary, mode string) {
	t.Helper()
	conn := s.acquire(t)
	defer conn.Close()
	if _, err := conn.ExecContext(context.Background(), "SET SESSION sql_mode=?", mode); err != nil {
		t.Fatal(err)
	}
}

func TestMySQLWAPVuserExpandedOriginalSavedWrite(t *testing.T) {
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			s := newVcountVisitWriteIsolated(t).userVisitTemporary
			vuserDomainSQLMode(t, s, mode)
			user, _ := vuserDomainSavedBLLs(t, s.db)
			for _, id := range []string{"key-4", "key-6", "key-7"} {
				t.Run(id, func(t *testing.T) {
					c := vuserDomainOriginalCase(t, id)
					if !c.Native || c.Exception != nil || c.Affected == nil || *c.Affected != 1 {
						t.Fatal("original expanded-domain UPDATE evidence changed", id)
					}
					vcountVisitWriteSeedOriginal(t, s, c)
					vcountVisitWriteVerifyOriginal(t, s.db, c.Before)
					count, err := user.UpdateSQL(context.Background(), c.LogicalSQL.Replace("{table}", "vcount"))
					if err != nil || count != int64(*c.Affected) {
						t.Fatal("saved native UserBLL disagrees with original expanded-domain UPDATE", count, err)
					}
					vcountVisitWriteVerifyOriginal(t, s.db, c.After)
				})
			}
			t.Log("saved native UserBLL: original fullwidth owner, raw lone-surrogate CP936 replacement and escaped apostrophe SQL each affect one row; all 25 fields and 11 original UTF16 wires match unchanged original Before/After")
		})
	}
}

func TestMySQLWAPVuserExpandedGlobalAtomicPending(t *testing.T) {
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			s := newVcountVisitWriteIsolated(t).userVisitTemporary
			vuserDomainSQLMode(t, s, mode)
			user, _ := vuserDomainSavedBLLs(t, s.db)
			baseline := vuserDomainOriginalCase(t, "branch-0")
			cases := []struct {
				name   string
				owners []any
			}{
				{"active-fullwidth-duplicate", []any{"\uff57\uff41\uff50"}},
				{"nonactive-fullwidth-duplicate", []any{"\uff4f\uff54\uff48\uff45\uff52"}},
				{"question-case-space-duplicate", []any{"a?b", "A?B "}},
				{"question-fullwidth-duplicate", []any{"a?b", "\uff21?\uff22"}},
				{"apostrophe-case-space-duplicate", []any{"a'b", "A'B "}},
				{"apostrophe-fullwidth-duplicate", []any{"a'b", "\uff21'\uff22"}},
				{"mixed-domain-duplicate", []any{"a?b'0", "\uff21?\uff22'\uff10 "}},
				{"outside-Chinese", []any{"\u4e2d"}},
				{"outside-NUL", []any{"other\x00"}},
				{"outside-tab", []any{"other\t"}},
				{"outside-fullwidth-question", []any{"other\uff1f"}},
				{"outside-fullwidth-apostrophe", []any{"other\uff07"}},
				{"outside-ideographic-space", []any{"other\u3000"}},
			}
			for _, c := range cases {
				for _, firstID := range []int{-2, 20} {
					t.Run(c.name+"/first-id-"+strconv.Itoa(firstID), func(t *testing.T) {
						vcountVisitWriteSeedOriginal(t, s, baseline)
						conn := s.acquire(t)
						for i, owner := range c.owners {
							if _, err := conn.ExecContext(context.Background(), "INSERT INTO `vcount` (`vid`,`vuser`,`vstarttime`,`vdate`,`vregtime`) VALUES(?,?,'2012-08-02 10:30:00','2026-10-31 00:00:00','2012-08-02 10:30:00')", firstID+i, owner); err != nil {
								conn.Close()
								t.Fatal("binary-unique diagnostic rows could not be seeded", err)
							}
						}
						conn.Close()
						before := vcountVisitWriteSnapshotAll(t, s.db)
						count, err := user.UpdateSQL(context.Background(), baseline.LogicalSQL.Replace("{table}", "vcount"))
						if count != 0 || !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
							t.Fatal("global expanded-domain duplicate/unknown key allowed native UPDATE", count, err)
						}
						if !slices.Equal(before, vcountVisitWriteSnapshotAll(t, s.db)) {
							t.Fatal("expanded-domain pending did not preserve complete rows atomically")
						}
					})
				}
			}
			for _, owner := range []string{"a?b", "a'b", "\uff21?\uff22'\uff10"} {
				t.Run("legal-outside-target-"+owner, func(t *testing.T) {
					vcountVisitWriteSeedOriginal(t, s, baseline)
					conn := s.acquire(t)
					if _, err := conn.ExecContext(context.Background(), "UPDATE `vcount` SET `vuser`=? WHERE `vid`=2", owner); err != nil {
						conn.Close()
						t.Fatal(err)
					}
					conn.Close()
					before := vuserDomainDatasetOwner(t, baseline.Before, 1, legacy.TextFromString(owner))
					after := vuserDomainDatasetOwner(t, baseline.After, 1, legacy.TextFromString(owner))
					vcountVisitWriteVerifyOriginal(t, s.db, before)
					count, err := user.UpdateSQL(context.Background(), baseline.LogicalSQL.Replace("{table}", "vcount"))
					if err != nil || baseline.Affected == nil || count != int64(*baseline.Affected) {
						t.Fatal("legal expanded owner outside target was incorrectly rejected", count, err)
					}
					vcountVisitWriteVerifyOriginal(t, s.db, after)
				})
			}
			t.Log("static active/nonactive canonical duplicates and out-of-domain stored keys refuse saved native UPDATE in both ID orders; complete 25-column snapshots unchanged; single legal question/apostrophe/mixed owners outside target still allow the original target write, with all outside fields unchanged")
		})
	}
}

func vuserDomainDatasetOwner(t *testing.T, source counterSQLDataset, row int, owner legacy.Text) counterSQLDataset {
	t.Helper()
	copy := source
	copy.Tables = slices.Clone(source.Tables)
	copy.Tables[0].Rows = slices.Clone(source.Tables[0].Rows)
	copy.Tables[0].Rows[row] = slices.Clone(source.Tables[0].Rows[row])
	copy.Tables[0].Rows[row][16].Text = slices.Clone(owner)
	copy.Tables[0].Rows[row][29].Hex = vcountVisitWriteUTF16Wire(owner)
	return copy
}

func vuserDomainOriginalParameter(t *testing.T, input legacy.Text) (legacy.Text, string) {
	t.Helper()
	for _, c := range readCounterSQLFixture(t, false).Wire {
		if slices.Equal(c.Input, input) && (c.Input == nil) == (input == nil) {
			if string(c.Original.Exception) != "null" || len(c.Original.Dataset.Tables) != 1 || len(c.Original.Dataset.Tables[0].Rows) != 1 {
				t.Fatal("frozen original VarChar50 wire evidence changed")
			}
			row := c.Original.Dataset.Tables[0].Rows[0]
			return row[2].Text, row[0].Hex
		}
	}
	raw, err := os.ReadFile("../legacy/testdata/sql_vuser_ascii_fullwidth_equality.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "57355955ED895E99C6696F0E3D763FF4B596893FFD9B97CD5FC855DC0CD65C54" {
		t.Fatal("independent original expanded equality evidence changed", err)
	}
	var f struct {
		CanonicalVerified bool `json:"canonical_verified"`
		Cases             []struct {
			Requested legacy.Text       `json:"requested_utf16"`
			Mode      string            `json:"request_mode"`
			Dataset   counterSQLDataset `json:"dataset"`
			Exception json.RawMessage   `json:"exception"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &f); err != nil || !f.CanonicalVerified || len(f.Cases) != 1134 {
		t.Fatal("original expanded equality corpus changed", err)
	}
	for _, c := range f.Cases {
		if c.Mode != "original-VarChar50-parameter" || !slices.Equal(c.Requested, input) || (c.Requested == nil) != (input == nil) {
			continue
		}
		if string(c.Exception) != "null" || len(c.Dataset.Tables) != 2 || len(c.Dataset.Tables[1].Rows) != 1 || len(c.Dataset.Tables[1].Rows[0]) != 3 {
			t.Fatal("original expanded parameter projection changed")
		}
		row := c.Dataset.Tables[1].Rows[0]
		return row[0].Text, row[2].Hex
	}
	t.Fatal("raw request absent from original VarChar50 evidence")
	return nil, ""
}

func vuserDomainAssertCounterModel(t *testing.T, got *auth.WAPCounterModel, original []counterSQLCell) {
	t.Helper()
	row := slices.Clone(original[:25])
	for _, column := range []int{5, 6, 23} {
		cell := &row[column]
		if cell.Kind == "System.DateTime" {
			if cell.DateKind != "Unspecified" || cell.Ticks%600000000 != 0 {
				t.Fatal("source date no longer exact original minute boundary")
			}
			// These original SMALLDATETIME values have no sub-minute component;
			// the native model must retain their captured civil ticks and Kind.
			cell.ParsedTicks = cell.Ticks
		}
	}
	assertCounterOriginalModel(t, got, row)
	for i, column := range vcountVisitWriteTextColumns {
		value, err := auth.WAPCounterModelText(got, vcountVisitWriteColumns[column])
		if err != nil {
			t.Fatal(err)
		}
		if original[column].Kind != "System.DBNull" && vcountVisitWriteUTF16Wire(value) != original[25+i].Hex {
			t.Fatal("saved counter model differs from original independent UTF16 wire", vcountVisitWriteColumns[column])
		}
	}
}

func TestMySQLWAPVuserExpandedSavedCounterReader(t *testing.T) {
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			s := newVcountVisitWriteIsolated(t).userVisitTemporary
			vuserDomainSQLMode(t, s, mode)
			_, counter := vuserDomainSavedBLLs(t, s.db)
			cases := []struct {
				name, baseline string
				input          legacy.Text
				stored         legacy.Text
			}{
				{"ASCII-for-fullwidth", "key-4", legacy.TextFromString("wap"), nil},
				{"fullwidth-parameter", "key-4", legacy.TextFromString("\uff57\uff41\uff50"), nil},
				{"question-parameter", "key-6", legacy.TextFromString("?"), nil},
				{"raw-lone-high-surrogate", "key-6", legacy.Text{0xd800}, nil},
				{"raw-lone-low-surrogate", "key-6", legacy.Text{0xdc00}, nil},
				{"raw-apostrophe-not-SQL-escape", "key-7", legacy.TextFromString("a'b"), nil},
				{"fullwidth-50units-100bytes", "key-4", legacy.TextFromString(strings.Repeat("\uff21", 50)), legacy.TextFromString(strings.Repeat("\uff21", 50))},
				{"fullwidth-51units-truncate-before-CP936", "key-4", legacy.TextFromString(strings.Repeat("\uff21", 51)), legacy.TextFromString(strings.Repeat("\uff21", 50))},
			}
			for _, c := range cases {
				t.Run(c.name, func(t *testing.T) {
					fixture := vuserDomainOriginalCase(t, c.baseline)
					vcountVisitWriteSeedOriginal(t, s, fixture)
					vcountVisitWriteVerifyOriginal(t, s.db, fixture.Before)
					want := slices.Clone(fixture.Before.Tables[0].Rows[0])
					if c.stored != nil {
						// Only fixture owner changes; all other model fields remain
						// the captured original Before row, not an invented After.
						conn := s.acquire(t)
						if _, err := conn.ExecContext(context.Background(), "UPDATE `vcount` SET `vuser`=? WHERE `vid`=1", c.stored.String()); err != nil {
							conn.Close()
							t.Fatal(err)
						}
						conn.Close()
						want[16].Text = slices.Clone(c.stored)
						want[29].Hex = vcountVisitWriteUTF16Wire(c.stored)
					}
					sent, originalWire := vuserDomainOriginalParameter(t, c.input)
					parameter := counterTestParameter(slices.Clone(c.input))
					coerced, err := counterUserParameter(parameter)
					if err != nil || !slices.Equal(coerced, sent) || !slices.Equal(parameter[0].Value, c.input) {
						t.Fatal("saved counter VarChar50 coercion changed raw/effective original input", err)
					}
					wire, err := legacy.EncodeSQLVarCharCP936(c.input[:min(len(c.input), 50)])
					if err != nil || !strings.EqualFold(hex.EncodeToString(wire), originalWire) {
						t.Fatal("saved reader Size50/CP936 bytes differ from original parameter evidence", err)
					}
					before := vcountVisitWriteSnapshotAll(t, s.db)
					model, err := counter.GetModel2(c.input, auth.WAPCounterFormattingZhCN())
					if err != nil || model == nil {
						t.Fatal("saved native GetModel2 expanded-domain lookup failed", err)
					}
					vuserDomainAssertCounterModel(t, model, want)
					if !slices.Equal(before, vcountVisitWriteSnapshotAll(t, s.db)) {
						t.Fatal("saved counter reader changed complete source rows")
					}
				})
			}
			t.Log("saved native GetModel2 retains original VarChar50 UTF16 truncation then CP936 wire, including fullwidth 100-byte values, raw apostrophe and lone surrogates; all 25 model fields/11 UTF16 wires and complete read-only row snapshots checked; no GetCount raw grammar expansion")
		})
	}
}
