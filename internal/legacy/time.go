package legacy

import (
	_ "embed"
	"time"
)

//go:embed testdata/Asia_Shanghai.tzif
var shanghaiTZ []byte

var shanghai = func() *time.Location {
	zone, err := time.LoadLocationFromTZData("Asia/Shanghai", shanghaiTZ)
	if err != nil {
		panic("embedded Asia/Shanghai timezone unavailable")
	}
	return zone
}()

// Shanghai is the single business timezone on both Windows and Ubuntu.
func Shanghai() *time.Location { return shanghai }

func BusinessNow() time.Time { return time.Now().In(shanghai) }
