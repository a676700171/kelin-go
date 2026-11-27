package legacy

import (
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"testing"
	"time"
)

func TestFrameworkRandomAgainstOriginalCLR(t *testing.T) {
	data, err := os.ReadFile("testdata/csharp_session_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Randoms []struct {
			Seed   int32
			Values []int
		}
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Randoms) != 6 {
		t.Fatal("missing CLR Random vectors")
	}
	for _, c := range fixture.Randoms {
		t.Run(strconv.FormatInt(int64(c.Seed), 10), func(t *testing.T) {
			r := NewFrameworkRandom(c.Seed)
			for i, want := range c.Values {
				if got := r.LoginNonce(); got != want {
					t.Fatalf("sample %d: %d != %d", i, got, want)
				}
			}
		})
	}
}

func TestLegacyYearNotGoDateNormalization(t *testing.T) {
	zone := Shanghai()
	for _, c := range []struct {
		year  int
		month time.Month
		day   int
		want  int
	}{
		{2024, time.February, 29, 28}, {2023, time.February, 28, 28}, {2024, time.January, 31, 31},
	} {
		now := time.Date(c.year, c.month, c.day, 14, 15, 16, 123400, zone)
		got, err := AddLegacyYear(now)
		if err != nil || got.Year() != c.year+1 || got.Month() != c.month || got.Day() != c.want ||
			got.Hour() != now.Hour() || got.Nanosecond() != now.Nanosecond() || got.Location() != zone {
			t.Fatalf("wrong AddYears: %v %v", got, err)
		}
	}
	for _, year := range []int{0, 9999} {
		if _, err := AddLegacyYear(time.Date(year, 1, 1, 0, 0, 0, 0, zone)); !errors.Is(err, ErrLegacyDateRange) {
			t.Fatal("missing date bounds failure")
		}
	}
}
