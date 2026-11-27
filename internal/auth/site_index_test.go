package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

func TestOriginalSiteIndex(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_site_index.json")
	if err != nil {
		t.Fatal(err)
	}
	var evidence struct {
		AssemblySHA256 string `json:"assembly_sha256"`
		ClassSHA256    string `json:"class_sha256"`
		Cases          []struct {
			Input struct {
				Version, Start, Site legacy.Text
			}
			Postback      bool
			DomainError   bool `json:"domain_error"`
			ResponseNull  bool `json:"response_null"`
			BLLNull       bool `json:"bll_null"`
			Profile       int
			Failure       string
			Exception     *string
			Events        []string
			Writes        []legacy.Text
			Redirects     []legacy.Text
			MessagesNull  bool `json:"messages_null"`
			MessagesCount int  `json:"messages_count"`
			FromFetch     bool `json:"from_fetch"`
			FromInitial   bool `json:"from_initial"`
		}
	}
	if err = json.Unmarshal(raw, &evidence); err != nil || len(evidence.Cases) != 574 || evidence.AssemblySHA256 != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || evidence.ClassSHA256 != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" {
		t.Fatal("original entry evidence incomplete or assemblies changed", err)
	}
	probeError := errors.New("original probe exception")
	text := legacy.TextFromString
	for i, c := range evidence.Cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			events, writes, redirects := []string{}, []legacy.Text{}, []legacy.Text{}
			event := func(name string) error {
				events = append(events, name)
				if name == c.Failure {
					return probeError
				}
				return nil
			}
			initial := []int{0, 0}
			var fetched *[]int
			if c.Profile >= 0 {
				rows := []int{}
				if c.Profile > 0 {
					rows = append(rows, 0)
				}
				fetched = &rows
			}
			s := SiteIndexState[int]{Version: c.Input.Version, HTTPStart: c.Input.Start, SiteID: c.Input.Site, Messages: &initial}
			p := SiteIndexSteps[int]{
				IsPostBack: func() (bool, error) { return c.Postback, event("postback") },
				GetDomainName: func() error {
					if err := event("domain"); err != nil {
						return err
					}
					if c.DomainError {
						return probeError
					}
					return nil
				},
				ExceptionText: func(err error) (legacy.Text, error) {
					if err != probeError {
						t.Fatal("wrong domain exception")
					}
					value := append(text("probe\r\ndomain\nx"), 0xd800, 'y')
					return value, event("exception-text")
				},
				Response: func() (*SiteIndexResponse, error) {
					if err := event("response"); err != nil {
						return nil, err
					}
					if c.ResponseNull {
						return nil, nil
					}
					return &SiteIndexResponse{
						Write: func(value legacy.Text) error {
							if err := event("write"); err != nil {
								return err
							}
							writes = append(writes, value)
							return nil
						},
						End: func() error { return event("end") },
						Redirect: func(value legacy.Text) error {
							if err := event("redirect"); err != nil {
								return err
							}
							redirects = append(redirects, value)
							return nil
						},
					}, nil
				},
				Config: func(name legacy.Text) (legacy.Text, error) {
					return text("probe-instance"), event("config:" + name.String())
				},
				NewMessageBLL: func(instance legacy.Text) (*SiteIndexMessageBLL[int], error) {
					if err := event("new-bll:" + instance.String()); err != nil {
						return nil, err
					}
					if c.BLLNull {
						return nil, nil
					}
					return &SiteIndexMessageBLL[int]{List: func(q SiteIndexMessageQuery) (*[]int, error) {
						name := fmt.Sprintf("list:%d:%d:%s:%s:%s:%d:%d", q.Size, q.Page, q.Filter.String(), q.Fields.String(), q.Order.String(), q.Maximum, q.Mode)
						return fetched, event(name)
					}}, nil
				},
			}
			err := LoadSiteIndex(&s, p)
			var exception *string
			if err != nil {
				name := ""
				switch {
				case errors.Is(err, probeError):
					name = "LegacySiteIndexOracle+ProbeException"
				case errors.Is(err, legacy.ErrCLRNullString):
					name = "System.NullReferenceException"
				default:
					t.Fatal("unexpected entry error", err)
				}
				exception = &name
			}
			count := -1
			if s.Messages != nil {
				count = len(*s.Messages)
			}
			if !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(writes, c.Writes) || !reflect.DeepEqual(redirects, c.Redirects) || (s.Messages == nil) != c.MessagesNull || count != c.MessagesCount || (s.Messages == fetched) != c.FromFetch || (s.Messages == &initial) != c.FromInitial {
				t.Fatalf("entry differs: err=%v events=%v writes=%v redirects=%v count=%d; original err=%v events=%v writes=%v redirects=%v count=%d", err, events, writes, redirects, count, c.Exception, c.Events, c.Writes, c.Redirects, c.MessagesCount)
			}
		})
	}
}

func TestSiteIndexPendingDomainIsNotRendered(t *testing.T) {
	initial := []int{1}
	s := SiteIndexState[int]{Version: legacy.TextFromString("1"), Messages: &initial}
	p := SiteIndexSteps[int]{
		IsPostBack:    func() (bool, error) { return false, nil },
		GetDomainName: func() error { return siteIndexPending("real domain adapter") },
		Response: func() (*SiteIndexResponse, error) {
			t.Fatal("pending domain rendered as original exception")
			return nil, nil
		},
	}
	if err := LoadSiteIndex(&s, p); !errors.Is(err, ErrSiteIndexPending) || s.Messages != &initial {
		t.Fatal("pending entry did not stop with state unchanged", err)
	}
}
