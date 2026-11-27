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

type basePageOracleOperation struct {
	Name   string
	Values []legacy.Text
}

type basePageInputVector struct {
	Input struct {
		Name, Form, Query, Level legacy.Text
		HTTPStart                legacy.Text `json:"http_start"`
		Failure                  string
		KLIn                     string `json:"kl_in"`
		Returns                  bool
		NullRequestAt            int `json:"null_request_at"`
		NullCollectionAt         int `json:"null_collection_at"`
		NullSessionAt            int `json:"null_session_at"`
		NullResponseAt           int `json:"null_response_at"`
		Boxes                    []*struct {
			Kind string
			Text legacy.Text
		}
	}
	Result     legacy.Text
	Exception  *string
	Events     []string
	Operations []basePageOracleOperation
}

func TestBasePageInputOriginalCompleteLeaves(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_base_page_input.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "B41B766DC5E9A9CC120B01BD8662752EEC68E8EFFC577B9804EB6C206D726B96" {
		t.Fatal("original BasePage input evidence changed")
	}
	var fixture struct {
		WebsiteSHA256 string `json:"website_sha256"`
		ClassSHA256   string `json:"class_sha256"`
		Culture       string
		CurrentKLIn   string `json:"current_kl_in"`
		RedirectEnd   bool   `json:"redirect_default_end_response_verified"`
		Audit         []struct {
			Method, Hooks string
			Instructions  int
			OriginalIL    []string `json:"original_il"`
		}
		Request, Manager []basePageInputVector
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.WebsiteSHA256 != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || fixture.ClassSHA256 != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.Culture != "zh-CN" || !fixture.RedirectEnd || len(fixture.Request) != 124 || len(fixture.Manager) != 118 || len(fixture.Audit) != 3 {
		t.Fatal("incomplete original BasePage input evidence")
	}
	if fixture.CurrentKLIn != "select|unicode|ascii|exec|insert|delete|master|truncate|declare|drop|create|eval|xp_|sp_|command|update" {
		t.Fatal("original selected KL_In config changed")
	}
	for _, audit := range fixture.Audit {
		if audit.Instructions != len(audit.OriginalIL) {
			t.Fatal("incomplete original leaf IL")
		}
	}
	for _, group := range []struct {
		name  string
		cases []basePageInputVector
	}{{"request", fixture.Request}, {"manager", fixture.Manager}} {
		for n, c := range group.cases {
			t.Run(group.name+"/"+fmt.Sprint(n), func(t *testing.T) {
				counts := map[string]int{}
				events := []string{}
				operations := []basePageOracleOperation{}
				injected, ended := errors.New("injected"), errors.New("controlled response ended")
				event := func(name string) (int, error) {
					counts[name]++
					events = append(events, name)
					if c.Input.Failure == name || c.Input.Failure == fmt.Sprintf("%s:%d", name, counts[name]) {
						return counts[name], injected
					}
					return counts[name], nil
				}
				op := func(name string, values ...legacy.Text) {
					operations = append(operations, basePageOracleOperation{Name: name, Values: values})
				}
				response := func() (*BasePageInputResponse, error) {
					n, err := event("response")
					if err != nil {
						return nil, err
					}
					if n == c.Input.NullResponseAt {
						return nil, nil
					}
					return &BasePageInputResponse{
						Write: func(value legacy.Text) error {
							if _, err := event("write"); err != nil {
								return err
							}
							op("write", value)
							return nil
						},
						End: func() error {
							if _, err := event("end"); err != nil {
								return err
							}
							if !c.Input.Returns {
								return ended
							}
							return nil
						},
						Redirect: func(value legacy.Text) error {
							if _, err := event("redirect"); err != nil {
								return err
							}
							op("redirect", value)
							if !c.Input.Returns {
								return ended
							}
							return nil
						},
					}, nil
				}
				var result legacy.Text
				var err error
				if group.name == "request" {
					collections := 0
					collection := func(form bool) (*WAPValueCollection, error) {
						name := "query"
						value := c.Input.Query
						if form {
							name, value = "form", c.Input.Form
						}
						if _, err := event(name); err != nil {
							return nil, err
						}
						collections++
						if collections == c.Input.NullCollectionAt {
							return nil, nil
						}
						return &WAPValueCollection{Get: func(key legacy.Text) (legacy.Text, error) {
							if _, err := event("get"); err != nil {
								return nil, err
							}
							op("get", key, value)
							return value, nil
						}}, nil
					}
					p := BasePageInputSteps{
						Request: func() (*WAPValueRequest, error) {
							n, err := event("request")
							if err != nil {
								return nil, err
							}
							if n == c.Input.NullRequestAt {
								return nil, nil
							}
							return &WAPValueRequest{Form: func() (*WAPValueCollection, error) { return collection(true) }, Query: func() (*WAPValueCollection, error) { return collection(false) }}, nil
						},
						Lower: func(value legacy.Text) (legacy.Text, error) {
							if _, err := event("lower"); err != nil {
								return nil, err
							}
							result, err := legacy.CLRLowerZhCN(value)
							if err == nil {
								op("lower", value, result)
							}
							return result, err
						},
						Numeric: func(value legacy.Text) (bool, error) {
							if _, err := event("numeric"); err != nil {
								return false, err
							}
							result, err := legacy.CLRIsNumericZhCN(value)
							text := "False"
							if result {
								text = "True"
							}
							op("numeric", value, legacy.TextFromString(text))
							return result, err
						},
						ToHtm: func(value legacy.Text) (legacy.Text, error) {
							if _, err := event("tohtm"); err != nil {
								return nil, err
							}
							op("tohtm-input", value)
							result, err := (legacy.InputFilter{KLIn: c.Input.KLIn}).Admin(value)
							if err == nil {
								op("tohtm-result", result)
							}
							return result, err
						},
						Response: response,
					}
					result, err = ReadBasePageRequestValue(c.Input.Name, p)
				} else {
					p := BasePageManagerSteps{
						Session: func() (*BasePageInputSession, error) {
							n, err := event("session")
							if err != nil {
								return nil, err
							}
							if n == c.Input.NullSessionAt {
								return nil, nil
							}
							return &BasePageInputSession{Get: func(key legacy.Text) (*BasePageSessionBox, error) {
								n, err := event("session-get")
								if err != nil {
									return nil, err
								}
								op("session-key", key)
								box := c.Input.Boxes[min(n-1, len(c.Input.Boxes)-1)]
								if box == nil || box.Kind == "text" && box.Text == nil {
									return nil, nil
								}
								return &BasePageSessionBox{ToString: func() (legacy.Text, error) {
									if _, err := event("tostring"); err != nil {
										return nil, err
									}
									value := box.Text
									if box.Kind == "dbnull" {
										value = legacy.Text{}
									} else if box.Kind == "nulltext" {
										value = nil
									}
									op("session-text", value)
									return value, nil
								}}, nil
							}}, nil
						},
						HTTPStart: func() (legacy.Text, error) {
							_, err := event("http-start")
							return c.Input.HTTPStart, err
						},
						Response: response,
					}
					err = CheckBasePageManagerLvl(c.Input.Level, p)
				}
				var exception *string
				if err != nil {
					name := "unmapped:" + err.Error()
					if errors.Is(err, injected) {
						name = "System.InvalidOperationException"
					} else if errors.Is(err, ended) {
						name = "controlled-response-ended"
					} else if errors.Is(err, legacy.ErrCLRNullString) {
						name = "System.NullReferenceException"
					}
					exception = &name
				}
				if !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(result, c.Result) || !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(operations, c.Operations) {
					t.Fatalf("err=%v\nexception=%v want=%v\nresult=%v want=%v\nevents=%v want=%v\nops=%v want=%v", err, exception, c.Exception, result, c.Result, events, c.Events, operations, c.Operations)
				}
			})
		}
	}
}

func TestBasePageInputMissingLifecycleDependenciesRemainPending(t *testing.T) {
	if _, err := ReadBasePageRequestValue(legacy.TextFromString("top"), BasePageInputSteps{}); !errors.Is(err, ErrBasePageInputPending) {
		t.Fatal("missing Request fabricated input", err)
	}
	if err := CheckBasePageManagerLvl(legacy.TextFromString("01"), BasePageManagerSteps{}); !errors.Is(err, ErrBasePageInputPending) {
		t.Fatal("missing Session fabricated permission", err)
	}
	p := BasePageManagerSteps{Session: func() (*BasePageInputSession, error) {
		return &BasePageInputSession{Get: func(legacy.Text) (*BasePageSessionBox, error) { return nil, nil }}, nil
	}}
	if err := CheckBasePageManagerLvl(legacy.TextFromString("01"), p); !errors.Is(err, ErrBasePageInputPending) {
		t.Fatal("missing Redirect fabricated authorization", err)
	}
}
