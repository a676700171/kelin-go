package render

import "kelin-go/internal/legacy"

// Shared local display assets from new-touch-pages-20261108. No captcha,
// third-party login or submission handlers are introduced by this profile.
func WAPTouchAssets() legacy.Text {
	return legacy.TextFromString(`<link class="kl-runtime-assets" rel="stylesheet" href="/Template/kelink_default_2_1.0/modern/modern.css?v=20260805-2"/><link class="kl-runtime-assets" rel="stylesheet" href="/Template/kelink_default_2_1.0/modern/integration.css?v=20260805-2"/>` + wapTouchCardCSS)
}

// integration.css:88-129 gates its cards on a body class absent from the
// original Top. Scope those same display rules to this shell instead of
// rewriting shared Top or any custom WEB template/body attributes.
const wapTouchCardCSS = `<style class="kl-runtime-assets">
.kl-modern-login > .subtitle {
min-height:0;margin-top:0!important;margin-bottom:0!important;padding:15px 20px;
display:block;color:var(--kl-primary);font-size:15px;font-weight:600;text-align:center;
background:var(--kl-surface);border:1px solid var(--kl-border);border-bottom:2px solid var(--kl-primary);
border-radius:var(--kl-radius-l) var(--kl-radius-l) 0 0;
}
.kl-modern-login > form {
display:block!important;margin-top:0!important;margin-bottom:0!important;overflow:hidden;
background:var(--kl-surface);border:1px solid var(--kl-border);border-top:0;
border-radius:0 0 var(--kl-radius-l) var(--kl-radius-l);box-shadow:var(--kl-shadow-3);
}
.kl-modern-login form .content {
margin:0!important;padding:20px;color:var(--kl-text-2);background:transparent;border:0;
border-radius:0;box-shadow:none;font-size:13px;line-height:1.8;
}
</style>`

func WAPTouchScript() legacy.Text {
	return legacy.TextFromString(`<script src="/Template/kelink_default_2_1.0/modern/modern.js?v=20260805-2"></script>`)
}

// SOURCE display shell: WapLogin.aspx:117-124. Keep the old SID transport and
// form contract instead of importing the newer authentication changes.
func wapLoginTouchStart(httpStart, siteID, sid legacy.Text) legacy.Text {
	t := legacy.TextFromString
	return loginRenderConcat(WAPTouchAssets(), t(`<div class="kl-modern-login"><div class="kl-login-brand"><a class="kl-login-brand__logo" href="`),
		httpStart, t("wapindex.aspx?siteid="), siteID, t("&amp;sid="), sid,
		t(`" aria-label="`), t("\u8fd4\u56de\u9996\u9875"), t(`"><svg width="28" height="28" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false"><path d="M20.24 12.24a6 6 0 0 0-8.48-8.48L3 12.5V21h8.5z"/><path d="m16 8-13 13M9 15h6"/></svg></a><div class="kl-login-brand__title">`),
		t("AI \u793e\u533a"), t(`</div><div class="kl-login-brand__sub">`), t("\u6b22\u8fce\u56de\u6765\uff0c\u767b\u5f55\u4ee5\u7ee7\u7eed"), t("</div></div>"))
}
