package repository

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

// This file is an opt-in acceptance instrument, never a normal-storage gate.
const bbsStorageEnv = "KELIN_TEST_BBS_ADMIN_STORAGE_"
const bbsStorageScope = "owned-bbs-admin-storage-only"
const bbsStorageUUID = "9389647c-d2a4-11f1-92c6-e43a6e12ac2d"
const bbsStorageAuditHash = "45FAB3354EF02B6D972C49771F7645FAA31A182CE456FB55232428D63A37E5AB"
const bbsStorageRunnerAuditHash = "6A7E5F28CE4D0575B7FC6D23A58F0B3EDF0E9A9D351275A0AC8DCC0644A1E2CB"
const bbsStorageIdentitySQL = "SELECT CONNECTION_ID(),DATABASE(),CURRENT_USER(),@@server_uuid,@@port,@@session.sql_mode,@@session.autocommit,@@session.time_zone,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,CURRENT_ROLE()"

var bbsStorageOwned = regexp.MustCompile(`^kelin_bbs_admin_mysql_[0-9a-f]{32}$`)
var bbsStorageHashPattern = regexp.MustCompile(`^[0-9A-F]{64}$`)
var bbsStorageNoncePattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
var bbsStorageModes = []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"}
var bbsStorageNames = strings.Fields(`top-set-one top-noop-zero top-missing-id top-other-site top-int32-min top-int32-max top-int32-below top-int32-above
good-set-one good-noop-zero good-int32-min good-int32-max good-int32-below good-int32-above
check-set-one check-noop-zero check-smallint-min check-smallint-max check-smallint-below check-smallint-above check-missing-id check-other-site
checkall-one checkall-zero checkall-missing-site checkall-smallint-max checkall-overflow
set-total-max set-total-min set-total-noop set-total-missing-class set-total-other-site
read-all-page1 read-all-page2 read-all-page3 read-stale-total5-page2 read-class42-page1 read-class42-page2 read-full-view read-null-optionals read-zero read-page0 read-null-required read-negative-top
read-size-int32-overflow read-page-int32-overflow read-total-int32-overflow`)

type bbsStorageBox struct {
	Type  string   `json:"type"`
	Value string   `json:"value,omitempty"`
	UTF16 []uint16 `json:"utf16,omitempty"`
	Ticks string   `json:"ticks,omitempty"`
	Kind  int32    `json:"kind,omitempty"`
	Civil string   `json:"civil,omitempty"`
}
type bbsStorageText struct {
	Text  string   `json:"text"`
	UTF16 []uint16 `json:"utf16"`
}
type bbsStorageError struct {
	Type      string           `json:"type"`
	Inner     *bbsStorageError `json:"inner"`
	SQLErrors []struct {
		Number int `json:"number"`
	} `json:"sql_errors"`
}
type bbsStorageState struct {
	Rows     map[string][]map[string]*bbsStorageBox `json:"rows"`
	Identity []map[string]*bbsStorageBox            `json:"identity"`
}
type bbsStorageColumn struct {
	Ordinal     int    `json:"ordinal"`
	Name        string `json:"name"`
	CLRType     string `json:"clr_type"`
	AllowDBNull bool   `json:"allow_dbnull"`
}
type bbsStorageDataset struct {
	Tables []struct {
		Ordinal int                `json:"ordinal"`
		Columns []bbsStorageColumn `json:"columns"`
		Rows    []struct {
			Ordinal int              `json:"ordinal"`
			Cells   []*bbsStorageBox `json:"cells"`
		} `json:"rows"`
	} `json:"tables"`
}
type bbsStorageCase struct {
	Name      string         `json:"name"`
	Group     string         `json:"group"`
	SQL       bbsStorageText `json:"sql"`
	Arguments struct {
		Site  string `json:"siteid"`
		Class string `json:"classid"`
		Total string `json:"total"`
	} `json:"arguments"`
	Size             string                      `json:"size"`
	Page             string                      `json:"page"`
	Total            string                      `json:"total"`
	Where            bbsStorageText              `json:"where"`
	Fields           string                      `json:"fields"`
	Order            string                      `json:"order"`
	Direction        int32                       `json:"direction"`
	MapperOnly       bool                        `json:"mapper_only"`
	Result           *bbsStorageBox              `json:"result"`
	Exception        *bbsStorageError            `json:"exception"`
	DatasetException *bbsStorageError            `json:"dataset_exception"`
	MapperException  *bbsStorageError            `json:"mapper_exception"`
	Dataset          *bbsStorageDataset          `json:"dataset"`
	Models           []map[string]*bbsStorageBox `json:"models"`
	Before           bbsStorageState             `json:"before"`
	After            bbsStorageState             `json:"after"`
}
type bbsStorageManifest struct {
	SchemaVersion         int               `json:"schema_version"`
	Nonce                 string            `json:"nonce"`
	Output                string            `json:"output_directory"`
	PreparePath           string            `json:"prepare_path"`
	PrepareHash           string            `json:"prepare_sha256"`
	ApprovalPath          string            `json:"approval_path"`
	ApprovalHash          string            `json:"approval_sha256"`
	NativeDirectory       string            `json:"native_directory"`
	NativeAuditHash       string            `json:"native_audit_sha256"`
	NativeRunnerAuditHash string            `json:"native_runner_audit_sha256"`
	NativeReceiptHash     string            `json:"native_receipt_sha256"`
	NativeDirectHash      string            `json:"native_direct_audit_sha256"`
	NativeOuterHash       string            `json:"native_outer_observation_sha256"`
	ConfigPath            string            `json:"config_path"`
	Modes                 []string          `json:"modes"`
	CaseNames             []string          `json:"case_names"`
	Files                 map[string]string `json:"files"`
	BeforeDirectory       string            `json:"runner_before_protection_directory"`
	BeforeFiles           map[string]string `json:"runner_before_protection_files"`
}
type bbsStorageEvidence struct {
	Manifest bbsStorageManifest
	Cases    []bbsStorageCase
	Seed     bbsStorageState
}

func bbsStorageHash(raw []byte) string { return fmt.Sprintf("%X", sha256.Sum256(raw)) }
func bbsStorageDecode(raw []byte, value any) error {
	// Reject duplicate keys before typed decoding; a signed hash must not hide
	// two parser-dependent interpretations of approval or evidence.
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var walk func() error
	walk = func() error {
		tok, err := d.Token()
		if err != nil {
			return err
		}
		delim, ok := tok.(json.Delim)
		if !ok {
			return nil
		}
		seen := map[string]bool{}
		for d.More() {
			if delim == '{' {
				key, err := d.Token()
				if err != nil {
					return err
				}
				s, ok := key.(string)
				if !ok || seen[s] {
					return errors.New("duplicate JSON key")
				}
				seen[s] = true
			}
			if err := walk(); err != nil {
				return err
			}
		}
		_, err = d.Token()
		return err
	}
	if err := walk(); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("trailing JSON")
	}
	d = json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	return d.Decode(value)
}
func bbsStorageReadHash(path, hash string) ([]byte, error) {
	if !filepath.IsAbs(path) || !bbsStorageHashPattern.MatchString(hash) {
		return nil, errors.New("absolute path and uppercase SHA256 required")
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil || !strings.EqualFold(filepath.Clean(real), filepath.Clean(path)) {
		return nil, errors.New("missing or redirected evidence path")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if bbsStorageHash(raw) != hash {
		return nil, fmt.Errorf("evidence hash differs: %s", path)
	}
	return raw, nil
}
func bbsStorageObject(raw []byte) (map[string]any, error) {
	var o map[string]any
	err := bbsStorageDecode(raw, &o)
	return o, err
}
func bbsStorageRequire(o map[string]any, required map[string]any) error {
	for k, v := range required {
		if actual, ok := o[k]; !ok || !reflect.DeepEqual(actual, v) {
			return fmt.Errorf("evidence field differs: %s", k)
		}
	}
	return nil
}
func bbsStorageSameJSON(a, b []byte) bool {
	var x, y any
	return bbsStorageDecode(a, &x) == nil && bbsStorageDecode(b, &y) == nil && reflect.DeepEqual(x, y)
}
func bbsStorageNamesCheck(cases []bbsStorageCase) error {
	if len(cases) != 47 {
		return errors.New("native47 missing or duplicated")
	}
	for i, c := range cases {
		if c.Name != bbsStorageNames[i] {
			return fmt.Errorf("native case %d order/membership differs", i)
		}
	}
	return nil
}
func bbsStorageApprovalBoundary(opt string) (bool, error) {
	if opt == "" {
		return false, nil
	}
	if opt != bbsStorageScope {
		return false, errors.New("unrecognized explicit isolated opt-in")
	}
	return true, nil
}
func bbsStorageLoadEvidence() (bbsStorageEvidence, error) {
	var e bbsStorageEvidence
	raw, err := bbsStorageReadHash(os.Getenv(bbsStorageEnv+"MANIFEST"), os.Getenv(bbsStorageEnv+"MANIFEST_SHA256"))
	if err != nil {
		return e, err
	}
	if err = bbsStorageDecode(raw, &e.Manifest); err != nil {
		return e, err
	}
	m := e.Manifest
	if m.SchemaVersion != 1 || !bbsStorageNoncePattern.MatchString(m.Nonce) || !reflect.DeepEqual(m.Modes, bbsStorageModes) || !reflect.DeepEqual(m.CaseNames, bbsStorageNames) || m.NativeAuditHash != bbsStorageAuditHash || m.NativeRunnerAuditHash != bbsStorageRunnerAuditHash {
		return e, errors.New("manifest scope, native frozen audit, modes or matrix differs")
	}
	for key, value := range map[string]string{"OUTPUT": m.Output, "NONCE": m.Nonce, "CONFIG": m.ConfigPath, "NATIVE_DIRECTORY": m.NativeDirectory, "NATIVE_RECEIPT_SHA256": m.NativeReceiptHash, "NATIVE_DIRECT_AUDIT_SHA256": m.NativeDirectHash, "PREPARE_SHA256": m.PrepareHash, "APPROVAL_SHA256": m.ApprovalHash} {
		if os.Getenv(bbsStorageEnv+key) != value {
			return e, fmt.Errorf("manifest/environment mismatch: %s", key)
		}
	}
	if !filepath.IsAbs(m.Output) || filepath.Clean(m.ApprovalPath) != filepath.Join(m.Output, "approval-bbs-admin-storage-mysql.json") || filepath.Dir(os.Getenv(bbsStorageEnv+"MANIFEST")) != m.Output {
		return e, errors.New("manifest/approval not in owned output")
	}
	approvalRaw, err := bbsStorageReadHash(m.ApprovalPath, m.ApprovalHash)
	if err != nil {
		return e, err
	}
	approval, err := bbsStorageObject(approvalRaw)
	if err != nil {
		return e, err
	}
	err = bbsStorageRequire(approval, map[string]any{"schema_version": json.Number("1"), "approved": true, "approval_source": "user", "scope": "bbs-admin-storage-mysql-fixture", "action": "ExecuteOnce", "nonce": m.Nonce, "output_directory": m.Output, "prepare_sha256": m.PrepareHash, "native_directory": m.NativeDirectory, "native_audit_sha256": m.NativeAuditHash, "native_runner_audit_sha256": m.NativeRunnerAuditHash, "native_receipt_sha256": m.NativeReceiptHash, "native_direct_audit_sha256": m.NativeDirectHash, "native_outer_observation_sha256": m.NativeOuterHash})
	if err != nil {
		return e, err
	}
	modesRaw, _ := json.Marshal(approval["modes"])
	wantedModes, _ := json.Marshal(m.Modes)
	if !bbsStorageSameJSON(modesRaw, wantedModes) {
		return e, errors.New("approval modes differ")
	}
	for _, field := range []string{"approval_text", "approval_reference"} {
		if text, _ := approval[field].(string); strings.TrimSpace(text) == "" {
			return e, errors.New("human approval text/reference missing")
		}
	}
	get := func(name string) ([]byte, error) {
		path := filepath.Join(m.NativeDirectory, name)
		return bbsStorageReadHash(path, m.Files[path])
	}
	for name, hash := range map[string]string{"audit.json": m.NativeAuditHash, "runner-audit.json": m.NativeRunnerAuditHash, "receipt.json": m.NativeReceiptHash, "runner-direct-audit.json": m.NativeDirectHash, "execute-outer-observation.json": m.NativeOuterHash} {
		if m.Files[filepath.Join(m.NativeDirectory, name)] != hash {
			return e, fmt.Errorf("native manifest pin missing: %s", name)
		}
	}
	readObject := func(name string) (map[string]any, error) {
		b, err := get(name)
		if err != nil {
			return nil, err
		}
		return bbsStorageObject(b)
	}
	r, err := readObject("receipt.json")
	if err != nil {
		return e, err
	}
	err = bbsStorageRequire(r, map[string]any{"complete": true, "case_count": json.Number("47"), "all_owned_drop_absence_verified": true, "complete_source_witness_unchanged": true, "original_source_DML": json.Number("0"), "development_DML": json.Number("0"), "grants": json.Number("0"), "created_triggers": json.Number("0"), "old_capture_replayed": false, "http": false, "normal_storage_enabled": false})
	if err != nil {
		return e, err
	}
	nativeNonce, ok := r["nonce"].(string)
	if !ok || !bbsStorageNoncePattern.MatchString(nativeNonce) {
		return e, errors.New("native nonce missing")
	}
	owned, ok := r["owned_database"].(string)
	if !ok || owned == "" {
		return e, errors.New("native owned catalog missing")
	}
	audit, err := readObject("audit.json")
	if err != nil {
		return e, err
	}
	if err = bbsStorageRequire(audit, map[string]any{"complete": true, "no_database": true, "no_http": true, "original_DLL_rewritten": false, "nonce": nativeNonce, "owned_database": owned, "output_directory": m.NativeDirectory, "schema_sha256": "BEAA03D88BA0EC1B77171D4AC0B6D4B5F2178EC1D8E0CA34D2DF41204A9F2CD7", "original_DLL_sha256": "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A"}); err != nil {
		return e, err
	}
	if r["schema_sha256"] != audit["schema_sha256"] || r["original_DLL_sha256"] != audit["original_DLL_sha256"] {
		return e, errors.New("native original schema/DLL pin differs")
	}
	direct, err := readObject("runner-direct-audit.json")
	if err != nil {
		return e, err
	}
	err = bbsStorageRequire(direct, map[string]any{"complete": true, "nonce": nativeNonce, "owned_database": owned, "native_actual_exit": json.Number("0"), "before_protection_actual_exit": json.Number("0"), "after_protection_actual_exit": json.Number("0"), "paired_protection_files": json.Number("90"), "development41_tables_and5_accounts_unchanged": true, "all_owned_drop_absence_verified": true, "complete_source_witness_unchanged": true, "receipt_sha256": m.NativeReceiptHash, "audit_sha256": m.NativeAuditHash, "runner_audit_sha256": m.NativeRunnerAuditHash, "normal_storage_enabled": false})
	if err != nil {
		return e, err
	}
	terminal, err := readObject("runner-terminal-Execute.json")
	if err != nil {
		return e, err
	}
	err = bbsStorageRequire(terminal, map[string]any{"action": "Execute", "nonce": nativeNonce, "complete": true, "runner_exit_code_to_return": json.Number("0"), "native_actual_exit": json.Number("0"), "before_protection_actual_exit": json.Number("0"), "after_protection_actual_exit": json.Number("0"), "automatic_replay": false, "normal_storage_enabled": false})
	if err != nil {
		return e, err
	}
	outer, err := readObject("execute-outer-observation.json")
	if err != nil {
		return e, err
	}
	err = bbsStorageRequire(outer, map[string]any{"schema_version": json.Number("1"), "action": "Execute", "completed": true, "actual_outer_process_exit_code": json.Number("0"), "nonce": nativeNonce, "owned_database": owned, "runner_terminal_sha256": m.Files[filepath.Join(m.NativeDirectory, "runner-terminal-Execute.json")], "native_direct_audit_sha256": m.NativeDirectHash, "outer_exit_observed_not_inferred_from_inner_status": true})
	if err != nil {
		return e, err
	}
	if chunk, ok := outer["actual_outer_terminal_chunk"].(string); !ok || strings.TrimSpace(chunk) == "" {
		return e, errors.New("actual native outer terminal chunk missing")
	}
	cleanup, err := readObject("cleanup.json")
	if err != nil {
		return e, err
	}
	err = bbsStorageRequire(cleanup, map[string]any{"complete": true, "owned_database": owned, "drop_absence_verified": true, "owner_sid_verified": true, "files_verified": true, "marker_verified": true, "ready_schema_verified": true, "creator_session_verified": true, "forced_disconnect": false})
	if err != nil {
		return e, err
	}
	if direct["cleanup_sha256"] != m.Files[filepath.Join(m.NativeDirectory, "cleanup.json")] || direct["protection_pairs_sha256"] != m.Files[filepath.Join(m.NativeDirectory, "protection-paired.json")] {
		return e, errors.New("direct cleanup/protection pin differs")
	}
	witness, ok := r["source_witness_sha256"].(string)
	if !ok || direct["source_witness_sha256"] != witness {
		return e, errors.New("source witness pin differs")
	}
	for _, name := range []string{"before-source-witness.json", "after-source-witness.json"} {
		if m.Files[filepath.Join(m.NativeDirectory, name)] != witness {
			return e, errors.New("source witness pair not identical")
		}
		if _, err = get(name); err != nil {
			return e, err
		}
	}
	casesRaw, _ := json.Marshal(r["cases"])
	if err = bbsStorageDecode(casesRaw, &e.Cases); err != nil {
		return e, err
	}
	if err = bbsStorageNamesCheck(e.Cases); err != nil {
		return e, err
	}
	var rawCases []json.RawMessage
	if err = bbsStorageDecode(casesRaw, &rawCases); err != nil {
		return e, err
	}
	for i, c := range e.Cases {
		b, err := get("native-case-" + c.Name + ".json")
		if err != nil {
			return e, err
		}
		if !bbsStorageSameJSON(rawCases[i], b) {
			return e, fmt.Errorf("native receipt/case differs: %s", c.Name)
		}
		stages := []string{"update"}
		if i >= 27 && i < 32 {
			stages = []string{"setTotal"}
		}
		if i >= 32 {
			stages = []string{"mapper"}
			if !c.MapperOnly {
				stages = append(stages, "dataset")
			}
		}
		caseObject, err := bbsStorageObject(b)
		if err != nil {
			return e, err
		}
		timeout := json.Number("120")
		if i < 27 {
			timeout = json.Number("30")
		}
		if err = bbsStorageRequire(caseObject, map[string]any{"observed_before_assertions": true, "original_timeout_seconds": timeout}); err != nil {
			return e, err
		}
		for _, stage := range stages {
			ret, err := readObject("native-return-" + c.Name + "-" + stage + ".json")
			if err != nil {
				return e, err
			}
			if err = bbsStorageRequire(ret, map[string]any{"name": c.Name, "stage": stage, "observed_before_state_and_assertions": true}); err != nil {
				return e, err
			}
			field := "exception"
			if stage == "dataset" {
				field = "dataset_exception"
			} else if stage == "mapper" {
				field = "mapper_exception"
			}
			if !reflect.DeepEqual(ret["exception"], caseObject[field]) {
				return e, errors.New("raw escaped exception differs from receipt")
			}
			if i < 27 && !reflect.DeepEqual(ret["result"], caseObject["result"]) {
				return e, errors.New("raw native matched result differs from receipt")
			}
		}
		if i >= 32 && !c.MapperOnly {
			pair, err := readObject("dataset-return-" + c.Name + ".json")
			if err != nil {
				return e, err
			}
			if err = bbsStorageRequire(pair, map[string]any{"name": c.Name, "independent_original_GetList_call": true, "not_same_dataset_as_mapper": true}); err != nil {
				return e, err
			}
			if !reflect.DeepEqual(pair["dataset"], caseObject["dataset"]) || !reflect.DeepEqual(pair["exception"], caseObject["dataset_exception"]) {
				return e, errors.New("independent original DataSet capture differs")
			}
			middle, err := get("between-reader-calls-" + c.Name + ".json")
			if err != nil {
				return e, err
			}
			before, _ := json.Marshal(caseObject["before"])
			if !bbsStorageSameJSON(middle, before) {
				return e, errors.New("native independent reader calls changed state")
			}
			if c.Dataset != nil {
				for _, ext := range []string{"xml", "xsd"} {
					if _, err = get("dataset-" + c.Name + "." + ext); err != nil {
						return e, err
					}
				}
			}
		}
	}
	seedRaw, err := get("seed-state.json")
	if err != nil {
		return e, err
	}
	if err = bbsStorageDecode(seedRaw, &e.Seed); err != nil {
		return e, err
	}
	if _, err = get("seed-inputs.json"); err != nil {
		return e, err
	}
	if err = bbsStorageValidateCases(e.Cases, e.Seed); err != nil {
		return e, err
	}
	// Only after the human/native boundary is closed may broader frozen inputs
	// (including the config's bytes, but never a password) be inspected.
	if _, err = bbsStorageReadHash(m.PreparePath, m.PrepareHash); err != nil {
		return e, err
	}
	executable, err := os.Executable()
	if err != nil || filepath.Dir(executable) != m.Output || m.Files[executable] == "" {
		return e, errors.New("running test executable is not the prepared output artifact")
	}
	for path, hash := range m.Files {
		if _, err = bbsStorageReadHash(path, hash); err != nil {
			return e, err
		}
	}
	if err = filepath.WalkDir(m.NativeDirectory, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&os.ModeSymlink != 0 {
			return errors.New("redirected native evidence")
		}
		if !d.IsDir() && m.Files[path] == "" {
			return fmt.Errorf("unmanifested native artifact: %s", path)
		}
		return nil
	}); err != nil {
		return e, err
	}
	if err = bbsStorageProtection(m.NativeDirectory, "before-protection", m.Files); err != nil {
		return e, err
	}
	if err = bbsStorageProtection(m.NativeDirectory, "after-protection", m.Files); err != nil {
		return e, err
	}
	for path, hash := range m.Files {
		if filepath.Dir(path) == filepath.Join(m.NativeDirectory, "before-protection") && m.Files[filepath.Join(m.NativeDirectory, "after-protection", filepath.Base(path))] != hash {
			return e, errors.New("native development90 changed")
		}
	}
	if len(m.BeforeFiles) != 90 || filepath.Dir(m.BeforeDirectory) != m.Output {
		return e, errors.New("new runner protection boundary missing")
	}
	if err = bbsStorageProtection(filepath.Dir(m.BeforeDirectory), filepath.Base(m.BeforeDirectory), m.BeforeFiles); err != nil {
		return e, err
	}
	return e, nil
}
func bbsStorageProtection(root, sub string, files map[string]string) error {
	dir := filepath.Join(root, sub)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(entries) != 90 {
		return errors.New("protection inventory not 90")
	}
	for _, entry := range entries {
		if entry.IsDir() {
			return errors.New("unexpected protection directory")
		}
		if _, err = bbsStorageReadHash(filepath.Join(dir, entry.Name()), files[filepath.Join(dir, entry.Name())]); err != nil {
			return err
		}
	}
	raw, err := bbsStorageReadHash(filepath.Join(dir, "receipt.json"), files[filepath.Join(dir, "receipt.json")])
	if err != nil {
		return err
	}
	r, err := bbsStorageObject(raw)
	if err != nil {
		return err
	}
	return bbsStorageRequire(r, map[string]any{"complete": true, "action": "ReadOnly", "snapshot_only": true, "database": "kelin", "server_uuid": bbsStorageUUID, "port": json.Number("13306"), "principal": "root@localhost", "business_base_tables": json.Number("41"), "all_account_count": json.Number("5"), "grants_attempted": json.Number("0"), "grants_executed": json.Number("0"), "business_dml_executed": false, "ddl_executed": false, "session_set_executed": false, "triggers_created": json.Number("0"), "acceptance_database_created": false, "sqlserver_accessed": false})
}

type bbsStoragePlanCase struct {
	Name, SQL, Group     string
	Site, ID, Value      int64
	Read                 WAPBBSPageQuery
	Overflow, MapperOnly bool
}

func bbsStoragePlan() []bbsStoragePlanCase {
	p := make([]bbsStoragePlanCase, 0, 47)
	add := func(action string, values [][4]int64) {
		for _, v := range values {
			c := bbsStoragePlanCase{Group: "MainBLL.UpdateSQL", Site: v[1], ID: v[2], Value: v[0], Overflow: v[3] != 0}
			field := map[string]string{"top": "book_top", "good": "book_good", "check": "ischeck", "checkall": "ischeck"}[action]
			if action == "checkall" {
				c.SQL = fmt.Sprintf("update wap_bbs set ischeck=%d  where ischeck <>%d and userid=%d", c.Value, c.Value, c.Site)
			} else if action == "check" {
				c.SQL = fmt.Sprintf("update wap_bbs set ischeck=%d  where id=%d and userid=%d", c.Value, c.ID, c.Site)
			} else {
				c.SQL = fmt.Sprintf("update wap_bbs set %s=%d where userid=%d and id=%d", field, c.Value, c.Site, c.ID)
			}
			p = append(p, c)
		}
	}
	add("top", [][4]int64{{1, 1000, 101, 0}, {0, 1000, 101, 0}, {1, 1000, 9999, 0}, {1, 2000, 101, 0}, {math.MinInt32, 1000, 101, 0}, {math.MaxInt32, 1000, 101, 0}, {math.MinInt32 - 1, 1000, 101, 1}, {math.MaxInt32 + 1, 1000, 101, 1}})
	add("good", [][4]int64{{1, 1000, 101, 0}, {0, 1000, 101, 0}, {math.MinInt32, 1000, 101, 0}, {math.MaxInt32, 1000, 101, 0}, {math.MinInt32 - 1, 1000, 101, 1}, {math.MaxInt32 + 1, 1000, 101, 1}})
	add("check", [][4]int64{{1, 1000, 101, 0}, {0, 1000, 101, 0}, {math.MinInt16, 1000, 101, 0}, {math.MaxInt16, 1000, 101, 0}, {math.MinInt16 - 1, 1000, 101, 1}, {math.MaxInt16 + 1, 1000, 101, 1}, {1, 1000, 9999, 0}, {1, 2000, 101, 0}})
	add("checkall", [][4]int64{{1, 1000, 0, 0}, {0, 1000, 0, 0}, {1, -1, 0, 0}, {math.MaxInt16, 1000, 0, 0}, {math.MaxInt16 + 1, 1000, 0, 1}})
	for _, v := range [][3]int64{{1000, 42, math.MaxInt64}, {1000, 42, math.MinInt64}, {1000, 42, 9}, {1000, 9999, 17}, {2000, 42, 17}} {
		p = append(p, bbsStoragePlanCase{Group: "class_DAL.setTotal", Site: v[0], ID: v[1], Value: v[2]})
	}
	all, one := " userid=1000 ", " userid=1000  and book_classid=42 "
	read := func(size, page, total int64, where string, only bool) {
		p = append(p, bbsStoragePlanCase{Group: "wap_bbs_BLL.GetListVo", MapperOnly: only, Read: WAPBBSPageQuery{Fields: legacy.TextFromString("*"), OrderField: legacy.TextFromString("id"), Where: legacy.TextFromString(where), PageSize: size, PageIndex: page, TotalCount: total, OrderType: 1}})
	}
	read(3, 1, 7, all, false)
	read(3, 2, 7, all, false)
	read(3, 3, 7, all, false)
	read(3, 2, 5, all, false)
	read(2, 1, 3, one, false)
	read(2, 2, 3, one, false)
	read(10, 1, 7, all, false)
	read(1, 1, 1, " userid=1000  and book_classid=44 ", false)
	read(3, 1, 0, " userid=-1 ", false)
	read(3, 0, 7, all, false)
	read(1, 1, 1, " userid=3000 ", false)
	read(3, 2, 0, all, false)
	read(math.MaxInt32+1, 1, 7, all, true)
	read(3, math.MaxInt32+1, 7, all, true)
	read(3, 1, math.MaxInt32+1, all, true)
	for i := range p {
		p[i].Name = bbsStorageNames[i]
	}
	return p
}
func bbsStorageSQLDomain(e *bbsStorageError, required int, allowed ...int) bool {
	if e == nil || e.Type != "System.Data.SqlClient.SqlException" || e.Inner != nil || len(e.SQLErrors) == 0 {
		return false
	}
	requiredSeen := false
	for _, item := range e.SQLErrors {
		requiredSeen = requiredSeen || item.Number == required
		found := false
		for _, n := range allowed {
			found = found || item.Number == n
		}
		if !found {
			return false
		}
	}
	return requiredSeen
}
func bbsStorageValidateCases(cases []bbsStorageCase, seed bbsStorageState) error {
	if err := bbsStorageNamesCheck(cases); err != nil {
		return err
	}
	if len(seed.Rows) != 2 || len(seed.Rows["class"]) != 3 || len(seed.Rows["wap_bbs"]) != 9 || len(seed.Identity) != 2 {
		return errors.New("full synthetic seed/identity inventory differs")
	}
	for table, rows := range seed.Rows {
		want := 33
		if table == "class" {
			want = 29
		}
		for _, row := range rows {
			if len(row) != want {
				return errors.New("seed omits physical columns")
			}
			for _, v := range row {
				if _, err := bbsStorageValue(v); err != nil {
					return err
				}
			}
		}
	}
	for i, p := range bbsStoragePlan() {
		c := cases[i]
		if c.Group != p.Group || !reflect.DeepEqual(c.Before, seed) {
			return fmt.Errorf("native input/before differs: %s", c.Name)
		}
		expected := bbsStorageState{}
		b, _ := json.Marshal(seed)
		if err := bbsStorageDecode(b, &expected); err != nil {
			return err
		}
		if i < 27 {
			if c.SQL.Text != p.SQL || !reflect.DeepEqual(c.SQL.UTF16, []uint16(legacy.TextFromString(p.SQL))) {
				return errors.New("native SQL differs from reviewed plan")
			}
			if p.Overflow {
				if !bbsStorageSQLDomain(c.Exception, 8115, 8115, 3621) {
					return fmt.Errorf("unrecognized native write error: %s", c.Name)
				}
			} else {
				field := "isCheck"
				if strings.HasPrefix(c.Name, "top-") {
					field = "book_top"
				}
				if strings.HasPrefix(c.Name, "good-") {
					field = "book_good"
				}
				var count int64
				for _, row := range expected.Rows["wap_bbs"] {
					site, _ := bbsStorageValue(row["userid"])
					id, _ := bbsStorageValue(row["id"])
					target := site == strconv.FormatInt(p.Site, 10) && id == strconv.FormatInt(p.ID, 10)
					if strings.HasPrefix(c.Name, "checkall-") {
						state, _ := bbsStorageValue(row["isCheck"])
						target = site == strconv.FormatInt(p.Site, 10) && row["isCheck"] != nil && state != strconv.FormatInt(p.Value, 10)
					}
					if target {
						count++
						kind := "System.Int16"
						if field != "isCheck" {
							kind = "System.Int32"
						}
						row[field] = &bbsStorageBox{Type: kind, Value: strconv.FormatInt(p.Value, 10)}
					}
				}
				if c.Exception != nil || c.Result == nil || c.Result.Type != "System.Int64" || c.Result.Value != strconv.FormatInt(count, 10) {
					return errors.New("native matched count differs")
				}
			}
		} else if i < 32 {
			if c.Exception != nil || c.Arguments.Site != strconv.FormatInt(p.Site, 10) || c.Arguments.Class != strconv.FormatInt(p.ID, 10) || c.Arguments.Total != strconv.FormatInt(p.Value, 10) {
				return errors.New("native typed total input/error differs")
			}
			for _, row := range expected.Rows["class"] {
				site, _ := bbsStorageValue(row["userid"])
				id, _ := bbsStorageValue(row["classid"])
				if site == strconv.FormatInt(p.Site, 10) && id == strconv.FormatInt(p.ID, 10) {
					row["total"] = &bbsStorageBox{Type: "System.Int64", Value: strconv.FormatInt(p.Value, 10)}
				}
			}
		} else {
			if c.Size != strconv.FormatInt(p.Read.PageSize, 10) || c.Page != strconv.FormatInt(p.Read.PageIndex, 10) || c.Total != strconv.FormatInt(p.Read.TotalCount, 10) || c.Where.Text != p.Read.Where.String() || !reflect.DeepEqual(c.Where.UTF16, []uint16(p.Read.Where)) || c.Fields != "*" || c.Order != "id" || c.Direction != 1 || c.MapperOnly != p.MapperOnly {
				return errors.New("native reader parameter differs")
			}
			switch c.Name {
			case "read-negative-top":
				if !bbsStorageSQLDomain(c.DatasetException, 102, 102, 156) || !bbsStorageSQLDomain(c.MapperException, 102, 102, 156) || c.Dataset != nil || c.Models != nil {
					return errors.New("native negative TOP error differs")
				}
			case "read-null-required":
				if c.MapperException == nil || c.MapperException.Type != "System.FormatException" || c.MapperException.Inner != nil || c.DatasetException != nil || c.Dataset == nil || c.Models != nil {
					return errors.New("native required DBNull domain differs")
				}
			default:
				if p.MapperOnly {
					e := c.MapperException
					if e == nil || e.Type != "System.OverflowException" || e.Inner == nil || e.Inner.Type != "System.OverflowException" || e.Inner.Inner != nil || c.Dataset != nil || c.Models != nil {
						return errors.New("native Int64/Int32 provider chain differs")
					}
				} else if c.DatasetException != nil || c.MapperException != nil || c.Dataset == nil {
					return errors.New("native reader unexpectedly failed")
				}
			}
			if c.Dataset != nil {
				if err := bbsStorageDatasetShape(c.Dataset); err != nil {
					return err
				}
			}
		}
		if !reflect.DeepEqual(expected, c.After) {
			return fmt.Errorf("native full post-state differs from exact planned cells: %s", c.Name)
		}
	}
	return nil
}
func bbsStorageValue(v *bbsStorageBox) (string, error) {
	if v == nil {
		return "", nil
	}
	switch v.Type {
	case "System.String":
		for i := 0; i < len(v.UTF16); i++ {
			u := v.UTF16[i]
			if u >= 0xD800 && u <= 0xDBFF {
				if i+1 >= len(v.UTF16) || v.UTF16[i+1] < 0xDC00 || v.UTF16[i+1] > 0xDFFF {
					return "", errors.New("unpaired UTF16 cannot be seeded as MySQL UTF8")
				}
				i++
			} else if u >= 0xDC00 && u <= 0xDFFF {
				return "", errors.New("unpaired UTF16 cannot be seeded as MySQL UTF8")
			}
		}
		return string(utf16.Decode(v.UTF16)), nil
	case "System.Int16", "System.Int32", "System.Int64":
		bits := map[string]int{"System.Int16": 16, "System.Int32": 32, "System.Int64": 64}[v.Type]
		n, err := strconv.ParseInt(v.Value, 10, bits)
		if err != nil || strconv.FormatInt(n, 10) != v.Value {
			return "", errors.New("noncanonical native signed integer")
		}
		return v.Value, nil
	case "System.DateTime":
		d, err := time.Parse("2006-01-02 15:04:05.0000000", v.Civil)
		if err != nil {
			return "", err
		}
		ticks := (d.Unix()+62135596800)*10000000 + int64(d.Nanosecond()/100)
		if v.Kind != 0 || v.Ticks != strconv.FormatInt(ticks, 10) {
			return "", errors.New("native DateTime civil/ticks/Kind differs")
		}
		return d.Format("2006-01-02 15:04:05.999999"), nil
	default:
		return "", fmt.Errorf("unsupported native box %q", v.Type)
	}
}
func bbsStorageEqualBox(a, b *bbsStorageBox) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if a.Type != b.Type {
		return false
	}
	if a.Type == "System.String" {
		if len(a.UTF16) != len(b.UTF16) {
			return false
		}
		for i := range a.UTF16 {
			if a.UTF16[i] != b.UTF16[i] {
				return false
			}
		}
		return true
	}
	if a.Type == "System.DateTime" {
		return a.Ticks == b.Ticks && a.Kind == b.Kind && a.Civil == b.Civil
	}
	return a.Value == b.Value
}
func bbsStorageDateBox(d legacy.CLRDateTimeValue) *bbsStorageBox {
	s := d.Ticks/10000000 - 62135596800
	n := (d.Ticks % 10000000) * 100
	return &bbsStorageBox{Type: "System.DateTime", Ticks: strconv.FormatInt(d.Ticks, 10), Kind: d.Kind, Civil: time.Unix(s, n).UTC().Format("2006-01-02 15:04:05.0000000")}
}
func bbsStorageCellBox(v any) (*bbsStorageBox, error) {
	switch x := v.(type) {
	case *auth.WAPCountDBNull:
		return nil, nil
	case *auth.WAPCountString:
		return &bbsStorageBox{Type: "System.String", UTF16: []uint16(x.Value)}, nil
	case *auth.WAPCountInt64:
		return &bbsStorageBox{Type: "System.Int64", Value: strconv.FormatInt(x.Value, 10)}, nil
	case *auth.WAPCounterInt32:
		return &bbsStorageBox{Type: "System.Int32", Value: strconv.FormatInt(int64(x.Value), 10)}, nil
	case *auth.WAPBBSListInt16:
		return &bbsStorageBox{Type: "System.Int16", Value: strconv.FormatInt(int64(x.Value), 10)}, nil
	case *auth.WAPCounterDateTime:
		return bbsStorageDateBox(x.Value), nil
	default:
		return nil, fmt.Errorf("unrecognized candidate cell %T", v)
	}
}
func bbsStorageDatasetShape(d *bbsStorageDataset) error {
	names := strings.Split(wapBBSAdminListColumns, ",")
	if d == nil || len(d.Tables) != 1 || d.Tables[0].Ordinal != 0 || len(d.Tables[0].Columns) != 25 {
		return errors.New("native DataSet/table/full25 missing")
	}
	for i, c := range d.Tables[0].Columns {
		if c.Ordinal != i || strings.ToLower(c.Name) != names[i] || c.CLRType != bbsStorageCLRType(names[i]) {
			return errors.New("native DataSet ordinal/name/CLR contract differs")
		}
	}
	for i, row := range d.Tables[0].Rows {
		if row.Ordinal != i || len(row.Cells) != 25 {
			return errors.New("native DataSet row shape differs")
		}
		for j, v := range row.Cells {
			if v != nil && v.Type != d.Tables[0].Columns[j].CLRType {
				return errors.New("native DataSet boxed type differs")
			}
			if _, err := bbsStorageValue(v); err != nil {
				return err
			}
		}
	}
	return nil
}
func bbsStorageCLRType(name string) string {
	switch name {
	case "book_title", "book_author", "book_pub", "book_content", "classname", "freerule":
		return "System.String"
	case "book_date", "redate":
		return "System.DateTime"
	case "book_good", "book_top", "isvote", "sendmoney", "hangbiaoshi":
		return "System.Int32"
	case "islock", "ischeck", "isdown":
		return "System.Int16"
	default:
		return "System.Int64"
	}
}
func bbsStorageCompareDataset(native *bbsStorageDataset, actual *auth.WAPCounterDataset) error {
	if err := bbsStorageDatasetShape(native); err != nil {
		return err
	}
	if actual == nil || actual.Tables == nil || len(actual.Tables.Values) != 1 || actual.Tables.Values[0] == nil || actual.Tables.Values[0].Rows == nil {
		return errors.New("candidate DataSet shape missing")
	}
	rows := actual.Tables.Values[0].Rows.Values
	table := native.Tables[0]
	if len(rows) != len(table.Rows) {
		return errors.New("DataSet row count differs")
	}
	for i, row := range rows {
		if row == nil || len(row.Cells) != 25 {
			return errors.New("candidate DataSet is not full25")
		}
		for j, c := range table.Columns {
			v, ok := row.Cells[strings.ToLower(c.Name)]
			if !ok {
				return errors.New("candidate DataSet alias absent")
			}
			box, err := bbsStorageCellBox(v)
			if err != nil {
				return err
			}
			if !bbsStorageEqualBox(table.Rows[i].Cells[j], box) {
				return fmt.Errorf("DataSet row %d column %s differs", i, c.Name)
			}
		}
	}
	return nil
}
func bbsStorageModelBoxes(m *auth.WAPBBSModel) map[string]*bbsStorageBox {
	if m == nil {
		return nil
	}
	v := reflect.ValueOf(m).Elem()
	typ := v.Type()
	r := map[string]*bbsStorageBox{}
	for i := 0; i < v.NumField(); i++ {
		name := typ.Field(i).Tag.Get("json")
		field := v.Field(i)
		switch x := field.Interface().(type) {
		case int64:
			r[name] = &bbsStorageBox{Type: "System.Int64", Value: strconv.FormatInt(x, 10)}
		case legacy.Text:
			if x == nil {
				r[name] = nil
			} else {
				r[name] = &bbsStorageBox{Type: "System.String", UTF16: []uint16(x)}
			}
		case legacy.CLRDateTimeValue:
			r[name] = bbsStorageDateBox(x)
		}
	}
	return r
}
func bbsStorageCompareModels(native []map[string]*bbsStorageBox, actual []*auth.WAPBBSModel) error {
	if (native == nil) != (actual == nil) || len(native) != len(actual) {
		return errors.New("model list null/count differs")
	}
	for i, m := range actual {
		a := bbsStorageModelBoxes(m)
		if len(a) != len(native[i]) || len(a) != 33 {
			return errors.New("complete model property inventory differs")
		}
		for name, n := range native[i] {
			v, ok := a[name]
			if !ok || !bbsStorageEqualBox(n, v) {
				return fmt.Errorf("model %d property %s (including unassigned defaults) differs", i, name)
			}
		}
	}
	return nil
}

type bbsStoragePhysicalColumn struct{ Name, CLRType string }
type bbsStorageTable struct {
	Name, DDL, Key, Insert string
	Columns                []bbsStoragePhysicalColumn
}

func bbsStorageTables() ([]bbsStorageTable, error) {
	var tables []bbsStorageTable
	for _, item := range []struct {
		name, path, key string
		count           int
	}{{"class", "testdata/wap_index_edit_class_ddl.txt", "classid", 29}, {"wap_bbs", "testdata/mysql_wap_bbs_xinuhan_ddl.txt", "id", 33}} {
		raw, err := os.ReadFile(item.path)
		if err != nil {
			return nil, err
		}
		ddl := strings.TrimRight(string(raw), "\r\n")
		if item.name == "class" && !wapIndexEditClassDDLProven(ddl) || item.name == "wap_bbs" && !wapBBSXiNuHanDDLProven(ddl) {
			return nil, errors.New("complete mapped DDL hash differs")
		}
		table := bbsStorageTable{Name: item.name, Key: item.key, DDL: smallTypeDeleteIsolationAllocator.ReplaceAllString(ddl, "AUTO_INCREMENT=1")}
		var names, marks []string
		for _, line := range strings.Split(ddl, "\n") {
			if !strings.HasPrefix(line, "  `") {
				continue
			}
			parts := strings.SplitN(strings.TrimSpace(line), " ", 2)
			name := strings.Trim(parts[0], "`")
			kind := strings.Fields(parts[1])[0]
			clr := ""
			switch {
			case kind == "bigint":
				clr = "System.Int64"
			case kind == "int":
				clr = "System.Int32"
			case kind == "smallint":
				clr = "System.Int16"
			case strings.HasPrefix(kind, "datetime"):
				clr = "System.DateTime"
			case strings.HasPrefix(kind, "varchar(") || kind == "longtext":
				clr = "System.String"
			default:
				return nil, fmt.Errorf("unmapped physical type %s", kind)
			}
			table.Columns = append(table.Columns, bbsStoragePhysicalColumn{Name: name, CLRType: clr})
			names = append(names, "`"+name+"`")
			marks = append(marks, "?")
		}
		if len(table.Columns) != item.count {
			return nil, errors.New("mapped physical column count differs")
		}
		table.Insert = "INSERT INTO `" + item.name + "` (" + strings.Join(names, ",") + ") VALUES (" + strings.Join(marks, ",") + ")"
		tables = append(tables, table)
	}
	return tables, nil
}
func bbsStorageDDLProven(table, ddl string) bool {
	if table == "class" {
		return wapIndexEditClassDDLProven(ddl)
	}
	return table == "wap_bbs" && wapBBSXiNuHanDDLProven(ddl)
}
func bbsStorageAllow(tables []bbsStorageTable) map[string]bool {
	a := map[string]bool{classTotalSessionQuery: true, "SHOW GRANTS": true, wapClassTotalUpdate: true}
	for _, table := range tables {
		for _, q := range []string{table.DDL, table.Insert, "DELETE FROM `" + table.Name + "`", "SHOW CREATE TABLE `" + table.Name + "`", "SELECT * FROM `" + table.Name + "` ORDER BY `" + table.Key + "`", "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='" + table.Name + "'"} {
			a[q] = true
		}
	}
	a["SELECT TABLE_NAME,AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() ORDER BY TABLE_NAME"] = true
	a["SELECT (SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE())+(SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=DATABASE())+(SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=DATABASE())+(SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE())"] = true
	for _, p := range bbsStoragePlan() {
		if p.SQL != "" {
			plan, err := planWAPBBSAdminListWrite(legacy.TextFromString(p.SQL))
			if err == nil {
				a[plan.query] = true
			}
		} else if p.Group == "wap_bbs_BLL.GetListVo" {
			plan, err := planWAPBBSAdminListPage(p.Read)
			if err == nil {
				a[plan.query] = true
			}
		}
	}
	return a
}

type bbsStorageTrace struct {
	SQL              string              `json:"sql"`
	Args             []driver.NamedValue `json:"arguments"`
	Deadline         bool                `json:"deadline_present"`
	RemainingSeconds float64             `json:"remaining_seconds_before_execution_after_guards"`
	Columns          []map[string]any    `json:"mysql_columns,omitempty"`
	Rows             [][]any             `json:"raw_rows,omitempty"`
	Count            *int64              `json:"matched_rows,omitempty"`
	Error            any                 `json:"error"`
}

func bbsStorageActualError(err error) any {
	if err == nil {
		return nil
	}
	r := map[string]any{"go_type": fmt.Sprintf("%T", err), "message": err.Error()}
	var my *mysql.MySQLError
	if errors.As(err, &my) {
		r["mysql_number"] = my.Number
		r["mysql_sqlstate"] = string(my.SQLState[:])
	}
	var pe *WAPBBSListParameterError
	if errors.As(err, &pe) {
		r["parameter"] = pe.Parameter
	}
	if inner := errors.Unwrap(err); inner != nil {
		r["inner"] = bbsStorageActualError(inner)
	}
	return r
}

type bbsStorageGuard struct {
	Catalog, Mode string
	Session       uint64
	Ready         bool
	Allowed       map[string]bool
	ReadSQL       map[string]bool
	Trace         []*bbsStorageTrace
}

func bbsStorageIdentity(v []driver.Value, catalog, mode string, session uint64, ready bool) (uint64, error) {
	if len(v) != 12 {
		return 0, errors.New("identity width differs")
	}
	s := make([]string, len(v))
	for i, x := range v {
		s[i] = smallTypeDeleteIsolationDriverText(x)
	}
	id, err := strconv.ParseUint(s[0], 10, 64)
	if err != nil || id == 0 || session != 0 && session != id || s[1] != catalog || s[2] != "root@localhost" || s[3] != bbsStorageUUID || s[4] != "13306" || s[6] != "1" || s[8] != "utf8mb4" || s[9] != "utf8mb4" || s[10] != "utf8mb4" || s[11] != "NONE" {
		return 0, errors.New("fixed connection/catalog/principal/UUID/port/autocommit/UTF8/role differs")
	}
	if ready {
		a, b := strings.Split(s[5], ","), strings.Split(mode, ",")
		sort.Strings(a)
		sort.Strings(b)
		if !reflect.DeepEqual(a, b) || s[7] != "+00:00" {
			return 0, errors.New("strict SQL mode or UTC session changed")
		}
	}
	return id, nil
}
func (g *bbsStorageGuard) check(ctx context.Context, c driver.Conn, q string) error {
	if g.Catalog != "kelin" && !bbsStorageOwned.MatchString(g.Catalog) || q != "" && !g.Allowed[q] {
		return errors.New("SQL outside finite fixture catalog/allowlist")
	}
	r, ok := c.(driver.QueryerContext)
	if !ok {
		return errors.New("driver identity reader unavailable")
	}
	rows, err := r.QueryContext(ctx, bbsStorageIdentitySQL, nil)
	if err != nil {
		return err
	}
	defer rows.Close()
	v := make([]driver.Value, 12)
	if err = rows.Next(v); err != nil {
		return err
	}
	id, err := bbsStorageIdentity(v, g.Catalog, g.Mode, g.Session, g.Ready)
	if err != nil {
		return err
	}
	if err = rows.Next(make([]driver.Value, 12)); err != io.EOF {
		return errors.New("ambiguous identity result")
	}
	g.Session = id
	return nil
}

// Refuse a second connection attempt before calling the real connector. This
// is stronger than accepting a new handshake and rejecting its first query.
type bbsStorageConnector struct {
	Inner     driver.Connector
	Guard     *bbsStorageGuard
	Attempted atomic.Bool
}

func (c *bbsStorageConnector) Driver() driver.Driver { return c.Inner.Driver() }
func (c *bbsStorageConnector) Connect(ctx context.Context) (driver.Conn, error) {
	if !c.Attempted.CompareAndSwap(false, true) {
		return nil, errors.New("isolated session lost; reconnect forbidden")
	}
	conn, err := c.Inner.Connect(ctx)
	if err != nil {
		return nil, err
	}
	if err = c.Guard.check(ctx, conn, ""); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return &bbsStorageConn{Conn: conn, Guard: c.Guard}, nil
}

type bbsStorageConn struct {
	driver.Conn
	Guard *bbsStorageGuard
}

func (c *bbsStorageConn) Begin() (driver.Tx, error) {
	return nil, errors.New("fixture transactions forbidden; autocommit required")
}
func (c *bbsStorageConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return c.Begin()
}
func (c *bbsStorageConn) CheckNamedValue(v *driver.NamedValue) error {
	if x, ok := c.Conn.(driver.NamedValueChecker); ok {
		return x.CheckNamedValue(v)
	}
	return driver.ErrSkip
}
func (c *bbsStorageConn) ResetSession(ctx context.Context) error {
	if x, ok := c.Conn.(driver.SessionResetter); ok {
		if err := x.ResetSession(ctx); err != nil {
			return err
		}
	}
	return c.Guard.check(ctx, c.Conn, "")
}
func (c *bbsStorageConn) IsValid() bool {
	if x, ok := c.Conn.(driver.Validator); ok {
		return x.IsValid()
	}
	return true
}
func (c *bbsStorageConn) Ping(ctx context.Context) error { return c.Guard.check(ctx, c.Conn, "") }
func (g *bbsStorageGuard) trace(ctx context.Context, q string, args []driver.NamedValue) *bbsStorageTrace {
	r := &bbsStorageTrace{SQL: q, Args: append([]driver.NamedValue(nil), args...)}
	deadline, ok := ctx.Deadline()
	r.Deadline = ok
	if ok {
		r.RemainingSeconds = time.Until(deadline).Seconds()
	}
	return r
}
func (c *bbsStorageConn) ExecContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	if err := c.Guard.check(ctx, c.Conn, q); err != nil {
		return nil, err
	}
	record := c.Guard.trace(ctx, q, args)
	r, err := c.Conn.(driver.ExecerContext).ExecContext(ctx, q, args)
	if !errors.Is(err, driver.ErrSkip) {
		c.observe(record, r, err)
	}
	return r, err
}
func (c *bbsStorageConn) observe(record *bbsStorageTrace, r driver.Result, err error) {
	if !strings.HasPrefix(record.SQL, "UPDATE ") {
		return
	}
	c.Guard.Trace = append(c.Guard.Trace, record)
	record.Error = bbsStorageActualError(err)
	if err == nil && r != nil {
		n, e := r.RowsAffected()
		record.Count = &n
		if e != nil {
			record.Error = bbsStorageActualError(e)
		}
	}
}
func (c *bbsStorageConn) QueryContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	if err := c.Guard.check(ctx, c.Conn, q); err != nil {
		return nil, err
	}
	record := c.Guard.trace(ctx, q, args)
	r, err := c.Conn.(driver.QueryerContext).QueryContext(ctx, q, args)
	return c.observeRows(record, r, err)
}
func (c *bbsStorageConn) observeRows(record *bbsStorageTrace, r driver.Rows, err error) (driver.Rows, error) {
	if errors.Is(err, driver.ErrSkip) || !c.Guard.ReadSQL[record.SQL] {
		return r, err
	}
	c.Guard.Trace = append(c.Guard.Trace, record)
	record.Error = bbsStorageActualError(err)
	if err != nil {
		return nil, err
	}
	for i, name := range r.Columns() {
		col := map[string]any{"ordinal": i, "name": name}
		if x, ok := r.(driver.RowsColumnTypeDatabaseTypeName); ok {
			col["database_type"] = x.ColumnTypeDatabaseTypeName(i)
		}
		if x, ok := r.(driver.RowsColumnTypeNullable); ok {
			value, known := x.ColumnTypeNullable(i)
			col["nullable"] = value
			col["nullable_known"] = known
		}
		if x, ok := r.(driver.RowsColumnTypeLength); ok {
			value, known := x.ColumnTypeLength(i)
			col["length"] = value
			col["length_known"] = known
		}
		record.Columns = append(record.Columns, col)
	}
	return &bbsStorageRows{Rows: r, Record: record}, nil
}
func (c *bbsStorageConn) Prepare(q string) (driver.Stmt, error) {
	return c.PrepareContext(context.Background(), q)
}
func (c *bbsStorageConn) PrepareContext(ctx context.Context, q string) (driver.Stmt, error) {
	if err := c.Guard.check(ctx, c.Conn, q); err != nil {
		return nil, err
	}
	var stmt driver.Stmt
	var err error
	if p, ok := c.Conn.(driver.ConnPrepareContext); ok {
		stmt, err = p.PrepareContext(ctx, q)
	} else {
		stmt, err = c.Conn.Prepare(q)
	}
	if err != nil {
		return nil, err
	}
	return &bbsStorageStmt{Stmt: stmt, Owner: c, SQL: q}, nil
}

type bbsStorageStmt struct {
	driver.Stmt
	Owner *bbsStorageConn
	SQL   string
}

func (s *bbsStorageStmt) Exec(v []driver.Value) (driver.Result, error) {
	a := make([]driver.NamedValue, len(v))
	for i, x := range v {
		a[i] = driver.NamedValue{Ordinal: i + 1, Value: x}
	}
	return s.ExecContext(context.Background(), a)
}
func (s *bbsStorageStmt) Query(v []driver.Value) (driver.Rows, error) {
	a := make([]driver.NamedValue, len(v))
	for i, x := range v {
		a[i] = driver.NamedValue{Ordinal: i + 1, Value: x}
	}
	return s.QueryContext(context.Background(), a)
}
func (s *bbsStorageStmt) ExecContext(ctx context.Context, a []driver.NamedValue) (driver.Result, error) {
	if err := s.Owner.Guard.check(ctx, s.Owner.Conn, s.SQL); err != nil {
		return nil, err
	}
	x, ok := s.Stmt.(driver.StmtExecContext)
	if !ok {
		return nil, errors.New("MySQL prepared ExecContext required")
	}
	record := s.Owner.Guard.trace(ctx, s.SQL, a)
	r, err := x.ExecContext(ctx, a)
	s.Owner.observe(record, r, err)
	return r, err
}
func (s *bbsStorageStmt) QueryContext(ctx context.Context, a []driver.NamedValue) (driver.Rows, error) {
	if err := s.Owner.Guard.check(ctx, s.Owner.Conn, s.SQL); err != nil {
		return nil, err
	}
	x, ok := s.Stmt.(driver.StmtQueryContext)
	if !ok {
		return nil, errors.New("MySQL prepared QueryContext required")
	}
	record := s.Owner.Guard.trace(ctx, s.SQL, a)
	r, err := x.QueryContext(ctx, a)
	return s.Owner.observeRows(record, r, err)
}
func (s *bbsStorageStmt) CheckNamedValue(v *driver.NamedValue) error {
	if x, ok := s.Stmt.(driver.NamedValueChecker); ok {
		return x.CheckNamedValue(v)
	}
	return driver.ErrSkip
}

type bbsStorageRows struct {
	driver.Rows
	Record *bbsStorageTrace
}

func (r *bbsStorageRows) Next(v []driver.Value) error {
	err := r.Rows.Next(v)
	if err == nil {
		copyValues := make([]any, len(v))
		for i, x := range v {
			if b, ok := x.([]byte); ok {
				copyValues[i] = map[string]any{"driver_bytes": append([]byte(nil), b...), "utf8_valid": utf8.Valid(b)}
			} else {
				copyValues[i] = x
			}
		}
		r.Record.Rows = append(r.Record.Rows, copyValues)
	} else if err != io.EOF {
		r.Record.Error = bbsStorageActualError(err)
	}
	return err
}

type bbsStorageCapability struct {
	Pool         *sql.DB
	Connector    *bbsStorageConnector
	DriverConfig *mysql.Config
	Charset      string
}

func (p *bbsStorageCapability) For(db *sql.DB) (bool, error) {
	if p == nil || db == nil || p.Pool != db || p.Connector == nil || p.Connector.Inner == nil || p.Connector.Guard == nil || p.DriverConfig == nil {
		return false, errors.New("missing or different-pool constructed capability proof")
	}
	d := p.DriverConfig
	g := p.Connector.Guard
	if !d.ClientFoundRows || d.ParseTime || d.MultiStatements || d.InterpolateParams || d.ReadTimeout != 0 || d.WriteTimeout != 0 || d.Net != "tcp" || d.Addr != "127.0.0.1:13306" || d.User != "root" || d.DBName != g.Catalog || p.Charset != "utf8mb4" || d.Collation != "utf8mb4_bin" {
		return false, errors.New("constructed driver capability/configuration differs")
	}
	return d.ClientFoundRows, nil
}
func bbsStorageOpen(cfg config.MySQL, password string, g *bbsStorageGuard) (*sql.DB, *bbsStorageCapability, error) {
	d := database.LegacyCommandDriverConfig(cfg, password)
	inner, err := mysql.NewConnector(d)
	if err != nil {
		return nil, nil, err
	}
	connector := &bbsStorageConnector{Inner: inner, Guard: g}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	db.SetConnMaxIdleTime(0)
	proof := &bbsStorageCapability{Pool: db, Connector: connector, DriverConfig: d, Charset: cfg.Charset}
	if _, err = proof.For(db); err != nil {
		_ = db.Close()
		return nil, nil, err
	}
	setup := "SET SESSION sql_mode='" + g.Mode + "',time_zone='+00:00',autocommit=1"
	g.Allowed[setup] = true
	if _, err = db.ExecContext(context.Background(), setup); err != nil {
		_ = db.Close()
		return nil, nil, err
	}
	delete(g.Allowed, setup)
	g.Ready = true
	if err = db.PingContext(context.Background()); err != nil {
		_ = db.Close()
		return nil, nil, err
	}
	return db, proof, nil
}

type bbsStorageMySQLState struct {
	Rows map[string][]map[string]*bbsStorageBox `json:"rows"`
	Next map[string]string                      `json:"next_auto_increment"`
	DDL  map[string]string                      `json:"mysql_show_create"`
}

func bbsStorageStateRead(db *sql.DB, tables []bbsStorageTable) (bbsStorageMySQLState, error) {
	s := bbsStorageMySQLState{Rows: map[string][]map[string]*bbsStorageBox{}, Next: map[string]string{}, DDL: map[string]string{}}
	var count int
	if err := db.QueryRow("SELECT (SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE())+(SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=DATABASE())+(SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=DATABASE())+(SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE())").Scan(&count); err != nil || count != 2 {
		return s, fmt.Errorf("owned object membership not two base tables: %d %v", count, err)
	}
	for _, table := range tables {
		var name, ddl string
		if err := db.QueryRow("SHOW CREATE TABLE `"+table.Name+"`").Scan(&name, &ddl); err != nil {
			return s, err
		}
		if name != table.Name || !bbsStorageDDLProven(name, ddl) {
			return s, errors.New("full columns/defaults/indexes DDL differs")
		}
		s.DDL[name] = ddl
		rows, err := db.Query("SELECT * FROM `" + table.Name + "` ORDER BY `" + table.Key + "`")
		if err != nil {
			return s, err
		}
		cols, err := rows.Columns()
		if err != nil {
			_ = rows.Close()
			return s, err
		}
		if len(cols) != len(table.Columns) {
			_ = rows.Close()
			return s, errors.New("full physical projection count differs")
		}
		for i, col := range cols {
			if col != table.Columns[i].Name {
				_ = rows.Close()
				return s, errors.New("physical column order/case differs")
			}
		}
		for rows.Next() {
			v := make([]sql.NullString, len(cols))
			dest := make([]any, len(v))
			for i := range v {
				dest[i] = &v[i]
			}
			if err = rows.Scan(dest...); err != nil {
				_ = rows.Close()
				return s, err
			}
			row := map[string]*bbsStorageBox{}
			for i, col := range table.Columns {
				var box *bbsStorageBox
				if v[i].Valid {
					box = &bbsStorageBox{Type: col.CLRType, Value: v[i].String}
					if col.CLRType == "System.String" {
						if !utf8.ValidString(v[i].String) {
							_ = rows.Close()
							return s, errors.New("invalid UTF8 physical cell")
						}
						box.Value = ""
						box.UTF16 = []uint16(legacy.TextFromString(v[i].String))
					} else if col.CLRType == "System.DateTime" {
						d, err := time.Parse("2006-01-02 15:04:05.999999", v[i].String)
						if err != nil {
							_ = rows.Close()
							return s, err
						}
						box = bbsStorageDateBox(legacy.CLRDateTimeValue{Ticks: (d.Unix()+62135596800)*10000000 + int64(d.Nanosecond()/100)})
					}
					if _, err = bbsStorageValue(box); err != nil {
						_ = rows.Close()
						return s, err
					}
				}
				row[col.Name] = box
			}
			s.Rows[table.Name] = append(s.Rows[table.Name], row)
		}
		if err = rows.Err(); err != nil {
			_ = rows.Close()
			return s, err
		}
		if err = rows.Close(); err != nil {
			return s, err
		}
	}
	r, err := db.Query("SELECT TABLE_NAME,AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() ORDER BY TABLE_NAME")
	if err != nil {
		return s, err
	}
	defer r.Close()
	for r.Next() {
		var name, next string
		if err = r.Scan(&name, &next); err != nil {
			return s, err
		}
		s.Next[name] = next
	}
	if err = r.Err(); err != nil {
		return s, err
	}
	return s, nil
}
func bbsStorageCompareState(native bbsStorageState, actual bbsStorageMySQLState) error {
	if len(native.Rows) != len(actual.Rows) || len(actual.Next) != 2 {
		return errors.New("full table/allocator membership differs")
	}
	for table, rows := range native.Rows {
		a, ok := actual.Rows[table]
		if !ok || len(rows) != len(a) {
			return fmt.Errorf("state table %s row count differs", table)
		}
		for i, row := range rows {
			if len(row) != len(a[i]) {
				return errors.New("physical row omitted cells")
			}
			for col, v := range row {
				b, ok := a[i][col]
				if !ok || !bbsStorageEqualBox(v, b) {
					return fmt.Errorf("state %s row %d column %s differs", table, i, col)
				}
			}
		}
	}
	// SQL Server last_value and MySQL next AUTO_INCREMENT are not identical
	// metadata: explicitly compare the mapped last+1, never their raw literals.
	if len(native.Identity) != 2 {
		return errors.New("native identity inventory differs")
	}
	for _, row := range native.Identity {
		name, err := bbsStorageValue(row["table_name"])
		if err != nil {
			return err
		}
		last, err := bbsStorageValue(row["last_value"])
		if err != nil {
			return err
		}
		seed, _ := bbsStorageValue(row["seed"])
		increment, _ := bbsStorageValue(row["increment_value"])
		if increment == "" {
			increment, _ = bbsStorageValue(row["increment"])
		}
		n, err := strconv.ParseInt(last, 10, 64)
		if err != nil || seed != "1" || increment != "1" || actual.Next[name] != strconv.FormatInt(n+1, 10) {
			return errors.New("identity last+1 mapping differs")
		}
	}
	return nil
}
func bbsStorageSeed(db *sql.DB, tables []bbsStorageTable, seed bbsStorageState) error {
	for i := len(tables) - 1; i >= 0; i-- {
		if _, err := db.Exec("DELETE FROM `" + tables[i].Name + "`"); err != nil {
			return err
		}
	}
	for _, table := range tables {
		for _, row := range seed.Rows[table.Name] {
			if len(row) != len(table.Columns) {
				return errors.New("seed physical column width differs")
			}
			args := make([]any, len(table.Columns))
			for i, col := range table.Columns {
				box, exists := row[col.Name]
				if !exists || box != nil && box.Type != col.CLRType {
					return errors.New("seed column/type mapping differs")
				}
				if box != nil {
					value, err := bbsStorageValue(box)
					if err != nil {
						return err
					}
					args[i] = value
				}
			}
			if _, err := db.Exec(table.Insert, args...); err != nil {
				return err
			}
		}
	}
	return nil
}

func bbsStorageSave(path string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(append(raw, '\n'))
	syncErr := f.Sync()
	closeErr := f.Close()
	return errors.Join(writeErr, syncErr, closeErr)
}
func bbsStorageMetadata(native *bbsStorageDataset, trace []*bbsStorageTrace) error {
	if native == nil {
		return nil
	}
	found := false
	for _, r := range trace {
		if len(r.Columns) == 0 {
			continue
		}
		found = true
		if len(r.Columns) != 28 {
			return errors.New("candidate raw query must retain full25 plus three private witnesses")
		}
		for i, n := range native.Tables[0].Columns {
			col := r.Columns[i]
			if col["name"] != strings.ToLower(n.Name) {
				return errors.New("candidate metadata alias/ordinal mapping differs")
			}
			typ, ok := col["database_type"].(string)
			if !ok {
				return errors.New("candidate MySQL metadata absent")
			}
			allowed := false
			switch n.CLRType {
			case "System.Int64":
				allowed = typ == "BIGINT"
			case "System.Int32":
				allowed = typ == "INT" || typ == "BIGINT"
			case "System.Int16":
				allowed = typ == "SMALLINT" || typ == "INT" || typ == "BIGINT"
			case "System.String":
				allowed = typ == "VARCHAR" || typ == "TEXT" || typ == "LONGTEXT" || typ == "MEDIUMTEXT" || typ == "CHAR"
			case "System.DateTime":
				allowed = typ == "DATETIME"
			}
			if !allowed {
				return fmt.Errorf("unsupported MySQL %s to %s metadata mapping for %s", typ, n.CLRType, n.Name)
			}
		}
	}
	if !found {
		return errors.New("candidate raw full-view metadata never observed")
	}
	return nil
}
func bbsStorageReaderError(name string, err error) error {
	switch name {
	case "read-negative-top":
		var e *WAPBBSListSQLError
		if !errors.As(err, &e) || e.Number != 102 {
			return errors.New("candidate negative TOP domain differs")
		}
	case "read-null-required":
		if !errors.Is(err, legacy.ErrCLRFormat) {
			return errors.New("candidate required DBNull mapper domain differs")
		}
	case "read-size-int32-overflow", "read-page-int32-overflow", "read-total-int32-overflow":
		var e *WAPBBSListParameterError
		want := map[string]string{"read-size-int32-overflow": "@PageSize", "read-page-int32-overflow": "@PageIndex", "read-total-int32-overflow": "@TotalCount"}[name]
		if !errors.As(err, &e) || e.Parameter != want || !errors.Is(e.Cause, legacy.ErrCLROverflow) {
			return errors.New("candidate checked provider parameter domain differs")
		}
	default:
		if err != nil {
			return err
		}
	}
	return nil
}

type bbsStorageModeResult struct {
	Database               string           `json:"database"`
	Mode                   string           `json:"mode"`
	CaseCount              int              `json:"case_count"`
	CaptureComplete        bool             `json:"capture_complete"`
	FullNativeParity       bool             `json:"full_native_parity"`
	FullExceptionParity    bool             `json:"full_exception_parity"`
	Pending                []map[string]any `json:"pending_stages"`
	Differences            []map[string]any `json:"differences"`
	Records                []map[string]any `json:"records"`
	NormalStorageEnabled   bool             `json:"normal_storage_enabled"`
	WholeMigrationComplete bool             `json:"whole_migration_complete"`
	SourceDML              int              `json:"source_DML"`
	DevelopmentDML         int              `json:"development_DML"`
	Grants                 int              `json:"grants"`
	Dropped                bool             `json:"all_owned_drop_absence_verified"`
}

func bbsStorageLedger(schema, mode, nonce string) map[string]any {
	return map[string]any{"database": schema, "mode": mode, "nonce": nonce, "server_uuid": bbsStorageUUID, "port": 13306, "principal": "root@localhost", "creation_attempted": false, "created": false, "ready": false, "drop_confirmed_absent": false, "cleanup_error": nil, "automatic_reconnect": false, "forced_disconnect": false, "source_DML": 0, "development_DML": 0, "grants": 0, "normal_storage_enabled": false}
}

func bbsStorageContinueModes(r bbsStorageModeResult) bool {
	return r.Dropped
}
func bbsStorageMode(t *testing.T, e bbsStorageEvidence, cfg config.MySQL, password, mode string, tables []bbsStorageTable) (report bbsStorageModeResult, err error) {
	var nonce [16]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		return report, err
	}
	schema := "kelin_bbs_admin_mysql_" + hex.EncodeToString(nonce[:])
	report = bbsStorageModeResult{Database: schema, Mode: mode, Pending: []map[string]any{}, Differences: []map[string]any{}, Records: []map[string]any{}}
	ledger := bbsStorageLedger(schema, mode, e.Manifest.Nonce)
	step := 0
	saveLedger := func() error {
		step++
		return bbsStorageSave(filepath.Join(e.Manifest.Output, fmt.Sprintf("%s-ledger-step-%02d.json", schema, step)), ledger)
	}
	absenceSQL := "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME='" + schema + "'"
	objectsSQL := "SELECT (SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA='" + schema + "' AND (TABLE_NAME NOT IN ('class','wap_bbs') OR TABLE_TYPE<>'BASE TABLE'))+(SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA='" + schema + "')+(SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA='" + schema + "')+(SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA='" + schema + "')"
	createSQL := "CREATE DATABASE `" + schema + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"
	dropSQL := "DROP DATABASE `" + schema + "`"
	creatorGuard := &bbsStorageGuard{Catalog: "kelin", Mode: mode, Allowed: map[string]bool{absenceSQL: true, objectsSQL: true, createSQL: true, dropSQL: true}, ReadSQL: map[string]bool{}}
	for _, table := range tables {
		creatorGuard.Allowed["SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA='"+schema+"' AND TABLE_NAME='"+table.Name+"'"] = true
		creatorGuard.Allowed["SHOW CREATE TABLE `"+schema+"`.`"+table.Name+"`"] = true
	}
	admin, _, err := bbsStorageOpen(cfg, password, creatorGuard)
	if err != nil {
		return report, err
	}
	defer admin.Close()
	creator, err := admin.Conn(context.Background())
	if err != nil {
		return report, err
	}
	defer creator.Close()
	ledger["creator_session"] = creatorGuard.Session
	var db *sql.DB
	cleanup := func() error {
		if db != nil {
			if closeErr := db.Close(); closeErr != nil {
				return closeErr
			}
		}
		var exists int
		if e := creator.QueryRowContext(context.Background(), absenceSQL).Scan(&exists); e != nil {
			return e
		}
		if exists == 0 {
			ledger["drop_confirmed_absent"] = true
			report.Dropped = true
			return nil
		}
		if exists != 1 || ledger["created"] != true || !bbsStorageOwned.MatchString(schema) {
			return errors.New("CREATE result unknown or ownership changed; retain catalog, never blind DROP")
		}
		var unexpected int
		if e := creator.QueryRowContext(context.Background(), objectsSQL).Scan(&unexpected); e != nil || unexpected != 0 {
			return fmt.Errorf("unexpected cleanup objects; retain catalog: %d %v", unexpected, e)
		}
		for _, table := range tables {
			var count int
			q := "SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA='" + schema + "' AND TABLE_NAME='" + table.Name + "'"
			if e := creator.QueryRowContext(context.Background(), q).Scan(&count); e != nil {
				return e
			}
			if count == 0 {
				if ledger["ready"] == true {
					return errors.New("READY table disappeared; retain catalog")
				}
				continue
			}
			var name, ddl string
			if e := creator.QueryRowContext(context.Background(), "SHOW CREATE TABLE `"+schema+"`.`"+table.Name+"`").Scan(&name, &ddl); e != nil {
				return e
			}
			if name != table.Name || !bbsStorageDDLProven(name, ddl) {
				return errors.New("cleanup complete DDL changed; retain catalog")
			}
		}
		ledger["before_drop_objects_verified"] = true
		ledger["before_drop_creator_session_verified"] = true
		if e := saveLedger(); e != nil {
			return e
		}
		if _, e := creator.ExecContext(context.Background(), dropSQL); e != nil {
			return e
		}
		if e := creator.QueryRowContext(context.Background(), absenceSQL).Scan(&exists); e != nil || exists != 0 {
			return errors.New("DROP absence not confirmed")
		}
		ledger["drop_confirmed_absent"] = true
		report.Dropped = true
		return nil
	}
	defer func() {
		cleanupErr := cleanup()
		if cleanupErr != nil {
			ledger["cleanup_error"] = cleanupErr.Error()
		}
		err = errors.Join(err, cleanupErr)
		report.CaptureComplete = err == nil && report.CaseCount == 47 && report.Dropped
		report.FullNativeParity = report.CaptureComplete && len(report.Pending) == 0 && len(report.Differences) == 0
		err = errors.Join(err, saveLedger(), bbsStorageSave(filepath.Join(e.Manifest.Output, schema+"-ledger.json"), ledger), bbsStorageSave(filepath.Join(e.Manifest.Output, schema+"-report.json"), report))
	}()
	var exists int
	if err = creator.QueryRowContext(context.Background(), absenceSQL).Scan(&exists); err != nil {
		return report, err
	}
	if exists != 0 {
		return report, errors.New("random catalog already exists; nothing created")
	}
	ledger["before_create_absent"] = true
	if err = saveLedger(); err != nil {
		return report, err
	}
	ledger["creation_attempted"] = true
	if err = saveLedger(); err != nil {
		return report, err
	}
	if _, err = creator.ExecContext(context.Background(), createSQL); err != nil {
		return report, err
	}
	ledger["created"] = true
	if err = saveLedger(); err != nil {
		return report, err
	}
	cfg.Database = schema
	g := &bbsStorageGuard{Catalog: schema, Mode: mode, Allowed: bbsStorageAllow(tables), ReadSQL: map[string]bool{}}
	for _, p := range bbsStoragePlan() {
		if p.Group == "wap_bbs_BLL.GetListVo" {
			q, planErr := planWAPBBSAdminListPage(p.Read)
			if planErr == nil {
				g.ReadSQL[q.query] = true
			}
		}
	}
	var proof *bbsStorageCapability
	db, proof, err = bbsStorageOpen(cfg, password, g)
	if err != nil {
		return report, err
	}
	ledger["candidate_session"] = g.Session
	for _, table := range tables {
		if _, err = db.Exec(table.DDL); err != nil {
			return report, err
		}
		delete(g.Allowed, table.DDL)
	}
	if err = bbsStorageSeed(db, tables, e.Seed); err != nil {
		return report, err
	}
	initial, err := bbsStorageStateRead(db, tables)
	if err != nil {
		return report, err
	}
	if err = bbsStorageCompareState(e.Seed, initial); err != nil {
		return report, err
	}
	ledger["ready"] = true
	ledger["ready_state"] = initial
	if err = saveLedger(); err != nil {
		return report, err
	}
	matchedProof, proofErr := proof.For(db)
	if proofErr != nil {
		return report, proofErr
	}
	ledger["foundRows_constructed_same_pool_proof"] = matchedProof
	ledger["driver_wrapper"] = "test-only single-attempt connector built with database.LegacyCommandDriverConfig; not OpenGuardedLegacyCommandPool"
	owner := &WAPBLLConnection{CommandDB: db, userVisitWriteFoundRows: matchedProof}
	main := &WAPUserBLL{dal: &wapUserDAL{connection: owner}}
	total := &WAPNavigationDAL{resolved: true, connection: *owner}
	reader := &WAPBBSListBLL{ctx: context.Background(), dal: &wapBBSListDAL{connection: owner}}
	var failures []error
	for i, p := range bbsStoragePlan() {
		if _, proofErr := proof.For(db); proofErr != nil {
			return report, proofErr
		}
		if err = bbsStorageSeed(db, tables, e.Seed); err != nil {
			return report, err
		}
		before, readErr := bbsStorageStateRead(db, tables)
		if readErr != nil {
			return report, readErr
		}
		if readErr = bbsStorageCompareState(e.Cases[i].Before, before); readErr != nil {
			return report, readErr
		}
		native := e.Cases[i]
		start := len(g.Trace)
		record := map[string]any{"name": p.Name, "mode": mode, "before": before, "full25_dataset_compared": false, "complete33_model_properties_compared": false, "normal_storage_enabled": false, "native_exception": native.Exception, "native_dataset_exception": native.DatasetException, "native_mapper_exception": native.MapperException}
		var callErr, compareErr error
		var dataset *auth.WAPCounterDataset
		var models []*auth.WAPBBSModel
		var count int64
		var datasetErr error
		if i < 27 {
			count, callErr = main.UpdateWAPBBSAdminListSQLCandidate(context.Background(), legacy.TextFromString(p.SQL))
			record["matched_rows"] = count
		} else if i < 32 {
			callErr = total.SetTotalCandidate(context.Background(), p.Site, p.ID, p.Value)
		} else {
			if !p.MapperOnly {
				dataset, datasetErr = owner.QueryWAPBBSAdminListPageCandidate(context.Background(), p.Read)
				record["dataset_result"] = dataset
				record["dataset_error"] = bbsStorageActualError(datasetErr)
				// Freeze the escaped raw result before any state query or assertion.
				if err = bbsStorageSave(filepath.Join(e.Manifest.Output, schema+"-return-"+p.Name+"-dataset.json"), map[string]any{"name": p.Name, "dataset": dataset, "error": bbsStorageActualError(datasetErr), "trace": g.Trace[start:], "observed_before_state_and_assertions": true}); err != nil {
					return report, err
				}
				middle, middleErr := bbsStorageStateRead(db, tables)
				if middleErr != nil {
					return report, middleErr
				}
				record["between_reader_calls"] = middle
				if middleErr = bbsStorageCompareState(native.Before, middle); middleErr != nil {
					return report, middleErr
				}
			}
			q := p.Read
			models, callErr = reader.GetAdminListVoCandidate(q.PageSize, q.PageIndex, q.Where, q.Fields, q.OrderField, q.TotalCount, q.OrderType)
			record["models"] = models
		}
		record["actual_error"] = bbsStorageActualError(callErr)
		record["trace"] = g.Trace[start:]
		if err = bbsStorageSave(filepath.Join(e.Manifest.Output, schema+"-return-"+p.Name+".json"), map[string]any{"name": p.Name, "result": record, "observed_before_state_and_assertions": true}); err != nil {
			return report, err
		}
		after, stateErr := bbsStorageStateRead(db, tables)
		if stateErr != nil {
			return report, stateErr
		}
		record["after"] = after
		if compareErr = bbsStorageCompareState(native.After, after); compareErr == nil {
			if i < 27 {
				if p.Overflow {
					var my *mysql.MySQLError
					if !errors.As(callErr, &my) || my.Number != 1264 {
						compareErr = errors.New("candidate write overflow is not MySQL1264")
					} else {
						d := map[string]any{"name": p.Name, "stage": "update", "reason": "native SqlException8115 versus unmodified MySQLError1264; only overflow/state semantics correspond", "mode": mode}
						report.Differences = append(report.Differences, d)
						record["difference"] = d
					}
				} else if callErr != nil || native.Result == nil || native.Result.Value != strconv.FormatInt(count, 10) {
					compareErr = errors.New("candidate native matched-row result differs")
				}
			} else if i < 32 {
				compareErr = callErr
			} else if errors.Is(callErr, ErrWAPBBSListStoragePending) || errors.Is(datasetErr, ErrWAPBBSListStoragePending) {
				known := p.Name == "read-all-page1" || p.Name == "read-full-view"
				reason := "deleted classname varchar(16) conversion"
				if !known || callErr == nil || datasetErr == nil || callErr.Error() != bbsListPending(reason).Error() || datasetErr.Error() != bbsListPending(reason).Error() {
					compareErr = errors.New("unexpected Pending is not an accepted diagnostic")
				} else {
					for _, stage := range []string{"dataset", "mapper"} {
						pending := map[string]any{"name": p.Name, "stage": stage, "reason": reason, "mode": mode}
						report.Pending = append(report.Pending, pending)
					}
					record["known_pending"] = true
					record["native_parity"] = false
					compareErr = bbsStorageMetadata(native.Dataset, g.Trace[start:])
				}
			} else {
				compareErr = bbsStorageReaderError(p.Name, callErr)
				if compareErr == nil && !p.MapperOnly {
					if p.Name == "read-negative-top" {
						compareErr = bbsStorageReaderError(p.Name, datasetErr)
					} else if datasetErr != nil {
						compareErr = datasetErr
					} else {
						compareErr = bbsStorageCompareDataset(native.Dataset, dataset)
						if compareErr == nil {
							record["full25_dataset_compared"] = true
							compareErr = bbsStorageMetadata(native.Dataset, g.Trace[start:])
						}
					}
				}
				if compareErr == nil && callErr == nil {
					compareErr = bbsStorageCompareModels(native.Models, models)
					if compareErr == nil {
						record["complete33_model_properties_compared"] = true
					}
				}
			}
		}
		// Capture budgets before the real execution. Guard work consumes some
		// budget, so remaining time is not asserted literally equal to 30/120.
		for _, trace := range g.Trace[start:] {
			want := 120.0
			if i < 27 {
				want = 30
			}
			if !trace.Deadline || trace.RemainingSeconds <= 0 || trace.RemainingSeconds > want {
				compareErr = errors.Join(compareErr, errors.New("actual candidate command deadline differs"))
			}
		}
		if compareErr != nil {
			record["comparison_error"] = compareErr.Error()
			failures = append(failures, fmt.Errorf("%s: %w", p.Name, compareErr))
		}
		record["capture_observed"] = true
		if err = bbsStorageSave(filepath.Join(e.Manifest.Output, schema+"-case-"+p.Name+".json"), record); err != nil {
			return report, err
		}
		report.Records = append(report.Records, record)
		report.CaseCount++
	}
	err = errors.Join(failures...)
	return report, err
}

func TestWAPBBSAdminStorageMySQLIsolated(t *testing.T) {
	enabled, err := bbsStorageApprovalBoundary(os.Getenv(bbsStorageEnv + "ISOLATED"))
	if err != nil {
		t.Fatal(err)
	}
	if !enabled {
		t.Skip("requires a new human approval and fully executed native47 receipt/outer observation before config, credentials or DB")
	}
	e, err := bbsStorageLoadEvidence()
	if err != nil {
		t.Fatal("pre-credential evidence boundary:", err)
	}
	if err = bbsStorageSave(filepath.Join(e.Manifest.Output, "candidate.started.json"), map[string]any{"nonce": e.Manifest.Nonce, "manifest_sha256": os.Getenv(bbsStorageEnv + "MANIFEST_SHA256"), "before_config_and_credentials": true, "automatic_replay": false}); err != nil {
		t.Fatal(err)
	}
	tables, err := bbsStorageTables()
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(e.Manifest.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" || cfg.MySQL.Charset != "utf8mb4" || cfg.MySQL.Collation != "utf8mb4_bin" {
		t.Fatal("config does not identify reviewed local MySQL profile")
	}
	cfg.MySQL.Username = "root"
	password, ok := os.LookupEnv(bbsStorageEnv + "ROOT_PASSWORD")
	if !ok || password == "" {
		t.Fatal("explicit isolated root credential missing")
	}
	reports := []bbsStorageModeResult{}
	pending := []map[string]any{}
	differences := []map[string]any{}
	var failures []error
	for _, mode := range bbsStorageModes {
		r, err := bbsStorageMode(t, e, cfg.MySQL, password, mode, tables)
		reports = append(reports, r)
		pending = append(pending, r.Pending...)
		differences = append(differences, r.Differences...)
		if err != nil {
			failures = append(failures, err)
		}
		if !bbsStorageContinueModes(r) {
			break
		}
	}
	complete := len(failures) == 0 && len(reports) == 2
	dropped := true
	for _, r := range reports {
		complete = complete && r.CaptureComplete && r.CaseCount == 47
		dropped = dropped && r.Dropped
	}
	receipt := map[string]any{"capture_complete": complete, "full_native_parity": complete && len(pending) == 0 && len(differences) == 0, "full_exception_parity": false, "case_count_per_mode": 47, "mode_count": len(reports), "all_owned_drop_absence_verified": dropped, "pending_stages": pending, "differences": differences, "reports": reports, "nonce": e.Manifest.Nonce, "native_receipt_sha256": e.Manifest.NativeReceiptHash, "manifest_sha256": os.Getenv(bbsStorageEnv + "MANIFEST_SHA256"), "normal_storage_enabled": false, "whole_migration_complete": false, "source_DML": 0, "development_DML": 0, "grants": 0, "mysql_metadata_is_not_CLR_metadata": true, "dataset_alias_mapping": "ordered native full25 CLR cells to lowercase MySQL aliases; raw metadata retained separately", "identity_mapping": "native last_value plus one equals MySQL next AUTO_INCREMENT", "driver_wrapper": "test-only no-reconnect wrapper of actual mysql.NewConnector(database.LegacyCommandDriverConfig); same-pool constructed CLIENT_FOUND_ROWS proof; not OpenGuardedLegacyCommandPool or LegacyCommandUsesMatchedRows"}
	if err = bbsStorageSave(filepath.Join(e.Manifest.Output, "candidate-receipt.json"), receipt); err != nil {
		t.Error(err)
	}
	if !complete || !dropped {
		t.Error("candidate capture or cleanup incomplete", errors.Join(failures...))
	}
}

func TestWAPBBSAdminStorageFixturePlan(t *testing.T) {
	plan := bbsStoragePlan()
	if len(plan) != 47 || len(bbsStorageNames) != 47 {
		t.Fatal("native47 plan incomplete")
	}
	counts := map[string]int{}
	overflows := 0
	for i, p := range plan {
		if p.Name != bbsStorageNames[i] {
			t.Fatal("case order differs")
		}
		counts[p.Group]++
		if p.Overflow {
			overflows++
		}
		if p.SQL != "" {
			q, err := planWAPBBSAdminListWrite(legacy.TextFromString(p.SQL))
			if err != nil || q.table != "wap_bbs" || q.insert {
				t.Fatal(p.Name, err)
			}
		} else if i >= 32 {
			q, err := planWAPBBSAdminListPage(p.Read)
			if p.MapperOnly || p.Name == "read-negative-top" {
				if err == nil {
					t.Fatal("expected checked arithmetic domain", p.Name)
				}
			} else if err != nil || len(q.columns) != 25 || !q.view {
				t.Fatal("full-view candidate plan differs", p.Name, err)
			}
		}
	}
	if counts["MainBLL.UpdateSQL"] != 27 || counts["class_DAL.setTotal"] != 5 || counts["wap_bbs_BLL.GetListVo"] != 15 || overflows != 7 {
		t.Fatal("case groups changed")
	}
	tables, err := bbsStorageTables()
	if err != nil {
		t.Fatal(err)
	}
	if len(tables) != 2 || len(tables[0].Columns) != 29 || len(tables[1].Columns) != 33 {
		t.Fatal("full physical DDL missing")
	}
	if strings.Contains(tables[1].DDL, "PRIMARY KEY") || !strings.Contains(tables[1].DDL, "UNIQUE KEY `PK_id` (`id`)") || !strings.Contains(tables[1].DDL, "KEY `PK_bbs` (`userid`,`book_classid`)") {
		t.Fatal("bbs mapped non-PK/index semantics changed")
	}
}
func TestWAPBBSAdminStorageFixtureNativeEvidenceTampering(t *testing.T) {
	// Synthetic validator-only inputs stay in memory. They are not a native
	// receipt and must never be emitted under an execution evidence filename.
	cases := make([]bbsStorageCase, 47)
	for i, name := range bbsStorageNames {
		cases[i].Name = name
	}
	if err := bbsStorageNamesCheck(cases); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func([]bbsStorageCase) []bbsStorageCase{func(c []bbsStorageCase) []bbsStorageCase { return c[:46] }, func(c []bbsStorageCase) []bbsStorageCase { c[1].Name = c[0].Name; return c }, func(c []bbsStorageCase) []bbsStorageCase { c[32], c[33] = c[33], c[32]; return c }} {
		copyCases := append([]bbsStorageCase(nil), cases...)
		if bbsStorageNamesCheck(mutate(copyCases)) == nil {
			t.Fatal("tampered native matrix admitted")
		}
	}
	var o map[string]any
	for _, raw := range []string{`{"complete":true,"complete":false}`, `{"complete":true} {}`, `{"nested":{"sha":"a","sha":"b"}}`} {
		if bbsStorageDecode([]byte(raw), &o) == nil {
			t.Fatal("ambiguous evidence admitted")
		}
	}
	if err := bbsStorageDecode([]byte(`{"complete":true,"case_count":47,"synthetic-validator-only":true}`), &o); err != nil {
		t.Fatal(err)
	}
	if bbsStorageRequire(o, map[string]any{"complete": true, "case_count": json.Number("47")}) != nil {
		t.Fatal("strict JSON number mismatch")
	}
	o["case_count"] = json.Number("46")
	if bbsStorageRequire(o, map[string]any{"case_count": json.Number("47")}) == nil {
		t.Fatal("truncated evidence admitted")
	}
	good := &bbsStorageError{Type: "System.Data.SqlClient.SqlException", SQLErrors: []struct {
		Number int `json:"number"`
	}{{8115}, {3621}}}
	if !bbsStorageSQLDomain(good, 8115, 8115, 3621) {
		t.Fatal("reviewed write error domain rejected")
	}
	good.SQLErrors[1].Number = 208
	if bbsStorageSQLDomain(good, 8115, 8115, 3621) {
		t.Fatal("unrelated native SQL error treated as overflow")
	}
	good.SQLErrors[1].Number = 3621
	good.Inner = &bbsStorageError{Type: "unexpected"}
	if bbsStorageSQLDomain(good, 8115, 8115, 3621) {
		t.Fatal("unexpected native inner exception admitted")
	}
	for _, check := range []struct {
		numbers  []int
		required int
		allowed  []int
		want     bool
	}{{[]int{156, 102}, 102, []int{102, 156}, true}, {[]int{156}, 102, []int{102, 156}, false}, {[]int{3621, 8115}, 8115, []int{8115, 3621}, true}, {[]int{3621}, 8115, []int{8115, 3621}, false}} {
		e := &bbsStorageError{Type: "System.Data.SqlClient.SqlException"}
		for _, n := range check.numbers {
			e.SQLErrors = append(e.SQLErrors, struct {
				Number int `json:"number"`
			}{n})
		}
		if bbsStorageSQLDomain(e, check.required, check.allowed...) != check.want {
			t.Fatal("native required-any/allowed-all collection semantics differ")
		}
	}
	ledgerRaw, err := json.Marshal(bbsStorageLedger("synthetic-validator-only", bbsStorageModes[0], "synthetic-validator-only"))
	if err != nil {
		t.Fatal(err)
	}
	ledger, err := bbsStorageObject(ledgerRaw)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"database", "mode", "creation_attempted", "created", "ready", "drop_confirmed_absent", "cleanup_error", "server_uuid", "port", "principal"} {
		if _, ok := ledger[field]; !ok {
			t.Fatal("runner StrictMode protocol field missing", field)
		}
	}
	if ledger["cleanup_error"] != nil {
		t.Fatal("successful ledger must have explicit null cleanup_error")
	}
	if bbsStorageHash([]byte("a")) == bbsStorageHash([]byte("b")) {
		t.Fatal("hash comparison unusable")
	}
}
func TestWAPBBSAdminStorageFixtureValues(t *testing.T) {
	empty := &bbsStorageBox{Type: "System.String", UTF16: []uint16{}}
	if bbsStorageEqualBox(nil, empty) {
		t.Fatal("DBNull/null conflated with empty text")
	}
	for _, v := range []*bbsStorageBox{{Type: "System.Int16", Value: "-32768"}, {Type: "System.Int32", Value: "2147483647"}, {Type: "System.Int64", Value: "-9223372036854775808"}, {Type: "System.Int64", Value: "9223372036854775807"}, {Type: "System.String", UTF16: []uint16{0x20, 0xD83D, 0xDE00, 0x20}}} {
		if _, err := bbsStorageValue(v); err != nil {
			t.Fatal(err)
		}
	}
	for _, v := range []*bbsStorageBox{{Type: "System.Int16", Value: "32768"}, {Type: "System.Int64", Value: "9223372036854775808"}, {Type: "System.Int32", Value: "01"}, {Type: "System.String", UTF16: []uint16{0xD800}}} {
		if _, err := bbsStorageValue(v); err == nil {
			t.Fatal("unsupported integer/UTF16 seed silently transformed")
		}
	}
	d := bbsStorageDateBox(legacy.CLRDateTimeValue{Ticks: 638448932969970000})
	if _, err := bbsStorageValue(d); err != nil {
		t.Fatal(err)
	}
	mutated := *d
	mutated.Kind = 1
	if bbsStorageEqualBox(d, &mutated) {
		t.Fatal("DateTime Kind lost")
	}
	mutated = *d
	mutated.Ticks = "0"
	if _, err := bbsStorageValue(&mutated); err == nil {
		t.Fatal("civil/ticks discrepancy admitted")
	}
	m := auth.NewWAPBBSModel()
	boxes := bbsStorageModelBoxes(m)
	if len(boxes) != 33 || boxes["book_title"] != nil || boxes["book_content"] != nil || boxes["userid"].Value != "0" || boxes["reDate"].Ticks != "0" {
		t.Fatal("unassigned CLR constructor defaults lost")
	}
	m.BookTitle = legacy.Text{}
	if bbsStorageModelBoxes(m)["book_title"] == nil {
		t.Fatal("assigned empty model string became null")
	}
	if err := bbsStorageCompareModels([]map[string]*bbsStorageBox{bbsStorageModelBoxes(m)}, []*auth.WAPBBSModel{m}); err != nil {
		t.Fatal(err)
	}
	n := *m
	n.FreeRule = legacy.TextFromString("unexpected default")
	if bbsStorageCompareModels([]map[string]*bbsStorageBox{bbsStorageModelBoxes(m)}, []*auth.WAPBBSModel{&n}) == nil {
		t.Fatal("unassigned property drift missed")
	}
}
func TestWAPBBSAdminStorageFixtureSQLGuard(t *testing.T) {
	tables, err := bbsStorageTables()
	if err != nil {
		t.Fatal(err)
	}
	allowed := bbsStorageAllow(tables)
	for _, q := range []string{"DROP DATABASE `kelin`", "UPDATE `kelin`.`wap_bbs` SET book_top=1", "DELETE FROM `user`", "BEGIN", "GRANT ALL ON *.* TO root", "SET SESSION sql_mode=''", "CREATE TRIGGER x BEFORE UPDATE ON wap_bbs FOR EACH ROW SET @a=1", "SELECT * FROM mysql.user"} {
		if allowed[q] {
			t.Fatal("unbounded SQL admitted", q)
		}
	}
	for _, p := range bbsStoragePlan() {
		if p.SQL != "" {
			q, err := planWAPBBSAdminListWrite(legacy.TextFromString(p.SQL))
			if err != nil || !allowed[q.query] {
				t.Fatal(p.Name, err)
			}
		}
	}
	v := []driver.Value{int64(42), "kelin_bbs_admin_mysql_00000000000000000000000000000000", "root@localhost", bbsStorageUUID, "13306", "STRICT_TRANS_TABLES", int64(1), "+00:00", "utf8mb4", "utf8mb4", "utf8mb4", "NONE"}
	if _, err := bbsStorageIdentity(v, v[1].(string), bbsStorageModes[0], 42, true); err != nil {
		t.Fatal(err)
	}
	for _, i := range []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11} {
		changed := append([]driver.Value(nil), v...)
		changed[i] = "changed"
		if _, err := bbsStorageIdentity(changed, v[1].(string), bbsStorageModes[0], 42, true); err == nil {
			t.Fatal("session identity guard missed field", i)
		}
	}
	if bbsStorageOwned.MatchString("kelin") || bbsStorageOwned.MatchString("kelin_bbs_admin_mysql_0;DROP DATABASE kelin") {
		t.Fatal("owned identifier too broad")
	}
	c := &bbsStorageConnector{}
	c.Attempted.Store(true)
	if _, err := c.Connect(context.Background()); err == nil {
		t.Fatal("reconnect was allowed")
	}
}
func TestWAPBBSAdminStorageFixtureApprovalBoundary(t *testing.T) {
	if enabled, err := bbsStorageApprovalBoundary(""); enabled || err != nil {
		t.Fatal("default must skip without inspecting prerequisites")
	}
	if enabled, err := bbsStorageApprovalBoundary(bbsStorageScope); !enabled || err != nil {
		t.Fatal("recognized opt-in rejected")
	}
	if _, err := bbsStorageApprovalBoundary("1"); err == nil {
		t.Fatal("ambiguous opt-in admitted")
	}
	for _, suffix := range []string{"MANIFEST", "MANIFEST_SHA256", "CONFIG", "ROOT_PASSWORD"} {
		t.Setenv(bbsStorageEnv+suffix, "")
	}
	if _, err := bbsStorageLoadEvidence(); err == nil {
		t.Fatal("explicit opt-in without manifest must fail before config/credential access")
	}
	for _, path := range []string{"receipt.json", "", "../approval.json"} {
		if _, err := bbsStorageReadHash(path, strings.Repeat("A", 64)); err == nil {
			t.Fatal("relative evidence path admitted")
		}
	}
	if bbsStorageContinueModes(bbsStorageModeResult{}) || bbsStorageContinueModes(bbsStorageModeResult{CaptureComplete: true}) {
		t.Fatal("unconfirmed DROP must prevent starting another fixture mode")
	}
	if !bbsStorageContinueModes(bbsStorageModeResult{Dropped: true, CaptureComplete: false}) {
		t.Fatal("closed fixture comparison failure need not suppress the independent second mode")
	}
}
func TestWAPBBSAdminStorageFixtureDriverContract(t *testing.T) {
	cfg := config.MySQL{Host: "127.0.0.1", Port: 13306, Database: "kelin_bbs_admin_mysql_00000000000000000000000000000000", Username: "root", TLS: "false", Charset: "utf8mb4", Collation: "utf8mb4_bin"}
	d := database.LegacyCommandDriverConfig(cfg, "synthetic-validator-only")
	if d.Addr != "127.0.0.1:13306" || d.User != "root" || d.DBName != cfg.Database || !d.ClientFoundRows || d.ParseTime || d.MultiStatements || d.InterpolateParams || d.ReadTimeout != 0 || d.WriteTimeout != 0 {
		t.Fatal("isolated driver contract differs")
	}
	if len(bbsStorageModes) != 2 || bbsStorageModes[0] != "STRICT_TRANS_TABLES" || bbsStorageModes[1] != "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES" {
		t.Fatal("strict mode matrix differs")
	}
	if _, err := (&bbsStorageConn{}).Begin(); err == nil {
		t.Fatal("transaction bypass admitted")
	}
	first, second := &sql.DB{}, &sql.DB{}
	inner, err := mysql.NewConnector(d)
	if err != nil {
		t.Fatal(err)
	}
	proof := &bbsStorageCapability{Pool: first, Connector: &bbsStorageConnector{Inner: inner, Guard: &bbsStorageGuard{Catalog: cfg.Database}}, DriverConfig: d, Charset: cfg.Charset}
	if found, err := proof.For(first); err != nil || !found {
		t.Fatal("same constructed pool capability rejected", err)
	}
	if _, err := proof.For(second); err == nil {
		t.Fatal("different pool accepted foundRows proof")
	}
	if _, err := (*bbsStorageCapability)(nil).For(first); err == nil {
		t.Fatal("nil capability proof admitted")
	}
	for _, change := range []func(*mysql.Config){func(c *mysql.Config) { c.ClientFoundRows = false }, func(c *mysql.Config) { c.DBName = "kelin" }, func(c *mysql.Config) { c.MultiStatements = true }, func(c *mysql.Config) { c.ParseTime = true }, func(c *mysql.Config) { c.User = "other" }, func(c *mysql.Config) { c.Addr = "127.0.0.1:3306" }} {
		copyConfig := *d
		change(&copyConfig)
		copyProof := *proof
		copyProof.DriverConfig = &copyConfig
		if _, err := copyProof.For(first); err == nil {
			t.Fatal("changed actual driver configuration admitted")
		}
	}
}
