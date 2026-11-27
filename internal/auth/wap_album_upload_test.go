package auth

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type albumUploadTestFile struct {
	name            string
	content, stream int64
}

type albumUploadTestRandom struct{}

func (albumUploadTestRandom) NextRange(min, max int) (int, error) {
	if min != 5000 || max != 99999 {
		return 0, errors.New("wrong upload Random range")
	}
	return 8765, nil
}

// These are controller callback tests, not a database or filesystem fixture.
type albumUploadFixture struct {
	s         *WAPAlbumUploadState
	p         WAPAlbumUploadPageSteps
	v         map[string]string
	numbers   map[string]int64
	slots     map[int64]string
	files     []*albumUploadTestFile
	events    []string
	spaces    []int64
	logs      []WAPAlbumUploadLog
	saves     []string
	thumbs    []string
	inserted  []*WAPAlbumBook
	fail      string
	failure   error
	pathCalls int
}

func newAlbumUploadFixture(t *testing.T, reference bool) *albumUploadFixture {
	t.Helper()
	x := legacy.TextFromString
	f := &albumUploadFixture{s: NewWAPAlbumUploadState(x("saved"), x("asp|exe")),
		v:       map[string]string{"action": "gomod", "book_title": " original title ", "book_content": "body", "toclassid": "886", "ishidden": "0"},
		numbers: map[string]int64{"myspace": 50, "sitespace": 100, "MaxFileSize": 100, "isCheck": 1},
		slots:   map[int64]string{4: "0", 8: "", 9: ""}, files: []*albumUploadTestFile{{"original.JPG", 1025, 1025}}}
	f.s.SiteID, f.s.UserID, f.s.ClassID, f.s.SmallTypeID = x("1000"), x("42"), x("886"), x("0")
	f.s.Site, f.s.User = "site", "user"
	f.p = WAPAlbumUploadPageSteps{
		ReferenceTemplate: reference,
		RequestValue: func(key legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "request:"+key.String())
			return x(f.v[key.String()]), nil
		},
		Query: func(site legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "query")
			if site.String() != "1000" {
				t.Fatal(site)
			}
			return x("original-query"), nil
		},
		IsLogin: func(user, back legacy.Text) error {
			if user.String() != "42" || back.String() != "original-query" {
				t.Fatal(user, back)
			}
			return f.event("login")
		},
		NewClasses: func(instance legacy.Text) (any, error) {
			if instance.String() != "saved" {
				t.Fatal(instance)
			}
			return "classes", f.event("new-classes")
		},
		Classes: func(owner any, site int64, url legacy.Text) ([]*WAPClassModel, error) {
			if owner != "classes" || site != 1000 || url.String() != "album/index.aspx" {
				t.Fatal(owner, site, url)
			}
			return nil, f.event("classes")
		},
		NewSubjects: func(instance legacy.Text) (any, error) { return "subjects", f.event("new-subjects") },
		Subjects: func(owner any, q WAPMyAlbumQuery) ([]*WAPMyAlbumSubject, error) {
			if owner != "subjects" || q.Where.String() != " siteid = 1000 and userid=42" || q.PageSize != 100 || q.PageIndex != 1 || q.TotalCount != 100 || q.OrderType != 0 || q.Fields.String() != "*" || q.OrderField.String() != "ordernum" || q.ReferenceTemplate != reference {
				t.Fatal(owner, q)
			}
			return nil, f.event("subjects")
		},
		MapPath:         func(value legacy.Text) (legacy.Text, error) { return x("D:/owned/" + value.String()), f.event("map") },
		DirectoryExists: func(legacy.Text) (bool, error) { return false, f.event("exists") },
		CreateDirectory: func(legacy.Text) error { return f.event("mkdir") },
		Files:           func() (any, error) { return f, f.event("files") },
		FileCount:       func(owner any) (int32, error) { return int32(len(f.files)), f.event("file-count") },
		FileAt:          func(owner any, i int32) (any, error) { return f.files[i], f.event(fmt.Sprintf("file:%d", i)) },
		FileName:        func(file any) (legacy.Text, error) { return x(file.(*albumUploadTestFile).name), f.event("filename") },
		FileExtension: func(name legacy.Text) (legacy.Text, error) {
			if name.String() == "invalid" {
				return nil, errors.New("invalid FileInfo")
			}
			return x(path.Ext(name.String())), f.event("extension")
		},
		ContentLength:      func(file any) (int64, error) { return file.(*albumUploadTestFile).content, f.event("content-length") },
		StreamLength:       func(file any) (int64, error) { return file.(*albumUploadTestFile).stream, f.event("stream-length") },
		Lower:              legacy.CLRLowerZhCN,
		IndexOf:            func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil },
		StartsWith:         func(a, b legacy.Text) (bool, error) { return strings.HasPrefix(a.String(), b.String()), nil },
		IsNumeric:          legacy.CLRIsNumericZhCN,
		IsNotChinese:       legacy.CLRIsNotChineseZhCN,
		DangerousExtension: func(ext legacy.Text) (bool, error) { return ext.String() == ".asp", nil },
		ExtensionListed: func(list, ext legacy.Text) (bool, error) {
			return slices.Contains(strings.Split(list.String(), "|"), strings.TrimPrefix(ext.String(), ".")), nil
		},
		SafeUploadPath: func(dir, name legacy.Text) (legacy.Text, error) {
			return concatWAPGateText(dir, name), f.event("safe-path")
		},
		DatePath: func() (legacy.Text, error) {
			f.pathCalls++
			return x(fmt.Sprintf("2026/11/%02d/", f.pathCalls)), f.event("date-path")
		},
		ClockText: func() (legacy.Text, error) { return x("121314"), f.event("clock") },
		NewRandom: func() (WAPChromeRandom, error) { return albumUploadTestRandom{}, f.event("random") },
		ModelText: func(owner any, key string) (legacy.Text, error) {
			if key == "UpFileType" {
				return x("jpg|png|gif|zip"), f.event("model:" + key)
			}
			if owner == "user" && key == "nickname" {
				return x("member"), f.event("model:" + key)
			}
			return nil, fmt.Errorf("unexpected text property %s", key)
		},
		ModelNumber: func(owner any, key string) (int64, error) {
			if owner != "site" {
				t.Fatal(owner)
			}
			value, exists := f.numbers[key]
			if !exists {
				t.Fatal(key)
			}
			return value, f.event("model:" + key)
		},
		UpdateSpace: func(site legacy.Text, size int64) error {
			if site.String() != "1000" {
				t.Fatal(site)
			}
			if err := f.event("space"); err != nil {
				return err
			}
			f.spaces = append(f.spaces, size)
			return nil
		},
		Log: func(log WAPAlbumUploadLog) error {
			if err := f.event("log"); err != nil {
				return err
			}
			f.logs = append(f.logs, log)
			return nil
		},
		SaveAs: func(file any, target legacy.Text) error {
			if err := f.event("save"); err != nil {
				return err
			}
			f.saves = append(f.saves, target.String())
			return nil
		},
		Thumbnail: func(src, dst legacy.Text, width, height int32, mode legacy.Text) error {
			if err := f.event("thumbnail"); err != nil {
				return err
			}
			f.thumbs = append(f.thumbs, fmt.Sprintf("%d/%d/%s/%s", width, height, mode.String(), dst.String()))
			return nil
		},
		SiteDefault: func(owner any, slot int64) (legacy.Text, error) {
			return x(f.slots[slot]), f.event(fmt.Sprintf("slot:%d", slot))
		},
		Host: func() (legacy.Text, error) { return x("localhost:8080"), f.event("host") },
		Watermark: func(src, dst, host, logo legacy.Text, font int64, color legacy.Text) error {
			return f.event("watermark")
		},
		IsLockUser: func(site, user, class legacy.Text) (int64, error) {
			if site.String() != "1000" || user.String() != "42" || class.String() != "886" {
				t.Fatal(site, user, class)
			}
			return -1, f.event("lock")
		},
		NewAlbum: func(instance legacy.Text) (any, error) { return "album", f.event("new-album") },
		Now:      func() (legacy.CLRDateTimeValue, error) { return legacy.CLRDateTimeValue{}, f.event("now") },
		Insert: func(owner any, item *WAPAlbumBook) (int32, error) {
			if owner != "album" {
				t.Fatal(owner)
			}
			f.inserted = append(f.inserted, item)
			return 9, f.event("insert")
		},
		ActionUserDo: func(id int32) error {
			if id != 8 {
				t.Fatal(id)
			}
			return f.event("action")
		},
		ExceptionText: func(err error) (legacy.Text, error) { return x(err.Error()), nil },
	}
	return f
}

func (f *albumUploadFixture) event(name string) error {
	f.events = append(f.events, name)
	if f.fail == name {
		if f.failure != nil {
			return f.failure
		}
		return errors.New("failed " + name)
	}
	return nil
}

func TestWAPAlbumUploadEntryOrder(t *testing.T) {
	for _, action := range []string{"", "go", "class", "GOMOD"} {
		t.Run(action, func(t *testing.T) {
			f := newAlbumUploadFixture(t, true)
			f.v["action"] = action
			if err := LoadWAPAlbumUploadPage(f.s, f.p); err != nil {
				t.Fatal(err)
			}
			want := []string{"request:action", "request:page", "request:toclassid", "query", "login", "request:num", "request:smalltypeid", "new-classes", "classes", "new-subjects", "subjects"}
			if !slices.Equal(f.events, want) || f.s.Num != 1 || f.s.SmallTypeID.String() != "0" {
				t.Fatal(f.events, f.s)
			}
		})
	}
	for _, failure := range []string{"login", "num", "classes", "subjects"} {
		t.Run(failure, func(t *testing.T) {
			f := newAlbumUploadFixture(t, true)
			if failure == "num" {
				f.v["num"] = "not-int"
			} else {
				f.fail = failure
			}
			if err := LoadWAPAlbumUploadPage(f.s, f.p); err == nil || f.s.ERROR.String() != "" || slices.Contains(f.events, "mkdir") {
				t.Fatal(err, f.events, f.s.ERROR)
			}
		})
	}
}

func TestWAPAlbumUploadProfilesAndMapping(t *testing.T) {
	for _, reference := range []bool{false, true} {
		t.Run(fmt.Sprint(reference), func(t *testing.T) {
			f := newAlbumUploadFixture(t, reference)
			f.files = append(f.files, &albumUploadTestFile{"second.zip", 2049, 2049})
			f.s.Num = 2
			if err := SubmitWAPAlbumUpload(f.s, f.p); err != nil {
				t.Fatal(err)
			}
			wantSpace := []int64{51, 52}
			wantSize, title := "3", "\u76f8\u518c\u4e0a\u4f20"
			if reference {
				wantSpace, wantSize, title = []int64{52, 55}, "5", "????"
			}
			if f.s.INFO.String() != "OK" || !slices.Equal(f.spaces, wantSpace) || len(f.logs) != 3 || len(f.saves) != 2 || len(f.inserted) != 1 {
				t.Fatal(f.s.INFO, f.spaces, f.logs, f.saves, f.inserted)
			}
			item := f.inserted[0]
			if item.UserID != 1000 || item.MakerID != 42 || item.ClassID != 886 || item.Title.String() != " original title " || item.Author.String() != "member" || item.Ext.String() != "zip" || item.Size.String() != wantSize || item.IsCheck != 1 || item.IsHidden != 0 || item.SmallType != 0 || item.Replies != 0 || item.Clicks != 0 || item.HangBiaoShi != 0 {
				t.Fatal(item)
			}
			if item.File.String() != "upload/1000/2026/11/02/42_1213140.jpg|upload/1000/2026/11/04/42_1213141.zip|" || item.Image.String() != "upload/1000/2026/11/03/S42_1213140.jpg" || f.pathCalls != 4 || f.s.R.String() != "8765" {
				t.Fatal(item.File, item.Image, f.pathCalls, f.s.R)
			}
			if f.logs[0].Title.String() != title || f.logs[0].UserID.String() != "42" || f.logs[0].SiteID.String() != "1000" || f.logs[1].Path.String() != "album/"+item.Image.String() {
				t.Fatal(f.logs)
			}
			if reference != slices.Contains(f.events, "action") || reference != (f.s.FileImages.String() == item.File.String()) {
				t.Fatal(f.events, f.s.FileImages)
			}
		})
	}
}

func TestWAPAlbumUploadCountAndSize(t *testing.T) {
	for _, reference := range []bool{false, true} {
		for _, size := range []int64{0, 1, 1023, 1024, 1025} {
			t.Run(fmt.Sprintf("%t-%d", reference, size), func(t *testing.T) {
				f := newAlbumUploadFixture(t, reference)
				f.files[0].content, f.files[0].stream = size, size
				if err := SubmitWAPAlbumUpload(f.s, f.p); err != nil {
					t.Fatal(err)
				}
				if reference && size == 0 {
					if f.s.INFO.String() != "NULL" || len(f.spaces) != 0 || len(f.inserted) != 0 {
						t.Fatal(f.s.INFO, f.events)
					}
					return
				}
				want := size / 1024
				if reference {
					want = (size + 1023) / 1024
				}
				if f.inserted[0].Size.String() != fmt.Sprint(want) || f.spaces[0] != 50+want {
					t.Fatal(f.inserted, f.spaces)
				}
			})
		}
		for _, requested := range []int32{-1, 0, 1, 2, 10, 99} {
			t.Run(fmt.Sprintf("%t-count-%d", reference, requested), func(t *testing.T) {
				f := newAlbumUploadFixture(t, reference)
				f.s.Num = requested
				f.files = []*albumUploadTestFile{{"1.zip", 1024, 1024}, {"2.zip", 1024, 1024}}
				if err := SubmitWAPAlbumUpload(f.s, f.p); err != nil {
					t.Fatal(err)
				}
				want := 2
				if reference && requested <= 1 {
					want = 1
				}
				if len(f.saves) != want {
					t.Fatal(f.saves)
				}
			})
		}
	}
}

func TestWAPAlbumUploadRejectAfterFileEffects(t *testing.T) {
	for _, reference := range []bool{false, true} {
		for _, rejection := range []string{"title", "format", "lock", "MAXFILE", "NOTSPACE", "EXTERR"} {
			t.Run(fmt.Sprintf("%t-%s", reference, rejection), func(t *testing.T) {
				f := newAlbumUploadFixture(t, reference)
				want := rejection
				switch rejection {
				case "title":
					f.v["book_title"], want = "ab", "NULL"
				case "format":
					f.v["book_title"], want = "abc$(", "ERR_FORMAT"
				case "lock":
					f.p.IsLockUser = func(_, _, _ legacy.Text) (int64, error) { return 0, nil }
					want = "LOCK"
				case "MAXFILE":
					f.numbers["MaxFileSize"] = 0
				case "NOTSPACE":
					f.numbers["sitespace"] = 0
				case "EXTERR":
					f.files[0].name = "file.asp"
				}
				if err := SubmitWAPAlbumUpload(f.s, f.p); err != nil {
					t.Fatal(err)
				}
				writes := 1
				if rejection == "EXTERR" || reference && (rejection == "MAXFILE" || rejection == "NOTSPACE") {
					writes = 0
				}
				if f.s.INFO.String() != want || len(f.spaces) != writes || len(f.saves) != writes || len(f.inserted) != 0 {
					t.Fatal(f.s.INFO, f.spaces, f.saves, f.inserted)
				}
			})
		}
	}
}

func TestWAPAlbumUploadPartialFailures(t *testing.T) {
	for _, failure := range []string{"space", "log", "save", "thumbnail", "insert", "action"} {
		t.Run(failure, func(t *testing.T) {
			f := newAlbumUploadFixture(t, true)
			f.fail = failure
			if err := SubmitWAPAlbumUpload(f.s, f.p); err != nil {
				t.Fatal(err)
			}
			if f.s.ERROR.String() != "Operation failed." {
				t.Fatal(f.s.ERROR)
			}
			if failure == "action" && f.s.INFO.String() != "OK" {
				t.Fatal(f.s.INFO)
			}
			if failure == "insert" || failure == "action" {
				if len(f.inserted) != 1 || len(f.saves) != 1 || len(f.logs) != 2 || f.s.FileImages.String() == "" {
					t.Fatal(f.events)
				}
			}
			if failure != "space" && len(f.spaces) != 1 {
				t.Fatal(f.spaces)
			}
			if failure == "save" && len(f.logs) != 1 {
				t.Fatal(f.logs)
			}
		})
	}
	for _, reference := range []bool{false, true} {
		t.Run(fmt.Sprintf("pending-%t", reference), func(t *testing.T) {
			f := newAlbumUploadFixture(t, reference)
			f.fail, f.failure = "save", ErrWAPAlbumUploadPending
			if err := SubmitWAPAlbumUpload(f.s, f.p); !errors.Is(err, ErrWAPAlbumUploadPending) || f.s.ERROR.String() != "" || len(f.spaces) != 1 || len(f.logs) != 1 {
				t.Fatal(err, f.s.ERROR, f.events)
			}
		})
	}
}

func TestWAPAlbumUploadBrokenFilenameKeepsPriorExtension(t *testing.T) {
	for _, name := range []string{"", "invalid"} {
		t.Run(name, func(t *testing.T) {
			f := newAlbumUploadFixture(t, true)
			f.s.Num = 2
			f.files = append(f.files, &albumUploadTestFile{name, 1024, 1024})
			if err := SubmitWAPAlbumUpload(f.s, f.p); err != nil || f.s.INFO.String() != "OK" || len(f.saves) != 1 || f.inserted[0].Ext.String() != "jpg" {
				t.Fatal(err, f.s.INFO, f.inserted)
			}
		})
	}
	for _, reference := range []bool{false, true} {
		t.Run(fmt.Sprintf("no-files-%t", reference), func(t *testing.T) {
			f := newAlbumUploadFixture(t, reference)
			f.files = nil
			if err := SubmitWAPAlbumUpload(f.s, f.p); err != nil || f.s.INFO.String() != "OK" || len(f.inserted) != 1 || f.inserted[0].Size.String() != "0" || !slices.Contains(f.events, "mkdir") {
				t.Fatal(err, f.s.INFO, f.events)
			}
		})
	}
}

func TestWAPAlbumUploadImageBranches(t *testing.T) {
	for _, dimensions := range [][2]string{{"100", "60"}, {"100", ""}, {"", "60"}, {"bad", ""}} {
		t.Run(fmt.Sprint(dimensions), func(t *testing.T) {
			f := newAlbumUploadFixture(t, true)
			f.v["swidth"], f.v["sheight"] = dimensions[0], dimensions[1]
			if err := SubmitWAPAlbumUpload(f.s, f.p); err != nil {
				t.Fatal(err)
			}
			if dimensions[0] == "bad" {
				if f.s.ERROR.String() != "Operation failed." || len(f.saves) != 1 || len(f.thumbs) != 0 || len(f.inserted) != 0 {
					t.Fatal(f.events, f.s.ERROR)
				}
				return
			}
			if len(f.thumbs) != 2 || !strings.HasPrefix(f.thumbs[1], "130/0/W/") {
				t.Fatal(f.thumbs)
			}
		})
	}
	f := newAlbumUploadFixture(t, true)
	f.slots[4], f.slots[13], f.slots[12], f.slots[16] = "1", "bad", "/logo.png", "FAE264"
	if err := SubmitWAPAlbumUpload(f.s, f.p); err != nil || !slices.Contains(f.events, "watermark") {
		t.Fatal(err, f.events)
	}
	if strings.Index(strings.Join(f.events, ","), "watermark") > strings.Index(strings.Join(f.events, ","), "thumbnail") {
		t.Fatal("watermark ran after first thumbnail", f.events)
	}
}
