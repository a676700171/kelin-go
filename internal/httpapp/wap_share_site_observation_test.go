package httpapp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

type shareSiteObservationPanicError struct{ unwrap bool }

func (*shareSiteObservationPanicError) Error() string { panic("Error must not be read") }
func (e *shareSiteObservationPanicError) Unwrap() error {
	if e.unwrap {
		panic("observer unwrap")
	}
	return nil
}

type shareSiteObservationPanicHandler struct{ slog.Handler }

type shareSiteObservationCycleError struct{ calls int }

func (*shareSiteObservationCycleError) Error() string { panic("Error must not be read") }
func (e *shareSiteObservationCycleError) Unwrap() error {
	e.calls++
	return e
}

type shareSiteObservationSliceError []string

func (shareSiteObservationSliceError) Error() string { panic("Error must not be read") }

func (shareSiteObservationPanicHandler) Handle(context.Context, slog.Record) error {
	panic("observer logger")
}

type shareSiteObservationConnection struct{ err error }

func (c shareSiteObservationConnection) QueryWAPShareSiteReferrer(context.Context, int32, legacy.Text) (*auth.WAPCountDataset, error) {
	return nil, c.err
}

func shareSiteObservationLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	old, output := slog.Default(), new(bytes.Buffer)
	slog.SetDefault(slog.New(slog.NewTextHandler(output, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	return output
}

func TestWAPShareSiteObservationSafeFields(t *testing.T) {
	secret := "Cookie=private-cookie; SELECT private-sql; DSN=private-dsn"
	var typedNil *mysql.MySQLError
	for _, tc := range []struct {
		name          string
		err           error
		number, state string
	}{
		{"nil", nil, "", ""},
		{"standard", errors.New(secret), "", ""},
		{"wrapped", fmt.Errorf("%w", errors.New(secret)), "", ""},
		{"no-error-method", &shareSiteObservationPanicError{}, "", ""},
		{"mysql", &mysql.MySQLError{Number: 1054, SQLState: [5]byte{'4', '2', 'S', '2', '2'}, Message: secret}, "1054", "42S22"},
		{"wrapped-mysql", fmt.Errorf("%w", &mysql.MySQLError{Number: 1146, SQLState: [5]byte{'4', '2', 'S', '0', '2'}, Message: secret}), "1146", "42S02"},
		{"typed-nil-mysql", typedNil, "", ""},
		{"invalid-state", &mysql.MySQLError{Number: 1054, SQLState: [5]byte{'H', 'Y', '0', '\n', 'a'}, Message: secret}, "1054", ""},
		{"known-category", fmt.Errorf("%w", auth.ErrWAPShareSitePending), "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output := shareSiteObservationLog(t)
			observeWAPShareSiteError(t.Context(), "page", tc.err)
			got := output.String()
			if tc.err == nil {
				if got != "" {
					t.Fatal("nil error logged")
				}
				return
			}
			if strings.Count(got, "shareSite returned error") != 1 || !strings.Contains(got, "error_stage=page") || !strings.Contains(got, "error_types=") {
				t.Fatal("missing categorical observation", got)
			}
			for _, value := range []string{"private-cookie", "private-sql", "private-dsn", "Cookie=", "SELECT", "DSN="} {
				if strings.Contains(got, value) {
					t.Fatal("secret entered observation")
				}
			}
			if strings.Contains(got, "mysql_number=") != (tc.number != "") || tc.number != "" && !strings.Contains(got, "mysql_number="+tc.number) {
				t.Fatal("MySQL number changed", got)
			}
			if strings.Contains(got, "mysql_sqlstate=") != (tc.state != "") || tc.state != "" && !strings.Contains(got, "mysql_sqlstate="+tc.state) {
				t.Fatal("unsafe or missing SQLState", got)
			}
			if tc.name == "known-category" && !strings.Contains(got, "error_category=share-site") {
				t.Fatal(got)
			}
		})
	}
}

func TestWAPShareSiteObservationBoundedAndNonComparable(t *testing.T) {
	t.Run("cycle", func(t *testing.T) {
		output := shareSiteObservationLog(t)
		err := &shareSiteObservationCycleError{}
		observeWAPShareSiteError(t.Context(), "page", err)
		if err.calls != 8 || strings.Count(output.String(), "shareSite returned error") != 1 {
			t.Fatal("error traversal was not bounded", err.calls)
		}
	})
	t.Run("non-comparable", func(t *testing.T) {
		output := shareSiteObservationLog(t)
		observeWAPShareSiteError(t.Context(), "page", shareSiteObservationSliceError{"private-cookie"})
		got := output.String()
		if !strings.Contains(got, "shareSiteObservationSliceError") || strings.Contains(got, "error_category=") || strings.Contains(got, "private-cookie") {
			t.Fatal("non-comparable error observation changed", got)
		}
	})
}

func TestWAPShareSiteObservationStagesPreserveReturnAndPrefix(t *testing.T) {
	t.Run("constructor", func(t *testing.T) {
		output := shareSiteObservationLog(t)
		if err := (WAPHomepageRuntime{}).ServeWAPShareSite(nil); err != auth.ErrWAPShareSitePending || !strings.Contains(output.String(), "error_stage=constructor") {
			t.Fatal("constructor observation changed")
		}
	})
	for _, stage := range []string{"transport", "lifecycle", "page", "domain-query", "referrer-query", "render"} {
		t.Run(stage, func(t *testing.T) {
			output := shareSiteObservationLog(t)
			want := legacy.ErrCLRNullString
			f := LegacyFlow{Sessions: bookListLifecycleSession(t, nil)}
			h, w := bookAdminTransportHTTP()
			s := shareSiteHTTPState(t)
			hooks := &wapShareSiteHTTPHooks{
				Load: func(_ *auth.WAPShareSiteState, _ auth.WAPHomepageSteps, p auth.WAPShareSitePageSteps) error {
					if stage == "lifecycle" {
						return want
					}
					if _, err := p.Request(); err != nil {
						return err
					}
					if stage == "domain-query" {
						_, err := p.GetModelID(nil, 1)
						return err
					}
					if stage == "referrer-query" {
						_, err := p.ExecuteDataset(shareSiteObservationConnection{want}, 1, nil)
						return err
					}
					if stage == "render" {
						return nil
					}
					return want
				},
				Render: func(_ *auth.WAPShareSiteState, p render.WAPShareSiteRenderSteps) (bool, error) {
					write, err := p.Response()
					if err != nil {
						return false, err
					}
					if err := write(legacy.TextFromString("original-prefix")); err != nil {
						return false, err
					}
					return false, want
				},
			}
			if stage == "transport" {
				s = nil
			}
			got := f.loadShareSiteHTTPWithHooks(h, s, hooks)
			if got != want || !strings.Contains(output.String(), "error_stage="+stage) {
				t.Fatal("error identity or stage changed", output.String())
			}
			if stage == "render" && (h.committed || h.ended || w.Body.Len() != 0 || h.buffer.String() != "original-prefix") {
				t.Fatal("buffered response changed")
			}
			if stage == "transport" {
				if len(f.Sessions.entries) != 0 || w.Body.Len() != 0 || h.committed || h.ended {
					t.Fatal("failed transport acquired a session or wrote a response")
				}
			} else {
				bookListLifecycleLocked(t, f.Sessions, false)
			}
		})
	}
}

func TestWAPShareSiteObservationPanicsDoNotReplaceBusinessError(t *testing.T) {
	for _, source := range []string{"unwrap", "logger"} {
		for _, committed := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/committed=%t", source, committed), func(t *testing.T) {
				shareSiteObservationLog(t)
				var want error = &shareSiteObservationPanicError{unwrap: source == "unwrap"}
				if source == "logger" {
					slog.SetDefault(slog.New(shareSiteObservationPanicHandler{slog.NewTextHandler(io.Discard, nil)}))
				}
				f := LegacyFlow{Sessions: bookListLifecycleSession(t, nil)}
				h, w := bookAdminTransportHTTP()
				err := f.loadShareSiteHTTPWithHooks(h, shareSiteHTTPState(t), &wapShareSiteHTTPHooks{
					Load: func(*auth.WAPShareSiteState, auth.WAPHomepageSteps, auth.WAPShareSitePageSteps) error { return nil },
					Render: func(_ *auth.WAPShareSiteState, p render.WAPShareSiteRenderSteps) (bool, error) {
						write, err := p.Response()
						if err != nil {
							return false, err
						}
						if err := write(legacy.TextFromString("original-prefix")); err != nil {
							return false, err
						}
						if committed {
							if err := h.Flush(); err != nil {
								return false, err
							}
						}
						return false, want
					},
				})
				if err != want || h.committed != committed || h.ended {
					t.Fatal("observer replaced business result")
				}
				if committed {
					if w.Code != 200 || w.Body.String() != "original-prefix" {
						t.Fatal("committed response changed")
					}
				} else if w.Body.Len() != 0 || h.buffer.String() != "original-prefix" {
					t.Fatal("buffered response changed")
				}
				bookListLifecycleLocked(t, f.Sessions, false)
			})
		}
	}
}
