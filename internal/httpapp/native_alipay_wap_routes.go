package httpapp

import (
	"bytes"
	"html/template"
	"io"
	"net/http"
	"sort"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
)

type nativeAlipayWAPHiddenField struct{ Name, Value string }

var nativeAlipayWAPProcessingTemplate = template.Must(template.New("alipay-processing").Parse(`<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional//EN" "http://www.w3.org/TR/xhtml1/DTD/xhtml1-transitional.dtd">
<html xmlns="http://www.w3.org/1999/xhtml"><head id="Head1"><title>&#25903;&#20184;&#23453;&#21363;&#26102;&#25910;&#27454;&#25509;&#21475;</title>
<style>*{margin:0;padding:0;}ul,ol{list-style:none;}.title{color:#ADADAD;font-size:14px;font-weight:bold;padding:8px 16px 5px 10px;}.hidden{display:none;}.new-btn-login-sp{border:1px solid #D74C00;padding:1px;display:inline-block;}.new-btn-login{background-color:transparent;background-image:url("images/new-btn-fixed.png");border:medium none;background-position:0 -198px;width:82px;color:#FFFFFF;font-weight:bold;height:28px;line-height:28px;padding:0 10px 3px;}.new-btn-login:hover{background-position:0 -167px;width:82px;color:#FFFFFF;font-weight:bold;height:28px;line-height:28px;padding:0 10px 3px;}.bank-list{overflow:hidden;margin-top:5px;}.bank-list li{float:left;width:153px;margin-bottom:5px;}#main{width:750px;margin:0 auto;font-size:14px;font-family:'\5B8B\4F53';}#logo{background-color:transparent;background-image:url("images/new-btn-fixed.png");border:medium none;background-position:0 0;width:166px;height:35px;float:left;}.red-star{color:#f00;width:10px;display:inline-block;}.null-star{color:#fff;}.content{margin-top:5px;}.content dt{width:160px;display:inline-block;text-align:right;float:left;}.content dd{margin-left:100px;margin-bottom:5px;}#foot{margin-top:10px;}.foot-ul li{text-align:center;}.note-help{color:#999999;font-size:12px;line-height:130%;padding-left:3px;}.cashier-nav{font-size:14px;margin:15px 0 10px;text-align:left;height:30px;border-bottom:solid 2px #CFD2D7;}.cashier-nav ol li{float:left;}.cashier-nav li.current{color:#AB4400;font-weight:bold;}.cashier-nav li.last{clear:right;}.alipay_link{text-align:right;}.alipay_link a:link{text-decoration:none;color:#8D8D8D;}.alipay_link a:visited{text-decoration:none;color:#8D8D8D;}</style>
</head><body><form id='alipaysubmit' name='alipaysubmit' action='{{.Endpoint}}' method='get'>{{range .Fields}}<input type='hidden' name='{{.Name}}' value='{{.Value}}'/>{{end}}<input type='submit' value='&#30830;&#35748;' style='display:none;'></form><script>document.forms['alipaysubmit'].submit();</script></body></html>`))

var nativeAlipayWAPReturnTemplate = template.Must(template.New("alipay-return").Parse(`<!DOCTYPE html><html><head>
<meta http-equiv="Content-Type" content="text/html; charset=utf-8"/><meta http-equiv="Cache-Control" content="no-cache"/><meta name="viewport" content="width=device-width; initial-scale=1.0; minimum-scale=1.0; maximum-scale=1.0">
{{if .}}<meta http-equiv="refresh" content="2;url=/myfile.html" />{{end}}
<link rel="stylesheet" href="/Template/default/default.css?v=20140618" type="text/css" /><title>&#25903;&#20184;&#23453;&#30005;&#33041;&#29256;&#25903;&#20184;&#32467;&#26524;</title></head><body>
{{if .}}<div class="line">&#25903;&#20184;&#25104;&#21151;&#65281;</div>{{else}}<div class="line">&#25903;&#20184;&#22833;&#36133;&#65281;</div>{{end}}
<div class="btBox"><div class="bt1"><a href="/myfile.html">&#26080;&#27861;&#33258;&#21160;&#36339;&#36716;&#28857;&#20987;&#27492;&#36820;&#22238;</a></div></div></body></html>`))

func RenderNativeAlipayWAPProcessing(w io.Writer, in *auth.NativeAlipayWAPSubmission) error {
	if w == nil || in == nil || in.Method != "get" || in.Order.ID <= 0 || in.Fields["out_trade_no"] != in.Order.OrderID || in.Fields["sign_type"] != "MD5" || in.Fields["sign"] == "" {
		return auth.ErrNativeAlipayWAP
	}
	keys := make([]string, 0, len(in.Fields))
	for key := range in.Fields {
		if key != "sign" && key != "sign_type" {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	keys = append(keys, "sign", "sign_type")
	fields := make([]nativeAlipayWAPHiddenField, 0, len(keys))
	for _, key := range keys {
		fields = append(fields, nativeAlipayWAPHiddenField{key, in.Fields[key]})
	}
	return nativeAlipayWAPProcessingTemplate.Execute(w, struct {
		Endpoint string
		Fields   []nativeAlipayWAPHiddenField
	}{in.Endpoint, fields})
}

func RenderNativeAlipayWAPReturn(w io.Writer, info string) error {
	return nativeAlipayWAPReturnTemplate.Execute(w, info == "OK")
}

// Template failures must not publish a partial document, success status or
// session cookies. Only the completed buffer is committed to the response.
func nativeAlipayWAPRenderPage(c *gin.Context, cookies []string, render func(io.Writer) error, unavailable string) {
	var body bytes.Buffer
	if render == nil {
		c.String(http.StatusServiceUnavailable, unavailable)
		return
	}
	if err := render(&body); err != nil {
		c.String(http.StatusServiceUnavailable, unavailable)
		return
	}
	for _, cookie := range cookies {
		c.Writer.Header().Add("Set-Cookie", cookie)
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/html; charset=utf-8", body.Bytes())
}

func RegisterNativeAlipayWAPBackendRoutes(engine *gin.Engine, service NativeAlipayWAPService) error {
	if engine == nil || service.Store == nil || service.Sessions == nil || service.Now == nil {
		return auth.ErrNativeAlipayWAP
	}
	paths := []struct{ method, path string }{{http.MethodGet, frontend.NativeAlipayWAPProcessingPath}, {http.MethodGet, NativeAlipayWAPReturnResultPath}}
	for _, route := range engine.Routes() {
		for _, want := range paths {
			if route.Method == want.method && route.Path == want.path {
				return auth.ErrNativeAlipayWAP
			}
		}
	}
	engine.GET(frontend.NativeAlipayWAPProcessingPath, func(c *gin.Context) {
		result, err := service.ResolveNativeAlipayWAPProcessing(c.Request.Context(), c.Request)
		if err != nil {
			c.String(http.StatusServiceUnavailable, "native alipay WEB processing unavailable")
			return
		}
		if result.RedirectURL != "" {
			for _, cookie := range result.SetCookies {
				c.Writer.Header().Add("Set-Cookie", cookie)
			}
			c.Header("Cache-Control", "no-cache")
			c.Redirect(result.Status, result.RedirectURL)
			return
		}
		if result.Status != http.StatusOK || result.Submission == nil {
			c.String(http.StatusServiceUnavailable, "native alipay WEB processing unavailable")
			return
		}
		nativeAlipayWAPRenderPage(c, result.SetCookies, func(w io.Writer) error { return RenderNativeAlipayWAPProcessing(w, result.Submission) }, "native alipay WEB processing unavailable")
	})
	engine.GET(NativeAlipayWAPReturnResultPath, func(c *gin.Context) {
		result, err := service.ResolveNativeAlipayWAPReturn(c.Request.Context(), c.Request)
		if err != nil || (result.PaymentState != "CREDITED" && result.PaymentState != "ALREADY_CREDITED") {
			result.INFO = "ERR"
		}
		nativeAlipayWAPRenderPage(c, nil, func(w io.Writer) error { return RenderNativeAlipayWAPReturn(w, result.INFO) }, "native alipay WEB return unavailable")
	})
	// An empty class (not even a Page subclass) is not evidence of a working
	// HTTP notify owner or its response. Do not register an invented 200/ack.
	return nil
}
