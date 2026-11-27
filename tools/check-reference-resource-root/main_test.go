package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func captureFixture(t *testing.T) []byte {
	t.Helper()
	rows := make([]captureStylesheet, 0, len(referenceCSS))
	for _, expected := range referenceCSS {
		rows = append(rows, captureStylesheet{URL: expected.CaptureURL, Status: 200, Bytes: expected.Bytes, SHA256: strings.ToLower(expected.SHA256)})
	}
	no, yes := false, true
	data, err := json.Marshal(referenceCaptureRecord{Origin: referenceOrigin, Stylesheets: rows, CredentialsUsed: &no, Submitted: &no, BrowserClosed: &yes})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestReferenceCaptureRequiresAllThreeExactObservedCSS(t *testing.T) {
	data := captureFixture(t)
	observations, err := validateCapture(data)
	if err != nil || len(observations) != 3 {
		t.Fatal("valid source-only capture fixture rejected", observations, err)
	}
	for _, expected := range referenceCSS {
		if observations[expected.Path] != 1 {
			t.Fatal("required reference CSS omitted", expected.Path)
		}
	}
	var capture referenceCaptureRecord
	if err := json.Unmarshal(data, &capture); err != nil {
		t.Fatal(err)
	}
	capture.Stylesheets = append(capture.Stylesheets, capture.Stylesheets[0])
	data, _ = json.Marshal(capture)
	observations, err = validateCapture(data)
	if err != nil || observations[referenceCSS[0].Path] != 2 {
		t.Fatal("identical repeated observations were not preserved", observations, err)
	}
}

func TestReferenceCaptureRejectsConflictsMissingOrChangedProvenance(t *testing.T) {
	for _, scenario := range []string{"missing", "digest", "length", "status", "origin", "credentials", "submitted", "open-browser", "query", "conflicting-duplicate", "trailing-json", "malformed"} {
		t.Run(scenario, func(t *testing.T) {
			var capture referenceCaptureRecord
			if err := json.Unmarshal(captureFixture(t), &capture); err != nil {
				t.Fatal(err)
			}
			yes, no := true, false
			switch scenario {
			case "missing":
				capture.Stylesheets = capture.Stylesheets[1:]
			case "digest":
				capture.Stylesheets[0].SHA256 = strings.Repeat("0", 64)
			case "length":
				capture.Stylesheets[0].Bytes = 94851
			case "status":
				capture.Stylesheets[0].Status = 404
			case "origin":
				capture.Origin = "http://other.invalid"
			case "credentials":
				capture.CredentialsUsed = &yes
			case "submitted":
				capture.Submitted = &yes
			case "open-browser":
				capture.BrowserClosed = &no
			case "query":
				capture.Stylesheets[0].URL += "&extra=1"
			case "conflicting-duplicate":
				item := capture.Stylesheets[0]
				item.Bytes--
				capture.Stylesheets = append(capture.Stylesheets, item)
			}
			data, _ := json.Marshal(capture)
			if scenario == "trailing-json" {
				data = append(data, []byte("{}")...)
			}
			if scenario == "malformed" {
				data = []byte("{")
			}
			if _, err := validateCapture(data); err == nil {
				t.Fatal("changed/missing source evidence admitted", scenario)
			}
		})
	}
}

func TestReferenceCheckerRejectsOtherInputsWithoutOutput(t *testing.T) {
	for _, input := range [][3]string{
		{"", referenceRoot, referenceCapture},
		{referenceManifest, "", referenceCapture},
		{referenceManifest, referenceRoot, ""},
		{"D:/other/manifest.json", referenceRoot, referenceCapture},
		{referenceManifest, referenceRoot + "-overlay", referenceCapture},
		{referenceManifest, referenceRoot, referenceCapture + ".copy"},
	} {
		var output bytes.Buffer
		if err := check(input[0], input[1], input[2], &output); err == nil || output.Len() != 0 {
			t.Fatal("alternate input admitted or emitted success", input, err)
		}
	}
	var output bytes.Buffer
	if err := check(referenceManifest, referenceRoot, referenceCapture, nil); err == nil || output.Len() != 0 {
		t.Fatal("nil output accepted")
	}
}

func TestReferenceCSSVerifierRequiresBodyDigestHeadersAndHEAD(t *testing.T) {
	data := []byte("abc")
	expected := cssExpectation{Path: "/fixture.css", Bytes: len(data), SHA256: digest(data)}
	for _, scenario := range []string{"valid", "mime", "length", "digest", "cookie", "head-body", "fallback"} {
		t.Run(scenario, func(t *testing.T) {
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/css; charset=utf-8")
				w.Header().Set("Content-Length", "3")
				w.Header().Set("X-Content-Type-Options", "nosniff")
				w.Header().Set("Cache-Control", "no-cache")
				w.Header().Set("ETag", "\""+strings.ToLower(expected.SHA256)+"\"")
				switch scenario {
				case "mime":
					w.Header().Set("Content-Type", "text/html")
				case "length":
					w.Header().Set("Content-Length", "4")
				case "cookie":
					w.Header().Set("Set-Cookie", "must-not-appear=1")
				case "fallback":
					w.Header().Set("X-Resource-Check", fallbackMarker)
				}
				if r.Method != http.MethodHead || scenario == "head-body" {
					body := data
					if scenario == "digest" {
						body = []byte("xyz")
					}
					_, _ = w.Write(body)
				}
			})
			_, err := cssResponse(handler, expected, expected.Path)
			if (err == nil) != (scenario == "valid") {
				t.Fatal("CSS/HEAD verifier outcome changed", scenario, err)
			}
		})
	}
}

func TestReferenceResultDoesNotClaimRuntimePublication(t *testing.T) {
	data, err := json.Marshal(checkResult{NativeLoaderPassed: true, PathMethodAdmissionPassed: true})
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if len(fields) != 8 || fields["live_http"] != false || fields["listener_started"] != false || fields["published"] != false {
		t.Fatal("receipt claims live HTTP/listener/publication", fields)
	}
}
