package render

import (
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

func TestWAPReferenceReplyTokenSyncJavaScript(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node required for isolated JavaScript execution")
	}
	harness := `
const assert = require('node:assert/strict');
const token1 = '00000000000000000000000000000000';
const token2 = '33333333333333333333333333333333';
const field = {type:'hidden',value:'old'};
const content = {value:'keep unsent text'};
global.document = {forms:{f:{elements:{actiontoken:field,content:content}}}};
function response(token) { return '<form name="f" action="/bbs/book_re.aspx" method="post"><input type="hidden" name="actiontoken" value="'+token+'"/></form><!--listS-->reply<!--listE-->'; }
klSyncReplyActionToken(response(token1)); assert.equal(field.value,token1);
klSyncReplyActionToken(response(token2)); assert.equal(field.value,token2);
assert.equal(content.value,'keep unsent text');
for (const invalid of ['', '<html>login</html>', response('short'), response(token1.toUpperCase()), response(token1).replace('</form>',''), '<!--listS--><input type="hidden" name="actiontoken" value="'+token1+'"/><!--listE-->']) {
 klSyncReplyActionToken(invalid); assert.equal(field.value,token2);
}
klSyncReplyActionToken(response(token1)+'<form name="f" action="x"><input type="hidden" name="actiontoken" value="'+token2+'"/></form>');
assert.equal(field.value,token1);
document.forms = {}; klSyncReplyActionToken(response(token2));
document.forms = {f:{elements:{actiontoken:{type:'text',value:'unchanged'}}}};
klSyncReplyActionToken(response(token2)); assert.equal(document.forms.f.elements.actiontoken.value,'unchanged');
console.log('token synchronization: two replies, invalid/missing response, main-form scope and user content PASS');
`
	if output, err := exec.Command(node, "-e", referenceReplyTokenSyncScript+harness).CombinedOutput(); err != nil {
		t.Fatalf("JavaScript failed: %v\n%s", err, output)
	}
}

func TestWAPReferenceReplyTokenSyncEmittedCallbacks(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node required for isolated JavaScript execution")
	}
	view, viewSteps, _ := referenceActionsFixture()
	viewSteps.SynchronizeReplyToken = true
	if err := AppendWAPReferenceBookViewActions(view, viewSteps); err != nil {
		t.Fatal(err)
	}
	reply, replySteps, out := referenceBookReplyFixture(t)
	replySteps.SynchronizeReplyToken = true
	replyHTML := referenceReplyRendered(t, reply, replySteps, out)
	for name, body := range map[string]string{"post": view.HTML.String(), "reply": replyHTML} {
		t.Run(name, func(t *testing.T) {
			var script string
			for _, match := range regexp.MustCompile(`<script type="text/javascript">([\s\S]*?)</script>`).FindAllStringSubmatch(body, -1) {
				if strings.Contains(match[1], "function fnTrue(num,messageid)") {
					script = match[1]
					break
				}
			}
			if !strings.Contains(script, "klSyncReplyActionToken(num);") {
				t.Fatal("emitted callback lacks token synchronization")
			}
			harness := `
const assert = require('node:assert/strict');
const field = {type:'hidden',value:'old'};
const elements = {submit:{disabled:'disabled',value:'sending'},bbsrelist:{innerHTML:'old list'},showfacelist:{innerHTML:''}};
global.document = {forms:{f:{elements:{actiontoken:field,content:{value:'unsent'}}}},getElementById:function(id){return elements[id];}};
let feedback = ''; global.showBox = function(value){feedback=value;};
for (const token of ['00000000000000000000000000000000','33333333333333333333333333333333']) {
 fnTrue('<form name="f" action="/bbs/book_re.aspx"><input type="hidden" name="actiontoken" value="'+token+'"/></form><!--listX-->accepted<!--listY--><!--listS-->fresh list<!--listE-->','bbsre');
 assert.equal(field.value,token); assert.equal(elements.bbsrelist.innerHTML,'fresh list'); assert.equal(feedback,'accepted');
 assert.equal(elements.submit.disabled,''); assert.equal(document.forms.f.elements.content.value,'unsent');
}
const saved=field.value; fnTrue('<div id="SmohanFaceBox">face</div>','bbsface');
assert.equal(field.value,saved); assert.match(elements.showfacelist.innerHTML,/face/);
`
			if output, err := exec.Command(node, "-e", script+harness).CombinedOutput(); err != nil {
				t.Fatalf("emitted callback failed: %v\n%s", err, output)
			}
		})
	}
}
