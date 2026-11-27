package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

type adminTipOracleOperation struct {
	Name   string
	Values []legacy.Text
}

func adminTipCLRException(err error, injected error) *string {
	if err == nil {
		return nil
	}
	name := ""
	switch {
	case errors.Is(err, injected):
		name = "System.InvalidOperationException"
	case errors.Is(err, legacy.ErrCLRInt64ArgumentNull):
		name = "System.ArgumentNullException"
	case errors.Is(err, legacy.ErrCLRFormat):
		name = "System.FormatException"
	case errors.Is(err, legacy.ErrCLROverflow):
		name = "System.OverflowException"
	case errors.Is(err, ErrAdminLayoutTipIndex):
		name = "System.IndexOutOfRangeException"
	case errors.Is(err, ErrAdminLayoutTipColumn):
		name = "System.ArgumentException"
	default:
		name = "unmapped:" + err.Error()
	}
	return &name
}

func TestAdminLayoutTipOriginalPageLoad(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_admin_layout_tip.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "794724D994D46E288C92D7C9F8C5724D194C61F5ED3148BA4DC353B4BC80807D" {
		t.Fatal("original Admin layout tip fixture changed")
	}
	var fixture struct {
		WebsiteSHA256 string `json:"website_sha256"`
		ClassSHA256   string `json:"class_sha256"`
		Audit         []struct {
			Page, Hooks  string
			Instructions int
			OriginalIL   []string `json:"original_il"`
		}
		Pages []struct {
			Page  string
			Cases []struct {
				Input struct {
					Action, ClassID, Top, SiteID, Connection, Stored legacy.Text
					Dataset, Failure                                 string
					Affected                                         int64
				}
				Exception    *string
				Events       []string
				Operations   []adminTipOracleOperation
				ClassID, Top legacy.Text
			}
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.WebsiteSHA256 != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || fixture.ClassSHA256 != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || len(fixture.Pages) != 2 || len(fixture.Audit) != 2 {
		t.Fatal("incomplete original layout tip evidence")
	}
	for _, audit := range fixture.Audit {
		if audit.Instructions != len(audit.OriginalIL) || audit.Hooks != "Connection=2,Execute=1,Manager=1,Query=1,Request=3,Response=1,Site=4,URL=1,Write=1" {
			t.Fatal("original complete Page_Load boundary audit changed")
		}
	}
	for _, page := range fixture.Pages {
		if len(page.Cases) != 57 || page.Page != "AddTop" && page.Page != "AddDown" {
			t.Fatal("original layout case bound changed")
		}
		for n, c := range page.Cases {
			t.Run(fmt.Sprintf("%s/%d", page.Page, n), func(t *testing.T) {
				s := &AdminLayoutTipState{ClassID: legacy.Text{}, Top: legacy.Text{}}
				events := []string{}
				operations := []adminTipOracleOperation{}
				injected := errors.New("probe:" + c.Input.Failure)
				event := func(name string) error {
					events = append(events, name)
					if c.Input.Failure == name {
						return injected
					}
					return nil
				}
				op := func(name string, values ...legacy.Text) {
					operations = append(operations, adminTipOracleOperation{Name: name, Values: values})
				}
				var connection legacy.Text
				p := AdminLayoutTipSteps{
					GetRequestValue: func(name legacy.Text) (legacy.Text, error) {
						if err := event("read:" + name.String()); err != nil {
							return nil, err
						}
						op("request", name)
						switch name.String() {
						case "Action":
							return c.Input.Action, nil
						case "classid":
							return c.Input.ClassID, nil
						case "top":
							return c.Input.Top, nil
						default:
							t.Fatal("unobserved request name")
							return nil, nil
						}
					},
					URLtoWAP: func(value legacy.Text) (legacy.Text, error) {
						if err := event("url"); err != nil {
							return nil, err
						}
						op("url-input", value)
						result, err := AdminLayoutURLtoWAP(value)
						if err == nil {
							op("url-result", result)
						}
						return result, err
					},
					CheckManager: func(value legacy.Text) error {
						if err := event("manager"); err != nil {
							return err
						}
						op("manager", value)
						return nil
					},
					SiteID: func() (legacy.Text, error) {
						return c.Input.SiteID, event("siteid")
					},
					Connection: func() (legacy.Text, error) {
						if err := event("connection"); err != nil {
							return nil, err
						}
						connection = c.Input.Connection
						return connection, nil
					},
					ExecuteDataset: func(query legacy.Text) (*AdminLayoutTipDataset, error) {
						if err := event("query"); err != nil {
							return nil, err
						}
						op("query", connection, legacy.TextFromString("1"), query)
						if c.Input.Dataset == "null" {
							return nil, nil
						}
						data := &AdminLayoutTipDataset{}
						if c.Input.Dataset == "no-tables" {
							return data, nil
						}
						data.Tables = [][]map[string]*AdminLayoutTipCell{{}}
						if c.Input.Dataset == "empty" {
							return data, nil
						}
						column := "topdata"
						if c.Input.Dataset == "missing-column" {
							column = "other"
						}
						cell := &AdminLayoutTipCell{Text: c.Input.Stored, DBNull: c.Input.Dataset == "dbnull" || c.Input.Dataset == "null-cell"}
						data.Tables[0] = append(data.Tables[0], map[string]*AdminLayoutTipCell{column: cell})
						return data, nil
					},
					ExecuteNonQuery: func(query legacy.Text) (int64, error) {
						if err := event("execute"); err != nil {
							return 0, err
						}
						op("execute", connection, legacy.TextFromString("1"), query)
						return c.Input.Affected, nil
					},
					Response: func() error { return event("response") },
					Write: func(value legacy.Text) error {
						if err := event("write"); err != nil {
							return err
						}
						op("write", value)
						return nil
					},
				}
				err := LoadAdminLayoutTip(s, p, page.Page == "AddDown")
				if got := adminTipCLRException(err, injected); !reflect.DeepEqual(got, c.Exception) {
					t.Fatalf("exception=%v want=%v; err=%v", got, c.Exception, err)
				}
				if !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(operations, c.Operations) || !reflect.DeepEqual(s.ClassID, c.ClassID) || !reflect.DeepEqual(s.Top, c.Top) {
					t.Fatalf("state/trace mismatch\nevents=%v want=%v\nops=%v want=%v\nclassid=%v want=%v\ntop=%v want=%v", events, c.Events, operations, c.Operations, s.ClassID, c.ClassID, s.Top, c.Top)
				}
			})
		}
	}
}

func TestAdminLayoutTipDependenciesDoNotInventSuccess(t *testing.T) {
	state := &AdminLayoutTipState{}
	if err := LoadAdminLayoutTip(state, AdminLayoutTipSteps{}, false); !errors.Is(err, ErrAdminLayoutTipPending) {
		t.Fatalf("missing request dependency: %v", err)
	}
	p := AdminLayoutTipSteps{
		GetRequestValue: func(name legacy.Text) (legacy.Text, error) {
			if name.String() == "classid" {
				return legacy.TextFromString("0"), nil
			}
			return legacy.Text{}, nil
		},
		URLtoWAP:     AdminLayoutURLtoWAP,
		CheckManager: func(legacy.Text) error { return nil },
		SiteID:       func() (legacy.Text, error) { return legacy.TextFromString("1000"), nil },
	}
	if err := LoadAdminLayoutTip(state, p, false); !errors.Is(err, ErrAdminLayoutTipPending) {
		t.Fatalf("missing storage must remain pending: %v", err)
	}
	p.CheckManager = nil
	if err := LoadAdminLayoutTip(state, p, false); !errors.Is(err, ErrAdminLayoutTipPending) {
		t.Fatalf("missing permission must remain pending: %v", err)
	}
}
