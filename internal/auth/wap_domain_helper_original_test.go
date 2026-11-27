package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPDomainIsExistStringOriginalFrameworkCorpus(t *testing.T) {
	raw, err := os.ReadFile("../render/testdata/csharp_wap_modify_domain_render.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "4AB69FF71C4EDBE01227552A77822F38DBF4596631E4BFF45E02BA5F5211E140" {
		t.Fatal("pinned domain helper receipt differs", err)
	}
	var data struct {
		Manifest struct {
			Source string `json:"helper_source_sha256"`
			Audit  struct {
				Helper struct {
					Unknown  int `json:"unknown_calls"`
					Handlers int
				}
			}
		}
		Cases []struct {
			Search, Key legacy.Text
			Value       bool
			Exception   string
		} `json:"helper_cases"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	if data.Manifest.Source != "C2B62ED9E7A0419FEA74C8D0680D132CB90540DFC5EDFBEAABE04C9E534016C5" || data.Manifest.Audit.Helper.Unknown != 0 || data.Manifest.Audit.Helper.Handlers != 0 || len(data.Cases) != 15 {
		t.Fatal("pure original helper accounting differs")
	}
	culture := testRuntimeWAPCulture(t)
	for i, v := range data.Cases {
		got, err := WAPDomainIsExistString(v.Search, v.Key, culture.IndexOf)
		switch v.Exception {
		case "":
			if err != nil || got != v.Value {
				t.Fatalf("case %d result=%v error=%v expected=%v", i, got, err, v.Value)
			}
		case "System.NullReferenceException":
			if !errors.Is(err, legacy.ErrCLRNullString) {
				t.Fatal(i, err)
			}
		case "System.IndexOutOfRangeException":
			if !errors.Is(err, ErrWAPDomainStringSplitIndex) {
				t.Fatal(i, err)
			}
		default:
			t.Fatal("uncaptured helper exception", i, v.Exception)
		}
	}
}
