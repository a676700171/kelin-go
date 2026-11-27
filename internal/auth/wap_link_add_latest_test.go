package auth

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// These fixtures prove orchestration only, not filesystem, CLR culture, SQL,
// multipart parsing, or thumbnail fidelity. No callback performs real I/O.
func latestLinkUploadFixture(events *[]string) WAPLinkAddUploadSteps {
	x := legacy.TextFromString
	effect := func(stage string) (WAPLinkAddUploadReceipt, error) {
		*events = append(*events, stage)
		return WAPLinkAddUploadReceipt{Stage: stage, Attempted: true, Confirmed: true}, nil
	}
	return WAPLinkAddUploadSteps{
		DatePath:        func() (legacy.Text, error) { return x("2026/11/"), nil },
		MapPath:         func(v legacy.Text) (legacy.Text, error) { return v, nil },
		Exists:          func(legacy.Text) (bool, error) { *events = append(*events, "exists"); return true, nil },
		CreateDirectory: func(legacy.Text) error { *events = append(*events, "mkdir"); return nil },
		Files: func() ([]WAPLinkAddUploadFile, error) {
			*events = append(*events, "files")
			return []WAPLinkAddUploadFile{{Name: x("a.png"), Bytes: 2048}}, nil
		},
		Extension:        func(legacy.Text) (legacy.Text, error) { return x(".png"), nil },
		RandomText:       func() (legacy.Text, error) { return x("5001"), nil },
		ClockHHmmss:      func() (legacy.Text, error) { return x("123456"), nil },
		FilePathFilter:   func(v legacy.Text) (legacy.Text, error) { return v, nil },
		Lower:            func(v legacy.Text) (legacy.Text, error) { return x(strings.ToLower(v.String())), nil },
		IndexOf:          func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil },
		IsNotChinese:     func(legacy.Text) (bool, error) { return true, nil },
		DeniedExtensions: func() (legacy.Text, error) { return x("|exe|"), nil },
		SiteNumber: func(key string) (int64, error) {
			if key == "myspace" {
				return 20, nil
			}
			return 100, nil
		},
		IsCheck:     func() (legacy.Text, error) { return x("1"), nil },
		UpdateSpace: func(legacy.Text, int64) (WAPLinkAddUploadReceipt, error) { return effect("quota") },
		UploadLog: func(site, user, class, title, ext legacy.Text, size int64, path, isCheck legacy.Text) (WAPLinkAddUploadReceipt, error) {
			if class.String() != "1" || title.String() != "友链上传" || ext.String() != ".png" || size != 2 || isCheck.String() != "1" || !strings.HasPrefix(path.String(), "link/upload/") {
				return WAPLinkAddUploadReceipt{}, errors.New("log argument mismatch")
			}
			return effect("log")
		},
		SaveAs:    func(WAPLinkAddUploadFile, legacy.Text) (WAPLinkAddUploadReceipt, error) { return effect("save") },
		Thumbnail: func(legacy.Text, int32, int32, string) (WAPLinkAddUploadReceipt, error) { return effect("thumbnail") },
	}
}

func latestLinkAddFixture(t *testing.T) (*linkAddFixture, *WAPLinkAddLatestState, WAPLinkAddLatestSteps) {
	t.Helper()
	x := legacy.TextFromString
	f := newLinkAddFixture(t)
	f.values["swidth"], f.values["sheight"], f.values["book_weixin"] = x(""), x(""), x("wx-42")
	u := latestLinkUploadFixture(&f.events)
	s := NewWAPLinkAddLatestState(x("link-owner"), x("7"))
	s.WAPLinkAddState = f.s
	s.LinkPaths = WAPLinkPagePaths{Add: "/link/admin_wapadd.html", List: "/link/book_list.html", Home: "/", Return: "/link/gourl.html"}
	p := WAPLinkAddLatestSteps{WAPLinkAddSteps: f.p, HTTPS: func() (legacy.Text, error) { return x("off"), nil }, ArrayPart: WAPLinkListArrayPart, Trim: TrimWAPLinkListText, Uploads: &u, InsertLatest: func(_ any, m *WAPLinkModel) (int32, error) {
		f.events = append(f.events, "insert18")
		f.writes++
		return 9, nil
	}}
	return f, s, p
}

func TestLoadWAPLinkAddLatest_GETDoesNotUploadOrVisit(t *testing.T) {
	f, s, p := latestLinkAddFixture(t)
	f.values["action"] = legacy.TextFromString("")
	if err := LoadWAPLinkAddLatestPage(s, p); err != nil {
		t.Fatal(err)
	}
	if s.Num != 1 || s.Layout.String() != "0" || s.Scheme.String() != "http://" || s.ToClassID.String() != "42" || f.writes != 0 || len(f.visits) != 0 || slices.Contains(f.events, "files") {
		t.Fatal(s, f.events)
	}
}

func TestLoadWAPLinkAddLatest_WeChatNumAndArrow(t *testing.T) {
	for _, num := range []string{"", "4"} {
		t.Run("num="+num, func(t *testing.T) {
			f, s, p := latestLinkAddFixture(t)
			x := legacy.TextFromString
			s.Class.SmallImg = x(strings.Repeat("|", 11) + "1")
			f.values["num"] = x(num)
			f.values["book_content"] = x("one→two")
			p.HTTPS = func() (legacy.Text, error) { return x("on"), nil }
			if err := LoadWAPLinkAddLatestPage(s, p); err != nil {
				t.Fatal(err)
			}
			want := int32(2)
			if num != "" {
				want = 4
			}
			if s.Num != want || s.Model.Content.String() != "one---two→wx-42" || s.Model.Pub.String() != "https://EXAMPLE.test:8080" || s.ToMyLink.String() != "https://local.test:8080/link/gourl.html?id=1000_9" || len(f.visits) != 0 {
				t.Fatal(s.Num, s.Model, s.ToMyLink)
			}
		})
	}
}

func TestLoadWAPLinkAddLatest_SubmissionOrder(t *testing.T) {
	f, s, p := latestLinkAddFixture(t)
	p.Trim = func(v legacy.Text) (legacy.Text, error) {
		f.events = append(f.events, "trim")
		return TrimWAPLinkListText(v)
	}
	if err := LoadWAPLinkAddLatestPage(s, p); err != nil {
		t.Fatal(err)
	}
	last := -1
	for _, stage := range []string{"files", "quota", "log", "save", "trim", "session-get:content", "delay:7", "lock:1000:1001:41", "session-set:content", "insert18", "host"} {
		i := slices.Index(f.events, stage)
		if i <= last {
			t.Fatal(stage, f.events)
		}
		last = i
	}
	if s.INFO.String() != "OK" || len(s.UploadReceipts) != 3 {
		t.Fatal(s.INFO, s.UploadReceipts)
	}
}

func TestLoadWAPLinkAddLatest_RejectionsKeepUploadEffects(t *testing.T) {
	for _, kind := range []string{"NULL", "REPEAT", "WAITING", "LOCK"} {
		t.Run(kind, func(t *testing.T) {
			f, s, p := latestLinkAddFixture(t)
			switch kind {
			case "NULL":
				f.values["book_title"] = legacy.TextFromString("x")
			case "REPEAT":
				f.prior = f.values["book_title"]
			case "WAITING":
				p.CheckIPTime = func(int64) (bool, error) { return true, nil }
			case "LOCK":
				p.IsLockUser = func(legacy.Text, legacy.Text, legacy.Text) (int64, error) { return 0, nil }
			}
			if err := LoadWAPLinkAddLatestPage(s, p); err != nil {
				t.Fatal(err)
			}
			if s.INFO.String() != kind || f.writes != 0 || len(s.UploadReceipts) != 3 || !slices.Contains(f.events, "save") || len(f.visits) != 0 {
				t.Fatal(s.INFO, f.events)
			}
		})
	}
}

func TestRunWAPLinkAddLatestUploads_InfoCanBeOverwritten(t *testing.T) {
	for _, kind := range []string{"NOTSPACE", "MAXFILE", "EXTERR"} {
		t.Run(kind, func(t *testing.T) {
			_, s, p := latestLinkAddFixture(t)
			p.Uploads.SiteNumber = func(key string) (int64, error) {
				if key == "myspace" {
					return 20, nil
				}
				if kind == "NOTSPACE" && key == "sitespace" {
					return 0, nil
				}
				if kind == "MAXFILE" && key == "MaxFileSize" {
					return 0, nil
				}
				return 100, nil
			}
			if kind == "EXTERR" {
				p.Uploads.IsNotChinese = func(legacy.Text) (bool, error) { return false, nil }
			}
			out, err := RunWAPLinkAddLatestUploads(s, *p.Uploads)
			if err != nil || out.Info != kind {
				t.Fatal(err, out.Info, kind)
			}
			if err := LoadWAPLinkAddLatestPage(s, p); err != nil {
				t.Fatal(err)
			}
			if s.INFO.String() != "OK" || s.AddedID != 9 {
				t.Fatal(s.INFO, s.AddedID)
			}
		})
	}
}

func TestRunWAPLinkAddLatestUploads_FirstImageAndTrailingFiles(t *testing.T) {
	_, s, p := latestLinkAddFixture(t)
	x := legacy.TextFromString
	p.Uploads.Files = func() ([]WAPLinkAddUploadFile, error) {
		return []WAPLinkAddUploadFile{{Name: x("a.png"), Bytes: 2048}, {Name: x("b.png"), Bytes: 2048}, {Name: x("")}, {Name: x("ignored.png"), Bytes: 2048}}, nil
	}
	out, err := RunWAPLinkAddLatestUploads(s, *p.Uploads)
	if err != nil {
		t.Fatal(err)
	}
	if out.Image.String() != "upload/1000/2026/11/1001_1234560.png" || out.Files.String() != "upload/1000/2026/11/1001_1234561.png|" || len(out.Receipts) != 6 {
		t.Fatal(out)
	}
}

func TestRunWAPLinkAddLatestUploads_ExceptionSuppressionAndPending(t *testing.T) {
	for _, pending := range []bool{false, true} {
		t.Run(map[bool]string{false: "ordinary", true: "pending"}[pending], func(t *testing.T) {
			_, s, p := latestLinkAddFixture(t)
			fault := errors.New("SaveAs failed")
			if pending {
				fault = ErrWAPLinkPending
			}
			p.Uploads.SaveAs = func(WAPLinkAddUploadFile, legacy.Text) (WAPLinkAddUploadReceipt, error) {
				return WAPLinkAddUploadReceipt{Stage: "save", Attempted: true}, fault
			}
			out, err := RunWAPLinkAddLatestUploads(s, *p.Uploads)
			if pending {
				if !errors.Is(err, ErrWAPLinkPending) {
					t.Fatal(err)
				}
			} else if err != nil || len(out.Suppressed) != 1 {
				t.Fatal(err, out)
			}
			if len(out.Receipts) != 3 || out.Image.String() != "" {
				t.Fatal(out)
			}
		})
	}
}

func TestLoadWAPLinkAddLatest_MissingOwnersArePending(t *testing.T) {
	for _, missing := range []string{"upload", "insert18", "return-path"} {
		t.Run(missing, func(t *testing.T) {
			f, s, p := latestLinkAddFixture(t)
			if missing == "upload" {
				p.Uploads = nil
			} else if missing == "return-path" {
				s.LinkPaths.Return = ""
			} else {
				p.InsertLatest = nil
			}
			if err := LoadWAPLinkAddLatestPage(s, p); !errors.Is(err, ErrWAPLinkPending) {
				t.Fatal(err)
			}
			if f.writes != 0 || s.INFO.String() == "OK" || len(f.visits) != 0 {
				t.Fatal(s.INFO, f.events)
			}
		})
	}
}

func TestRunWAPLinkAddLatestUploads_DirectoryOutsideSuppression(t *testing.T) {
	_, s, p := latestLinkAddFixture(t)
	fault := errors.New("directory denied")
	p.Uploads.Exists = func(legacy.Text) (bool, error) { return false, nil }
	p.Uploads.CreateDirectory = func(legacy.Text) error { return fault }
	out, err := RunWAPLinkAddLatestUploads(s, *p.Uploads)
	if !errors.Is(err, fault) || len(out.Suppressed) != 0 || len(out.Receipts) != 0 {
		t.Fatal(err, out)
	}
}

func TestRunWAPLinkAddLatestUploads_NonCumulativeQuotaAndThumbnailBoundary(t *testing.T) {
	f, s, p := latestLinkAddFixture(t)
	x := legacy.TextFromString
	var spaces []int64
	p.Uploads.Files = func() ([]WAPLinkAddUploadFile, error) {
		return []WAPLinkAddUploadFile{{Name: x("a.png"), Bytes: 2048}, {Name: x("b.png"), Bytes: 2048}}, nil
	}
	p.Uploads.UpdateSpace = func(_ legacy.Text, value int64) (WAPLinkAddUploadReceipt, error) {
		spaces = append(spaces, value)
		return WAPLinkAddUploadReceipt{Stage: "quota", Attempted: true, Confirmed: true}, nil
	}
	out, err := RunWAPLinkAddLatestUploads(s, *p.Uploads)
	if err != nil || !slices.Equal(spaces, []int64{22, 22}) || len(out.Receipts) != 6 {
		t.Fatal(err, spaces, out)
	}
	f.values["swidth"], f.values["sheight"] = x("120"), x("120")
	p.Uploads.Thumbnail = func(_ legacy.Text, w, h int32, mode string) (WAPLinkAddUploadReceipt, error) {
		if w != 120 || h != 120 || mode != "HW" {
			t.Fatal(w, h, mode)
		}
		return WAPLinkAddUploadReceipt{Stage: "thumbnail", Attempted: true}, errors.New("thumbnail failed")
	}
	if err := LoadWAPLinkAddLatestPage(s, p); err != nil {
		t.Fatal(err)
	}
	if s.INFO.String() != "OK" || len(s.UploadErrors) != 1 || s.Model.Image.String() == "" || s.Model.File.String() != "" || f.writes != 1 {
		t.Fatal(s.INFO, s.UploadErrors, s.Model, f.writes)
	}
}
