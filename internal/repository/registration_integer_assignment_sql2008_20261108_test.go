package repository

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"unicode/utf16"
)

// Exact bytes from the completed SQL2008 READ_ONLY variable-assignment capture.
// Receipt 32471348229F4BC94CF5BADBC43F9E84922D1788C555AB36CD5DC10E912E9622;
// summary 3E8F63D1559AAB4FC41629474A327D410E4C3A0B363D5D2438C3542BB64B14C0.
// This replay does not connect to SQL, allocate an identity, or establish that
// our pending errors reproduce the source exception or its HTTP behavior.
const registrationIntegerSQL2008FixtureSHA20261108 = "F04DB2529BAAB1F46838FD495D4B544F35DEF40449C64AAF38361550ABF3B214"

type registrationIntegerSQL2008Case20261108 struct {
	Ordinal             int      `json:"ordinal"`
	CaseID              string   `json:"case_id"`
	InputID             string   `json:"input_id"`
	SQLType             string   `json:"sql_type"`
	Raw                 string   `json:"raw"`
	RawUTF16            []uint16 `json:"raw_utf16"`
	SQL                 string   `json:"sql"`
	SQLUTF16            []uint16 `json:"sql_utf16"`
	Outcome             string   `json:"outcome"`
	Fatal               bool     `json:"fatal"`
	PostSessionVerified bool     `json:"post_session_verified"`
	ConnectionBefore    string   `json:"connection_state_before"`
	ConnectionAfter     string   `json:"connection_state_after"`
	ProviderSQLType     string   `json:"provider_sql_type"`
	FieldCount          int      `json:"field_count"`
	HasResultRow        bool     `json:"has_result_row"`
	Result              *struct {
		Kind             string `json:"kind"`
		CLRType          string `json:"clr_type"`
		InvariantDecimal string `json:"invariant_decimal"`
	} `json:"result"`
	Exception *struct {
		Kind   string `json:"kind"`
		Number int    `json:"number"`
		Class  int    `json:"class"`
	} `json:"exception"`
	PostSession struct {
		SPID             int    `json:"spid"`
		Options          int    `json:"options"`
		EnginePID        int    `json:"engine_pid"`
		Database         string `json:"database"`
		TransactionCount int    `json:"transaction_count"`
		TransactionState int    `json:"transaction_state"`
		Identity         struct {
			Kind             string  `json:"kind"`
			CLRType          string  `json:"clr_type"`
			InvariantDecimal *string `json:"invariant_decimal"`
		} `json:"identity"`
	} `json:"post_session"`
}

func TestRegistrationIntegerAssignmentSQL2008Vectors20261108(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "registration_integer_assignment_sql2008_20261108.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%X", sha256.Sum256(raw)); got != registrationIntegerSQL2008FixtureSHA20261108 {
		t.Fatal("original 225-case capture bytes changed; do not regenerate expectations")
	}
	lines := bytes.Split(raw, []byte{'\n'})
	if len(lines) != 226 || len(lines[225]) != 0 {
		t.Fatal("exact 225 newline-terminated original records required")
	}
	types := []string{"smallint", "int", "bigint"}
	bits := []int{16, 32, 64}
	clr := []string{"System.Int16", "System.Int32", "System.Int64"}
	seen := make(map[string]bool, 225)
	inputs := make(map[string]int, 75)
	var previous registrationIntegerSQL2008Case20261108
	scalars, exceptions := 0, 0
	for i, line := range lines[:225] {
		var tc registrationIntegerSQL2008Case20261108
		if err := json.Unmarshal(line, &tc); err != nil {
			t.Fatalf("original record %d: %v", i+1, err)
		}
		index := i % 3
		if tc.Ordinal != i+1 || tc.SQLType != types[index] || tc.InputID == "" || tc.CaseID != tc.InputID+"/"+tc.SQLType || seen[tc.CaseID] {
			t.Fatalf("original one-based ordinal/type/unique case identity differs at %d", i+1)
		}
		if index != 0 && (tc.InputID != previous.InputID || tc.Raw != previous.Raw) {
			t.Fatal("original three-type group changed its exact raw input")
		}
		seen[tc.CaseID], previous = true, tc
		inputs[tc.InputID]++
		query := "DECLARE @v " + tc.SQLType + "; SET @v='" + tc.Raw + "'; SELECT @v"
		if tc.SQL != query || !reflect.DeepEqual(tc.RawUTF16, utf16.Encode([]rune(tc.Raw))) || !reflect.DeepEqual(tc.SQLUTF16, utf16.Encode([]rune(query))) {
			t.Fatal("original raw/non-N SQL UTF16 was rewritten")
		}
		session := tc.PostSession
		if tc.Fatal || !tc.PostSessionVerified || tc.ConnectionBefore != "Open" || tc.ConnectionAfter != "Open" ||
			session.SPID != 51 || session.Options != 5432 || session.EnginePID != 1252 || session.Database != "kelin_legacy_source" || session.TransactionCount != 0 || session.TransactionState != 0 ||
			session.Identity.Kind != "DBNull" || session.Identity.CLRType != "System.DBNull" || session.Identity.InvariantDecimal != nil {
			t.Fatal("original connection/session/identity qualification is incomplete")
		}
		switch tc.Outcome {
		case "scalar":
			scalars++
			if tc.Result == nil || tc.Exception != nil || tc.Result.Kind != "value" || tc.Result.CLRType != clr[index] || tc.ProviderSQLType != tc.SQLType || tc.FieldCount != 1 || !tc.HasResultRow {
				t.Fatal("original scalar provider/CLR/result shape changed")
			}
		case "sql_exception":
			exceptions++
			if tc.Exception == nil || tc.Exception.Kind != "SqlException" || tc.Exception.Number <= 0 || tc.Exception.Class >= 20 || tc.Result != nil || tc.HasResultRow {
				t.Fatal("original nonfatal SQL exception shape changed")
			}
		default:
			t.Fatalf("unobserved or unexpected original outcome %q", tc.Outcome)
		}
		t.Run(tc.CaseID, func(t *testing.T) {
			got, err := registrationIntegerLiteral(tc.Raw, bits[index])
			if tc.Outcome == "sql_exception" {
				if !errors.Is(err, ErrRegistrationWritePending) {
					t.Fatalf("source-rejected assignment accepted: value=%d err=%v", got, err)
				}
				return
			}
			want, parseErr := strconv.ParseInt(tc.Result.InvariantDecimal, 10, bits[index])
			if parseErr != nil || err != nil || got != want {
				t.Fatalf("original integer %q (%s): got=%d err=%v want=%s parse=%v", tc.Raw, tc.SQLType, got, err, tc.Result.InvariantDecimal, parseErr)
			}
			// Exercise the actual user-plan boundary too, without changing its
			// other fields. Sex is SMALLINT; raw money is BIGINT and wins over typed.
			if index == 0 || index == 2 {
				in := registrationPlanInput20261108()
				arg := 5
				if index == 0 {
					in.Sex = tc.Raw
				} else {
					in.InitialMoney = -105
					in.InitialMoneyLiteral = &tc.Raw
					arg = 8
				}
				plan, planErr := planRegistrationUserInsert(in)
				if planErr != nil || len(plan.args) != 12 || plan.args[arg] != want {
					t.Fatalf("original scalar lost at the user-plan boundary: %#v %v", plan, planErr)
				}
			}
		})
	}
	if len(seen) != 225 || len(inputs) != 75 || scalars != 84 || exceptions != 141 {
		t.Fatal("original 75x3 matrix/outcome membership is incomplete")
	}
	for id, count := range inputs {
		if count != 3 {
			t.Fatalf("original input %s has %d types, want 3", id, count)
		}
	}
}
