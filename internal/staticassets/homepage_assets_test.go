package staticassets_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/simplifiedchinese"

	"kelin-go/internal/httpapp"
	"kelin-go/internal/staticassets"
)

var homepageOriginalAssetCopies = []struct {
	path string
	size int
	hash string
}{
	{"chinabank_WAP/Alipay/images/layout.css", 15421, "25B104D590D04BDFB1AB4A6E0A9DF031BF7B295F8D27504163B952CBBD004606"},
	{"chinabank/Alipay/images/layout.css", 15421, "25B104D590D04BDFB1AB4A6E0A9DF031BF7B295F8D27504163B952CBBD004606"},
	{"WapStyle/cssImg/dbaeebe5.jpg", 1681, "9A2A8CE1544266BE5CD8BEDD7E58176E02DE45F4C4B0504D98ABD8851A2C68F3"},
	{"WapStyle/images/arrowclose.gif", 101, "EDE2E4DA39A6565BA61609BF7E2B2BF83DBBB2E0F065B3D96818E216DF313BFF"},
	{"WapStyle/images/arrowopen.gif", 96, "9238186011291376E6B9DF2E3931E05711E4F0F1F4AA9FED8648161EBBC8E0B9"},
	{"WapStyle/images/bg_menu.gif", 154, "A190BC4F43DD6252FDCDF4EE3214EC71B78A5228FAD6D08E58BF2768A6B99318"},
	{"WapStyle/images/bg_nav.gif", 156, "263AD77164457FE711606C8A0D611C29B638D40D1E80DF56AC4B3B18D2B43246"},
	{"WapStyle/images/buttonSkinB_A.gif", 151, "77658FA677A64F2F26CC8675530B4BC1BE6D12F531FC8E71748D3C63E7751DEA"},
	{"WapStyle/images/colorpicker.jpg", 20416, "CAFFA4F04D75805FB754EAE2DD971FF7B265C1F4FFB97CF865DD99564F53B745"},
	{"WapStyle/images/css.css", 8983, "93801D0FB211EA68D3ECD54E35406B81BED04267EC7BD83EBE0A6995B5048102"},
	{"WapStyle/images/cssDesigner.css", 4795, "CD018ED29951680AA9A7300F68EA700E1B4D3A4D6FBD07A5A9F05730CFEDA3EC"},
	{"WapStyle/images/cssDesigner.js", 28853, "B1700D33BFBAB0F1A9424174115F462ADC8A8BCA4CE193BF8B62862D42C2DDF8"},
	{"WapStyle/images/dot1.gif", 204, "3FD9554C364A2ABE334990EF6C45F40E91790E698EA40EE1AEA7E44FD4B97F1E"},
	{"WapStyle/images/dot2.gif", 201, "614DC3F1D928E490542404D1935AA5B826F199C3BD1EE85D3F09ECD553D2187D"},
	{"WapStyle/images/icon_grid.gif", 173, "77862B33ADD1A22FC73468C1B828AB7A35E85A31514FAF28F2C316FC58DAD9D5"},
	{"WapStyle/images/menu_L_1.gif", 212, "D4FF0D0507527CAFABC3AA0AAAC7DECA799FD71BEAA18F1DF8BC629E9807B444"},
	{"WapStyle/images/menu_r_1.gif", 114, "B6B27B83927F200A8F022565E2ADA3A38215DB746BEDB31E34CBCBC2E45A7F4F"},
	{"WapStyle/images/pulldown-down.gif", 107, "4A6D484A5CA677A23C2936342E6E0A4B6D3EE393D58F939E32BC2B433E86235F"},
	{"WapStyle/images/pulldown-normal.gif", 107, "41BDBD9F703B3C7D6862DC4C3EB4DC9287EC36119912C37872B4A45316EB199D"},
	{"WapStyle/images/spinner-downdown.gif", 138, "FE6985756D9B5021CCDC54E758133256E53293D302D9F598C1636EAD550C4CF1"},
	{"WapStyle/images/spinner-normal.gif", 124, "F573DFE5EAD849D6432FAF6C8926F0081E973D7CAC7056D2F910F232FF578286"},
	{"WapStyle/images/spinner-updown.gif", 138, "FC3FDB1DC5B06EF932932E67B288D3851F613CE191A87BA501A6953730DB97A4"},
	{"WapStyle/images/tile_sub.gif", 304, "AB4D4CAAEDB1DD899276123A4CCA13890B29E398BEF1C2CB29A0928FAD10454C"},
	{"WapStyle/images/transparentpixel.gif", 43, "376F6C554F20F590E06128798AF747506AF84676FFB235C768662B545450E62C"},
	{"WEB/CSS/superfish.css", 3288, "E2B710B66BAE3E5E50A27907BD76F064984A197AD58B3AFB8F08F69ECF1A6581"},
	{"WEB/EditPage/Images/1edit.css", 1330, "586A3482F2220A5BBE7DF10A98F090BEECAB4D91173AC51A293CCB11DEB5B3D7"},
	{"WEB/EditPage/Images/DhtmlEdit.js", 9870, "94EA484E8B43ADBF898CFD42F86F53AE01CA9E8D501306F9DB44EF4923009A38"},
	{"WEB/EditPage/Images/edit.css", 1592, "E3F95021A160349C816DECEE7CEF68193E12CC6A30F9F698610060E217366F5B"},
	{"WEB/EditPage/Images/editor.js", 26401, "B4615D72B98536CED7AC5870DFA153A46D51A81A0A0255C655C0F9C90142491F"},
	{"WEB/EditPage/Images/pop.css", 307, "67D0F94BCC2FC159D0C2CE5EA0FF3EE5B2614DE7374F88AC8A14CF9CD1A496E4"},
	{"WEB/EditPage/Images/post.js", 14421, "B6765D84277055391F9BE8721BD7AF53F366E10B89025919513A2DD1363C25C6"},
	{"WEB/Style/images/arrowclose.gif", 101, "EDE2E4DA39A6565BA61609BF7E2B2BF83DBBB2E0F065B3D96818E216DF313BFF"},
	{"WEB/Style/images/arrowopen.gif", 96, "9238186011291376E6B9DF2E3931E05711E4F0F1F4AA9FED8648161EBBC8E0B9"},
	{"WEB/Style/images/bg_menu.gif", 154, "A190BC4F43DD6252FDCDF4EE3214EC71B78A5228FAD6D08E58BF2768A6B99318"},
	{"WEB/Style/images/bg_nav.gif", 156, "263AD77164457FE711606C8A0D611C29B638D40D1E80DF56AC4B3B18D2B43246"},
	{"WEB/Style/images/buttonSkinB_A.gif", 151, "77658FA677A64F2F26CC8675530B4BC1BE6D12F531FC8E71748D3C63E7751DEA"},
	{"WEB/Style/images/colorpicker.jpg", 20416, "CAFFA4F04D75805FB754EAE2DD971FF7B265C1F4FFB97CF865DD99564F53B745"},
	{"WEB/Style/images/css.css", 8983, "93801D0FB211EA68D3ECD54E35406B81BED04267EC7BD83EBE0A6995B5048102"},
	{"WEB/Style/images/cssDesigner.css", 4795, "CD018ED29951680AA9A7300F68EA700E1B4D3A4D6FBD07A5A9F05730CFEDA3EC"},
	{"WEB/Style/images/cssDesigner.js", 28853, "B1700D33BFBAB0F1A9424174115F462ADC8A8BCA4CE193BF8B62862D42C2DDF8"},
	{"WEB/Style/images/dot1.gif", 204, "3FD9554C364A2ABE334990EF6C45F40E91790E698EA40EE1AEA7E44FD4B97F1E"},
	{"WEB/Style/images/dot2.gif", 201, "614DC3F1D928E490542404D1935AA5B826F199C3BD1EE85D3F09ECD553D2187D"},
	{"WEB/Style/images/icon_grid.gif", 173, "77862B33ADD1A22FC73468C1B828AB7A35E85A31514FAF28F2C316FC58DAD9D5"},
	{"WEB/Style/images/menu_L_1.gif", 212, "D4FF0D0507527CAFABC3AA0AAAC7DECA799FD71BEAA18F1DF8BC629E9807B444"},
	{"WEB/Style/images/menu_r_1.gif", 114, "B6B27B83927F200A8F022565E2ADA3A38215DB746BEDB31E34CBCBC2E45A7F4F"},
	{"WEB/Style/images/pulldown-down.gif", 107, "4A6D484A5CA677A23C2936342E6E0A4B6D3EE393D58F939E32BC2B433E86235F"},
	{"WEB/Style/images/pulldown-normal.gif", 107, "41BDBD9F703B3C7D6862DC4C3EB4DC9287EC36119912C37872B4A45316EB199D"},
	{"WEB/Style/images/spinner-downdown.gif", 138, "FE6985756D9B5021CCDC54E758133256E53293D302D9F598C1636EAD550C4CF1"},
	{"WEB/Style/images/spinner-normal.gif", 124, "F573DFE5EAD849D6432FAF6C8926F0081E973D7CAC7056D2F910F232FF578286"},
	{"WEB/Style/images/spinner-updown.gif", 138, "FC3FDB1DC5B06EF932932E67B288D3851F613CE191A87BA501A6953730DB97A4"},
	{"WEB/Style/images/tile_sub.gif", 304, "AB4D4CAAEDB1DD899276123A4CCA13890B29E398BEF1C2CB29A0928FAD10454C"},
	{"WEB/Style/images/transparentpixel.gif", 43, "376F6C554F20F590E06128798AF747506AF84676FFB235C768662B545450E62C"},
	{"WEBModel/01/images/CSS.CSS", 617, "0B65BAB22FC43FFAA32E94F475B2E269457A0A53C105C8050B097E2EC04F5DE9"},
}

func TestHomepageOriginalAssetsPreserveBytesHashesAndCasing(t *testing.T) {
	for _, asset := range homepageOriginalAssetCopies {
		t.Run(asset.path, func(t *testing.T) {
			data, contentType, ok := staticassets.Read("/" + asset.path)
			sum := sha256.Sum256(data)
			if !ok || len(data) != asset.size || !strings.EqualFold(hex.EncodeToString(sum[:]), asset.hash) {
				t.Fatal("embedded asset differs from its original byte copy", len(data), asset.hash, ok)
			}
			for _, spelling := range []string{strings.ToLower(asset.path), strings.ToUpper(asset.path)} {
				got, gotType, found := staticassets.Read("/" + spelling)
				if !found || !bytes.Equal(got, data) || gotType != contentType {
					t.Fatal("IIS-style asset casing changed bytes/type", spelling)
				}
			}
			switch strings.ToLower(filepath.Ext(asset.path)) {
			case ".css":
				charset := "gb2312"
				switch strings.ToLower(asset.path) {
				case "wapstyle/images/css.css", "wapstyle/images/cssdesigner.css", "web/style/images/css.css", "web/style/images/cssdesigner.css":
					charset = "utf-8"
				}
				if contentType != "text/css; charset="+charset {
					t.Fatal("original CSS byte encoding was mislabeled", contentType)
				}
			case ".js":
				charset := "gb2312"
				switch strings.ToLower(asset.path) {
				case "web/editpage/images/dhtmledit.js", "web/editpage/images/editor.js", "web/editpage/images/post.js":
					charset = "utf-8"
				}
				if contentType != "text/javascript; charset="+charset {
					t.Fatal("original script byte encoding was mislabeled", contentType)
				}
			default:
				if !strings.HasPrefix(contentType, "image/") {
					t.Fatal("referenced original image has a non-image content type", contentType)
				}
			}
			original, err := os.ReadFile(filepath.Join("..", "..", "reference", "legacy", filepath.FromSlash(asset.path)))
			if err == nil && !bytes.Equal(original, data) {
				t.Fatal("reference source and embedded copy differ")
			}
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
		})
	}
}

func TestHomepageAssetHTTPCharsetDecodesOriginalText(t *testing.T) {
	router := httpapp.Router(httpapp.PendingLoginFlow{}, httpapp.PendingAuthenticator{})
	for _, tc := range []struct{ path, charset, literal string }{
		{"/WapStyle/images/css.css", "utf-8", "\"\u5b8b\u4f53\""},
		{"/WEB/Style/images/css.css", "utf-8", "\"\u5b8b\u4f53\""},
		{"/WapStyle/images/cssDesigner.css", "utf-8", "input{height:20px;"},
		{"/WEB/Style/images/cssDesigner.css", "utf-8", "input{height:20px;"},
		{"/NetCSS/day.js", "utf-8", "font-family:\u5b8b\u4f53;"},
		{"/WEB/EditPage/Images/DhtmlEdit.js", "utf-8", "alert(\"\u60a8\u4e0d\u80fd\u4f7f\u7528\u8fd9\u4e2a\u529f\u80fd!\")"},
		{"/WEB/EditPage/Images/editor.js", "utf-8", "window.alert(\"\u8bf7\u9009\u62e9\u76f8\u5e94\u5185\u5bb9\uff01\")"},
		{"/WEB/EditPage/Images/post.js", "utf-8", "\"\u8bf7\u8f93\u5165\u8fde\u63a5\u7f51\u5740\""},
		{"/NetCSS/style.css", "gb2312", "FONT-FAMILY: \"\u5b8b\u4f53\""},
		{"/NetCSS/WEBCSS.css", "gb2312", "FONT-FAMILY: \"\u5b8b\u4f53\""},
		{"/WapStyle/images/cssDesigner.js", "gb2312", "\u900f\u660e</a>"},
		{"/WEB/Style/images/cssDesigner.js", "gb2312", "\u900f\u660e</a>"},
		{"/NetCSS/teamdtree.css", "windows-1252", "Geir Landr\u00f6"},
		{"/NetCSS/tree.js", "windows-1252", "Geir Landr\u00f6"},
		{"/NetCSS/treeWEB.js", "windows-1252", "Geir Landr\u00f6"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, tc.path, nil))
			_, params, err := mime.ParseMediaType(response.Header().Get("Content-Type"))
			if err != nil || response.Code != http.StatusOK || params["charset"] != tc.charset {
				t.Fatal("original asset charset changed", response.Code, response.Header(), err)
			}
			original, err := os.ReadFile(filepath.Join("..", "..", "reference", "legacy", filepath.FromSlash(strings.TrimPrefix(tc.path, "/"))))
			if err == nil && !bytes.Equal(original, response.Body.Bytes()) {
				t.Fatal("charset labeling changed the original response bytes", err)
			}
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			decoded := response.Body.Bytes()
			err = nil
			switch params["charset"] {
			case "utf-8":
				if !utf8.Valid(decoded) {
					t.Fatal("invalid UTF-8 response bytes")
				}
				decoded = bytes.TrimPrefix(decoded, []byte{0xef, 0xbb, 0xbf})
			case "gb2312":
				decoded, err = simplifiedchinese.GBK.NewDecoder().Bytes(decoded)
			case "windows-1252":
				decoded, err = charmap.Windows1252.NewDecoder().Bytes(decoded)
			default:
				t.Fatal("unexpected charset", params["charset"])
			}
			if err != nil || !strings.Contains(string(decoded), tc.literal) {
				t.Fatal("response charset corrupted original font/script literal", tc.literal, err)
			}
		})
	}
}

func TestHomepageOriginalAssetsEncodedHTTPPathsRemainVerbatim(t *testing.T) {
	router := httpapp.Router(httpapp.PendingLoginFlow{}, httpapp.PendingAuthenticator{})
	for _, tc := range []struct{ request, decoded string }{
		{"/WapStyle/cssImg/dbaeebe5.jpg", "/WapStyle/cssImg/dbaeebe5.jpg"},
		{"/wapstyle/CSSIMG/DBAEEBE5.JPG", "/WapStyle/cssImg/dbaeebe5.jpg"},
		{"/%57apStyle/cssImg/%64baeebe5.jpg", "/WapStyle/cssImg/dbaeebe5.jpg"},
		{"/WEB/%43SS/superfish.css", "/WEB/CSS/superfish.css"},
		{"/%77eb/STYLE/images/cssDesigner.js", "/WEB/Style/images/cssDesigner.js"},
		{"/wapstyle/images/cssDesigner.css", "/WapStyle/images/cssDesigner.css"},
	} {
		want, contentType, found := staticassets.Read(tc.decoded)
		if !found {
			t.Fatal("asset expected by routing test is absent", tc.decoded)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, tc.request+"?v=original", nil))
		if response.Code != http.StatusOK || !bytes.Equal(response.Body.Bytes(), want) || response.Header().Get("Content-Type") != contentType || response.Header().Get("Cache-Control") != "no-cache" || response.Header().Get("Location") != "" || len(response.Header().Values("Set-Cookie")) != 0 {
			t.Fatal("static route changed original bytes/headers or fabricated identity", tc.request, response.Code, response.Header())
		}
	}
}

func TestHomepageOriginalAssetsDoNotExposeReferenceConfigOrASPX(t *testing.T) {
	router := httpapp.Router(httpapp.PendingLoginFlow{}, httpapp.PendingAuthenticator{})
	for _, name := range []string{
		"/web.config", "/WEB.CONFIG", "/config/local.yaml",
		"/reference/legacy/web.config", "/internal/staticassets/assets.go",
		"/WapStyle/cssDesigner.aspx", "/WEB/Style/cssDesigner.aspx",
		"/WapStyle/cssImg/dbaeebe5.jpg.aspx", "/bin/KenLin_ClassManager.dll",
		"/NetCSS/../web.config", "/%2e%2e/reference/legacy/web.config",
	} {
		if data, _, found := staticassets.Read(name); found || len(data) != 0 {
			t.Fatal("non-whitelisted source/config/ASPX exposed as a static asset", name)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, name, nil))
		if response.Code != http.StatusNotFound || len(response.Header().Values("Set-Cookie")) != 0 {
			t.Fatal("private/nonimplemented source path became public", name, response.Code)
		}
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodHead} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(method, "/WapStyle/cssImg/dbaeebe5.jpg", nil))
		if response.Code != http.StatusNotFound || strings.HasPrefix(response.Header().Get("Content-Type"), "image/") || len(response.Header().Values("Set-Cookie")) != 0 {
			t.Fatal("static endpoint accepted an unsupported method", method, response.Code)
		}
	}
}
