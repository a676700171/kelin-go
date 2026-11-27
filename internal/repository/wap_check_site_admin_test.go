package repository

import (
	"context"
	"crypto/sha256"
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

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

func TestWAPAdminDomainQueryKeepsAllColumnsDBNullAndNoRows(t *testing.T) {
	repo, mock := testRepo(t)
	columns := strings.Split(auth.WAPAdminDomainColumns, ",")
	mock.ExpectQuery(wapAdminDomainQuery).WithArgs(int64(1)).WillReturnRows(sqlmock.NewRows(columns))
	if model, err := repo.GetWAPAdminDomain(context.Background(), 1); model != nil || err != nil {
		t.Fatal("original no-row result differs", model, err)
	}
	row := sqlmock.NewRows(columns).AddRow(1, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	mock.ExpectQuery(wapAdminDomainQuery).WithArgs(int64(1)).WillReturnRows(row)
	model, err := repo.GetWAPAdminDomain(context.Background(), 1)
	if err != nil || model == nil || model.ID != 1 || model.Domain == nil || len(model.Domain) != 0 || model.InfoLock == nil || model.HangBiaoShi != 0 {
		t.Fatal("SQL DBNull/default constructor semantics differ", model, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPAdminDomainQueryCannotIgnoreUnrelatedNumericFailure(t *testing.T) {
	repo, mock := testRepo(t)
	columns := strings.Split(auth.WAPAdminDomainColumns, ",")
	rows := sqlmock.NewRows(columns).AddRow(1, "domain", "path", "bad", 0, "", "", "", "", "mail", "tel", "", 0, 0, 0, 0, 0, 0, "", "locked", "closed", "domain message")
	mock.ExpectQuery(wapAdminDomainQuery).WithArgs(int64(1)).WillReturnRows(rows)
	model, err := repo.GetWAPAdminDomain(context.Background(), 1)
	var column *auth.WAPAdminDomainColumnError
	if model != nil || !errors.As(err, &column) || column.Column != "length" || !errors.Is(err, legacy.ErrCLRFormat) {
		t.Fatal("truncated contact projection bypassed the original full mapper", model, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func wapAdminDomainValues(model *auth.WAPAdminDomainModel) map[string]string {
	if model == nil {
		return nil
	}
	result := map[string]string{}
	for name, value := range map[string]int64{"ID": model.ID, "length": model.Length, "isJump": model.IsJump, "siteid": model.SiteID,
		"sitespace": model.SiteSpace, "isUseDNS": model.IsUseDNS, "siteDates": model.SiteDates, "isCheck": model.IsCheck, "isclose": model.IsClose, "HangBiaoShi": model.HangBiaoShi} {
		result[name] = strconv.FormatInt(value, 10)
	}
	for name, value := range map[string]legacy.Text{"domain": model.Domain, "realpath": model.RealPath, "filter": model.Filter, "title": model.Title,
		"siteimg": model.SiteImg, "sitebanner": model.SiteBanner, "email": model.Email, "tel": model.Tel, "copyright": model.Copyright, "remark": model.Remark,
		"infolock": model.InfoLock, "infoclose": model.InfoClose, "infodomainname": model.InfoDomainName} {
		var encoded strings.Builder
		for _, unit := range value {
			fmt.Fprintf(&encoded, "%04X", unit)
		}
		result[name] = encoded.String()
	}
	return result
}

func TestMySQLWAPCheckSiteAdminAgainstOriginalSource(t *testing.T) {
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" {
		t.Skip("requires managed development MySQL and read-only source DomainName evidence")
	}
	source := os.Getenv("KELIN_WAP_CHECK_SITE_ADMIN_SOURCE")
	if source == "" {
		source = filepath.Join(filepath.Dir(filepath.Dir(path)), ".tools", "oracle-wap-check-site-admin", "original-source-output.json")
	}
	raw, err := os.ReadFile(source)
	if err != nil {
		t.Fatal("source DomainName evidence unavailable", err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "4642669EA789D64F82C429DC1F2E1E007176A8A362905B450BDE30D7E1B9D171" {
		t.Fatal("original read-only source administrator helper evidence changed")
	}
	var fixture struct {
		Source    bool
		SourceSHA string `json:"source_sha256"`
		Columns   []string
		Cases     []struct {
			Kind        *string
			Empty, Fail bool
			Result      struct {
				Text   *string
				Error  *string
				Events []struct {
					Kind, Field string
					Value       *string
				}
			}
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || !fixture.Source || fixture.SourceSHA != "5B7B8AEEC349654772314F9B2EDF1F80543587E60FACCB354335FA42A143EF35" || len(fixture.Cases) != 8 || strings.Join(fixture.Columns, ",") != auth.WAPAdminDomainColumns {
		t.Fatal("incomplete original read-only source helper evidence", err)
	}
	cfg, err := config.Load(path)
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("not the managed development MySQL", err)
	}
	db, err := database.Open(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	repo := Users{DB: db, Timeout: cfg.MySQL.QueryTimeout}
	decode := func(value *string) legacy.Text {
		if value == nil {
			return nil
		}
		bytes, err := hex.DecodeString(*value)
		if err != nil || len(bytes)%2 != 0 {
			t.Fatal("bad original UTF-16 evidence", err)
		}
		text := make(legacy.Text, len(bytes)/2)
		for i := range text {
			text[i] = uint16(bytes[2*i])<<8 | uint16(bytes[2*i+1])
		}
		return text
	}
	for i, c := range fixture.Cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			if c.Fail {
				t.Fatal("source mode must not fabricate database failures")
			}
			var actual *auth.WAPAdminDomainModel
			value, err := auth.GetWAPAdminSuperInfo(decode(c.Kind), func(id int64) (*auth.WAPAdminDomainModel, error) {
				model, err := repo.GetWAPAdminDomain(context.Background(), id)
				actual = model
				return model, err
			})
			if c.Result.Error == nil {
				if err != nil {
					t.Fatal(err)
				}
			} else if *c.Result.Error != "System.NullReferenceException" || !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatalf("source/MySQL failure differs: %v want %s", err, *c.Result.Error)
			}
			want := map[string]string{"ID": "0", "length": "0", "isJump": "0", "siteid": "0", "sitespace": "0", "isUseDNS": "0", "siteDates": "0", "isCheck": "0", "isclose": "0", "HangBiaoShi": "0"}
			for _, event := range c.Result.Events {
				if event.Kind == "set" && event.Value != nil {
					want[event.Field] = *event.Value
				}
			}
			if expected := decode(c.Result.Text); !reflect.DeepEqual(value, expected) {
				mapped := wapAdminDomainValues(actual)
				differences := []string{}
				for _, name := range append(append([]string{}, fixture.Columns...), "HangBiaoShi") {
					if mapped[name] != want[name] {
						differences = append(differences, name)
					}
				}
				t.Fatalf("actual MySQL original helper message differs: UTF-16 units actual=%d original=%d; full-model differing fields=%s", len(value), len(expected), strings.Join(differences, ","))
			}
			if c.Empty {
				if actual != nil {
					t.Fatal("MySQL contains a DomainName row absent from the original")
				}
				return
			}
			if len(want) != 23 || !reflect.DeepEqual(wapAdminDomainValues(actual), want) {
				t.Fatal("actual MySQL full 23-property DomainName model differs from original source mapper; no implicit data repair performed")
			}
		})
	}
	if !t.Failed() {
		t.Log("8 original helper kinds and complete 23-property source DomainName model verified against actual MySQL; no writes, original HTTP or account/charge permission claim")
	}
}
