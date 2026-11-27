package auth

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func shareSiteState(t *testing.T) *WAPShareSiteState {
	t.Helper()
	s, err := NewWAPShareSiteState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved-instance"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.SiteID, s.UserID, s.SID = legacy.TextFromString("1000"), legacy.TextFromString("7"), legacy.TextFromString("old-sid")
	return s
}

func shareSitePage(t *testing.T, s *WAPShareSiteState, data *WAPCountDataset, failAt int) (WAPShareSitePageSteps, *[]string, error) {
	t.Helper()
	x := legacy.TextFromString
	events := []string{}
	failure := errors.New("share-site-boundary")
	record := func(name string) error {
		events = append(events, name)
		if len(events) == failAt {
			return failure
		}
		return nil
	}
	owner, conn := &struct{ label string }{"domain"}, &struct{ label string }{"wap-static"}
	model := &WAPAdminDomainModel{Domain: x("www.wap.site.test")}
	p := WAPShareSitePageSteps{
		Request: func() (*WAPLoadInputRequest, error) {
			return &WAPLoadInputRequest{ServerVariables: func() (*WAPLoadInputVariables, error) {
				return &WAPLoadInputVariables{Get: func(key legacy.Text) (legacy.Text, error) {
					if key.String() != "HTTP_HOST" {
						t.Fatal(key)
					}
					return x("raw-host.test:81"), record("host")
				}}, record("variables")
			}}, record("request")
		},
		NewBLL: func(instance legacy.Text) (any, error) {
			if instance.String() != "saved-instance" || s.HTTPStart.String() != "http://raw-host.test:81/" {
				t.Fatal(instance, s.HTTPStart)
			}
			return owner, record("new-domain")
		},
		GetModelID: func(got any, id int64) (any, error) {
			if got != owner || id != 1 {
				t.Fatal(got, id)
			}
			return model, record("get-model")
		},
		Connection: func() (any, error) {
			if s.Domain != model {
				t.Fatal("dvo store after connection")
			}
			return conn, record("connection")
		},
		ExecuteDataset: func(got any, command int32, query legacy.Text) (any, error) {
			if got != conn || command != 1 || query.String() != "select userid  from wap_friends where siteid=1000 and  friendtype=5  and  frienduserid =7" {
				t.Fatal(got, command, query)
			}
			return data, record("dataset")
		},
		QueryURL:  func() (legacy.Text, error) { return x("bbs/shareSite.aspx?x=<raw>&siteid=1000"), record("query-url") },
		URLEncode: func(v legacy.Text) (legacy.Text, error) { return x(legacy.URLEncode(v)), record("url-encode") },
	}
	d := WAPShareSiteDatasetSteps(legacy.FormatCLRMembershipInt64ZhCN)
	p.Dataset = d
	p.Dataset.Tables = func(v any) (any, error) {
		if err := record("tables"); err != nil {
			return nil, err
		}
		return d.Tables(v)
	}
	p.Dataset.Table = func(v any, i int32) (any, error) {
		if err := record("table"); err != nil {
			return nil, err
		}
		return d.Table(v, i)
	}
	p.Dataset.Rows = func(v any) (any, error) {
		if err := record("rows"); err != nil {
			return nil, err
		}
		return d.Rows(v)
	}
	p.Dataset.Count = func(v any) (int32, error) {
		if err := record("count"); err != nil {
			return 0, err
		}
		return d.Count(v)
	}
	p.Dataset.Row = func(v any, i int32) (any, error) {
		if err := record("row"); err != nil {
			return nil, err
		}
		return d.Row(v, i)
	}
	p.Dataset.Cell = func(v any, k legacy.Text) (any, error) {
		if err := record("cell"); err != nil {
			return nil, err
		}
		return d.Cell(v, k)
	}
	p.Dataset.ToString = func(v any) (legacy.Text, error) {
		if err := record("string"); err != nil {
			return nil, err
		}
		return d.ToString(v)
	}
	return p, &events, failure
}

func TestWAPShareSiteConstructorOrderAndFailurePrefixes(t *testing.T) {
	want := []string{"config", "a", "INFO", "ERROR", "backurl", "whoTelMe", "new-model", "dvo", "base"}
	for failAt := 0; failAt <= len(want); failAt++ {
		t.Run(fmt.Sprint(failAt), func(t *testing.T) {
			events := []string{}
			marker := errors.New("ctor")
			record := func(name string) error {
				events = append(events, name)
				if len(events) == failAt {
					return marker
				}
				return nil
			}
			model := &WAPAdminDomainModel{}
			s, err := newWAPShareSiteState(&wapShareSiteConstructorHooks{
				Config: func(key legacy.Text) (legacy.Text, error) {
					if key.String() != "InstanceName" {
						t.Fatal(key)
					}
					return nil, record("config")
				},
				Store: func(s *WAPShareSiteState, name string, value any) error {
					if s.WAPLoadBodyState != nil {
						t.Fatal("base ran before initializer")
					}
					return record(name)
				},
				NewDomainModel: func() (any, error) { return model, record("new-model") },
				Base: func(s *WAPShareSiteState) (*WAPLoadBodyState, error) {
					if s.Domain != model {
						t.Fatal("lost model")
					}
					return newWAPBaseState(), record("base")
				},
			})
			if failAt == 0 {
				if err != nil || s.WAPLoadBodyState == nil || s.INFO == nil || s.WhoTelMe == nil {
					t.Fatal(s, err)
				}
			} else if !errors.Is(err, marker) {
				t.Fatal(err)
			}
			n := len(want)
			if failAt > 0 {
				n = failAt
			}
			if !slices.Equal(events, want[:n]) {
				t.Fatal(events, want[:n])
			}
		})
	}
	if _, err := NewWAPShareSiteState(nil); !errors.Is(err, ErrWAPShareSitePending) {
		t.Fatal(err)
	}
}

func TestWAPShareSiteConstructorFailedFactoryDoesNotStore(t *testing.T) {
	marker := errors.New("factory failed after producing a value")
	s, err := newWAPShareSiteState(&wapShareSiteConstructorHooks{
		Config: func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("not stored"), marker },
	})
	if !errors.Is(err, marker) || s.InstanceName != nil || s.Domain != nil {
		t.Fatal("failed GetAppString stored a field", s, err)
	}
	s, err = newWAPShareSiteState(&wapShareSiteConstructorHooks{
		Config:         func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil },
		NewDomainModel: func() (any, error) { return &WAPAdminDomainModel{}, marker },
	})
	if !errors.Is(err, marker) || s.InstanceName.String() != "saved" || s.Domain != nil || s.WAPLoadBodyState != nil {
		t.Fatal("failed newobj reached dvo/base store", s, err)
	}
}

func TestWAPShareSitePageReadOrderAndFailurePrefixes(t *testing.T) {
	data := NewWAPCountDataset([]*WAPCountRow{{Cells: map[string]any{"userid": &WAPCountInt64{Value: 9223372036854775807}}}})
	want := []string{"request", "variables", "host", "new-domain", "get-model", "connection", "dataset", "tables", "table", "rows", "count", "tables", "table", "rows", "row", "cell", "string", "query-url", "url-encode", "tables", "table", "rows", "row", "cell", "string"}
	for failAt := 0; failAt <= len(want); failAt++ {
		t.Run(fmt.Sprint(failAt), func(t *testing.T) {
			s := shareSiteState(t)
			s.WhoTelMe = legacy.TextFromString("retained")
			p, events, marker := shareSitePage(t, s, data, failAt)
			err := LoadWAPShareSitePage(s, p)
			n := len(want)
			if failAt > 0 {
				n = failAt
				if !errors.Is(err, marker) || s.WhoTelMe.String() != "retained" {
					t.Fatal(err, s.WhoTelMe)
				}
			} else {
				wantLink := "<a href=\"http://raw-host.test:81/bbs/userinfo.aspx?siteid=1000&amp;touserid=9223372036854775807&amp;backurl=bbs%2fshareSite.aspx%3fx%3d%3craw%3e%26siteid%3d1000&amp;sid=old-sid\">9223372036854775807</a>"
				if err != nil || s.WhoTelMe.String() != wantLink {
					t.Fatal(err, s.WhoTelMe.String())
				}
			}
			if !slices.Equal(*events, want[:n]) {
				t.Fatal(*events, want[:n])
			}
			if s.INFO.String() != "" || s.ERROR.String() != "" {
				t.Fatal("invented page catch", s.INFO, s.ERROR)
			}
		})
	}
}

func TestWAPShareSitePageRepeatedCellsAndOperandSnapshots(t *testing.T) {
	s := shareSiteState(t)
	row := &WAPCountRow{Cells: map[string]any{"userid": &WAPCountString{Value: legacy.TextFromString("first<&")}}}
	p, _, _ := shareSitePage(t, s, NewWAPCountDataset([]*WAPCountRow{row}), 0)
	p.QueryURL = func() (legacy.Text, error) {
		s.HTTPStart, s.SiteID, s.SID = legacy.TextFromString("changed/"), legacy.TextFromString("99"), legacy.TextFromString("new-sid")
		row.Cells["userid"] = &WAPCountString{Value: legacy.TextFromString("second<&")}
		return legacy.TextFromString("q=<&"), nil
	}
	if err := LoadWAPShareSitePage(s, p); err != nil {
		t.Fatal(err)
	}
	want := "<a href=\"http://raw-host.test:81/bbs/userinfo.aspx?siteid=1000&amp;touserid=first<&&amp;backurl=q%3d%3c%26&amp;sid=new-sid\">second<&</a>"
	if s.WhoTelMe.String() != want {
		t.Fatal(s.WhoTelMe.String())
	}
}

func TestWAPShareSiteDatasetNullEmptyAndTypedCells(t *testing.T) {
	for _, tc := range []struct {
		name      string
		data      *WAPCountDataset
		want      string
		errorType any
	}{
		{"null", nil, "\u65e0", nil},
		{"empty", NewWAPCountDataset(nil), "\u65e0", nil},
		{"no-table", &WAPCountDataset{Tables: &WAPCountTables{}}, "", &WAPCountDataIndexError{}},
		{"null-tables", &WAPCountDataset{}, "", legacy.ErrCLRNullString},
		{"missing-cell", NewWAPCountDataset([]*WAPCountRow{{Cells: map[string]any{}}}), "", &WAPCountDataColumnError{}},
		{"dbnull", NewWAPCountDataset([]*WAPCountRow{{Cells: map[string]any{"userid": &WAPCountDBNull{}}}}), "dbnull", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := shareSiteState(t)
			p, _, _ := shareSitePage(t, s, tc.data, 0)
			err := LoadWAPShareSitePage(s, p)
			if tc.errorType != nil {
				if err == nil || reflect.TypeOf(err) != reflect.TypeOf(tc.errorType) {
					t.Fatal(err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc.want == "dbnull" {
				if !slices.Contains([]string{s.WhoTelMe.String()}, "<a href=\"http://raw-host.test:81/bbs/userinfo.aspx?siteid=1000&amp;touserid=&amp;backurl=bbs%2fshareSite.aspx%3fx%3d%3craw%3e%26siteid%3d1000&amp;sid=old-sid\"></a>") {
					t.Fatal(s.WhoTelMe)
				}
			} else if s.WhoTelMe.String() != tc.want {
				t.Fatal(s.WhoTelMe)
			}
		})
	}
	p := WAPShareSiteDatasetSteps(legacy.FormatCLRMembershipInt64ZhCN)
	if _, err := p.Cell(&WAPCountRow{}, legacy.TextFromString("other")); !errors.Is(err, ErrWAPShareSitePending) {
		t.Fatal(err)
	}
}
