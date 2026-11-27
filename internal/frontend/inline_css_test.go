package frontend

import (
	"strings"
	"testing"
)

func TestNativeInlineCSSOriginalAndStandardStyles(t *testing.T) {
	for _, css := range []string{
		"", " \r\n\t/* empty style */",
		`.listcd,.listrmb,.listmore{height:0;overflow:hidden;opacity:0}.listcd.show,.listrmb.show,.listmore.show{height:auto;opacity:1}`,
		`body{font-family:"Microsoft YaHei","\5fae\8f6f\96c5\9ed1",sans-serif;color:#333}a:before{content:"\e607\A 返回 <"}`,
		`@media(max-width:600px){.main{display:grid;grid-template-columns:repeat(2,minmax(0,1fr))}}@keyframes fade{0%{opacity:0}100%{opacity:1}}`,
		`@font-face{font-family:site;src:local("Arial"),url('../font/site.woff2') format('woff2')}`,
		`.search2{background:url('/Template/img/a.png?v=1#x');filter:url(#shadow);mask:url(./mask.svg)}`,
		`.search2{background:image-set("/img/a.webp" type("image/webp") 1x,url('/img/a.jpg') 2x)}`,
		`.search2{background:-webkit-image-set('/img/a.png' 1x,'../img/b.png' 2x)}`,
		`.theme{--primary:#fff;color:var(--primary);margin:calc(1em + 2px);content:"https://example.test is text"}`,
		`.expression,.behavior:hover,.progid:hover,-moz-binding:focus{color:red}.sample{content:"@import expression() behavior:"}`,
		`/* @import url(https://example.test) is only a comment */ .x{content:"/* text */"}`,
		`<!-- .x{color:red} -->`,
		`.x{background:u\72l('/img/a.png');content:"quote\" and slash\\"}`,
		".x{content:\"joined\\\r\nline\"}",
	} {
		before := css
		if err := ValidateNativeInlineCSS(css); err != nil {
			t.Errorf("safe original CSS rejected: %v", err)
		}
		if css != before {
			t.Fatal("CSS rewritten during preflight")
		}
	}
}

func TestNativeInlineCSSRejectsUnsafeAndMalformedStyles(t *testing.T) {
	for _, css := range []string{
		`.x{} </StYlE><script>alert(1)</script>`, `.x{content:"</style>"}`, `/* </style> */`, `<img src=x>`,
		`@import "/a.css";`, `@im\70ort '/a.css';`, `@im/**/port url('/a.css');`,
		`.x{width:expression(alert(1))}`, `.x{width:e\78 pression (alert(1))}`, `.x{width:ex/**/pression(alert(1))}`,
		`.x{behavior:url('/a.htc')}`, `.x{b\65havior : url('/a.htc')}`, `.x{*behavior:url('/a.htc')}`,
		`.x{_behavior:url('/a.htc')}`, `.x{-moz-binding:url('/binding.xml')}`, `.x{-m\6fz-binding:url('/binding.xml')}`,
		`.x{filter:progid:DXImageTransform.Microsoft.AlphaImageLoader(src='https://example.test/a')}`,
		`.x{-ms-filter:"progid:DXImageTransform.Microsoft.AlphaImageLoader(src='https://example.test/a')"}`,
		`.x{background:url(https://example.test/a)}`, `.x{background:u\72l('d\61ta:image/png;base64,AAAA')}`,
		`.x{background:url('j\61vascript:alert(1)')}`, `.x{background:url('//example.test/a')}`,
		`.x{background:url('/%2fexample.test/a')}`, `.x{background:url('%5c%5cexample.test/a')}`,
		`.x{background:url('/img/a.png\A')}`, `.x{background:url('/img/a%00.png')}`,
		`.x{background:image-set("https://example.test/a" 1x)}`, `.x{background:-webkit-image-set('data:image/png,AAAA' 1x)}`,
		`.x{background:src('https://example.test/a')}`, `.x{background:image('https://example.test/a')}`,
		`.x{background:image-set(var(--unknown-image) 1x)}`,
		`.x{background:url('/a' junk)}`, `.x{background:url(/a b)}`, `.x{background:url(/a}`, `.x{background:url('/a)}`,
		`.x{content:'unfinished}`, `.x{color:red;/* unfinished}`, `.x{content:"raw` + "\n" + `line"}`,
		`.x{color:rgb(1,2,3]}`, `.x{color:red`, `.x[data-x="a"]{color:red}}`, `.x{content:"\0"}`, `.x{content:"\110000"}`,
		".x{color:red}\x00", ".x{color:red}\x7f", ".x{color:red}\u0085", string([]byte{0xff}),
		strings.Repeat(" ", maxNativeInlineCSSBytes+1), strings.Repeat("(", 257) + strings.Repeat(")", 257),
	} {
		if ValidateNativeInlineCSS(css) == nil {
			t.Error("unsafe or malformed CSS accepted")
		}
	}
}

func TestNativeInlineCSSLimitsAndNoPrivateErrorText(t *testing.T) {
	if err := ValidateNativeInlineCSS(strings.Repeat(" ", maxNativeInlineCSSBytes)); err != nil {
		t.Fatal("maximum sized inert stylesheet rejected")
	}
	private := `.x{background:url('https://private-css-credential.test/secret')}`
	err := ValidateNativeInlineCSS(private)
	if err == nil || strings.Contains(err.Error(), "private-css-credential") || strings.Contains(err.Error(), "secret") {
		t.Fatal("CSS source leaked through preflight error")
	}
}
