package httpapp

import (
	"context"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/legacy"
)

func TestOriginalConfiguredAllowIPUsesActualLocalAndExampleSettings(t *testing.T) {
	for _, path := range []string{"../../config/local.yaml", "../../config/config.example.yaml"} {
		t.Run(path, func(t *testing.T) {
			cfg, err := config.Load(path)
			if err != nil {
				t.Fatal(err)
			}
			value := cfg.Legacy.AppSettings["KL_Allow_IP"]
			if value == nil || *value != allowIPOriginalRanges20261107 {
				t.Fatal("original AllowIP configuration missing or changed")
			}
			settings, err := legacy.NewAppSettings(cfg.Legacy.AppSettings)
			if err != nil {
				t.Fatal(err)
			}
			flow := LegacyFlow{WAPSettings: settings, WAPCache: &auth.WAPCacheRuntime{}}
			_, mobile := flow.wapMobileAccess()
			frame := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState()}
			charge := flow.bindBookViewCharge(context.Background(), frame, nil, nil,
				auth.WAPHomepageSteps{}, auth.WAPBookViewBodySteps{}, auth.WAPBookViewChargeSteps{})
			for _, leaf := range []allowIPBoundLeaf20261107{{"mobile", mobile}, {"book-view", charge.AllowIP}} {
				for _, c := range []struct {
					ip   string
					want bool
				}{{"192.0.2.31", true}, {"192.0.2.58", false}, {"127.0.0.1", false}} {
					got, err := leaf.call(legacy.TextFromString(c.ip))
					if err != nil || got != c.want {
						t.Fatal("formal configuration changed original IP conversion", leaf.name, c.ip, got, err)
					}
				}
			}
		})
	}
}
