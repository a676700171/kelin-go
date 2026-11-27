package render

import (
	"html/template"
	"strings"
)

// Navigation URLs are supplied only after the native registrar owns the route.
type NativeAdminOriginalLoginPage struct {
	Message, RegisterURL, RecoveryURL string
	HideExtraActions                  bool
	AvailablePaths                    []string
}

func NativeAdminOriginalLogin(p NativeAdminOriginalLoginPage) string {
	p.RegisterURL = nativeAdminRegisteredTarget(p.RegisterURL, p.AvailablePaths)
	p.RecoveryURL = nativeAdminRegisteredTarget(p.RecoveryURL, p.AvailablePaths)
	var out strings.Builder
	if err := nativeAdminOriginalLoginTemplate.Execute(&out, p); err != nil {
		panic("native original admin login template execution failed")
	}
	return out.String()
}

// Layout and artwork come from the latest CP936 hjw/Login.aspx and starry.css.
// Native form IDs, captcha refresh and authentication field names stay intact.
var nativeAdminOriginalLoginTemplate = template.Must(template.New("native-original-login").Parse(`<!doctype html>
<html lang="zh-CN" data-kelin-unified="1"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>站长登录 -后台管理</title><link rel="stylesheet" id="kelin-unified-style" href="` + nativeAdminCompactCSS + `">
<style id="native-admin-original-login-style">
html,body{margin:0;padding:0;width:100%;min-height:100%}
body.native-admin-login{background:url('/NetCSS/admin/images/admin-bg.jpg') no-repeat;background-size:100%;font:12px "Helvetica Neue","Hiragino Sans GB","Microsoft YaHei",Arial,sans-serif;color:#222;overflow-x:hidden}
.native-admin-login *{box-sizing:content-box}.native-admin-login a{text-decoration:none}.native-admin-login p,.native-admin-login ul{padding:0;margin:0}
.native-admin-login .top_div{background:url('/NetCSS/admin/images/kelink-cms.png') no-repeat center 0;width:100%;height:400px}
.native-admin-login .login{position:relative;background:rgba(255,255,255,.4);margin:-100px auto 30px;border:1px solid #d5f2e5;width:400px;max-width:calc(100% - 24px);min-height:300px;text-align:center;border-radius:5px;box-shadow:0 0 10px #989898}
.native-admin-login.native-admin-login-original main.login{background:transparent!important}
.native-admin-login .login-art{width:165px;height:96px;position:absolute;z-index:5;left:calc(50% - 200px)}
html[data-kelin-unified="1"] .native-admin-login .ipt{border:1px solid #d3d3d3;padding:4px 10px 4px 35px!important;width:calc(100% - 60px)!important;max-width:337px!important;border-radius:4px;background:rgba(255,255,255,.5);box-shadow:inset 0 1px 1px rgba(0,0,0,.075);transition:border-color .15s,box-shadow .15s;box-sizing:border-box!important}
html[data-kelin-unified="1"] .native-admin-login #Login .ipt{padding-left:35px!important}
.native-admin-login .ipt:focus{border-color:#66afe9;outline:0;box-shadow:inset 0 1px 1px rgba(0,0,0,.075),0 0 8px rgba(102,175,233,.6)}
.native-admin-login .u_logo,.native-admin-login .p_logo,.native-admin-login .y_logo{position:absolute;padding:10px;z-index:1}
.native-admin-login .u_logo{background:url('/NetCSS/admin/images/username.png') no-repeat;background-size:20px;top:37px;left:30px}
.native-admin-login .p_logo{background:url('/NetCSS/admin/images/password.png') no-repeat;background-size:20px;top:7px;left:30px}
.native-admin-login .y_logo{background:url('/NetCSS/admin/images/passwords.png') no-repeat;top:8px;left:32px}
.native-admin-login .yzm{position:absolute;top:8px;right:60px}
html[data-kelin-unified="1"] .native-admin-login #refresh-admin-captcha{border:0;background:transparent;width:70px!important;height:20px!important;padding:0!important;margin:0;border-radius:0!important;line-height:20px!important;cursor:pointer}
.native-admin-login .captcha{display:block;width:70px;height:20px}.native-admin-login #admin-checkcode{padding-right:100px!important}
.native-admin-login .tou{background:url('/NetCSS/admin/images/tou.png') no-repeat;width:97px;height:92px;position:absolute;top:-87px;left:140px}
.native-admin-login .initial_left_hand{background:url('/NetCSS/admin/images/hand.png') no-repeat;width:30px;height:20px;position:absolute;top:-12px;left:100px}
.native-admin-login .initial_right_hand{background:url('/NetCSS/admin/images/hand.png') no-repeat;width:30px;height:20px;position:absolute;top:-12px;right:-112px}
.native-admin-login .left_hand{background:url('/NetCSS/admin/images/left_hand.png') no-repeat;width:32px;height:37px;position:absolute;top:-38px;left:150px;transition:left 2s,top 2s}
.native-admin-login .right_hand{background:url('/NetCSS/admin/images/right_hand.png') no-repeat;width:32px;height:37px;position:absolute;top:-38px;right:-64px;transition:right 2s,top 2s}
html[data-kelin-unified="1"] .native-admin-login .btn{display:block;background:#fbb542;color:#fff;border:0;font-size:15px!important;height:32px!important;text-align:center;line-height:24px!important;border-radius:5px;text-shadow:0 1px 3px #91651c;margin:0 auto;padding:4px 0!important;cursor:pointer;box-sizing:border-box!important}
html[data-kelin-unified="1"] .native-admin-login .btn-dl{background:#44b549;text-shadow:0 1px 3px #1b6612;width:85%!important}.native-admin-login .btn-dl:hover{background:#30a635}
html[data-kelin-unified="1"] .native-admin-login .btn-zc,html[data-kelin-unified="1"] .native-admin-login .btn-mm{background:#595f59;width:100%!important;height:30px!important;line-height:22px!important}
.native-admin-login .btn-zc:hover{background:#399edd}.native-admin-login .btn-mm:hover{background:#c75254}.native-admin-login .btn:disabled{cursor:not-allowed}
.native-admin-login .morebg{width:85%;margin:15px auto;height:30px}.native-admin-login .more{width:100%;position:relative;list-style:none}.native-admin-login .more li{display:block;height:30px;width:47%;position:absolute;top:0}.native-admin-login .more .register{left:0}.native-admin-login .more .recovery{right:0}
.native-admin-login #native-admin-login-error{color:#a00;text-align:left;margin:12px 30px 0;white-space:pre-wrap;overflow-wrap:anywhere}
@media(max-width:424px){.native-admin-login .login-art{left:calc(50% - 200px)}.native-admin-login .yzm{right:36px}.native-admin-login .u_logo,.native-admin-login .p_logo{left:32px}}
@media(prefers-reduced-motion:reduce){.native-admin-login .left_hand,.native-admin-login .right_hand{transition:none}}
</style></head><body class="native-admin-login native-admin-login-original"><div class="top_div"></div><main class="login">
<div class="login-art" aria-hidden="true"><div class="tou"></div><div class="initial_left_hand" id="left_hand"></div><div class="initial_right_hand" id="right_hand"></div></div>
{{if .Message}}<p id="native-admin-login-error" role="alert">{{.Message}}</p>{{end}}
<form name="Login" id="Login" action="/admin/login.html" method="post" accept-charset="utf-8"><input type="hidden" name="ActionStatus" value="login">
<p style="padding:30px 0 10px;position:relative;z-index:9"><span class="u_logo" aria-hidden="true"></span><input id="admin-username" name="UserName" class="ipt" type="text" placeholder="请输入管理员用户名" aria-label="用户名" autocomplete="username" required></p>
<p style="position:relative;z-index:10"><span class="p_logo" aria-hidden="true"></span><input id="admin-password" name="Password" class="ipt" type="password" placeholder="请输入管理员密码" aria-label="密码" autocomplete="current-password" required></p>
<p style="position:relative;margin-top:10px"><span class="y_logo" aria-hidden="true"></span><input id="admin-checkcode" name="CheckCode" class="ipt" type="text" size="4" placeholder="请输入验证码" aria-label="验证码" autocomplete="off" inputmode="numeric" required><span class="yzm"><button type="button" id="refresh-admin-captcha" aria-label="换一张验证码"><img class="captcha" id="admin-captcha" src="/admin/captcha.gif" width="70" height="20" alt="验证码"></button></span></p>
<div style="height:50px;line-height:50px;margin-top:20px"><p><input type="submit" name="bt" value="立即登录" class="btn btn-dl"></p>
{{if not .HideExtraActions}}<div class="morebg"><ul class="more"><li class="register"><input class="btn btn-zc" type="button" value="注册站长"{{if .RegisterURL}} data-register-url="{{.RegisterURL}}"{{else}} disabled aria-disabled="true" data-pending="1" title="注册站长功能尚未开放"{{end}}></li><li class="recovery"><input class="btn btn-mm" type="button" value="忘记密码"{{if .RecoveryURL}} data-recovery-url="{{.RecoveryURL}}"{{else}} disabled aria-disabled="true" data-pending="1" title="密码找回功能尚未开放"{{end}}></li></ul></div>{{end}}
</div></form></main><script id="native-admin-login-display-script">
(function(){"use strict";var password=document.getElementById("admin-password"),left=document.getElementById("left_hand"),right=document.getElementById("right_hand");
document.querySelectorAll("#Login .ipt").forEach(function(input){input.addEventListener("focus",function(){this.select();});});
password.addEventListener("focus",function(){left.className="left_hand";right.className="right_hand";});password.addEventListener("blur",function(){left.className="initial_left_hand";right.className="initial_right_hand";});
document.getElementById("refresh-admin-captcha").addEventListener("click",function(){document.getElementById("admin-captcha").src="/admin/captcha.gif?r="+Date.now();});
var register=document.querySelector("[data-register-url]"),recovery=document.querySelector("[data-recovery-url]");if(register){register.addEventListener("click",function(){window.location.assign(this.getAttribute("data-register-url"));});}if(recovery){recovery.addEventListener("click",function(){window.open(this.getAttribute("data-recovery-url"),"getmail","height=200,width=430,toolbar=no,menubar=no,scrollbars=no,resizable=no,location=no,status=no");});}}());
</script></body></html>`))
