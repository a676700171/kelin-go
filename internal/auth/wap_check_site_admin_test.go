package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPAdminSuperInfoNullAndEmpty(t *testing.T) {
	model := &WAPAdminDomainModel{Tel: legacy.TextFromString("100"), Email: legacy.TextFromString("admin@example.test")}
	lookup := func(id int64) (*WAPAdminDomainModel, error) {
		if id != 1 {
			t.Fatalf("original lookup ID = %d", id)
		}
		return model, nil
	}
	value, err := GetWAPAdminSuperInfo(legacy.TextFromString("infolock"), lookup)
	if err != nil || value != nil {
		t.Fatalf("CLR null selected message must not trigger empty fallback: %04X %v", value, err)
	}
	model.InfoLock = legacy.Text{}
	value, err = GetWAPAdminSuperInfo(legacy.TextFromString("infolock"), lookup)
	if err != nil || value.String() != "Contact Me!<b>TEL:100<br/>Email:admin@example.test</b>" {
		t.Fatalf("fallback differs: %q %v", value.String(), err)
	}
	model = nil
	if _, err := GetWAPAdminSuperInfo(nil, lookup); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatalf("no row must not become an empty/success message: %v", err)
	}
}

func TestWAPAdminDomainPreservesFullMappingFailures(t *testing.T) {
	var row [22]legacy.Text
	for i := range row {
		row[i] = legacy.Text{}
	}
	row[3], row[17] = legacy.TextFromString("bad"), legacy.TextFromString("9223372036854775808")
	_, err := MapWAPAdminDomain(row)
	var column *WAPAdminDomainColumnError
	if !errors.As(err, &column) || column.Column != "length" || !errors.Is(err, legacy.ErrCLRFormat) {
		t.Fatalf("mapper must fail in original full column order, not read only contact text: %v", err)
	}
}

// The replay path is explicit so newly generated original evidence is never
// silently substituted for existing checked-in vectors.
func TestWAPCheckSiteAdminAgainstOriginalIL(t *testing.T) {
	path := os.Getenv("KELIN_WAP_CHECK_SITE_ADMIN_FIXTURE")
	if path == "" {
		path = "wap_check_site_admin_vectors.json"
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "B877E352DB6899054B1D600E64CC313E0762234041E30FA8A27B339A691090A8" {
		t.Fatal("original administrator site-check vectors changed")
	}
	var fixture struct {
		Source  bool
		Columns []string
		Cases   []struct {
			Name   string
			Kind   *string
			Empty  bool
			Fail   bool
			Second bool
			Row    []*string
			Result struct {
				Text   *string
				Error  *string
				Events []struct {
					Kind  string
					Field string
					Value *string
				}
			}
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Source || len(fixture.Columns) != 22 || len(fixture.Cases) != 190 {
		t.Fatalf("incomplete original replay: %d columns / %d cases", len(fixture.Columns), len(fixture.Cases))
	}
	decode := func(value *string) legacy.Text {
		if value == nil {
			return nil
		}
		bytes, err := hex.DecodeString(*value)
		if err != nil || len(bytes)%2 != 0 {
			t.Fatalf("invalid original UTF-16 hex: %v", err)
		}
		text := make(legacy.Text, len(bytes)/2)
		for i := range text {
			text[i] = uint16(bytes[2*i])<<8 | uint16(bytes[2*i+1])
		}
		return text
	}
	for _, c := range fixture.Cases {
		t.Run(c.Name, func(t *testing.T) {
			if len(c.Row) != 22 {
				t.Fatal("incomplete full original row")
			}
			queries := 0
			var mapped *WAPAdminDomainModel
			value, err := GetWAPAdminSuperInfo(decode(c.Kind), func(id int64) (*WAPAdminDomainModel, error) {
				queries++
				if id != 1 {
					t.Fatalf("original ID got %d want 1", id)
				}
				if c.Fail {
					return nil, errors.New("probe: database unavailable")
				}
				if c.Empty {
					return nil, nil
				}
				var row [22]legacy.Text
				for i, v := range c.Row {
					row[i] = decode(v)
					if row[i] == nil {
						row[i] = legacy.Text{}
					}
				}
				model, err := MapWAPAdminDomain(row)
				mapped = model
				return model, err
			})
			if queries != 1 {
				t.Fatalf("lookup must occur once before kind branching: %d", queries)
			}
			if c.Result.Error == nil {
				if err != nil {
					t.Fatal(err)
				}
			} else {
				switch *c.Result.Error {
				case "System.NullReferenceException":
					if !errors.Is(err, legacy.ErrCLRNullString) {
						t.Fatal("wrong null error", err)
					}
				case "System.FormatException":
					if !errors.Is(err, legacy.ErrCLRFormat) {
						t.Fatal("wrong format error", err)
					}
				case "System.OverflowException":
					if !errors.Is(err, legacy.ErrCLROverflow) {
						t.Fatal("wrong overflow error", err)
					}
				case "System.InvalidOperationException":
					if !c.Fail || err == nil || err.Error() != "probe: database unavailable" {
						t.Fatal("wrong query error", err)
					}
				default:
					t.Fatal("unexpected original error", *c.Result.Error)
				}
			}
			if !reflect.DeepEqual(value, decode(c.Result.Text)) {
				t.Fatalf("exact helper output differs: %04X want %v", value, c.Result.Text)
			}
			if mapped != nil {
				want := map[string]string{"ID": "0", "length": "0", "isJump": "0", "siteid": "0", "sitespace": "0", "isUseDNS": "0", "siteDates": "0", "isCheck": "0", "isclose": "0", "HangBiaoShi": "0"}
				for _, event := range c.Result.Events {
					if event.Kind == "set" && event.Value != nil {
						want[event.Field] = *event.Value
					}
				}
				if len(want) != 23 || !reflect.DeepEqual(wapCheckSiteAdminModelValues(mapped), want) {
					t.Fatal("full original 23-property model differs from getter/setter evidence")
				}
			}
			var column *WAPAdminDomainColumnError
			if errors.As(err, &column) {
				// Every numeric parse failure happens before its setter observer.
				set := map[string]bool{}
				for _, event := range c.Result.Events {
					if event.Kind == "set" {
						set[event.Field] = true
					}
				}
				if set[column.Column] {
					t.Fatal("failed conversion unexpectedly assigned in original", column.Column)
				}
				numeric := map[string]bool{"ID": true, "length": true, "isJump": true, "siteid": true, "sitespace": true, "isUseDNS": true, "siteDates": true, "isCheck": true, "isclose": true}
				for i, name := range fixture.Columns {
					if numeric[name] && len(decode(c.Row[i])) != 0 && !set[name] {
						if column.Column != name {
							t.Fatalf("parse failure column %s differs from original first unassigned nonempty numeric %s", column.Column, name)
						}
						break
					}
				}
				position := -1
				for i, name := range fixture.Columns {
					if name == column.Column {
						position = i
					}
				}
				for i := position + 1; i < len(fixture.Columns); i++ {
					if set[fixture.Columns[i]] {
						t.Fatalf("Go failed before an original later assignment: %s -> %s", column.Column, fixture.Columns[i])
					}
				}
			}
		})
	}
	t.Log(fmt.Sprintf("%d original helper/full-DAL cases, exact UTF-16 outputs and failures", len(fixture.Cases)))
}

func wapCheckSiteAdminModelValues(model *WAPAdminDomainModel) map[string]string {
	values := map[string]string{}
	for name, value := range map[string]int64{"ID": model.ID, "length": model.Length, "isJump": model.IsJump, "siteid": model.SiteID,
		"sitespace": model.SiteSpace, "isUseDNS": model.IsUseDNS, "siteDates": model.SiteDates, "isCheck": model.IsCheck, "isclose": model.IsClose, "HangBiaoShi": model.HangBiaoShi} {
		values[name] = strconv.FormatInt(value, 10)
	}
	for name, value := range map[string]legacy.Text{"domain": model.Domain, "realpath": model.RealPath, "filter": model.Filter, "title": model.Title,
		"siteimg": model.SiteImg, "sitebanner": model.SiteBanner, "email": model.Email, "tel": model.Tel, "copyright": model.Copyright, "remark": model.Remark,
		"infolock": model.InfoLock, "infoclose": model.InfoClose, "infodomainname": model.InfoDomainName} {
		var encoded strings.Builder
		for _, unit := range value {
			fmt.Fprintf(&encoded, "%04X", unit)
		}
		values[name] = encoded.String()
	}
	return values
}
