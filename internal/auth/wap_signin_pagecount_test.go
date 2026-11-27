package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"slices"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPSigninPageCountNative(t *testing.T) {
	data, err := os.ReadFile(`D:\kelin-go-runtime\layout-signin-pagecount-clr2-b3ee3bff151948bfb3cfada994d4c0ef\native.stdout.json`)
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(data)
	if hex.EncodeToString(hash[:]) != "5ee4ca05d9749a7403ab6d303751a880247adf26371bf6a66d1330ce45419c88" {
		t.Fatal("saved CLR2 PageCount16 evidence differs")
	}
	type doubleInfo struct {
		Bits  string
		IsNaN bool `json:"is_nan"`
	}
	var native struct {
		Complete bool
		Runtime  string `json:"runtime_version"`
		X64      bool   `json:"is_64bit_process"`
		Cases    []struct {
			ID, Total, Size, Result string
			Completed               bool       `json:"conversion_completed"`
			TotalDouble             doubleInfo `json:"total_double"`
			SizeDouble              doubleInfo `json:"size_double"`
			Quotient                doubleInfo
			Ceiling                 doubleInfo
		}
	}
	if err := json.Unmarshal(data, &native); err != nil || !native.Complete || native.Runtime != "2.0.50727.9179" || !native.X64 || len(native.Cases) != 16 {
		t.Fatal("native envelope differs", err)
	}
	seen := map[string]bool{}
	for _, test := range native.Cases {
		if seen[test.ID] {
			t.Fatal("duplicate native test")
		}
		seen[test.ID] = true
		t.Run(test.ID, func(t *testing.T) {
			parse := func(text string) int64 {
				n, err := strconv.ParseInt(text, 10, 64)
				if err != nil || strconv.FormatInt(n, 10) != text {
					t.Fatal("noncanonical native integer", text, err)
				}
				return n
			}
			total, size, want := parse(test.Total), parse(test.Size), parse(test.Result)
			if !test.Completed {
				t.Fatal("native conversion was not observed")
			}
			got, err := WAPSigninPageCountCLR2X64(total, size)
			if err != nil || got != want {
				t.Fatal("Go/native PageCount differs", got, want, err)
			}
			checkBits := func(got float64, text string) {
				want, err := strconv.ParseUint(text, 16, 64)
				if err != nil || math.Float64bits(got) != want {
					t.Fatal("binary64 intermediate differs", text, err)
				}
			}
			checkBits(float64(total), test.TotalDouble.Bits)
			checkBits(float64(size), test.SizeDouble.Bits)
			quotient := float64(total) / float64(size)
			if test.Quotient.IsNaN {
				if !math.IsNaN(quotient) {
					t.Fatal("native quotient NaN changed")
				}
			} else {
				checkBits(quotient, test.Quotient.Bits)
			}
			ceiling := math.Ceil(quotient)
			if test.Ceiling.IsNaN {
				if !math.IsNaN(ceiling) {
					t.Fatal("native NaN changed")
				}
			} else {
				checkBits(ceiling, test.Ceiling.Bits)
			}
		})
	}
}

func TestWAPSigninPageCountProducer(t *testing.T) {
	for _, branch := range []string{"New", "FengYun"} {
		t.Run(branch, func(t *testing.T) {
			in := WAPSigninRenderInput{SiteID: legacy.TextFromString("1000"), SID: legacy.TextFromString("raw&sid"),
				Action: legacy.TextFromString("index"), Mod: legacy.TextFromString(branch), Page: 2, Total: 7, Size: 3,
				Models: []*WAPSigninModel{}, Rows: legacy.Text{}, Pager: legacy.Text{}}
			if branch == "FengYun" {
				in.Models = nil
			}
			roleReads, countReads, versionReads := 0, 0, 0
			steps := WAPSigninRenderSteps{
				ManagerLevel: func() (legacy.Text, error) { roleReads++; return legacy.TextFromString("00"), nil },
				ListCount: func(models []*WAPSigninModel) (int32, error) {
					countReads++
					if models == nil || len(models) != 0 {
						t.Fatal("empty producer list changed")
					}
					return 0, nil
				},
				PageCount:    WAPSigninPageCountCLR2X64,
				ObjectConcat: legacy.ConcatCLRVisitBoxesZhCN,
				StringConcat: func(parts []legacy.Text) (legacy.Text, error) {
					result := legacy.Text{}
					for _, text := range parts {
						result = append(result, text...)
					}
					return result, nil
				},
				Version: func() (legacy.Text, error) { versionReads++; return legacy.TextFromString("2"), nil },
			}
			var out *WAPSigninRenderState
			var err error
			if branch == "New" {
				out, err = RenderWAPSigninNewPage(context.Background(), in, steps)
			} else {
				out, err = RenderWAPSigninFengYunPage(context.Background(), in, steps)
			}
			if err != nil || out.PageCount != 3 || roleReads != 1 || versionReads != 1 {
				t.Fatal("bound Q producer failed", err)
			}
			wantRows := legacy.Text{}
			wantCount := 1
			if branch == "FengYun" {
				wantRows = legacy.TextFromString("\u6682\u65e0\u7b7e\u5230\u8bb0\u5f55\uff01<br />")
				wantCount = 0
			}
			url := "Signin.aspx?Action=index&amp;Mod=" + branch
			want := "\u5171 7 \u6761,\u7b2c 2/3\u9875<br />" +
				"<a href=\"" + url + "&amp;page=3&amp;siteid=1000&amp;sid=raw&sid\">\u4e0b\u9875</a>" +
				"<a href=\"" + url + "&amp;page=1&amp;siteid=1000&amp;sid=raw&sid\">\u4e0a\u9875</a>" +
				"<br/><form name=\"f\" action=\"" + url + "&amp;siteid=1000&amp;sid=raw&sid\" method=\"post\">" +
				"<input type=\"text\" name=\"page\"  size=\"3\" /><input type=\"submit\" name=\"submit\" value=\"\u8df3\u8f6c\" /></form>"
			if countReads != wantCount || !slices.Equal(out.Rows, wantRows) || !slices.Equal(out.Pager, legacy.TextFromString(want)) {
				t.Fatal("actual Q + explicit zh-CN formatter/raw pager composition differs", out.Pager.String())
			}
		})
	}
}
