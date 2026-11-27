package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

func TestMySQLWAPHomepageTemplateAgainstOriginalSource(t *testing.T) {
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" {
		t.Skip("requires managed development MySQL and original source web evidence")
	}
	root := filepath.Dir(filepath.Dir(path))
	raw, err := os.ReadFile(filepath.Join(root, ".tools", "oracle-wap-index-web-source", "original-source-output.json"))
	if err != nil {
		t.Fatal("source web evidence unavailable", err)
	}
	hash := sha256.Sum256(raw)
	if !strings.EqualFold(hex.EncodeToString(hash[:]), "F22C07180BF805910894ADA49599F7E2782853A3776C5D39296B077B319CACA6") {
		t.Fatal("source web output evidence changed")
	}
	var evidence struct {
		WebsiteSHA256 string `json:"website_sha256"`
		SourceSHA256  string `json:"source_model_sha256"`
		Cases         []struct {
			Site, Column int64
			Version, CSS string
			Result       legacy.Text
			Exception    *string
			Events       []string
			Operations   []struct {
				Kind                  string
				Source, Value, Result legacy.Text
				Index                 int
			}
		}
	}
	if err = json.Unmarshal(raw, &evidence); err != nil || len(evidence.Cases) != 28 || evidence.WebsiteSHA256 != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || evidence.SourceSHA256 != "1C25B0C8E77EE14DEE7880808C382758C686916A49B379EA85CB587EDEB1A746" {
		t.Fatal("source web evidence incomplete", err)
	}
	cfg, err := config.Load(path)
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("not the managed development MySQL")
	}
	resource := cfg.Legacy.CultureResource
	if resource == "" {
		t.Fatal("actual CLR culture resource is required for the combined data/render replay")
	}
	if !filepath.IsAbs(resource) {
		resource = filepath.Join(filepath.Dir(path), resource)
	}
	engine, err := clrculture.LoadFile(resource)
	if err != nil {
		t.Fatal(err)
	}
	culture := auth.NewWAPCultureSteps(engine)
	db, err := database.Open(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	repo := Users{DB: db, Timeout: cfg.MySQL.QueryTimeout}
	runtime := NewWAPBLLRuntime(repo, func() time.Time { t.Fatal("template BLL read GETDATE"); return time.Time{} })
	settings, err := legacy.NewAppSettings(cfg.Legacy.AppSettings)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range evidence.Cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			text := legacy.TextFromString
			s := &auth.WAPLoadBodyState{SIDReadState: &auth.SIDReadState{Ver: text(c.Version), SiteID: text(strconv.FormatInt(c.Site, 10)), CS: text(c.CSS)}, ClassID: text(strconv.FormatInt(c.Column, 10)), Class: &auth.WAPClassModel{ClassID: c.Column, ParentID: 0, TypePath: text("null/index.aspx")}, Children: &auth.WAPClassList{}}
			events, operation := []string{}, 0
			event := func(value string) { events = append(events, value) }
			web := auth.WAPLiveIndexWebSteps{OpenWeb: func() (legacy.Text, error) { return text("1"), nil }, Template: auth.WAPWebTemplateSteps{
				Config: func(name legacy.Text) (legacy.Text, error) {
					event("config:" + name.String())
					return text("probe-instance"), nil
				},
				Factory: func(instance legacy.Text) error { event("factory:" + instance.String()); return nil },
				IndexOf: func(source, value legacy.Text) (int, error) {
					event("index")
					if operation >= len(c.Operations) {
						t.Fatal("uncaptured culture operation")
					}
					o := c.Operations[operation]
					operation++
					if o.Kind != "index" || !reflect.DeepEqual(o.Source, source) || !reflect.DeepEqual(o.Value, value) {
						t.Fatal("IndexOf inputs differ from original source output")
					}
					actual, err := culture.IndexOf(source, value)
					if err != nil || actual != o.Index {
						t.Fatal("actual Go IndexOf differs from original template output", err, actual, o.Index)
					}
					return actual, err
				},
			}, Query: func() (legacy.Text, error) { event("query"); return text("wapindex.aspx?siteid=1000&classid=7"), nil }, Charge: func(key, query, back legacy.Text) error {
				event("charge:" + key.String() + ":" + query.String() + ":" + back.String())
				return nil
			}}
			bound := repo.BindWAPHomepageData(context.Background(), auth.WAPLiveIndexSteps{}, web)
			p := *bound.WebTemplate
			p.Template = runtime.BindTemplate(context.Background(), p.Template)
			p.Template.Config = func(name legacy.Text) (legacy.Text, error) {
				event("config:" + name.String())
				return settings.GetAppString(name)
			}
			newBLL, css, lower := p.Template.NewBLL, p.Template.CSS, p.Lower
			p.Template.NewBLL = func(instance legacy.Text) (auth.WAPWebTemplateBLL, error) {
				// The historical source oracle used a synthetic connection name;
				// keep its event marker, but resolve the real configured instance.
				event("factory:probe-instance")
				b, err := newBLL(instance)
				if err != nil {
					return nil, err
				}
				return observedTemplateBLL{BLL: b, Event: event}, nil
			}
			p.Template.CSS = func(site, style legacy.Text) (legacy.Text, error) {
				event("css:" + site.String() + ":" + style.String())
				return css(site, style)
			}
			p.Lower = func(source legacy.Text) (legacy.Text, error) {
				event("lower")
				if operation >= len(c.Operations) {
					t.Fatal("uncaptured lower operation")
				}
				o := c.Operations[operation]
				operation++
				result, err := lower(source)
				if err != nil || o.Kind != "lower" || !reflect.DeepEqual(o.Source, source) || !reflect.DeepEqual(result, o.Result) {
					t.Fatal("actual Go casing differs from original", err)
				}
				return result, nil
			}
			got, err := auth.ShowWAPLiveWEBIndex(s, p)
			if err != nil || c.Exception != nil || !reflect.DeepEqual(got, c.Result) || !reflect.DeepEqual(events, c.Events) || operation != len(c.Operations) {
				t.Fatal("bound MySQL web output/sequence differs", err, events, c.Events)
			}
		})
	}
	var templates, styles int
	if err := db.QueryRow("SELECT COUNT(*) FROM wap3_htmlContent").Scan(&templates); err != nil || templates != 5 {
		t.Fatal("template rows changed")
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM wap3_style").Scan(&styles); err != nil || styles != 2 {
		t.Fatal("style rows changed")
	}
	t.Log("28 source-row homepage template outputs match actual configured template BLL, MySQL and pure-Go CLR IndexOf; query/charge and event observers remain controlled; no HTTP/ToWML proof or writes.")
}

type observedTemplateBLL struct {
	BLL   auth.WAPWebTemplateBLL
	Event func(string)
}

func (b observedTemplateBLL) GetModel(site, column int64) (*auth.WAPWebTemplateModel, error) {
	b.Event("lookup:" + strconv.FormatInt(site, 10) + ":" + strconv.FormatInt(column, 10))
	return b.BLL.GetModel(site, column)
}
