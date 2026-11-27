package httpapp

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func albumHelperPageOwner(events *[]string, failure error) *auth.WAPAlbumUploadReferencePageStatics {
	return auth.NewWAPAlbumUploadReferencePageStatics(auth.WAPAlbumUploadReferencePageSteps{Config: func(key legacy.Text) (legacy.Text, error) {
		*events = append(*events, key.String())
		return legacy.TextFromString("page:" + key.String()), failure
	}})
}

func TestWAPAlbumUploadHelperPageHTTPSelection(t *testing.T) {
	for _, method := range []string{"dispatch", "direct-load"} {
		for _, failed := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%t", method, failed), func(t *testing.T) {
				generated, resolves := 0, 0
				f := albumUploadHTTPRuntime(t, true, &generated, &resolves)
				old := &WAPPageStatics{CloseTip: legacy.TextFromString("old")}
				events, loads := []string{}, 0
				var failure error
				if failed {
					failure = legacy.ErrAppSettingsPending
				}
				owner := albumHelperPageOwner(&events, failure)
				f.WAPStatics, f.WAPAlbumUploadPageReference = old, owner
				selected, err := f.albumUploadReferenceFlow()
				if err != nil || len(events) != 0 || selected.WAPStatics != owner.Common() || f.WAPStatics != old {
					t.Fatal("selector eagerly initialized or changed original flow", err)
				}
				stop := errors.New("stop at controlled Load hook")
				var first *auth.WAPPageInitializationError
				for request := 0; request < 2; request++ {
					root := albumUploadSpoolDirectory(t)
					h, _ := albumUploadHTTPTransport(t, strings.NewReader(albumUploadSpoolBody("abc")), albumUploadSpoolOptions(root))
					t.Cleanup(func() {
						if err := h.CloseAlbumUpload(); err != nil {
							t.Error(err)
						}
					})
					// This new request owns its own spool, including on early init failure.
					files, err := h.albumUploadFiles()
					if err != nil || len(files) != 1 || files[0].closed {
						t.Fatal("new owned spool unavailable", err)
					}
					s := auth.NewWAPAlbumUploadState(legacy.TextFromString("saved"), nil)
					s.PageStatics = old
					hooks := &wapAlbumUploadHTTPHooks{
						Load: func(cur *auth.WAPAlbumUploadState, base auth.WAPHomepageSteps, p auth.WAPAlbumUploadPageSteps) error {
							loads++
							if failed || cur.PageStatics != owner.Common() || len(events) != 21 || resolves != 0 {
								t.Fatal("field consumer before correct PageWap initializer")
							}
							want := "page:KL_CloseWeb_Tip"
							if request == 1 {
								want = "updated shared close tip"
							}
							if got, err := base.Bootstrap.CloseTip(); err != nil || got.String() != want {
								t.Fatal("CloseTip closure captured old/static snapshot", got, err)
							}
							prior := owner.Common().CloseTip
							owner.Common().CloseTip = legacy.TextFromString("same closure updated value")
							if got, err := base.Bootstrap.CloseTip(); err != nil || got.String() != "same closure updated value" {
								t.Fatal("same CloseTip closure copied field value", got, err)
							}
							owner.Common().CloseTip = prior
							if got, err := p.DangerousExtension(nil); !got || err != nil {
								t.Fatal("Dangerous did not reuse same PageWap owner", got, err)
							}
							return stop
						},
						Render: func(*auth.WAPAlbumUploadState, render.WAPAlbumUploadRenderSteps) (bool, error) {
							t.Fatal("render after stopped/failed Load")
							return false, nil
						},
						Transfer: func(_ *WAPHomepageHTTP, err error) error {
							if failed {
								t.Fatal("transfer closure reached before PageWap init")
							}
							return err
						},
					}
					if method == "dispatch" {
						err = f.dispatchAlbumUploadHTTP(h, s, auth.WAPAlbumUploadPageSteps{}, hooks)
					} else {
						err = f.LegacyFlow.loadAlbumUploadHTTP(h, s, auth.WAPAlbumUploadPageSteps{}, hooks)
					}
					if failed {
						var initialization *auth.WAPPageInitializationError
						if !errors.As(err, &initialization) || !errors.Is(err, failure) || generated != 0 || loads != 0 || len(events) != 1 {
							t.Fatal("failure moved into Session/Load/Submit", err, generated, loads, events)
						}
						if request == 0 {
							first = initialization
						} else if initialization != first {
							t.Fatal("poison not shared across requests")
						}
					} else if !errors.Is(err, stop) || generated != request+1 || loads != request+1 {
						t.Fatal("shared owner Load did not execute", err, generated, loads)
					}
					if method == "dispatch" {
						if !h.uploadClosed || !files[0].closed || !files[0].spool.closed {
							t.Fatal("dispatch init failure/exit leaked new spool")
						}
						albumUploadSpoolAbsent(t, h)
					}
					if err := h.CloseAlbumUpload(); err != nil || !files[0].closed {
						t.Fatal("explicit direct-load owner cleanup failed", err)
					}
					albumUploadSpoolAbsent(t, h)
					if f.WAPStatics != old {
						t.Fatal("new upload selection changed other flows")
					}
					if !failed {
						owner.Common().CloseTip = legacy.TextFromString("updated shared close tip")
					}
				}
			})
		}
	}
}

func TestWAPAlbumUploadHelperBindingProfilesLazy(t *testing.T) {
	for _, reference := range []bool{false, true} {
		t.Run(fmt.Sprint(reference), func(t *testing.T) {
			events := []string{}
			owner := albumHelperPageOwner(&events, nil)
			old := &WAPPageStatics{CloseTip: legacy.TextFromString("old")}
			f := LegacyFlow{ReferencePostTemplate: reference, WAPStatics: old, WAPAlbumUploadPageReference: owner,
				TickCount: func() (int32, error) { t.Fatal("TickCount at binding"); return 0, nil }}
			selected, err := f.albumUploadReferenceFlow()
			want := old
			if reference {
				want = owner.Common()
			}
			if err != nil || selected.WAPStatics != want || len(events) != 0 {
				t.Fatal("opt-in page selection differs", err)
			}
			p := selected.bindAlbumUploadHelpers(nil, auth.WAPAlbumUploadPageSteps{})
			if p.NewRandom == nil || p.IsNotChinese == nil || p.SiteDefault == nil || p.Host == nil || (p.DangerousExtension != nil) != reference || (p.ExtensionListed != nil) != reference || len(events) != 0 || p.SaveAs != nil || p.Thumbnail != nil || p.ActionUserDo != nil {
				t.Fatal("helper binding eager or fabricated unrelated edges")
			}
			if !reference {
				if err := selected.initializeAlbumUploadPageReference(nil); err != nil || len(events) != 0 {
					t.Fatal("F initialized S owner", err)
				}
			}
		})
	}
}

func TestWAPAlbumUploadHelperSuppliedCallbacks(t *testing.T) {
	marker, priorMarker := errors.New("supplied callback"), errors.New("prior Pending classifier")
	calls := 0
	f := LegacyFlow{ReferencePostTemplate: true, TickCount: func() (int32, error) { t.Fatal("supplied Random replaced"); return 0, nil }}
	p := f.bindAlbumUploadHelpers(nil, auth.WAPAlbumUploadPageSteps{
		NewRandom:          func() (auth.WAPChromeRandom, error) { calls++; return nil, marker },
		IsNotChinese:       func(legacy.Text) (bool, error) { calls++; return false, marker },
		SiteDefault:        func(any, int64) (legacy.Text, error) { calls++; return nil, marker },
		Host:               func() (legacy.Text, error) { calls++; return nil, marker },
		DangerousExtension: func(legacy.Text) (bool, error) { calls++; return false, marker },
		ExtensionListed:    func(legacy.Text, legacy.Text) (bool, error) { calls++; return false, marker },
		IsPending:          func(err error) bool { return err == priorMarker },
	})
	if calls != 0 {
		t.Fatal("binding invoked supplied callbacks")
	}
	_, a := p.NewRandom()
	_, b := p.IsNotChinese(nil)
	_, c := p.SiteDefault(nil, 0)
	_, d := p.Host()
	_, e := p.DangerousExtension(nil)
	_, g := p.ExtensionListed(nil, nil)
	for _, err := range []error{a, b, c, d, e, g} {
		if err != marker {
			t.Fatal("supplied error changed", err)
		}
	}
	if calls != 6 || !p.IsPending(priorMarker) || !p.IsPending(legacy.ErrLegacyTickCountPending) || p.IsPending(marker) {
		t.Fatal("supplied/prior classifier replaced", calls)
	}
}

func TestWAPAlbumUploadHelperWrapperOwners(t *testing.T) {
	for _, mode := range []string{"page-poison", "tool-poison", "missing-page", "missing-tool"} {
		t.Run(mode, func(t *testing.T) {
			marker := errors.New("escaped static initialization error")
			pageEvents := []string{}
			pageFailure := error(nil)
			if mode == "page-poison" {
				pageFailure = marker
			}
			page := albumHelperPageOwner(&pageEvents, pageFailure)
			toolFailure := error(nil)
			if mode == "tool-poison" {
				toolFailure = marker
			}
			tool, toolEvents := albumUploadSHTTPFixture(t, toolFailure)
			f := LegacyFlow{ReferencePostTemplate: true, WAPAlbumUploadPageReference: page, WAPCache: tool.cache.Common()}
			if mode == "missing-page" {
				f.WAPAlbumUploadPageReference = nil
			}
			if mode == "missing-tool" {
				f.WAPCache = nil
			}
			lowers, models := 0, 0
			p := f.bindAlbumUploadHelpers(nil, auth.WAPAlbumUploadPageSteps{
				Lower: func(legacy.Text) (legacy.Text, error) {
					lowers++
					t.Fatal("Lower after failed initializer or null body")
					return nil, nil
				},
				ModelText: func(any, string) (legacy.Text, error) { models++; return nil, nil },
			})
			var first, second error
			if mode == "page-poison" || mode == "missing-page" {
				_, first = p.DangerousExtension(nil)
				_, second = p.DangerousExtension(legacy.TextFromString(""))
				if len(*toolEvents) != 0 || models != 0 {
					t.Fatal("Dangerous initialized WapTool")
				}
			} else {
				_, first = p.ExtensionListed(nil, nil)
				_, second = p.ExtensionListed(nil, legacy.TextFromString(""))
				_, third := p.IsNotChinese(nil)
				_, fourth := p.SiteDefault(true, 0)
				if mode == "tool-poison" && (third != first || fourth != first) {
					t.Fatal("SiteDefault did not share WapTool poison")
				}
				if models != 1 || len(pageEvents) != 0 {
					t.Fatal("WapTool helpers used PageWap owner")
				}
			}
			if strings.HasPrefix(mode, "missing") {
				if !errors.Is(first, auth.ErrWAPAlbumUploadPending) || !errors.Is(second, auth.ErrWAPAlbumUploadPending) {
					t.Fatal("null static/helper body bypassed missing owner", first, second)
				}
			} else if first != second || !errors.Is(first, marker) {
				t.Fatal("helper initializer poison not shared", first, second)
			}
			if lowers != 0 {
				t.Fatal("culture reached before initializer failure")
			}
		})
	}
}

func TestWAPAlbumUploadHelperRandomAndClassifier(t *testing.T) {
	reads := 0
	f := LegacyFlow{TickCount: func() (int32, error) { reads++; return 12345, nil }}
	p := f.bindAlbumUploadHelpers(nil, auth.WAPAlbumUploadPageSteps{})
	if reads != 0 {
		t.Fatal("Random created at binding")
	}
	a, err := p.NewRandom()
	if err != nil {
		t.Fatal(err)
	}
	b, err := p.NewRandom()
	if err != nil || a == b || reads != 2 {
		t.Fatal("per-file Random owner not new", err, reads)
	}
	want := legacy.NewFrameworkRandom(12345)
	for range 3 {
		expected, _ := want.NextRange(5000, 99999)
		one, e1 := a.NextRange(5000, 99999)
		two, e2 := b.NextRange(5000, 99999)
		if e1 != nil || e2 != nil || one != expected || two != expected {
			t.Fatal("Random sequence differs", one, two)
		}
	}
	if reads != 2 {
		t.Fatal("NextRange reread clock")
	}
	marker := errors.New("ordinary TickCount fault")
	f.TickCount = func() (int32, error) { return 0, marker }
	p = f.bindAlbumUploadHelpers(nil, auth.WAPAlbumUploadPageSteps{})
	if value, err := p.NewRandom(); value != nil || err != marker || p.IsPending(err) {
		t.Fatal("ordinary error misclassified", value, err)
	}
	f.TickCount = func() (int32, error) { return 0, legacy.ErrLegacyTickCountPending }
	p = f.bindAlbumUploadHelpers(nil, auth.WAPAlbumUploadPageSteps{})
	if value, err := p.NewRandom(); value != nil || !p.IsPending(err) {
		t.Fatal("TickCount Pending lost", value, err)
	}
}

func TestWAPAlbumUploadHelperSiteDefaultOrder(t *testing.T) {
	tool, events := albumUploadSHTTPFixture(t, nil)
	f := LegacyFlow{WAPCache: tool.cache.Common()}
	version, models := legacy.TextFromString("first|second"), 0
	p := f.bindAlbumUploadHelpers(nil, auth.WAPAlbumUploadPageSteps{ModelText: func(owner any, field string) (legacy.Text, error) {
		models++
		if field != "Version" {
			t.Fatal("wrong model getter field")
		}
		if owner == nil {
			return nil, legacy.ErrCLRNullString
		}
		if models == 2 && len(*events) != 0 {
			t.Fatal("Ensure happened before Version getter")
		}
		return version, nil
	}})
	if _, err := p.SiteDefault(nil, 1); !errors.Is(err, legacy.ErrCLRNullString) || len(*events) != 0 {
		t.Fatal("null model initialized cache", err)
	}
	if got, err := p.SiteDefault(true, 1); err != nil || got.String() != "second" || len(*events) != 13 {
		t.Fatal("first SiteDefault failed", got, err, *events)
	}
	version = legacy.TextFromString("first|updated")
	if got, err := p.SiteDefault(true, 1); err != nil || got.String() != "updated" || len(*events) != 13 {
		t.Fatal("cached Version or repeated cctor", got, err)
	}
	version = nil
	if got, err := p.SiteDefault(true, 0); err != nil || got == nil || len(got) != 0 {
		t.Fatal("null Version not source concat-empty", got, err)
	}
	if _, err := p.SiteDefault(true, 1<<32); !errors.Is(err, auth.ErrWAPAlbumUploadPending) {
		t.Fatal("wide slot silently wrapped", err)
	}
}

func TestWAPAlbumUploadHelperHostRaw(t *testing.T) {
	h, _ := albumUploadHTTPTransport(t, strings.NewReader(""), nil)
	t.Cleanup(func() { _ = h.CloseAlbumUpload() })
	h.context.Request.Host = "MiXeD.Local:8080"
	h.context.Request.Header.Set("X-Forwarded-Host", "not-the-original-host")
	p := (LegacyFlow{}).bindAlbumUploadHelpers(h, auth.WAPAlbumUploadPageSteps{})
	if got, err := p.Host(); err != nil || got.String() != "MiXeD.Local:8080" {
		t.Fatal("Host normalized or used forwarded headers", got, err)
	}
	h.context.Request.Host = "Other.Local:9090"
	if got, err := p.Host(); err != nil || got.String() != "Other.Local:9090" {
		t.Fatal("Host captured at binding", got, err)
	}
}

func TestWAPAlbumUploadHelperSubmitGuards(t *testing.T) {
	for _, mode := range []string{"dangerous", "allow-miss", "ascii-fail", "tick-pending", "tick-error-S", "tick-error-F"} {
		t.Run(mode, func(t *testing.T) {
			x := legacy.TextFromString
			root, events := albumUploadSpoolDirectory(t), []string{}
			reference := mode != "tick-error-F"
			marker := errors.New("ordinary Random failure")
			f := LegacyFlow{Culture: bookReNLSHTTP(t), ReferencePostTemplate: reference, TickCount: func() (int32, error) {
				events = append(events, "tick")
				if mode == "tick-pending" {
					return 0, legacy.ErrLegacyTickCountPending
				}
				if strings.HasPrefix(mode, "tick-error") {
					return 0, marker
				}
				return 42, nil
			}}
			pageEvents := []string{}
			f.WAPAlbumUploadPageReference = albumHelperPageOwner(&pageEvents, nil)
			tool, _ := albumUploadSHTTPFixture(t, nil)
			f.WAPCache = tool.cache.Common()
			h, _ := albumUploadHTTPTransport(t, strings.NewReader(""), nil)
			t.Cleanup(func() { _ = h.CloseAlbumUpload() })
			ext, allowed := ".jpg", "zip"
			if mode == "dangerous" {
				ext = ".asp"
			}
			if mode == "ascii-fail" {
				ext, allowed = ".jp-g", "jp-g"
			}
			s := auth.NewWAPAlbumUploadState(x("saved"), x("denied"))
			s.SiteID, s.UserID, s.Site, s.Num = x("1000"), x("1000"), true, 1
			p := auth.WAPAlbumUploadPageSteps{
				RequestValue: func(key legacy.Text) (legacy.Text, error) {
					if key.String() == "book_title" {
						return x("owned title"), nil
					}
					return x(""), nil
				},
				DatePath:        func() (legacy.Text, error) { return x("2026/11/11/"), nil },
				MapPath:         func(legacy.Text) (legacy.Text, error) { return x(root + "\\new"), nil },
				DirectoryExists: func(legacy.Text) (bool, error) { events = append(events, "exists"); return false, nil },
				CreateDirectory: func(path legacy.Text) error { events = append(events, "create"); return os.Mkdir(path.String(), 0700) },
				Files:           func() (any, error) { events = append(events, "files"); return true, nil },
				FileCount:       func(any) (int32, error) { return 1, nil }, FileAt: func(any, int32) (any, error) { return true, nil },
				FileName:      func(any) (legacy.Text, error) { events = append(events, "filename"); return x("photo" + ext), nil },
				FileExtension: func(legacy.Text) (legacy.Text, error) { return x(ext), nil },
				ContentLength: func(any) (int64, error) { events = append(events, "length"); return 1024, nil },
				StreamLength:  func(any) (int64, error) { events = append(events, "length"); return 1024, nil },
				ModelNumber: func(_ any, key string) (int64, error) {
					if key != "myspace" {
						t.Fatal("late model number after guard", key)
					}
					events = append(events, "myspace")
					return 0, nil
				},
				ModelText: func(_ any, key string) (legacy.Text, error) {
					if key != "UpFileType" {
						t.Fatal("late model text after guard", key)
					}
					events = append(events, "type")
					return x(allowed), nil
				},
				ClockText: func() (legacy.Text, error) { events = append(events, "clock"); return x("010203"), nil },
				ExceptionText: func(err error) (legacy.Text, error) {
					if err != marker {
						t.Fatal("formatter did not receive actual Random error", err)
					}
					events = append(events, "format")
					return x("controlled Random exception"), nil
				},
				UpdateSpace: func(legacy.Text, int64) error { t.Fatal("space after guard"); return nil },
				Log:         func(auth.WAPAlbumUploadLog) error { t.Fatal("log after guard"); return nil },
				SaveAs:      func(any, legacy.Text) error { t.Fatal("SaveAs after guard"); return nil },
				NewAlbum:    func(legacy.Text) (any, error) { t.Fatal("album after guard"); return nil, nil },
			}
			p = f.bindAlbumUploadTransport(s, h, auth.WAPHomepageSteps{}, p)
			danger, listed, chinese := p.DangerousExtension, p.ExtensionListed, p.IsNotChinese
			if reference {
				p.DangerousExtension = func(value legacy.Text) (bool, error) { events = append(events, "danger"); return danger(value) }
				p.ExtensionListed = func(list, value legacy.Text) (bool, error) {
					events = append(events, "listed")
					return listed(list, value)
				}
			}
			p.IsNotChinese = func(value legacy.Text) (bool, error) { events = append(events, "chinese"); return chinese(value) }
			err := auth.SubmitWAPAlbumUpload(s, p)
			want := []string{"exists", "create", "files", "filename"}
			if reference {
				want = append(want, "filename", "length", "length")
			} else {
				want = append(want, "length")
			}
			want = append(want, "myspace", "tick")
			switch mode {
			case "dangerous", "allow-miss", "ascii-fail":
				want = append(want, "clock", "danger")
				if mode != "dangerous" {
					want = append(want, "type", "listed")
				}
				if mode == "ascii-fail" {
					want = append(want, "chinese")
				}
				if err != nil || s.INFO.String() != "EXTERR" || s.ERROR.String() != "" {
					t.Fatal("source type guard failed", err, s.INFO, s.ERROR)
				}
			case "tick-pending":
				if !errors.Is(err, legacy.ErrLegacyTickCountPending) || !p.IsPending(err) || s.INFO.String() != "" || s.ERROR.String() != "" {
					t.Fatal("S catch swallowed TickCount Pending", err, s.ERROR)
				}
			case "tick-error-S":
				if err != nil || s.ERROR.String() != "Operation failed." || s.INFO.String() != "" {
					t.Fatal("ordinary S failure misclassified", err, s.ERROR)
				}
			case "tick-error-F":
				want = append(want, "format")
				if err != nil || s.ERROR.String() != "controlled Random exception" || s.INFO.String() != "" {
					t.Fatal("ordinary F failure misclassified", err, s.ERROR)
				}
			}
			if !slices.Equal(events, want) {
				t.Fatal("Submit narrow dependency/effect order differs", events, want)
			}
			if info, err := os.Stat(root + "\\new"); err != nil || !info.IsDir() {
				t.Fatal("guard compensated prior directory", err)
			}
		})
	}
}
