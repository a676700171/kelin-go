package repository

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type uploadAddCatchRandom struct{}

func (uploadAddCatchRandom) NextRange(int, int) (int, error) { return 5000, nil }

// Only AddUpload is real here. Accounting, logs and saved files are event fakes;
// the SQL mock accepts no command, proving overflow reaches the page catch first.
func TestWAPAlbumUploadAddProviderOverflowCatchAfterSavedEffects(t *testing.T) {
	for _, reference := range []bool{false, true} {
		name := "F"
		if reference {
			name = "S"
		}
		t.Run(name, func(t *testing.T) {
			x := legacy.TextFromString
			connection, _ := userVisitReadTestConnection(t)
			runtime := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
				if instance.String() != "saved-controller" {
					t.Fatal(instance)
				}
				return connection, nil
			}}
			s := auth.NewWAPAlbumUploadState(x("saved-controller"), x(""))
			s.SiteID, s.UserID, s.ClassID, s.SmallTypeID = x("1000"), x("42"), x("886"), x("0")
			s.Site, s.User = "site", "member"
			var events []string
			requests := map[string]string{"book_title": "original title", "book_content": "body", "toclassid": "886", "ishidden": "32768"}
			p := auth.WAPAlbumUploadPageSteps{
				ReferenceTemplate:  reference,
				RequestValue:       func(key legacy.Text) (legacy.Text, error) { return x(requests[key.String()]), nil },
				MapPath:            func(v legacy.Text) (legacy.Text, error) { return x("D:/synthetic/" + v.String()), nil },
				DirectoryExists:    func(legacy.Text) (bool, error) { return true, nil },
				DatePath:           func() (legacy.Text, error) { return x("2026/11/11/"), nil },
				ClockText:          func() (legacy.Text, error) { return x("010203"), nil },
				NewRandom:          func() (auth.WAPChromeRandom, error) { return uploadAddCatchRandom{}, nil },
				Files:              func() (any, error) { return "collection", nil },
				FileCount:          func(any) (int32, error) { return 1, nil },
				FileAt:             func(any, int32) (any, error) { return "file", nil },
				FileName:           func(any) (legacy.Text, error) { return x("raw.zip"), nil },
				FileExtension:      func(legacy.Text) (legacy.Text, error) { return x(".zip"), nil },
				ContentLength:      func(any) (int64, error) { return 1024, nil },
				StreamLength:       func(any) (int64, error) { return 1024, nil },
				Lower:              func(v legacy.Text) (legacy.Text, error) { return x(strings.ToLower(v.String())), nil },
				IndexOf:            func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil },
				IsNumeric:          legacy.CLRIsNumericZhCN,
				IsNotChinese:       func(legacy.Text) (bool, error) { return true, nil },
				DangerousExtension: func(legacy.Text) (bool, error) { return false, nil },
				ExtensionListed: func(list, ext legacy.Text) (bool, error) {
					return list.String() == "zip" && ext.String() == ".zip", nil
				},
				SafeUploadPath: func(dir, file legacy.Text) (legacy.Text, error) { return x(dir.String() + file.String()), nil },
				ModelText: func(owner any, key string) (legacy.Text, error) {
					if owner == "site" && key == "UpFileType" {
						return x("zip"), nil
					}
					if owner == "member" && key == "nickname" {
						return x("member"), nil
					}
					t.Fatal(owner, key)
					return nil, nil
				},
				ModelNumber: func(owner any, key string) (int64, error) {
					if owner != "site" {
						t.Fatal(owner)
					}
					switch key {
					case "myspace":
						return 0, nil
					case "sitespace", "MaxFileSize":
						return 100, nil
					case "isCheck":
						return 1, nil
					}
					t.Fatal(key)
					return 0, nil
				},
				UpdateSpace: func(legacy.Text, int64) error { events = append(events, "space"); return nil },
				Log:         func(auth.WAPAlbumUploadLog) error { events = append(events, "log"); return nil },
				SaveAs:      func(any, legacy.Text) error { events = append(events, "save"); return nil },
				Thumbnail: func(legacy.Text, legacy.Text, int32, int32, legacy.Text) error {
					events = append(events, "thumbnail")
					return nil
				},
				SiteDefault: func(any, int64) (legacy.Text, error) { return x("0"), nil },
				IsLockUser:  func(legacy.Text, legacy.Text, legacy.Text) (int64, error) { return -1, nil },
				NewAlbum: func(instance legacy.Text) (any, error) {
					events = append(events, "album")
					return runtime.NewAlbumBookViewBLL(instance, false, reference)
				},
				Now: func() (legacy.CLRDateTimeValue, error) {
					return legacy.CLRDateTimeValue{Ticks: replyCivilTicks(2026, 11, 11)}, nil
				},
				Insert: func(owner any, item *auth.WAPAlbumBook) (int32, error) {
					events = append(events, "insert")
					if item.IsHidden != 32768 {
						t.Fatal(item.IsHidden)
					}
					id, err := owner.(*WAPAlbumBookViewBLL).AddUpload(context.Background(), item)
					if !errors.Is(err, legacy.ErrCLROverflow) || errors.Is(err, auth.ErrWAPAlbumUploadPending) {
						t.Fatal("overflow marked unfinished", err)
					}
					return id, err
				},
				ActionUserDo: func(int32) error { t.Fatal("Action8 ran after failed Add"); return nil },
				ExceptionText: func(err error) (legacy.Text, error) {
					events = append(events, "exception")
					return x("ordinary overflow"), nil
				},
			}
			err := auth.SubmitWAPAlbumUpload(s, p)
			wantEvents := []string{"space", "log", "save", "thumbnail", "log", "album", "insert"}
			wantError := "Operation failed."
			if !reference {
				wantEvents = append(wantEvents, "exception")
				wantError = "ordinary overflow"
			}
			if err != nil || s.ERROR.String() != wantError || s.INFO.String() != "" || s.Image.String() == "" || !reflect.DeepEqual(events, wantEvents) {
				t.Fatal(err, s.ERROR, s.INFO, s.Image, events)
			}
		})
	}
}
