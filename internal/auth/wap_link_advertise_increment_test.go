package auth

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// These finite injected calls qualify page ordering only, not the missing
// two-argument DAL, native exceptions, natural HTTP or actual database writes.
func wapLinkAdvertiseIncrementFixture(t *testing.T, events *[]string) (*WAPLinkAdvertiseState, WAPLinkAdvertiseSteps, map[string]legacy.Text) {
	x := legacy.TextFromString
	s := NewWAPLinkAdvertiseState(x("ad-instance"))
	s.SiteID, s.UserID, s.ClassID = x("1000"), x("9"), x("8")
	model := &WAPAdShowModel{ID: 73, SiteID: 2000, SysType: x("other"), MakerID: 2, HangBiaoShi: 17,
		SecondShowTop: x("old0"), SecondShowDown: x("old1"), ThreeShowTop: x("old2"), ThreeShowDown: x("old3")}
	owner := new(int)
	v := map[string]legacy.Text{"action": x("gomod"), "page": x("2"), "secondShowTop": x(" raw[br]<&\" "),
		"secondShowDown": x("down"), "threeShowTop": nil, "threeShowDown": x("")}
	log := func(event string) { *events = append(*events, event) }
	write := func(receiver any, ad *WAPAdShowModel, kind string) {
		log(kind)
		if receiver != owner || ad != s.Ad {
			t.Fatal("write lost saved BLL or current model reference")
		}
	}
	p := WAPLinkAdvertiseSteps{
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			log("read:" + name.String())
			return v[name.String()], nil
		},
		Query: func() (legacy.Text, error) { log("query"); return x("back-query"), nil },
		Manager: func(allow, admin, back legacy.Text) error {
			log("manager")
			if allow.String() != "01" || admin == nil || len(admin) != 0 || back.String() != "back-query" {
				t.Fatal("full allow01/empty classadmin/query arguments changed")
			}
			return nil
		},
		NewAd: func(instance legacy.Text) (any, error) {
			log("newad")
			if instance.String() != "ad-instance" {
				t.Fatal("local ad BLL instance changed")
			}
			return owner, nil
		},
		GetModel: func(receiver any, site int64, systype legacy.Text) (*WAPAdShowModel, error) {
			log("model")
			if receiver != owner || site != 1000 || systype.String() != "link" {
				t.Fatal("two-argument saved lookup changed")
			}
			return model, nil
		},
		NewModel: func() (*WAPAdShowModel, error) { log("newmodel"); return NewWAPAdShowModel(), nil },
		ParseInt64: func(value legacy.Text) (int64, error) {
			log("parse:" + value.String())
			return legacy.ParseCLRInt64ZhCN(value)
		},
		Add:    func(receiver any, ad *WAPAdShowModel) (int32, error) { write(receiver, ad, "add"); return 1234, nil },
		Update: func(receiver any, ad *WAPAdShowModel) (int64, error) { write(receiver, ad, "update"); return 0, nil },
		ExceptionString: func(err error) (legacy.Text, error) {
			log("catch:" + err.Error())
			return x("EX:" + err.Error()), nil
		},
	}
	return s, p, v
}

func wapLinkAdvertiseIncrementTexts(m *WAPAdShowModel) []legacy.Text {
	return []legacy.Text{m.SecondShowTop, m.SecondShowDown, m.ThreeShowTop, m.ThreeShowDown}
}

func TestWAPLinkAdvertisePageIncrement(t *testing.T) {
	x := legacy.TextFromString
	names := []string{"secondShowTop", "secondShowDown", "threeShowTop", "threeShowDown"}
	t.Run("constructor-null-model-and-exact-empty-page-strings", func(t *testing.T) {
		s := NewWAPLinkAdvertiseState(x("instance"))
		if s.WAPLoadBodyState == nil || s.SIDReadState == nil || s.Ad != nil || s.BLL != nil || s.InstanceName.String() != "instance" {
			t.Fatal("initial model/BLL/frame differs")
		}
		for _, value := range []legacy.Text{s.Action, s.Page, s.INFO, s.ERROR} {
			if value == nil || len(value) != 0 {
				t.Fatal("constructor substituted null for empty string")
			}
		}
	})
	t.Run("ordered-allow01-two-argument-load-and-eight-mutations", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkAdvertiseIncrementFixture(t, &events)
		if err := LoadWAPLinkAdvertisePage(s, p); err != nil {
			t.Fatal(err)
		}
		want := []string{"read:action", "read:page", "query", "manager", "newad", "parse:1000", "model",
			"read:secondShowTop", "read:secondShowDown", "read:threeShowTop", "read:threeShowDown", "parse:9", "parse:1000", "update"}
		if !slices.Equal(events, want) || s.Ad.ID != 73 || s.Ad.SiteID != 1000 || s.Ad.MakerID != 9 || s.Ad.HangBiaoShi != 0 ||
			s.Ad.SysType.String() != "link" || s.INFO.String() != "OK" || s.ERROR.String() != "" || s.Page.String() != "2" {
			t.Fatalf("ordered load/state %v/%+v", events, s)
		}
		for i, value := range wapLinkAdvertiseIncrementTexts(s.Ad) {
			if (value == nil) != (v[names[i]] == nil) || !slices.Equal(value, v[names[i]]) {
				t.Fatal("page trimmed/escaped/normalized request value")
			}
		}
	})
	t.Run("lookup-null-defaults-outside-catch", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkAdvertiseIncrementFixture(t, &events)
		v["action"] = x("go")
		p.GetModel = func(any, int64, legacy.Text) (*WAPAdShowModel, error) { return nil, nil }
		if err := LoadWAPLinkAdvertisePage(s, p); err != nil || s.Ad == nil || !slices.Contains(events, "newmodel") ||
			s.Ad.ID != 0 || s.Ad.SiteID != 0 || s.Ad.MakerID != 0 || s.Ad.HangBiaoShi != 0 || s.Ad.SysType != nil {
			t.Fatal("null lookup default reference/scalars differ")
		}
		for _, value := range wapLinkAdvertiseIncrementTexts(s.Ad) {
			if value == nil || len(value) != 0 {
				t.Fatal("default text was not explicitly empty")
			}
		}
	})
	t.Run("nonnull-model-is-not-reinitialized-or-site-guarded", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkAdvertiseIncrementFixture(t, &events)
		v["action"] = x("go")
		if err := LoadWAPLinkAdvertisePage(s, p); err != nil || s.Ad.SiteID != 2000 || s.Ad.SysType.String() != "other" ||
			s.Ad.HangBiaoShi != 17 || s.Ad.MakerID != 2 || s.Ad.SecondShowTop.String() != "old0" || slices.Contains(events, "newmodel") {
			t.Fatal("loaded model changed or invented site constraint")
		}
	})
	t.Run("exact-action-only", func(t *testing.T) {
		for _, action := range []string{"go", "GOMOD", "gomod ", "", "null"} {
			t.Run(action, func(t *testing.T) {
				var events []string
				s, p, v := wapLinkAdvertiseIncrementFixture(t, &events)
				v["action"] = x(action)
				if action == "null" {
					v["action"] = nil
				}
				if err := LoadWAPLinkAdvertisePage(s, p); err != nil || !slices.Contains(events, "model") || slices.Contains(events, "read:secondShowTop") ||
					slices.Contains(events, "update") || s.INFO.String() != "" {
					t.Fatal("case/trim normalization or early load skip introduced")
				}
			})
		}
	})
	t.Run("prefix-failures-escape-write-catch", func(t *testing.T) {
		for _, stage := range []string{"action", "page", "query", "manager", "newad", "parse-site", "model", "newmodel"} {
			t.Run(stage, func(t *testing.T) {
				var events []string
				s, p, _ := wapLinkAdvertiseIncrementFixture(t, &events)
				s.ERROR = x("retained")
				failure := errors.New(stage)
				read := p.RequestValue
				switch stage {
				case "action", "page":
					p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
						if name.String() == stage {
							return nil, failure
						}
						return read(name)
					}
				case "query":
					p.Query = func() (legacy.Text, error) { return nil, failure }
				case "manager":
					p.Manager = func(legacy.Text, legacy.Text, legacy.Text) error { return failure }
				case "newad":
					p.NewAd = func(legacy.Text) (any, error) { return nil, failure }
				case "parse-site":
					p.ParseInt64 = func(legacy.Text) (int64, error) { return 0, failure }
				case "model":
					p.GetModel = func(any, int64, legacy.Text) (*WAPAdShowModel, error) { return nil, failure }
				case "newmodel":
					p.GetModel = func(any, int64, legacy.Text) (*WAPAdShowModel, error) { return nil, nil }
					p.NewModel = func() (*WAPAdShowModel, error) { return nil, failure }
				}
				if err := LoadWAPLinkAdvertisePage(s, p); !errors.Is(err, failure) || s.ERROR.String() != "retained" || slices.Contains(events, "read:secondShowTop") {
					t.Fatalf("prefix error caught/continued %v/%v", err, events)
				}
				for _, event := range events {
					if strings.HasPrefix(event, "catch:") {
						t.Fatal("prefix error formatted by write catch")
					}
				}
			})
		}
	})
	t.Run("null-model-constructor-fails-outside-catch", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkAdvertiseIncrementFixture(t, &events)
		p.GetModel = func(any, int64, legacy.Text) (*WAPAdShowModel, error) { return nil, nil }
		p.NewModel = func() (*WAPAdShowModel, error) { return nil, nil }
		if err := LoadWAPLinkAdvertisePage(s, p); !errors.Is(err, legacy.ErrCLRNullString) || s.ERROR.String() != "" || slices.Contains(events, "read:secondShowTop") {
			t.Fatal("null new model was caught/substituted")
		}
	})
	t.Run("add-identity-ignored-and-no-reload", func(t *testing.T) {
		for _, identity := range []int32{0, 1, 2147483647} {
			t.Run(fmt.Sprint(identity), func(t *testing.T) {
				var events []string
				s, p, _ := wapLinkAdvertiseIncrementFixture(t, &events)
				p.GetModel = func(any, int64, legacy.Text) (*WAPAdShowModel, error) { return nil, nil }
				add := p.Add
				p.Add = func(owner any, ad *WAPAdShowModel) (int32, error) { _, err := add(owner, ad); return identity, err }
				if err := LoadWAPLinkAdvertisePage(s, p); err != nil || s.Ad.ID != 0 || s.INFO.String() != "OK" ||
					!slices.Contains(events, "add") || slices.Contains(events, "update") {
					t.Fatal("Add identity assigned or successful zero rejected")
				}
			})
		}
	})
	t.Run("negative-id-still-update-and-zero-rows-ok", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkAdvertiseIncrementFixture(t, &events)
		get := p.GetModel
		p.GetModel = func(owner any, site int64, kind legacy.Text) (*WAPAdShowModel, error) {
			ad, err := get(owner, site, kind)
			ad.ID = -1
			return ad, err
		}
		if err := LoadWAPLinkAdvertisePage(s, p); err != nil || !slices.Contains(events, "update") || slices.Contains(events, "add") || s.INFO.String() != "OK" {
			t.Fatal("id>0 or affected count validation added")
		}
	})
	t.Run("text-read-errors-retain-exact-partial-mutations", func(t *testing.T) {
		for i, name := range names {
			t.Run(name, func(t *testing.T) {
				var events []string
				s, p, v := wapLinkAdvertiseIncrementFixture(t, &events)
				s.INFO = x("old-info")
				read := p.RequestValue
				p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
					if key.String() == name {
						return nil, errors.New(name)
					}
					return read(key)
				}
				if err := LoadWAPLinkAdvertisePage(s, p); err != nil || s.ERROR.String() != "EX:"+name || s.INFO.String() != "old-info" ||
					s.Ad.SysType.String() != "other" || slices.Contains(events, "parse:9") || slices.Contains(events, "update") {
					t.Fatal("text error catch or later setters differ")
				}
				for j, value := range wapLinkAdvertiseIncrementTexts(s.Ad) {
					want := x(fmt.Sprint("old", j))
					if j < i {
						want = v[names[j]]
					}
					if (value == nil) != (want == nil) || !slices.Equal(value, want) {
						t.Fatal("partial mutation rolled back or failed assignment committed")
					}
				}
			})
		}
	})
	t.Run("each-text-setter-snapshots-receiver-before-request", func(t *testing.T) {
		for i, name := range names {
			t.Run(name, func(t *testing.T) {
				var events []string
				s, p, v := wapLinkAdvertiseIncrementFixture(t, &events)
				var original *WAPAdShowModel
				replacement := &WAPAdShowModel{ID: 81, SecondShowTop: x("replacement"), SecondShowDown: x("replacement"),
					ThreeShowTop: x("replacement"), ThreeShowDown: x("replacement")}
				read := p.RequestValue
				p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
					if key.String() == name {
						original, s.Ad = s.Ad, replacement
					}
					return read(key)
				}
				if err := LoadWAPLinkAdvertisePage(s, p); err != nil || original == nil || s.Ad != replacement ||
					!slices.Equal(wapLinkAdvertiseIncrementTexts(original)[i], v[name]) || wapLinkAdvertiseIncrementTexts(replacement)[i].String() != "replacement" ||
					replacement.MakerID != 9 || replacement.SiteID != 1000 || replacement.SysType.String() != "link" {
					t.Fatal("text receiver followed callback replacement or later frame cached")
				}
			})
		}
	})
	t.Run("maker-receiver-before-parse-and-site-receiver-before-parse", func(t *testing.T) {
		for _, stage := range []string{"maker", "site"} {
			t.Run(stage, func(t *testing.T) {
				var events []string
				s, p, _ := wapLinkAdvertiseIncrementFixture(t, &events)
				parse := p.ParseInt64
				var original *WAPAdShowModel
				replacement := &WAPAdShowModel{ID: 82, MakerID: 55, SiteID: 66, HangBiaoShi: 88}
				calls := 0
				p.ParseInt64 = func(value legacy.Text) (int64, error) {
					calls++
					if stage == "maker" && calls == 2 || stage == "site" && calls == 3 {
						original, s.Ad = s.Ad, replacement
					}
					return parse(value)
				}
				if err := LoadWAPLinkAdvertisePage(s, p); err != nil || original == nil || s.Ad != replacement {
					t.Fatal("numeric frame replacement failed")
				}
				if stage == "maker" && (original.MakerID != 9 || replacement.MakerID != 55 || replacement.SiteID != 1000 || replacement.HangBiaoShi != 0) ||
					stage == "site" && (original.SiteID != 1000 || replacement.SiteID != 66 || replacement.HangBiaoShi != 88) {
					t.Fatal("numeric setter followed changed frame or reused old receiver")
				}
			})
		}
	})
	t.Run("numeric-error-retains-prefix-and-no-write", func(t *testing.T) {
		for _, stage := range []string{"maker", "site"} {
			t.Run(stage, func(t *testing.T) {
				var events []string
				s, p, _ := wapLinkAdvertiseIncrementFixture(t, &events)
				parse, calls := p.ParseInt64, 0
				p.ParseInt64 = func(value legacy.Text) (int64, error) {
					calls++
					if stage == "maker" && calls == 2 || stage == "site" && calls == 3 {
						return 0, errors.New(stage)
					}
					return parse(value)
				}
				if err := LoadWAPLinkAdvertisePage(s, p); err != nil || s.ERROR.String() != "EX:"+stage || s.Ad.SysType.String() != "link" ||
					s.Ad.SiteID != 2000 || slices.Contains(events, "update") || stage == "maker" && (s.Ad.MakerID != 2 || s.Ad.HangBiaoShi != 17) ||
					stage == "site" && (s.Ad.MakerID != 9 || s.Ad.HangBiaoShi != 0) {
					t.Fatal("numeric error rolled back or committed failed assignment")
				}
			})
		}
	})
	t.Run("null-setter-still-evaluates-request-before-null-error", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkAdvertiseIncrementFixture(t, &events)
		read := p.RequestValue
		p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
			if name.String() == "secondShowTop" {
				s.Ad = nil
			}
			return read(name)
		}
		if err := LoadWAPLinkAdvertisePage(s, p); err != nil || !slices.Contains(events, "read:secondShowDown") || slices.Contains(events, "read:threeShowTop") ||
			!strings.HasPrefix(s.ERROR.String(), "EX:") || s.Ad != nil {
			t.Fatal("null setter checked before RHS or bypassed sole catch")
		}
	})
	t.Run("saved-local-bll-survives-query-and-write-callbacks", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkAdvertiseIncrementFixture(t, &events)
		parse := p.ParseInt64
		p.ParseInt64 = func(value legacy.Text) (int64, error) { s.BLL = new(int); return parse(value) }
		if err := LoadWAPLinkAdvertisePage(s, p); err != nil || s.INFO.String() != "OK" {
			t.Fatal("lookup or write used mutable observational BLL")
		}
	})
	t.Run("typed-null-owner-parses-site-before-callvirt-error", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkAdvertiseIncrementFixture(t, &events)
		p.NewAd = func(legacy.Text) (any, error) { return (*int)(nil), nil }
		if err := LoadWAPLinkAdvertisePage(s, p); !errors.Is(err, legacy.ErrCLRNullString) || !slices.Contains(events, "parse:1000") ||
			slices.Contains(events, "model") || s.ERROR.String() != "" {
			t.Fatal("lookup owner null check moved ahead of argument Parse")
		}
	})
	t.Run("ordinary-add-and-update-failures-caught-with-partial-model", func(t *testing.T) {
		for _, mode := range []string{"add", "update"} {
			t.Run(mode, func(t *testing.T) {
				var events []string
				s, p, _ := wapLinkAdvertiseIncrementFixture(t, &events)
				s.INFO = x("old-info")
				failure := errors.New("raw<&\" " + mode)
				if mode == "add" {
					p.GetModel = func(any, int64, legacy.Text) (*WAPAdShowModel, error) { return nil, nil }
					p.Add = func(any, *WAPAdShowModel) (int32, error) { return 0, failure }
				} else {
					p.Update = func(any, *WAPAdShowModel) (int64, error) { return 0, failure }
				}
				if err := LoadWAPLinkAdvertisePage(s, p); err != nil || s.ERROR.String() != "EX:"+failure.Error() || s.INFO.String() != "old-info" ||
					s.Ad.MakerID != 9 || s.Ad.SiteID != 1000 || s.Ad.HangBiaoShi != 0 {
					t.Fatal("ordinary exception sanitized, success committed or model rolled back")
				}
			})
		}
	})
	t.Run("unfinished-and-terminal-errors-never-enter-catch", func(t *testing.T) {
		for _, kind := range []string{"link", "loadbody", "request", "ad-dataset", "classified", "terminal"} {
			t.Run(kind, func(t *testing.T) {
				var events []string
				s, p, _ := wapLinkAdvertiseIncrementFixture(t, &events)
				failure := error(fmt.Errorf("%w: nested", ErrWAPLinkPending))
				switch kind {
				case "loadbody":
					failure = fmt.Errorf("%w: nested", ErrWAPLoadBodyPending)
				case "request":
					failure = fmt.Errorf("%w: nested", ErrWAPRequestValuePending)
				case "ad-dataset":
					failure = fmt.Errorf("%w: nested", ErrWAPAdShowDatasetPending)
				case "classified":
					failure = errors.New("classified")
					p.IsPending = func(err error) bool { return errors.Is(err, failure) }
				case "terminal":
					failure = errors.New("terminal")
					p.IsTerminal = func(err error) bool { return errors.Is(err, failure) }
				}
				p.Update = func(any, *WAPAdShowModel) (int64, error) { return 0, failure }
				s.ERROR = x("retained")
				if err := LoadWAPLinkAdvertisePage(s, p); !errors.Is(err, failure) || s.ERROR.String() != "retained" || s.INFO.String() != "" || s.Ad.MakerID != 9 {
					t.Fatal("unfinished/terminal formatted or mutation undone")
				}
			})
		}
	})
	t.Run("exception-formatter-failure-and-missing-formatter-escape", func(t *testing.T) {
		for _, mode := range []string{"error", "missing"} {
			t.Run(mode, func(t *testing.T) {
				var events []string
				s, p, _ := wapLinkAdvertiseIncrementFixture(t, &events)
				s.ERROR = x("retained")
				p.Update = func(any, *WAPAdShowModel) (int64, error) { return 0, errors.New("write") }
				failure := error(ErrWAPLinkPending)
				p.ExceptionString = nil
				if mode == "error" {
					failure = errors.New("formatter")
					p.ExceptionString = func(error) (legacy.Text, error) { return nil, failure }
				}
				if err := LoadWAPLinkAdvertisePage(s, p); !errors.Is(err, failure) || s.ERROR.String() != "retained" {
					t.Fatal("formatter failure overwrote ERROR or invented exception text")
				}
			})
		}
	})
	t.Run("missing-required-dependencies-remain-pending", func(t *testing.T) {
		for _, stage := range []string{"request", "query", "manager", "newad", "model", "add", "update"} {
			t.Run(stage, func(t *testing.T) {
				var events []string
				s, p, _ := wapLinkAdvertiseIncrementFixture(t, &events)
				switch stage {
				case "request":
					p.RequestValue = nil
				case "query":
					p.Query = nil
				case "manager":
					p.Manager = nil
				case "newad":
					p.NewAd = nil
				case "model":
					p.GetModel = nil
				case "add":
					p.GetModel = func(any, int64, legacy.Text) (*WAPAdShowModel, error) { return nil, nil }
					p.Add = nil
				case "update":
					p.Update = nil
				}
				if err := LoadWAPLinkAdvertisePage(s, p); !errors.Is(err, ErrWAPLinkPending) || s.ERROR.String() != "" || s.INFO.String() != "" {
					t.Fatal("missing dependency treated as original caught error or success")
				}
			})
		}
	})
	t.Run("default-model-constructor-and-default-clr-parser", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkAdvertiseIncrementFixture(t, &events)
		p.GetModel = func(any, int64, legacy.Text) (*WAPAdShowModel, error) { return nil, nil }
		p.NewModel, p.ParseInt64 = nil, nil
		s.UserID = x(" +0009 ")
		if err := LoadWAPLinkAdvertisePage(s, p); err != nil || s.Ad.ID != 0 || s.Ad.MakerID != 9 || s.INFO.String() != "OK" {
			t.Fatal("optional original constructor/parser defaults differ")
		}
	})
	t.Run("null-frames-rejected-before-page-callback", func(t *testing.T) {
		for _, kind := range []string{"state", "body", "sid"} {
			t.Run(kind, func(t *testing.T) {
				var events []string
				s, p, _ := wapLinkAdvertiseIncrementFixture(t, &events)
				switch kind {
				case "state":
					s = nil
				case "body":
					s.WAPLoadBodyState = nil
				case "sid":
					s.SIDReadState = nil
				}
				if err := LoadWAPLinkAdvertisePage(s, p); !errors.Is(err, legacy.ErrCLRNullString) || len(events) != 0 {
					t.Fatal("page accepted null base frame")
				}
				if err := LoadWAPLinkAdvertise(s, WAPHomepageSteps{}, p); !errors.Is(err, legacy.ErrCLRNullString) || len(events) != 0 {
					t.Fatal("lifecycle wrapper accepted null base frame")
				}
			})
		}
	})
}
