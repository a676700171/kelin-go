package auth

import (
	"errors"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPLinkAddLatestHTTPDBReturnDoesNotClaimFileConfirmation(t *testing.T) {
	for _, fileConfirmed := range []bool{true, false} {
		_, s, p := latestLinkAddFixture(t)
		p.Uploads.UpdateSpace = func(legacy.Text, int64) (WAPLinkAddUploadReceipt, error) {
			return WAPLinkAddUploadReceipt{Stage: "link-quota-return", Attempted: true}, nil
		}
		p.Uploads.UploadLog = func(legacy.Text, legacy.Text, legacy.Text, legacy.Text, legacy.Text, int64, legacy.Text, legacy.Text) (WAPLinkAddUploadReceipt, error) {
			return WAPLinkAddUploadReceipt{Stage: "link-log-return", Attempted: true}, nil
		}
		p.Uploads.SaveAs = func(WAPLinkAddUploadFile, legacy.Text) (WAPLinkAddUploadReceipt, error) {
			return WAPLinkAddUploadReceipt{Stage: "link-file-save", Attempted: true, Confirmed: fileConfirmed}, nil
		}
		err := LoadWAPLinkAddLatestPage(s, p)
		if fileConfirmed {
			if err != nil || s.INFO.String() != "OK" || len(s.UploadReceipts) != 3 || s.UploadReceipts[0].Confirmed || s.UploadReceipts[1].Confirmed || !s.UploadReceipts[2].Confirmed {
				t.Fatal(s.INFO, s.UploadReceipts, err)
			}
		} else if !errors.Is(err, ErrWAPLinkPending) || s.INFO.String() == "OK" {
			t.Fatal(s.INFO, err)
		}
	}
}
