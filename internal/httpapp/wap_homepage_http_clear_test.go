package httpapp

import (
	"bytes"
	"encoding/base64"
	"errors"
	"net/http"
	"reflect"
	"testing"
)

func TestWAPHomepageHTTPActualHostedClear(t *testing.T) {
	var evidence struct {
		WebHash    string `json:"system_web_sha256"`
		CoreHash   string `json:"corelib_sha256"`
		ConfigHash string `json:"config_sha256"`
		Cases      []originalHomepageHTTPCase
	}
	readHomepageHTTPEvidence(t, "testdata/csharp_wap_http_clear.json", "9CB97879DF2409CAEF441624CF4749C9DB6B57AAFF83B533E237AE3A70136330", &evidence)
	if len(evidence.Cases) != 7 || evidence.WebHash != "A38E14A5989AA0AF8024FD0B44D36E12266DD83B72426D9881568E0DABF0439A" || evidence.CoreHash != "CBBA0B14D43901FF3D92CC44EFE6A79149BFCAA3006C08CA05E186B2A75B54B5" || evidence.ConfigHash != "A92DD8CABA317AC9D10170F99C72BA37CA5829D846ECA92EA22490A1927E2690" {
		t.Fatal("hosted Clear evidence reduced or runtime changed")
	}
	for _, c := range evidence.Cases {
		t.Run(c.Input.Action, func(t *testing.T) {
			h, w := homepageHTTPForTest(homepageHTTPOriginalRequest(c), WAPHomepageHTTPOptions{})
			err := runHomepageHTTPResponseCase(h, c)
			if c.Terminal == nil && err != nil || c.Terminal != nil && (*c.Terminal != "System.Threading.ThreadAbortException" || !errors.Is(err, ErrWAPHomepageResponseEnded)) {
				t.Fatal("Clear/End termination differs", err)
			}
			body, err := base64.StdEncoding.DecodeString(c.Body)
			if err != nil {
				t.Fatal(err)
			}
			wantHeaders := make(http.Header)
			for _, header := range c.Headers {
				wantHeaders.Add(header.Name, header.Value)
			}
			if w.Code != c.Status || !bytes.Equal(w.Body.Bytes(), body) || !reflect.DeepEqual(w.Result().Header, wantHeaders) {
				t.Fatal("Clear altered sent bytes or preserved headers/cookies", w.Code, w.Body.String(), w.Result().Header)
			}
			before := append([]byte{}, w.Body.Bytes()...)
			if !errors.Is(h.Clear(), ErrWAPHomepageResponseEnded) || !bytes.Equal(before, w.Body.Bytes()) {
				t.Fatal("Clear resumed the terminal adapter or erased sent output")
			}
		})
	}
}
