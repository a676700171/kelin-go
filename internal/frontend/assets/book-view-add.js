(function () {
  "use strict";
  var main = document.querySelector(".kl-book-view-add#main");
  if (!main) return;
  var created = main.querySelector("[data-book-add-created]");
  if (created) {
    window.setTimeout(function () { window.location.assign(created.href); }, 4000);
    return;
  }
  var form = main.querySelector("#postForm");
  if (!form) return;
  var source = form.querySelector("#book_content");
  var editor = form.querySelector("#editor-content");
  var container = form.querySelector("#editor-container");
  var toolbar = form.querySelector("#editor-toolbar");
  if (!source || !editor || !container || !toolbar || typeof document.execCommand !== "function") return;
  var dirty = false;
  var active = false;
  var pasteMode = "rich";
  var savedRange = null;
  var dialogs = ["image-dialog", "link-dialog", "paste-mode-tip"];
  var overlay = form.querySelector("#editor-overlay");
  var allowed = new Set(["p", "div", "span", "br", "hr", "b", "strong", "i", "em", "u", "s", "small", "blockquote", "pre", "code", "ul", "ol", "li", "h1", "h2", "h3", "table", "thead", "tbody", "tr", "th", "td", "a", "img"]);
  var discarded = new Set(["script", "style", "iframe", "object", "embed", "svg", "math", "form", "input", "textarea", "button", "select", "video", "audio", "link", "meta", "base"]);

  function safeURL(value, image) {
    if (!value || /[\s\\<>"']/.test(value)) return null;
    var decoded = value;
    for (var n = 0; n < 8; n++) {
      if (/[\x00-\x20\\<>"']/.test(decoded) || /\.aspx/i.test(decoded) || /^\/\//.test(decoded) || /^(javascript|vbscript|data|file|blob):/i.test(decoded)) return null;
      var next;
      try { next = decodeURIComponent(decoded); } catch (_) { break; }
      if (next === decoded) break;
      decoded = next;
      if (n === 7) return null;
    }
    if (/(^|\/)\.\.?($|\/)/.test(decoded)) return null;
    var url;
    try { url = new URL(value, window.location.origin); } catch (_) { return null; }
    if ((url.protocol !== "http:" && url.protocol !== "https:") || url.username || url.password) return null;
    var local = value.charAt(0) === "/";
    if (!local && !/^https?:\/\//i.test(value)) return null;
    if (local && /^\/admin(?:\/|$)/i.test(decoded)) return null;
    if (local && /\.(asp|ashx|asmx|php|jsp|cgi|exe)(?:[?#]|$)/i.test(decoded)) return null;
    if (image && (url.hash || local && /\.html(?:[?#]|$)/i.test(decoded))) return null;
    return value;
  }

  // Clipboard/edited DOM stays untrusted. This only produces inert input;
  // the native submit service still owns all content and write validation.
  function clean(node) {
    if (node.nodeType === Node.TEXT_NODE) return document.createTextNode(node.nodeValue);
    var fragment = document.createDocumentFragment();
    if (node.nodeType !== Node.ELEMENT_NODE) return fragment;
    var tag = node.tagName.toLowerCase();
    if (discarded.has(tag)) return fragment;
    var output = allowed.has(tag) ? document.createElement(tag) : fragment;
    if (tag === "a" && output.nodeType === Node.ELEMENT_NODE) {
      var href = safeURL(node.getAttribute("href"), false);
      if (href) output.setAttribute("href", href);
    }
    if (tag === "img" && output.nodeType === Node.ELEMENT_NODE) {
      var src = safeURL(node.getAttribute("src"), true);
      if (!src) return fragment;
      output.setAttribute("src", src);
      output.setAttribute("alt", node.getAttribute("alt") || "");
    }
    Array.from(node.childNodes).forEach(function (child) { output.appendChild(clean(child)); });
    return output;
  }

  function cleanHTML(root) {
    var output = document.createElement("div");
    Array.from(root.childNodes).forEach(function (child) { output.appendChild(clean(child)); });
    return output.innerHTML;
  }

  function sync() {
    if (active && dirty) source.value = cleanHTML(editor);
  }

  function remember() {
    var selection = window.getSelection();
    if (selection && selection.rangeCount && editor.contains(selection.anchorNode) && editor.contains(selection.focusNode)) savedRange = selection.getRangeAt(0).cloneRange();
  }

  function restore() {
    editor.focus();
    if (!savedRange || !editor.contains(savedRange.commonAncestorContainer)) return;
    var selection = window.getSelection();
    selection.removeAllRanges();
    selection.addRange(savedRange);
  }

  function fallback() {
    sync();
    active = false;
    container.hidden = true;
    source.hidden = false;
    source.focus();
  }

  function command(name, value) {
    try {
      restore();
      if (!document.execCommand(name, false, value || null)) return false;
      dirty = true;
      sync();
      remember();
      return true;
    } catch (_) { fallback(); return false; }
  }

  function closeDialogs() {
    dialogs.forEach(function (id) { form.querySelector("#" + id).hidden = true; });
    overlay.hidden = true;
    restore();
  }

  function openDialog(id) {
    remember();
    dialogs.forEach(function (name) { form.querySelector("#" + name).hidden = name !== id; });
    overlay.hidden = false;
    var input = form.querySelector("#" + id + " input, #" + id + " button");
    if (input) input.focus();
  }

  if (editor.dataset.richInitial !== "1") editor.textContent = source.value;
  editor.addEventListener("input", function () { dirty = true; sync(); remember(); });
  editor.addEventListener("keyup", remember);
  editor.addEventListener("mouseup", remember);
  editor.addEventListener("paste", function (event) {
    if (!event.clipboardData) return;
    event.preventDefault();
    remember();
    if (pasteMode === "text" || !event.clipboardData.getData("text/html")) {
      command("insertText", event.clipboardData.getData("text/plain"));
      return;
    }
    var inert = document.createElement("template");
    inert.innerHTML = event.clipboardData.getData("text/html");
    command("insertHTML", cleanHTML(inert.content));
  });
  editor.addEventListener("dragover", function (event) { event.preventDefault(); });
  editor.addEventListener("drop", function (event) {
    event.preventDefault();
    if (event.dataTransfer) command("insertText", event.dataTransfer.getData("text/plain"));
  });
  toolbar.addEventListener("mousedown", function (event) { if (event.target.closest("button[data-cmd]")) { remember(); event.preventDefault(); } });
  toolbar.addEventListener("click", function (event) {
    var button = event.target.closest("button[data-cmd]");
    if (!button) return;
    var name = button.dataset.cmd;
    if (name === "createLink") return openDialog("link-dialog");
    if (name === "insertImage") return openDialog("image-dialog");
    if (name === "pasteMode") return openDialog("paste-mode-tip");
    if (["bold", "italic", "underline", "insertUnorderedList", "insertOrderedList"].indexOf(name) >= 0) command(name);
  });
  form.querySelector("#insert-image").addEventListener("click", function () {
    var value = safeURL(form.querySelector("#image-url").value, true);
    if (!value) return;
    var image = document.createElement("img");
    image.setAttribute("src", value);
    image.setAttribute("alt", "");
    command("insertHTML", image.outerHTML);
    closeDialogs();
  });
  form.querySelector("#insert-link").addEventListener("click", function () {
    var value = safeURL(form.querySelector("#link-url").value, false);
    if (!value) return;
    var link = document.createElement("a");
    link.setAttribute("href", value);
    link.textContent = form.querySelector("#link-text").value || value;
    command("insertHTML", link.outerHTML);
    closeDialogs();
  });
  ["cancel-image", "cancel-link", "close-paste-tip"].forEach(function (id) { form.querySelector("#" + id).addEventListener("click", closeDialogs); });
  overlay.addEventListener("click", closeDialogs);
  form.addEventListener("keydown", function (event) { if (event.key === "Escape" && !overlay.hidden) { event.preventDefault(); closeDialogs(); } });
  form.querySelector("#switch-to-text").addEventListener("click", function () {
    pasteMode = pasteMode === "rich" ? "text" : "rich";
    form.querySelector("#current-mode").textContent = pasteMode === "rich" ? this.dataset.richLabel : this.dataset.textLabel;
    this.textContent = pasteMode === "rich" ? this.dataset.textSwitch : this.dataset.richSwitch;
  });
  form.addEventListener("submit", function () { sync(); });
  source.hidden = true;
  container.hidden = false;
  active = true;
}());
