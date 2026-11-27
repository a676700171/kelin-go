package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

type sitePreviewOracleInput struct {
	Name, Failure, Dataset, Missing, DBNull, Bad string
	Instance, Connection, Site                   legacy.Text
	BadValue                                     legacy.Text `json:"bad_value"`
	Rows                                         int
	BadRow                                       int   `json:"bad_row"`
	SiteNumber                                   int64 `json:"site_number"`
	IsSystem                                     int64 `json:"is_system"`
	NullModel                                    bool  `json:"null_model"`
	NullBLL                                      bool  `json:"null_bll"`
	Versions                                     []legacy.Text
	Domain, UserName                             legacy.Text
}

type sitePreviewOracleModel struct {
	ID, SiteID int64
	Style      legacy.Text
	StyleType  int64                   `json:"style_type"`
	StyleName  legacy.Text             `json:"style_name"`
	CreateUser int64                   `json:"create_user"`
	CreateTime legacy.CLRDateTimeValue `json:"create_time"`
	Rank       int64
	StyleColor legacy.Text `json:"style_color"`
	IsSystem   int64
}

func sitePreviewOracleModelValue(model *sitePreviewOracleModel) *WAP2StyleModel {
	if model == nil {
		return nil
	}
	return &WAP2StyleModel{ID: model.ID, SiteID: model.SiteID, Style: model.Style, StyleType: model.StyleType, StyleName: model.StyleName, CreateUser: model.CreateUser, CreateTime: model.CreateTime, Rank: model.Rank, StyleColor: model.StyleColor, IsSystem: model.IsSystem}
}

type sitePreviewOracleCase struct {
	Input      sitePreviewOracleInput
	Exception  *string
	Events     []string
	Operations []struct {
		Name   string
		Values []legacy.Text
	}
	Model    *sitePreviewOracleModel
	List     []*sitePreviewOracleModel
	Result   legacy.Text
	BLLSaved bool `json:"bll_saved"`
}

type sitePreviewOracle struct {
	Constructors, Loads, Dals, Domains []sitePreviewOracleCase
	Audit                              []json.RawMessage
}

func readSitePreviewOracle(t *testing.T) sitePreviewOracle {
	t.Helper()
	data, err := os.ReadFile("testdata/csharp_site_preview.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(data)) != "3CB138768078A39F84A4E0881358E4DDDE9A5DD397259EA99FE59CFF792C8A20" {
		t.Fatal("original SitePreview evidence missing or changed")
	}
	var oracle sitePreviewOracle
	if err := json.Unmarshal(data, &oracle); err != nil || len(oracle.Constructors) != 5 || len(oracle.Loads) != 20 || len(oracle.Dals) != 71 || len(oracle.Domains) != 12 || len(oracle.Audit) < 10 {
		t.Fatal("original SitePreview evidence shape differs", err, len(oracle.Dals))
	}
	return oracle
}

var sitePreviewProbeError = errors.New("site-preview-observer-failure")

func sitePreviewOracleException(err error) *string {
	if err == nil {
		return nil
	}
	name := "unmapped"
	switch {
	case errors.Is(err, sitePreviewProbeError):
		name = "System.InvalidOperationException"
	case errors.Is(err, legacy.ErrCLRNullString):
		name = "System.NullReferenceException"
	case errors.Is(err, legacy.ErrCLRInt64ArgumentNull):
		name = "System.ArgumentNullException"
	case errors.Is(err, legacy.ErrCLRFormat):
		name = "System.FormatException"
	case errors.Is(err, legacy.ErrCLROverflow):
		name = "System.OverflowException"
	case errors.Is(err, ErrSitePreviewStyleColumn):
		name = "System.ArgumentException"
	}
	return &name
}

func sitePreviewOracleDataset(input sitePreviewOracleInput) *SitePreviewStyleDataset {
	if input.Dataset == "null" {
		return nil
	}
	dataset := &SitePreviewStyleDataset{}
	if input.Dataset == "no-tables" {
		return dataset
	}
	dataset.Tables = [][]map[string]*SitePreviewStyleCell{{}}
	if input.Dataset == "empty" {
		return dataset
	}
	for n := 0; n < input.Rows; n++ {
		values := map[string]legacy.Text{
			"ID": legacy.TextFromString(strconv.Itoa(73 + n)), "siteid": legacy.TextFromString("1000"), "style": append(legacy.TextFromString("body{color:red;}\r\n<&"), 0xd800), "style_type": legacy.TextFromString("1"), "style_name": legacy.TextFromString("\u4e2d\u6587<&\""), "create_user": legacy.TextFromString("1000"), "create_time": legacy.TextFromString("2026/11/1 12:34:56"), "rank": legacy.TextFromString(strconv.Itoa(-7 + n)), "style_color": legacy.TextFromString("red,#fff"), "isSystem": legacy.TextFromString("0"),
		}
		row := map[string]*SitePreviewStyleCell{}
		for name, value := range values {
			if name == input.Missing {
				continue
			}
			cell := &SitePreviewStyleCell{Text: value, DBNull: name == input.DBNull}
			if name == input.Bad && (input.BadRow < 0 || input.BadRow == n) {
				cell.Text = input.BadValue
				cell.DBNull = input.BadValue == nil
			}
			row[name] = cell
		}
		dataset.Tables[0] = append(dataset.Tables[0], row)
	}
	return dataset
}

// The ISO value is an explicit original-parser vector in this fixture only;
// production DAL receives typed dates and uses their zh-CN general form.
func sitePreviewOracleParseDate(value legacy.Text) (legacy.CLRDateTimeValue, error) {
	if len(value) == 0 {
		return legacy.CLRDateTimeValue{}, legacy.ErrCLRFormat
	}
	date, err := legacy.ParseCLRVisitGeneralDateZhCN(value)
	if err == nil {
		return date, nil
	}
	if value.String() == "2026-11-01 12:34:56.789" {
		civil, parseErr := time.Parse("2006-01-02 15:04:05.999", value.String())
		if parseErr == nil {
			return legacy.CLRDateTimeValue{Ticks: (civil.Unix()+62135596800)*10000000 + int64(civil.Nanosecond()/100)}, nil
		}
	}
	return legacy.CLRDateTimeValue{}, legacy.ErrCLRFormat
}

func assertSitePreviewOracleList(t *testing.T, got []*WAP2StyleModel, want []*sitePreviewOracleModel) {
	t.Helper()
	var expected []*WAP2StyleModel
	if want != nil {
		expected = []*WAP2StyleModel{}
		for _, model := range want {
			expected = append(expected, sitePreviewOracleModelValue(model))
		}
	}
	if !reflect.DeepEqual(got, expected) {
		t.Fatal("all original model fields/list nil state differ", got, expected)
	}
}

func TestSitePreviewOriginalConstructor(t *testing.T) {
	for n, item := range readSitePreviewOracle(t).Constructors {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			state := &SitePreviewState[*string]{}
			events := []string{"init:list", "init:model", "init:result"}
			observe := func(name string) error {
				events = append(events, name)
				if item.Input.Failure == name {
					return sitePreviewProbeError
				}
				return nil
			}
			err := InitSitePreview(state, SitePreviewInitSteps[*string]{
				Config: func(name legacy.Text) (legacy.Text, error) {
					if state.StyleList == nil || len(state.StyleList) != 0 || state.Model == nil || state.CommandResult == nil {
						t.Fatal("derived field initializers did not precede config")
					}
					if name.String() != "InstanceName" {
						t.Fatal("config key differs")
					}
					return item.Input.Instance, observe("config:InstanceName")
				},
				NewStyleBLL: func(instance legacy.Text) (*string, error) {
					if !reflect.DeepEqual(instance, item.Input.Instance) {
						t.Fatal("constructor instance differs")
					}
					if err := observe("connection"); err != nil {
						return nil, err
					}
					value := item.Input.Connection.String()
					if err := observe("init:bll"); err != nil {
						return nil, err
					}
					return &value, nil
				},
				BaseConstructor: func() error {
					if state.StyleBLL == nil {
						t.Fatal("style BLL owner not saved before BasePage constructor")
					}
					return observe("base-ctor")
				},
			})
			if !reflect.DeepEqual(sitePreviewOracleException(err), item.Exception) || !reflect.DeepEqual(events, item.Events) || !reflect.DeepEqual(state.Model, sitePreviewOracleModelValue(item.Model)) || !reflect.DeepEqual(state.CommandResult, item.Result) || (state.StyleBLL != nil) != item.BLLSaved {
				t.Fatal("original constructor order/partial state differs", err, events, item.Events)
			}
			assertSitePreviewOracleList(t, state.StyleList, item.List)
		})
	}
}

func TestSitePreviewOriginalLoadAndFullDAL(t *testing.T) {
	oracle := readSitePreviewOracle(t)
	for _, group := range []struct {
		name  string
		cases []sitePreviewOracleCase
		load  bool
	}{{"load", oracle.Loads, true}, {"dal", oracle.Dals, false}} {
		for n, item := range group.cases {
			t.Run(group.name+"/"+strconv.Itoa(n), func(t *testing.T) {
				events := []string{}
				observe := func(name string) error {
					events = append(events, name)
					if name == item.Input.Failure {
						return sitePreviewProbeError
					}
					return nil
				}
				query := func(model *WAP2StyleModel) ([]*WAP2StyleModel, error) {
					sql, err := SitePreviewStyleSQL(model)
					if err != nil {
						return nil, err
					}
					if err := observe("query"); err != nil {
						return nil, err
					}
					if len(item.Operations) == 0 || item.Operations[len(item.Operations)-1].Name != "query" || !reflect.DeepEqual(sql, item.Operations[len(item.Operations)-1].Values[2]) {
						t.Fatal("original SQL projection/conditions/order differs", sql.String())
					}
					return MapSitePreviewStyleDataset(sitePreviewOracleDataset(item.Input), SitePreviewStyleMapSteps{ParseDate: sitePreviewOracleParseDate, Observe: observe})
				}
				var result []*WAP2StyleModel
				var err error
				if group.load {
					owner := "saved-style-provider"
					state := &SitePreviewState[*string]{Model: &WAP2StyleModel{}, StyleList: []*WAP2StyleModel{}, StyleBLL: &owner}
					if item.Input.NullModel {
						state.Model = nil
					}
					if item.Input.NullBLL {
						state.StyleBLL = nil
					}
					err = LoadSitePreview(state, SitePreviewLoadSteps[*string]{CheckManager: func(level legacy.Text) error {
						if level.String() != "01" {
							t.Fatal("original Manager01 level changed")
						}
						return observe("manager")
					}, SiteID: func() (legacy.Text, error) { return item.Input.Site, observe("siteid") }, GetStyleList: func(actual *string, model *WAP2StyleModel) ([]*WAP2StyleModel, error) {
						if actual == nil {
							return nil, legacy.ErrCLRNullString
						}
						if actual != &owner {
							t.Fatal("load changed constructor owner")
						}
						return query(model)
					}})
					result = state.StyleList
					if !reflect.DeepEqual(state.Model, sitePreviewOracleModelValue(item.Model)) {
						t.Fatal("original setter order/partial model differs")
					}
				} else {
					model := &WAP2StyleModel{SiteID: item.Input.SiteNumber, IsSystem: item.Input.IsSystem}
					if item.Input.NullModel {
						model = nil
					}
					result, err = query(model)
				}
				if !reflect.DeepEqual(sitePreviewOracleException(err), item.Exception) || !reflect.DeepEqual(events, item.Events) {
					t.Fatal("original exception/read order differs", err, events, item.Events, item.Exception)
				}
				assertSitePreviewOracleList(t, result, item.List)
			})
		}
	}
}

func TestSitePreviewOriginalMyDomain(t *testing.T) {
	for n, item := range readSitePreviewOracle(t).Domains {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			events := []string{}
			reads := 0
			observe := func(name string) error {
				events = append(events, name)
				if name == item.Input.Failure {
					return sitePreviewProbeError
				}
				return nil
			}
			result, err := SitePreviewMyDomain(SitePreviewDomainSteps{Version: func() (legacy.Text, error) {
				if err := observe("version"); err != nil {
					return nil, err
				}
				at := min(reads, len(item.Input.Versions)-1)
				reads++
				return item.Input.Versions[at], nil
			}, Domain: func() (legacy.Text, error) { return item.Input.Domain, observe("domain") }, UserName: func() (legacy.Text, error) { return item.Input.UserName, observe("username") }})
			if !reflect.DeepEqual(sitePreviewOracleException(err), item.Exception) || !reflect.DeepEqual(events, item.Events) || !reflect.DeepEqual(result, item.Result) {
				t.Fatal("original GetMyDomain order/result differs", err, events, result)
			}
		})
	}
}
