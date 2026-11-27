package auth

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type classTotalOriginalParameter struct {
	Name      legacy.Text
	SQLType   int32 `json:"sql_type"`
	Size      int
	Precision int
	Scale     int
	Direction int
	Nullable  bool
	ValueType string `json:"value_type"`
	Value     string
}

type classTotalOriginalEvent struct {
	Stage      string
	Instance   legacy.Text
	Connection legacy.Text
	Command    int32
	SQL        legacy.Text
	Parameters []classTotalOriginalParameter
}

type classTotalOriginalCase struct {
	Name, Mode, Total, Failure, Exception string
	Instance, Site, Column, Connection    legacy.Text
	Result                                int32
	Events                                []classTotalOriginalEvent
}

func TestWAPClassTotalOriginalRetainedIL(t *testing.T) {
	compressed, err := os.ReadFile("testdata/csharp_wap_class_total.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(compressed)) != "91006FFF1C819932D1D132AD57DD2B98D989ACC512B7D0CB694134B469B2C6C7" {
		t.Fatal("original class-total compressed fixture changed")
	}
	reader, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	raw, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "4473DE6144697CDFB89CA85A1C9E3148E6C128841F0F1AD1B9F426A6EFB2BEC8" {
		t.Fatal("original class-total receipt changed")
	}
	var fixture struct {
		Manifest struct {
			Version int
			Page    string
			Cases   int
			Culture string
			Audit   map[string]json.RawMessage
		}
		Cases []classTotalOriginalCase
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Manifest.Version != 1 || fixture.Manifest.Page != "class-total" || fixture.Manifest.Cases != 73 || fixture.Manifest.Culture != "zh-CN" || len(fixture.Cases) != 73 {
		t.Fatal("original class-total manifest differs")
	}
	for key, expected := range map[string]string{
		"original_class_sha256": "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A",
		"source_sha256":         "344B84063783FAB59CE7871D950ACE6DBF036A1EF3AAA67AD84F87096F211CF0",
		"runner_sha256":         "3D94F76D4C4F3492394D11F5AA5A49CC62988B4C978D19EE5EA09D167146C706",
		"cecil_sha256":          "C41BDB9FFD3C5F6E17D2382C1012D73703E035E3F1100245FDD4E08C8DC6EB5B",
		"tool_sha256":           "9AD0FB419A14668265CA801F401CC9C7355B68813012ACF35C82496B5BC17E74",
		"derived_sha256":        "81A3CECD49916C667ED421DA27F8DBB869E17ED121DBABD14975C85A48E2529A",
	} {
		var actual string
		if err := json.Unmarshal(fixture.Manifest.Audit[key], &actual); err != nil || actual != expected {
			t.Fatalf("original class-total %s changed: %q, %v", key, actual, err)
		}
	}
	for _, key := range []string{"original_methods_unchanged", "only_two_boundary_bodies_and_tool_cctor_replaced", "module_initializer_absent", "no_original_SqlConnection_reachable"} {
		var actual bool
		if err := json.Unmarshal(fixture.Manifest.Audit[key], &actual); err != nil || !actual {
			t.Fatalf("original class-total scope %s changed: %v", key, err)
		}
	}
	for key, expected := range map[string]string{
		"helper":      "4771CE38E265A859D115E5BC49F4AEF6DBC42AB0561CD535131A5F16EED8EB60",
		"constructor": "6ABDE5E8A38AABF36EB6E9AAB749C57C66660998CD99CBB7ECBF58EF5C113175",
		"dal":         "993E3F337F6DD7EDB4F93B6FBDE966184A6CF781D5149E4DD0E5A78A83C7E29D",
	} {
		var method struct {
			SHA256   string
			Handlers string
		}
		if err := json.Unmarshal(fixture.Manifest.Audit[key], &method); err != nil || method.SHA256 != expected || method.Handlers != "" {
			t.Fatalf("original class-total method %s changed: %+v, %v", key, method, err)
		}
	}
	var names []string
	if err := json.Unmarshal(fixture.Manifest.Audit["case_names"], &names); err != nil || len(names) != 73 {
		t.Fatal("original class-total case inventory changed", err)
	}
	seen := make(map[string]bool)
	for i, c := range fixture.Cases {
		if c.Name != names[i] || seen[c.Name] {
			t.Fatal("original class-total case order/uniqueness changed", c.Name)
		}
		seen[c.Name] = true
		t.Run(c.Name, func(t *testing.T) {
			testClassTotalOriginalCase(t, c)
		})
	}
}

func testClassTotalOriginalCase(t *testing.T, c classTotalOriginalCase) {
	t.Helper()
	total, err := strconv.ParseInt(c.Total, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	type owner struct{ connection legacy.Text }
	var events []classTotalOriginalEvent
	stop := errors.New("controlled native class-total boundary")
	newDAL := func(instance legacy.Text) (any, error) {
		events = append(events, classTotalOriginalEvent{Stage: "connection", Instance: slices.Clone(instance)})
		if c.Failure == "connection" {
			return nil, stop
		}
		return &owner{connection: slices.Clone(c.Connection)}, nil
	}
	setTotal := func(receiver any, site, column, value int64) error {
		saved, ok := receiver.(*owner)
		if !ok || saved == nil {
			t.Fatal("saved class_DAL owner was replaced")
		}
		return ExecuteWAPClassTotalDAL(saved, site, column, value, WAPClassTotalDALSteps{
			ExecuteNonQuery: func(connection any, command int32, sql legacy.Text, parameters []*WAPClassTotalParameter) (int64, error) {
				if connection != saved {
					t.Fatal("saved connection identity changed")
				}
				event := classTotalOriginalEvent{Stage: "execute", Connection: slices.Clone(saved.connection), Command: command, SQL: slices.Clone(sql)}
				for _, p := range parameters {
					if p == nil {
						t.Fatal("null original SQL parameter")
					}
					// Remaining fields are the native SqlParameter constructor defaults.
					event.Parameters = append(event.Parameters, classTotalOriginalParameter{
						Name: slices.Clone(p.Name), SQLType: p.SQLDbType, Direction: 1,
						ValueType: "System.Int64", Value: strconv.FormatInt(p.Value, 10),
					})
				}
				events = append(events, event)
				if c.Failure == "execute" {
					return int64(c.Result), stop
				}
				return int64(c.Result), nil
			},
		})
	}
	switch c.Mode {
	case "helper":
		err = SetWAPClassTotal(c.Site, c.Column, total, WAPClassTotalSteps{
			InstanceName: func() (legacy.Text, error) { return slices.Clone(c.Instance), nil },
			NewDAL:       newDAL,
			SetTotal:     setTotal,
		})
	case "dal":
		// Match the native host: construct first, then parse typed DAL inputs.
		var receiver any
		receiver, err = newDAL(c.Instance)
		if err == nil {
			var site, column int64
			site, err = legacy.ParseCLRInt64ZhCN(c.Site)
			if err == nil {
				column, err = legacy.ParseCLRInt64ZhCN(c.Column)
			}
			if err == nil {
				err = setTotal(receiver, site, column, total)
			}
		}
	default:
		t.Fatal("unexpected native mode", c.Mode)
	}
	exception := ""
	switch {
	case err == nil:
	case errors.Is(err, stop):
		exception = "System.InvalidOperationException"
	case errors.Is(err, legacy.ErrCLRInt64ArgumentNull):
		exception = "System.ArgumentNullException"
	case errors.Is(err, legacy.ErrCLRFormat):
		exception = "System.FormatException"
	case errors.Is(err, legacy.ErrCLROverflow):
		exception = "System.OverflowException"
	default:
		t.Fatalf("unmapped class-total error: %T %v", err, err)
	}
	if exception != c.Exception || !reflect.DeepEqual(events, c.Events) {
		actual, _ := json.Marshal(events)
		expected, _ := json.Marshal(c.Events)
		t.Fatalf("native class-total differs: exception %q want %q\nactual %s\nexpect %s", exception, c.Exception, actual, expected)
	}
}
