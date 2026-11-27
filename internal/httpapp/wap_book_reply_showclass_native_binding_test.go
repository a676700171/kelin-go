package httpapp

import (
	"context"
	"slices"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPBookReplyShowClassNativeDefaultBinding(t *testing.T) {
	showAll := "1"
	settings, err := legacy.NewAppSettings(map[string]*string{"KL_ShowAllError": &showAll})
	if err != nil {
		t.Fatal(err)
	}
	var expected legacy.Text
	for _, item := range readBookReplyShowClassNativeCases(t) {
		if item.Name == "native-showclass-null-class" {
			expected = item.Error
		}
	}
	if expected == nil {
		t.Fatal("missing native null-class ERROR")
	}
	for _, throughAdd := range []bool{false, true} {
		t.Run(map[bool]string{false: "showclass", true: "add-continuation"}[throughAdd], func(t *testing.T) {
			s := newBookReplyShowClassBindingFrame(t)
			s.Class = nil
			f := LegacyFlow{WAPSettings: settings}
			request := func(legacy.Text) (legacy.Text, error) {
				t.Fatal("null getter reached request")
				return nil, nil
			}
			if throughAdd {
				p := f.bindBookReplyAdd(context.Background(), s, nil, auth.WAPHomepageSteps{}, nil, auth.WAPBookReplyAddSteps{
					RequestValue: request,
					Observe: func(*auth.WAPBookReplyEvent) error {
						t.Fatal("Add observer leaked into ShowClass")
						return nil
					},
				})
				err = p.ShowClass(s)
			} else {
				p := f.bindBookReplyShowClass(context.Background(), nil, auth.WAPHomepageSteps{}, auth.WAPBookReplyShowClassSteps{RequestValue: request})
				err = auth.LoadWAPBookReplyShowClass(s, p)
			}
			if err != nil || !slices.Equal(s.ERROR, expected) {
				t.Fatal("default binding lost native ShowClass ERROR", err, s.ERROR.String())
			}
		})
	}
}
