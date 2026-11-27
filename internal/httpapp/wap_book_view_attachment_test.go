package httpapp

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestBookViewAttachmentBindingLazySavedOwnerAndCommonPermissions(t *testing.T) {
	for _, nonempty := range []bool{false, true} {
		t.Run(map[bool]string{false: "nil-list", true: "cross-site-row"}[nonempty], func(t *testing.T) {
			f := runtimeWAPRender(t)
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			resolves := 0
			f.WAPBLL = &repository.WAPBLLRuntime{Resolve: func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
				resolves++
				if instance.String() != "saved-attachment-instance" {
					t.Fatal("attachment constructor lost instance", instance)
				}
				return &repository.WAPBLLConnection{CommandDB: db}, nil
			}}
			text := legacy.TextFromString
			s, err := auth.NewWAPBookViewState(func(legacy.Text) (legacy.Text, error) { return text("1"), nil })
			if err != nil {
				t.Fatal(err)
			}
			s.InstanceName, s.SiteID, s.ClassID, s.ID = text("saved-attachment-instance"), text("1000"), text("42"), text("101")
			s.UserID, s.SID, s.HTTPStart, s.Content = text("0"), text("sid"), text("/"), text("intro[go]secret")
			s.Book.IsDown, s.Book.ViewType = 1, 1
			s.Class = auth.NewWAPClassModel()
			s.Class.SmallImg = text(strings.Repeat("|", 17) + "0002|03")
			site := auth.NewWAPUserModel()
			site.SiteMoneyName, site.SaveUpFilesPath = text("coin"), text("original-path")
			s.Site = site
			columns := strings.Split("ID,siteid,userid,book_id,book_title,book_ext,book_size,book_type,book_file,book_content,book_click,platform,screen,serial,manual", ",")
			rows := sqlmock.NewRows(columns)
			if nonempty {
				// The original attachment lookup does not include siteid.
				rows.AddRow(int64(9), int64(1001), int64(8), int64(101), "attached", "zip", "1KB", "BBS ", "file.zip", "description", int64(2), "", "", "", "")
			}
			mock.ExpectQuery("^SELECT .* FROM `wap2_attachment` WHERE `book_id`=CAST\\(\\? AS DECIMAL\\(38,0\\)\\) ORDER BY `ID` ASC$").WithArgs(int64(101)).WillReturnRows(rows).RowsWillBeClosed()
			user, ad, bbs := new(int), new(int), new(int)
			stop := errors.New("cache boundary")
			calls := 0
			attachmentContent := ""
			body := auth.WAPBookViewBodySteps{IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf}
			p := f.bindBookViewCharge(context.Background(), s, bbs, nil, auth.WAPHomepageSteps{}, body, auth.WAPBookViewChargeSteps{
				AfterStore: func(frame *auth.WAPBookViewState, _ string, value any, offset int) error {
					if frame != s {
						t.Fatal("attachment store copied frame")
					}
					if offset == 0x3ebc {
						attachmentContent = value.(legacy.Text).String()
					}
					return nil
				},
				CachePolicy: func(frame *auth.WAPBookViewState, gotUser, gotAd any) error {
					if frame != s || gotUser != user || gotAd != ad {
						t.Fatal("common permissions changed owners")
					}
					calls++
					return stop
				},
			})
			if resolves != 0 || calls != 0 || p.Attachment == nil || p.Purchase != nil {
				t.Fatal("binding executed DAL or enabled an incomplete purchase", resolves, calls)
			}
			if err := auth.LoadWAPBookViewChargeGate(s, user, ad, p); err != stop || resolves != 1 || calls != 1 {
				t.Fatal("attachment/common gate did not retain saved owner and order", err, resolves, calls)
			}
			if nonempty {
				if !strings.Contains(attachmentContent, "(\u62630002\u4e2acoin/\u900103\u4e2acoin)") || !strings.Contains(attachmentContent, "download.aspx?") || !strings.Contains(attachmentContent, "attached.zip") {
					t.Fatal("original raw label/cross-site attachment was lost", attachmentContent)
				}
			} else if attachmentContent != "intro[go]secret" {
				t.Fatal("nil attachment list invented output", attachmentContent)
			}
			if s.Content.String() != "intro<br/>{\u6b64\u5904\u5185\u5bb9\u9700\u8981\u767b\u5f55\u624d\u80fd\u67e5\u770b}" {
				t.Fatal("attachment exposed restricted content", s.Content)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestBookViewAttachmentStoragePendingStaysOutsideBusinessCatch(t *testing.T) {
	f := runtimeWAPRender(t)
	p := f.bindBookViewBody(context.Background(), nil, nil, auth.WAPHomepageSteps{}, auth.WAPBookViewBodySteps{})
	for _, err := range []error{repository.ErrWAPAttachmentStoragePending, auth.ErrWAPAttachmentListPending} {
		if p.IsPending == nil || !p.IsPending(err) {
			t.Fatal("unfinished attachment entered fabricated CLR business catch", err)
		}
	}
}
