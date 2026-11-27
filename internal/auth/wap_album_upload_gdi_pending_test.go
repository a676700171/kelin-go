package auth

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPAlbumUploadGDIPendingPrefixes(t *testing.T) {
	for _, profile := range []string{"F", "S"} {
		for _, stage := range []string{"resize", "watermark", "thumbnail"} {
			for _, classifier := range []string{"nil", "false"} {
				t.Run(profile+"-"+stage+"-"+classifier, func(t *testing.T) {
					for _, failure := range []error{
						legacy.ErrWAPGDIPending,
						fmt.Errorf("wrapped image: %w", legacy.ErrWAPGDIPending),
						&legacy.WAPGDIStatusPending{Stage: "native-image", Status: 2},
						fmt.Errorf("wrapped color: %w", legacy.ErrWAPWatermarkColorPending),
					} {
						f := newAlbumUploadFixture(t, profile == "S")
						f.s.Num = 2
						f.files = []*albumUploadTestFile{{"one.PNG", 1025, 1025}, {"two.PNG", 1025, 1025}}
						f.s.ERROR = legacy.TextFromString("old-error")
						f.failure, f.fail = failure, "thumbnail"
						if classifier == "false" {
							f.p.IsPending = func(error) bool { return false }
						}
						if stage == "resize" {
							f.v["swidth"] = "200"
						}
						if stage == "watermark" {
							f.fail = "watermark"
							f.slots[4], f.slots[12], f.slots[13], f.slots[16] = "1", "", "18", "FAE264"
						}
						thumbnail, watermark := f.p.Thumbnail, f.p.Watermark
						f.p.Thumbnail = func(src, dst legacy.Text, width, height int32, mode legacy.Text) error {
							if f.fail == "thumbnail" {
								f.s.INFO = legacy.TextFromString("old-info")
							}
							return thumbnail(src, dst, width, height, mode)
						}
						f.p.Watermark = func(src, dst, host, logo legacy.Text, font int64, color legacy.Text) error {
							f.s.INFO = legacy.TextFromString("old-info")
							return watermark(src, dst, host, logo, font, color)
						}
						f.p.ExceptionText = func(error) (legacy.Text, error) {
							t.Fatal("Pending was formatted as an ordinary upload error")
							return nil, nil
						}
						err := SubmitWAPAlbumUpload(f.s, f.p)
						if err != failure || !errors.Is(err, legacy.ErrWAPGDIPending) || f.s.ERROR.String() != "old-error" || f.s.INFO.String() != "old-info" {
							t.Fatalf("Pending identity/state lost: %v / %v", failure, err)
						}
						if len(f.spaces) != 1 || len(f.logs) != 1 || len(f.saves) != 1 || len(f.thumbs) != 0 || len(f.inserted) != 0 || f.s.Image.String() != "" {
							t.Fatalf("committed prefix or later effects differ: %v", f.events)
						}
						space, log, save, stop := slices.Index(f.events, "space"), slices.Index(f.events, "log"), slices.Index(f.events, "save"), slices.Index(f.events, f.fail)
						if space < 0 || space >= log || log >= save || save >= stop || stop != len(f.events)-1 {
							t.Fatalf("file prefix/order differs: %v", f.events)
						}
						for _, forbidden := range []string{"file:1", "new-album", "lock", "insert", "action"} {
							if slices.Contains(f.events, forbidden) {
								t.Fatal("continued after Pending", forbidden)
							}
						}
					}
				})
			}
		}
	}
	for _, profile := range []string{"F", "S"} {
		t.Run(profile+"-ordinary", func(t *testing.T) {
			f := newAlbumUploadFixture(t, profile == "S")
			f.fail, f.failure = "thumbnail", errors.New("ordinary image failure")
			calls := 0
			f.p.ExceptionText = func(err error) (legacy.Text, error) {
				calls++
				if err != f.failure {
					t.Fatal("ordinary cause changed")
				}
				return legacy.TextFromString("original formatted error"), nil
			}
			if err := SubmitWAPAlbumUpload(f.s, f.p); err != nil {
				t.Fatal(err)
			}
			want, wantCalls := "original formatted error", 1
			if profile == "S" {
				want, wantCalls = "Operation failed.", 0
			}
			if f.s.ERROR.String() != want || calls != wantCalls || len(f.saves) != 1 || len(f.logs) != 1 || len(f.inserted) != 0 {
				t.Fatal("ordinary error branch or committed prefix changed")
			}
		})
	}
}
