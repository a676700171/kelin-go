(function (root) {
  "use strict";

  function one(parent, selector) {
    var found = parent.querySelectorAll(selector);
    return found.length === 1 ? found[0] : null;
  }

  function publicTarget(value, origin, site, depth) {
    if (typeof value !== "string" || value.length > 8192 || depth > 4 ||
        !value.startsWith("/") || value.startsWith("//") || /[\\\r\n\t\0]/.test(value) || /%(?![0-9a-f]{2})/i.test(value)) return false;
    var rawPath;
    try { rawPath = decodeURIComponent(value.split(/[?#]/)[0]); } catch (_) { return false; }
    if (rawPath.startsWith("//") || /[\\\r\n\t\0]/.test(rawPath) ||
        rawPath.split("/").some(function (part) { return part === "." || part === ".."; })) return false;
    var url;
    try { url = new URL(value, origin); } catch (_) { return false; }
    if (url.origin !== origin || url.username || url.password ||
        (url.pathname !== "/" && !url.pathname.toLowerCase().endsWith(".html"))) return false;
    var siteCount = 0, valid = true, returns = Object.create(null);
    url.searchParams.forEach(function (entry, name) {
      name = name.toLowerCase();
      if (/^(sid|token|csrf|csrftoken|password|passwd|logpass|session|sessionid)$/.test(name)) valid = false;
      if (name === "siteid") { siteCount += 1; if (!entry || entry !== site) valid = false; }
      if (name === "backurl" || name === "return") {
        returns[name] = (returns[name] || 0) + 1;
        if (returns[name] > 1 || entry && !publicTarget(entry, origin, site, depth + 1)) valid = false;
      }
    });
    return valid && siteCount <= 1;
  }

  // The existing native search navigation carries SID, but is not an identity
  // proof. Its strict route/scope contract is separate from public menu links.
  function searchFallbackTarget(value, origin, site, cls) {
    if (typeof value !== "string" || !value.startsWith("/") || value.startsWith("//") ||
        value.length > 8192 || /[\\\r\n\t\0]/.test(value) || /%(?![0-9a-f]{2})/i.test(value)) return false;
    if (value.split(/[?#]/)[0] !== "/bbs/book_search.html") return false;
    var url;
    try { url = new URL(value, origin); } catch (_) { return false; }
    if (url.origin !== origin || url.username || url.password || url.hash || url.pathname !== "/bbs/book_search.html") return false;
    var counts = { siteid: 0, classid: 0, sid: 0 }, valid = true;
    url.searchParams.forEach(function (entry, name) {
      if (!Object.prototype.hasOwnProperty.call(counts, name)) { valid = false; return; }
      counts[name] += 1;
      if (counts[name] > 1 || name === "siteid" && entry !== site || name === "classid" && entry !== cls) valid = false;
    });
    return valid && counts.siteid === 1 && counts.classid === 1;
  }

  function enhance(doc, origin) {
    var header = one(doc, '[data-header-interaction="1"]');
    if (!header || header.dataset.headerReady === "1" ||
        doc.body.classList.contains("kl-native--main-login")) return false;
    var menu = one(header, "[data-header-menu]");
    var toggle = one(header, "[data-header-toggle]");
    var panel = one(header, "[data-header-panel]");
    var mask = one(header, "[data-header-mask]");
    var search = one(header, "[data-header-search-toggle]");
    var site = header.getAttribute("data-siteid");
    var cls = header.getAttribute("data-classid");
    if (!site || !menu || menu.tagName !== "DETAILS" || !toggle || toggle.tagName !== "SUMMARY" ||
        toggle.parentNode !== menu || !panel || panel.parentNode !== header ||
        !mask || !search || search.tagName !== "A" ||
        !searchFallbackTarget(search.getAttribute("href"), origin, site, cls)) return false;
    var panelID = panel.getAttribute("id");
    if (panelID !== "kl-header-panel" || doc.querySelectorAll('[id="' + panelID + '"]').length !== 1 ||
        toggle.getAttribute("aria-controls") !== panelID) return false;

    // Validate every relevant node before mutating the trusted, typed shell.
    var forms = header.querySelectorAll("[data-header-search-form]");
    var form = null, key = null, close = null;
    if (forms.length > 1) return false;
    if (forms.length === 1) {
      form = forms[0];
      var id = form.getAttribute("id");
      var action = form.getAttribute("action");
      var searchClass = form.getAttribute("data-classid");
      if (form.tagName !== "FORM" || id !== "kl-header-search-form" || doc.querySelectorAll('[id="' + id + '"]').length !== 1 ||
          !cls || !/^(0|[1-9][0-9]*)$/.test(searchClass || "") || search.getAttribute("aria-controls") !== id ||
          (form.getAttribute("method") || "").toLowerCase() !== "get" ||
          (action !== "/bbs/book_search.html" && action !== "/bbs/book_list.html")) return false;
      var expected = { siteid: site, classid: searchClass, action: "search", type: "title" };
      var fields = Array.from(form.elements).filter(function (element) { return !!element.name; });
      if (fields.length !== 5) return false;
      for (var name of Object.keys(expected)) {
        var matches = fields.filter(function (element) { return element.name === name; });
        if (matches.length !== 1 || matches[0].type !== "hidden" || matches[0].disabled ||
            matches[0].value !== expected[name]) return false;
      }
      var keys = fields.filter(function (element) { return element.name === "key"; });
      key = keys.length === 1 ? keys[0] : null;
      close = one(form, "[data-header-search-close]");
      if (!key || key.type !== "text" || key.disabled || !close || close.tagName !== "BUTTON" ||
          close.type !== "button" || !one(form, 'button[type="submit"]')) return false;
    }
    var publicLinks = panel.querySelectorAll("[data-header-public] a");
    for (var link of publicLinks) {
      if (!publicTarget(link.getAttribute("href"), origin, site, 0)) return false;
    }

    var mode = "closed";
    var restore = null;
    var priorOverflow = doc.body.style.overflow;
    var focusGeneration = 0, focusFrame = null, focusTransition = null;
    function cancelMenuFocus() {
      focusGeneration += 1;
      if (focusFrame !== null && typeof root.cancelAnimationFrame === "function") root.cancelAnimationFrame(focusFrame);
      focusFrame = null;
      if (focusTransition !== null) panel.removeEventListener("transitionend", focusTransition);
      focusTransition = null;
    }
    function focusablePanel() {
      return Array.from(panel.querySelectorAll('a[href], button:not([disabled]), [tabindex="0"]'))
        .filter(function (element) { return !element.hidden && element.getAttribute("aria-disabled") !== "true"; });
    }
    function show(next, returnFocus, opener) {
      cancelMenuFocus();
      var wasOpen = mode !== "closed";
      if (next !== "closed" && (!wasOpen || opener)) restore = opener || doc.activeElement;
      mode = next;
      header.dataset.menuOpen = next === "menu" ? "1" : "0";
      doc.body.dataset.headerMenuOpen = next === "menu" ? "1" : "0";
      header.dataset.searchOpen = next === "search" ? "1" : "0";
      menu.open = next === "menu";
      toggle.setAttribute("aria-expanded", next === "menu" ? "true" : "false");
      panel.setAttribute("aria-hidden", next === "menu" ? "false" : "true");
      mask.hidden = next === "closed";
      if (form) { form.hidden = next !== "search"; search.setAttribute("aria-expanded", next === "search" ? "true" : "false"); }
      doc.body.style.overflow = next === "menu" ? "hidden" : priorOverflow;
      if (next === "menu") {
        var first = focusablePanel()[0];
        (first || toggle).focus();
        if (first && !panel.contains(doc.activeElement) && typeof root.requestAnimationFrame === "function") {
          var generation = focusGeneration, anchor = doc.activeElement;
          // A newly visible CSS panel may reject the synchronous focus attempt.
          focusFrame = root.requestAnimationFrame(function () {
            if (generation !== focusGeneration) return;
            focusFrame = null;
            var current = function () {
              return generation === focusGeneration && mode === "menu" && menu.open && panel.isConnected && first.isConnected &&
                doc.activeElement === anchor && !panel.contains(doc.activeElement);
            };
            var visible = function () {
              return typeof root.getComputedStyle !== "function" || root.getComputedStyle(panel).visibility === "visible";
            };
            if (!current()) return;
            if (visible()) { first.focus(); return; }
            // Visibility can stay hidden beyond the first frame of its transition.
            var settled = function (event) {
              if (generation !== focusGeneration || event.target !== panel ||
                  event.propertyName !== "visibility" && event.propertyName !== "transform") return;
              if (current() && !visible()) return;
              if (focusTransition === settled) {
                panel.removeEventListener("transitionend", settled);
                focusTransition = null;
              }
              if (current()) first.focus();
            };
            focusTransition = settled;
            panel.addEventListener("transitionend", settled);
          });
        }
      } else if (next === "search") key.focus();
      else if (returnFocus && wasOpen && restore && restore.isConnected) restore.focus();
    }
    doc.addEventListener("focusin", function () { if (focusFrame !== null || focusTransition !== null) cancelMenuFocus(); });
    toggle.addEventListener("click", function (event) {
      event.preventDefault();
      show(mode === "menu" ? "closed" : "menu", true, toggle);
    });
    // Native summary still works when JS is absent; reconcile programmatic/native toggles.
    menu.addEventListener("toggle", function () {
      if (menu.open !== (mode === "menu")) show(menu.open ? "menu" : "closed", true);
    });
    mask.addEventListener("click", function () { show("closed", true); });
    if (form) {
      search.addEventListener("click", function (event) {
        if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey || event.button > 0) return;
        event.preventDefault();
        show(mode === "search" ? "closed" : "search", true, search);
      });
      close.addEventListener("click", function () { show("closed", true); });
      // Do not intercept submit: Enter and the real submit button use the browser's GET.
    }
    doc.addEventListener("keydown", function (event) {
      if (mode === "closed") return;
      if (event.key === "Escape") { event.preventDefault(); show("closed", true); return; }
      if (mode !== "menu" || event.key !== "Tab") return;
      cancelMenuFocus();
      var items = [toggle].concat(focusablePanel());
      var current = items.indexOf(doc.activeElement);
      if (event.shiftKey && current <= 0) { event.preventDefault(); items[items.length - 1].focus(); }
      else if (!event.shiftKey && (current === items.length - 1 || current === -1)) { event.preventDefault(); items[0].focus(); }
    });
    header.dataset.headerReady = "1";
    doc.body.classList.add("kl-native-header-ready");
    show(menu.open ? "menu" : "closed", false);
    return true;
  }

  if (typeof module === "object" && module.exports) module.exports = { enhance: enhance, publicTarget: publicTarget, searchFallbackTarget: searchFallbackTarget };
  else if (root.document) {
    if (root.document.readyState === "loading") root.document.addEventListener("DOMContentLoaded", function () { enhance(root.document, root.location.origin); }, { once: true });
    else enhance(root.document, root.location.origin);
  }
})(typeof window !== "undefined" ? window : globalThis);
