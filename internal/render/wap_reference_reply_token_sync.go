package render

// Only read the server-rendered main form, never evaluate response HTML or
// replace the user's content. The original callback replaces lists only.
const referenceReplyTokenSyncScript = `function klSyncReplyActionToken(html) {
    var start = html.indexOf('<form name="f" ');
    if (start < 0) { return; }
    var end = html.indexOf('</form>', start);
    if (end < 0) { return; }
    var match = /<input type="hidden" name="actiontoken" value="([0-9a-f]{32})"\/>/.exec(html.substring(start, end));
    var form = document.forms['f'];
    var field = form && form.elements['actiontoken'];
    if (match && field && field.type === 'hidden') { field.value = match[1]; }
}
`
