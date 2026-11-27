(function () {
  "use strict";

  function nonce(value) { return /^(?:[5-9]\d{3}|[1-9]\d{4})$/.test(value) && Number(value) < 99999; }
  function integer(value, minimum) {
    if (!/^-?(?:0|[1-9]\d*)$/.test(String(value))) return null;
    var number = Number(value);
    return Number.isSafeInteger(number) && number >= minimum ? number : null;
  }
  function sourceURL(value, context) {
    try {
      if (typeof value !== "string" || !value.startsWith("/") || value.startsWith("//") || /[\\\s]/.test(value)) return null;
      var parsed = new URL(value, "http://native.invalid");
      if (parsed.origin !== "http://native.invalid" || parsed.pathname !== "/bbs/userguessbook.html" || parsed.hash) return null;
      var expected = {action: "class", siteid: context.site, classid: context.classid, touserid: context.target, ot: context.order, getTotal: context.total};
      var seen = new Set();
      for (var pair of parsed.searchParams) {
        if (seen.has(pair[0]) || !Object.prototype.hasOwnProperty.call(expected, pair[0]) || pair[1] !== expected[pair[0]]) return null;
        seen.add(pair[0]);
      }
      if (seen.size !== Object.keys(expected).length) return null;
      return parsed;
    } catch (_) { return null; }
  }
  function pageURL(source, number) {
    if (integer(number, 0) === null) return null;
    var parsed = new URL(source.href);
    parsed.searchParams.set("page", String(number));
    return parsed.pathname + parsed.search;
  }
  function textForm(form) {
    var value = form.getAttribute("data-guestbook-source-nonce");
    var inputName = form.getAttribute("data-guestbook-source-input");
    if (!nonce(value) || inputName !== "con" + value + "tent" || form.getAttribute("data-guestbook-post-field") !== "content" ||
        form.getAttribute("action") !== "/bbs/userguessbook.html" || form.method.toLowerCase() !== "post") return false;
    var input = form.querySelector('[data-guestbook-content="1"]');
    if (!input || input.name !== inputName || String(input.maxLength) !== "300") return false;
    var fields = Array.from(form.querySelectorAll('input[type="hidden"]'));
    var names = ["action", "touserid", "siteid", "face", "classid", "sid"];
    if (fields.length !== names.length || fields.some(function (field, i) { return field.name !== names[i]; }) || fields[0].value !== "add") return false;
    var submit = form.querySelector('[data-guestbook-bridge-submit="1"]');
    if (submit && "onformdata" in form) submit.disabled = false;
    form.addEventListener("formdata", function (event) {
      var submitted = event.formData.get(inputName);
      event.formData.delete(inputName);
      event.formData.set("content", submitted === null ? "" : submitted);
    });
    form.addEventListener("submit", function (event) {
      if (!("onformdata" in form)) event.preventDefault();
    });
    return true;
  }
  function inertRows(list) {
    if (!list || list.querySelector("script,form,input,textarea,button,select,iframe,object,embed,style,link,meta,base")) return false;
    for (var node of list.querySelectorAll("*")) {
      for (var attribute of node.attributes) {
        if (/^on/i.test(attribute.name) || attribute.name === "srcdoc") return false;
      }
    }
    return true;
  }
  function installPager(root, pager) {
    var count = integer(pager.getAttribute("data-guestbook-pager-count"), 2);
    var current = integer(pager.getAttribute("data-guestbook-pager-page"), 1);
    var value = pager.getAttribute("data-guestbook-pager-nonce");
    if (count === null || current === null || !nonce(value) || value !== root.getAttribute("data-guestbook-nonce") || pager.getAttribute("data-guestbook-pager-field") !== "page") return false;
    var sourceText = pager.getAttribute("data-guestbook-pager-source");
    var context = {site: root.getAttribute("data-guestbook-site"), classid: root.getAttribute("data-guestbook-class"), target: root.getAttribute("data-guestbook-target"), order: root.getAttribute("data-guestbook-order"), total: pager.getAttribute("data-guestbook-pager-total")};
    var source = sourceURL(sourceText, context);
    if (!source) return false;
    var custom = pager.querySelector('[data-guestbook-custompage="1"]');
    if (custom) custom.addEventListener("keydown", function (event) {
      if (event.key !== "Enter") return;
      event.preventDefault();
      var target = integer(custom.value, 0);
      if (target !== null) window.location.assign(pageURL(source, target));
    });
    var select = pager.querySelector('[data-guestbook-select="1"]');
    if (select) {
      if (select.getAttribute("data-guestbook-select-first") !== "1" || integer(select.getAttribute("data-guestbook-select-last"), 2) !== count) return false;
      // Large original select ranges stay reachable via an adjacent lazy
      // window, rather than allocating one option for every possible page.
      function windowOptions(center) {
        var first = Math.max(1, Math.min(center - 64, count - 127));
        var last = Math.min(count, first + 127);
        var fragment = document.createDocumentFragment();
        for (var n = first; n <= last; n++) {
          var option = document.createElement("option");
          option.value = String(n); option.textContent = "\u7b2c" + n + "\u9875"; option.selected = n === center;
          fragment.appendChild(option);
        }
        select.replaceChildren(fragment);
      }
      windowOptions(Math.min(count, current));
      select.addEventListener("change", function () {
        var target = integer(select.value, 1);
        if (target !== null && target <= count) window.location.assign(pageURL(source, target));
      });
    }
    var more = pager.querySelector('[data-guestbook-loadmore="1"]');
    if (more) {
      var busy = false;
      more.addEventListener("click", async function (event) {
        event.preventDefault();
        if (busy || current >= count) return;
        var list = root.querySelector('[data-guestbook-list="1"]');
        if (!list) return;
        busy = true;
        try {
          var response = await fetch(pageURL(source, current + 1), {method: "GET", credentials: "same-origin", redirect: "error", headers: {Accept: "text/html"}});
          if (response.status !== 200 || !/^text\/html\b/i.test(response.headers.get("content-type") || "")) return;
          var parsed = new DOMParser().parseFromString(await response.text(), "text/html");
          var incoming = parsed.querySelector("main.kl-member-guestbook");
          if (!incoming || incoming.getAttribute("data-guestbook-site") !== context.site || incoming.getAttribute("data-guestbook-class") !== context.classid || incoming.getAttribute("data-guestbook-target") !== context.target || incoming.getAttribute("data-guestbook-order") !== context.order || incoming.getAttribute("data-guestbook-page") !== String(current + 1) || incoming.getAttribute("data-guestbook-list-reached") !== "true") return;
          var rows = incoming.querySelector('[data-guestbook-list="1"]');
          if (!inertRows(rows)) return;
          var actual = Array.from(rows.children).filter(function (node) { return node.getAttribute("data-guestbook-entry") === "1"; });
          if (!actual.length) return;
          for (var row of actual) list.appendChild(document.importNode(row, true));
          current++;
          var tip = pager.querySelector("#KL_show_tip");
          if (tip) tip.textContent = "\u52a0\u8f7d\u66f4\u591a(" + current + "/" + count + ")";
          more.setAttribute("href", pageURL(source, current + 1));
          if (current >= count) more.setAttribute("aria-disabled", "true");
        } catch (_) {
          more.setAttribute("data-pending-reason", "native guestbook next page could not be confirmed");
        } finally { busy = false; }
      });
    }
    return true;
  }
  function install() {
    var root = document.querySelector("main.kl-member-guestbook");
    if (!root) return;
    for (var form of root.querySelectorAll('form[data-guestbook-form="text"]')) {
      if (!textForm(form)) {
        form.setAttribute("data-pending-reason", "native TEXT input bridge could not be admitted");
        form.addEventListener("submit", function (event) { event.preventDefault(); });
      }
    }
    for (var pager of root.querySelectorAll("[data-guestbook-pager]")) installPager(root, pager);
  }
  if (typeof module !== "undefined" && module.exports) module.exports = {nonce: nonce, integer: integer, sourceURL: sourceURL, pageURL: pageURL, textForm: textForm, inertRows: inertRows, installPager: installPager};
  if (typeof document !== "undefined") {
    if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", install, {once: true});
    else install();
  }
}());
