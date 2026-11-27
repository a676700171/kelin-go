package repository

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

const wapBBSXiNuHanOracleSHA = "050BFA71FD5AF09B0BAD4A22CB621851042A0C376154142E85CA6491B1026BD1"

type wapBBSXiNuHanOriginalCase struct {
	Name   string
	SiteID legacy.Text `json:"siteid_utf16"`
	ID     legacy.Text `json:"id_utf16"`
	Type   legacy.Text `json:"type_utf16"`
	FailAt int         `json:"fail_at"`
	Error  string      `json:"exception"`
	Inner  string      `json:"inner_exception"`
	Number *int        `json:"sql_number"`
	Events []struct {
		Stage, Name, Number string
		ValueType           string `json:"value_type"`
		Text, Right         legacy.Text
		Completed           bool
	}
	Command *struct {
		Owner       legacy.Text `json:"owner_utf16"`
		CommandType int         `json:"command_type"`
		SQL         legacy.Text `json:"sql_utf16"`
		Parameters  []struct {
			Name      string
			Type      int `json:"sql_type"`
			Size      int32
			ValueType string      `json:"value_type"`
			Value     legacy.Text `json:"value_utf16"`
		}
	}
}

type wapBBSXiNuHanNativeCase struct {
	Name, Profile string
	Before, After [][]*string
	Original      wapBBSXiNuHanOriginalCase
}

func loadWAPBBSXiNuHanOriginal(t *testing.T) ([]wapBBSXiNuHanOriginalCase, []wapBBSXiNuHanNativeCase) {
	t.Helper()
	raw, err := os.ReadFile("testdata/sql_wap_bbs_xinuhan_v2.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != wapBBSXiNuHanOracleSHA {
		t.Fatal("independent original XiNuHan freeze changed", err)
	}
	var receipt struct {
		Version     int
		Identity    string
		ClassSHA    string `json:"class_sha256"`
		Before      string `json:"source_before_sha256"`
		After       string `json:"source_after_sha256"`
		Count       int    `json:"case_count"`
		NativeCount int    `json:"native_case_count"`
		Same        bool   `json:"same_session_verified"`
		Removed     bool   `json:"temporary_fixture_removed"`
		Absent      bool   `json:"independent_physical_fixture_absent"`
		Cases       []wapBBSXiNuHanOriginalCase
		Native      []wapBBSXiNuHanNativeCase `json:"native_cases"`
	}
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.Version != 1 || receipt.Identity != "kelin_legacy_source|KELINLEGACY|Chinese_PRC_CI_AS|1|80" || receipt.ClassSHA != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || receipt.Before != "5FE29B711D871778E77B5CA4D74933918B30FA88F417437260421F65625A15C1" || receipt.After != receipt.Before || receipt.Count != 21 || receipt.NativeCount != 23 || len(receipt.Cases) != 21 || len(receipt.Native) != 23 || !receipt.Same || !receipt.Removed || !receipt.Absent {
		t.Fatal("original XiNuHan engine/source/owned fixture ledger differs")
	}
	return receipt.Cases, receipt.Native
}

type wapBBSXiNuHanProbeError struct{}

func (*wapBBSXiNuHanProbeError) Error() string { return "original XiNuHan observed failure" }
func (*wapBBSXiNuHanProbeError) CLRType() string {
	return "LegacyWapBBSXiNuHanOracle+ProbeException"
}

func wapBBSXiNuHanException(err error) (string, string, *int) {
	if err == nil {
		return "", "", nil
	}
	var sql *WAPBBSListSQLError
	if errors.As(err, &sql) {
		return "System.Data.SqlClient.SqlException", "", &sql.Number
	}
	var conversion *legacy.SQLBigIntConversionError
	if errors.As(err, &conversion) {
		return conversion.CLRType(), conversion.CLRType(), nil
	}
	return bbsViewModelException(err), "", nil
}

func TestWAPBBSXiNuHanOriginalBranchAndFailureOrder(t *testing.T) {
	cases, _ := loadWAPBBSXiNuHanOriginal(t)
	for _, item := range cases {
		t.Run(item.Name, func(t *testing.T) {
			var events []*wapBBSXiNuHanEvent
			var command *wapBBSXiNuHanCommand
			err := runWAPBBSXiNuHan(item.SiteID, item.ID, item.Type, func(e *wapBBSXiNuHanEvent) error {
				events = append(events, e)
				if len(events) == item.FailAt {
					return &wapBBSXiNuHanProbeError{}
				}
				return nil
			}, func(c wapBBSXiNuHanCommand) (int64, error) {
				command = &c
				return -1, nil
			})
			if got, _, _ := wapBBSXiNuHanException(err); got != item.Error {
				t.Fatal("original XiNuHan failure type changed", got, item.Error)
			}
			if len(events) != len(item.Events) {
				t.Fatal("original event count changed", len(events), len(item.Events))
			}
			for i, e := range events {
				original := item.Events[i]
				want := wapBBSXiNuHanEvent{Stage: original.Stage, Name: original.Name, Number: original.Number, ValueType: original.ValueType, Text: original.Text, Right: original.Right, Completed: original.Completed}
				if !reflect.DeepEqual(*e, want) {
					t.Fatal("original event changed", i+1, *e, want)
				}
			}
			if (command == nil) != (item.Command == nil) {
				t.Fatal("original ExecuteNonQuery boundary changed")
			}
			if command != nil {
				if !slices.Equal(command.SQL, item.Command.SQL) || item.Command.CommandType != 1 || item.Command.Owner.String() != "saved-original-XiNuHan" || len(command.Parameters) != 2 || len(item.Command.Parameters) != 2 {
					t.Fatal("original XiNuHan SQL/owner/parameter shape changed")
				}
				for i, parameter := range command.Parameters {
					p := item.Command.Parameters[i]
					if parameter.Name != p.Name || parameter.Size != p.Size || p.Type != 0 || !slices.Equal(parameter.Value, p.Value) {
						t.Fatal("original two BigInt string parameters/order changed", i)
					}
				}
			}
		})
	}
}

func TestWAPBBSXiNuHanFullMappedDDLProof(t *testing.T) {
	raw, err := os.ReadFile("testdata/mysql_wap_bbs_xinuhan_ddl.txt")
	if err != nil || !wapBBSXiNuHanDDLProven(string(raw)) {
		t.Fatal("full witnessed mapped wap_bbs DDL changed", err)
	}
	for _, changed := range []string{
		strings.Replace(string(raw), "`suport` bigint", "`suport` int", 1),
		strings.Replace(string(raw), "`book_click` bigint", "`book_click` bigint unsigned", 1),
		strings.Replace(string(raw), "UNIQUE KEY `PK_id`", "KEY `PK_id`", 1),
		strings.Replace(string(raw), "`book_re` bigint DEFAULT '0'", "`book_re` bigint NOT NULL DEFAULT '0'", 1),
		strings.Replace(string(raw), "`book_author` varchar(50)", "`book_author` varchar(51)", 1),
	} {
		if wapBBSXiNuHanDDLProven(changed) {
			t.Fatal("full column/nullability/unique/index contract drift admitted")
		}
	}
	if !wapBBSXiNuHanDDLProven(strings.Replace(string(raw), "AUTO_INCREMENT=21", "AUTO_INCREMENT=1024", 1)) {
		t.Fatal("legitimate unchanged-schema allocator advance rejected")
	}
}
