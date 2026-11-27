package auth

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPDomainOriginal8152ErrorToStringCaptured(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_domain_error_delta.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "6D12AF9DFBAA0CF8FA16019B1059B91370BBCFA1DBFC7573425B1C6F2A77DC6D" {
		t.Fatal("unchanged native Domain error delta required", err)
	}
	type text struct {
		Text  string   `json:"text"`
		UTF16 []uint16 `json:"utf16"`
	}
	var receipt struct {
		Complete bool   `json:"complete"`
		Action   string `json:"action"`
		Records  []struct {
			Show    string `json:"show_all_error"`
			Drop    bool   `json:"drop_absence_verified"`
			Capture struct {
				Raw       text `json:"raw"`
				Error     text `json:"error"`
				Preserved bool `json:"original_frames_preserved"`
				Rethrown  bool `json:"exception_rethrown"`
			} `json:"capture"`
		} `json:"records"`
	}
	if err := json.Unmarshal(raw, &receipt); err != nil || !receipt.Complete || receipt.Action != "Execute" || len(receipt.Records) != 2 {
		t.Fatal("native delta receipt shape", err)
	}
	for i, record := range receipt.Records {
		t.Run(record.Show, func(t *testing.T) {
			if record.Show != fmt.Sprint(i) || !record.Drop || !record.Capture.Preserved || record.Capture.Rethrown {
				t.Fatal("native capture/cleanup boundary changed")
			}
			input := legacy.Text(record.Capture.Raw.UTF16)
			if !slices.Equal(input, legacy.TextFromString(record.Capture.Raw.Text)) || !slices.Equal(record.Capture.Error.UTF16, []uint16(legacy.TextFromString(record.Capture.Error.Text))) {
				t.Fatal("native UTF16 and JSON string differ")
			}
			for _, frame := range []string{"SqlCommand.ExecuteNonQuery", "DbHelperSQL.ExecuteQuery", "user_DAL.UpdateSQL", "user_BLL.UpdateSQL", "ClientConnectionId:"} {
				if !strings.Contains(input.String(), frame) {
					t.Fatal("original stack/dynamic line omitted", frame)
				}
			}
			reads := 0
			got, err := ErrorToWAPString(input, func(key legacy.Text) (legacy.Text, error) {
				reads++
				if key.String() != "KL_ShowAllError" {
					t.Fatal("unexpected formatter setting", key)
				}
				return legacy.TextFromString(record.Show), nil
			})
			if err != nil || reads != 1 || !slices.Equal(got, record.Capture.Error.UTF16) {
				t.Fatal("original native error UTF16 mismatch", err, reads)
			}
			if record.Show == "0" && !strings.HasSuffix(got.String(), "\r<br/>") {
				t.Fatal("original lone CR was normalized")
			}
		})
	}
}
