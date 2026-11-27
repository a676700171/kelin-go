(() => {
  "use strict";

  const roots = document.querySelectorAll(".kl-book-view--reference[data-book-state='READY']");
  if (roots.length !== 1) return;
  const root = roots[0];
  const buttons = Array.from(root.querySelectorAll("button[data-view-toggle]"));
  const bindings = [];
  const seen = new Set();

  // Keep all information and native actions visible if enhancement is absent
  // or the complete page structure cannot be verified before changing it.
  for (const button of buttons) {
    const kind = button.getAttribute("data-view-toggle");
    const id = button.getAttribute("aria-controls");
    if (seen.has(kind) || !button.hidden || button.type !== "button") return;
    seen.add(kind);
    const expected = kind === "author" ? "book-view-author-details"
      : kind === "more" ? "book-view-more-actions" : "";
    if (!expected || id !== expected) return;
    const targets = document.querySelectorAll("#" + expected);
    if (targets.length !== 1 || !root.contains(targets[0]) || targets[0].hidden) return;
    const target = targets[0];
    const marker = kind === "author" ? "data-author-details" : "data-view-more-actions";
    if (!target.hasAttribute(marker)) return;
    bindings.push({ button, target, kind });
  }

  // Every collapsible region must have exactly one matching button.
  if (root.querySelectorAll("[data-author-details], [data-view-more-actions]").length !== bindings.length) return;
  for (const { button, target } of bindings) {
    button.addEventListener("click", () => {
      target.hidden = !target.hidden;
      button.setAttribute("aria-expanded", String(!target.hidden));
    });
  }
  // The saved reference shows author details, not the separate more-actions region.
  for (const { button, target, kind } of bindings) {
    target.hidden = kind === "more";
    button.setAttribute("aria-expanded", String(!target.hidden));
    button.hidden = false;
  }
})();


(() => {
  "use strict";

  const roots = document.querySelectorAll(".kl-book-view--reference[data-book-state='READY']");
  if (roots.length !== 1) return;
  const root = roots[0];
  const forms = root.querySelectorAll("form[data-view-form-purpose='QUICK_REPLY']");
  if (forms.length !== 1) return;
  const form = forms[0];
  if (form.getAttribute("data-original-show-ajax") !== "true") return;
  if (typeof fetch !== "function" || typeof FormData !== "function" ||
      typeof URLSearchParams !== "function" || typeof DOMParser !== "function") return;

  const keys = ["action", "id", "siteid", "lpage", "classid", "reply", "replyid", "touserid", "sid", "csrf"];
  const contextKeys = keys.filter(key => key !== "csrf");
  const controls = new Set([...keys, "content", "face", "secret", "sendmsg", "sendmsg2"]);
  const one = (parent, selector) => {
    const nodes = parent.querySelectorAll(selector);
    return nodes.length === 1 ? nodes[0] : null;
  };
  const readContext = source => {
    const fields = source.querySelectorAll("input[type='hidden']");
    if (fields.length < keys.length || fields.length > keys.length + 1) throw new Error("reply hidden context");
    const faces = source.querySelectorAll("[name='face']");
    if (faces.length !== 1 || (faces[0].tagName !== "SELECT" &&
        !(faces[0].tagName === "INPUT" && faces[0].getAttribute("type") === "hidden")))
      throw new Error("reply face control");
    const values = Object.create(null);
    for (const field of fields) {
      const key = field.getAttribute("name");
      if (key === "face") continue;
      if (!keys.includes(key) || Object.prototype.hasOwnProperty.call(values, key)) throw new Error("reply hidden field");
      values[key] = field.value;
    }
    if (Object.keys(values).length !== keys.length || values.action !== "add" || !values.csrf.trim())
      throw new Error("reply admission");
    return values;
  };
  const targetURL = (source, values) => {
    if (source.getAttribute("method").toLowerCase() !== "post") throw new Error("reply method");
    const url = new URL(source.getAttribute("action"), location.href);
    if (url.origin !== location.origin || url.pathname !== "/bbs/book_re.html" ||
        url.hash || url.username || url.password) throw new Error("reply native target");
    const seen = new Set();
    for (const [key, value] of url.searchParams) {
      if (!keys.includes(key) || seen.has(key) || values[key] !== value) throw new Error("reply target context");
      seen.add(key);
    }
    return url;
  };

  const submit = one(form, "input[type='button'][name='g']#submit");
  const content = one(form, "textarea[name='content']");
  const records = one(root, "#bbsrelist[data-view-slot='replies']");
  if (!submit || !content || !records || form.id !== "book-view-quick-form") return;
  let context, target;
  try {
    context = readContext(form);
    target = targetURL(form, context);
    if (context.id !== root.getAttribute("data-post-id") ||
        context.siteid !== root.getAttribute("data-view-site-id") ||
        context.classid !== root.getAttribute("data-view-class-id") ||
        !form.getAttribute("data-view-original-query")) return;
  } catch (_) { return; }

  const idleLabel = submit.value;
  const refreshNotice = "\u8bf7\u5237\u65b0\u9875\u9762\u540e\u518d\u63d0\u4ea4\uff0c\u5f53\u524d\u8349\u7a3f\u672a\u6e05\u9664\u3002";
  let busy = false, admitted = true;
  let popup = null;
  const notice = document.createElement("p");
  notice.className = "tip";
  notice.setAttribute("data-view-quick-notice", "");
  notice.setAttribute("role", "status");
  notice.hidden = true;
  form.appendChild(notice);

  // Preserve showBox's luck structure and two-second lifetime, not its HTML sink.
  const showBox = (message, formatted) => {
    if (popup && popup.parentNode) popup.parentNode.removeChild(popup);
    const box = document.createElement("div");
    box.className = "luck kl-view-quick-popup";
    box.id = "book-view-quick-luck";
    const make = (className, parent, tag = "div") => {
      const element = document.createElement(tag);
      element.className = className;
      parent.appendChild(element);
      return element;
    };
    const child = make("luck-child", make("luck-table-cell", make("luck-table", box)));
    child.setAttribute("role", "status");
    const title = make("luck-title", child, "h3");
    title.appendChild(document.createTextNode("\u7cfb\u7edf\u63d0\u793a"));
    const close = make("luck-close", title, "button");
    close.type = "button";
    close.textContent = "\u00d7";
    close.setAttribute("aria-label", "\u5173\u95ed");
    const body = make("luck-con", child);
    if (formatted) body.appendChild(formatted);
    else body.textContent = message;
    make("luck-shade", box);
    document.body.appendChild(box);
    popup = box;
    const remove = () => {
      if (box.parentNode) box.parentNode.removeChild(box);
      if (popup === box) popup = null;
    };
    close.addEventListener("click", remove);
    setTimeout(remove, 2000);
  };

  const messageFragment = source => {
    const fragment = document.createDocumentFragment();
    const copy = (node, parent) => {
      if (node.nodeType === 3) parent.appendChild(document.createTextNode(node.nodeValue));
      else if (node.nodeType === 1 && node.tagName === "B" && node.attributes.length === 0) {
        const bold = document.createElement("b");
        parent.appendChild(bold);
        for (const child of node.childNodes) copy(child, bold);
      } else throw new Error("reply message markup");
    };
    for (const child of source.childNodes) copy(child, fragment);
    return fragment;
  };
  const recordFragment = source => {
    const forbidden = new Set(["SCRIPT", "STYLE", "META", "LINK", "BASE", "FORM", "INPUT", "BUTTON",
      "TEXTAREA", "SELECT", "OPTION", "IFRAME", "FRAME", "FRAMESET", "OBJECT", "EMBED", "TEMPLATE"]);
    for (const element of source.querySelectorAll("*")) {
      if (forbidden.has(element.tagName) || element.tagName.includes("-") ||
          element.hasAttribute("is") || element.namespaceURI !== "http://www.w3.org/1999/xhtml")
        throw new Error("reply active record");
      for (const attr of element.attributes) {
        if (/^on/i.test(attr.name) || ["srcdoc", "srcset"].includes(attr.name.toLowerCase()))
          throw new Error("reply active attribute");
        if (["href", "src", "xlink:href", "poster", "background"].includes(attr.name.toLowerCase())) {
          const url = new URL(attr.value, target);
          if (url.protocol !== "http:" && url.protocol !== "https:") throw new Error("reply active URL");
        }
        if (attr.name.toLowerCase() === "style" &&
            /expression\s*\(|(?:javascript|vbscript)\s*:|@import|behavior\s*:|-moz-binding/i.test(attr.value))
          throw new Error("reply active style");
      }
    }
    const fragment = document.createDocumentFragment();
    for (const child of source.childNodes) fragment.appendChild(document.importNode(child, true));
    return fragment;
  };

  const send = async () => {
    if (busy) return;
    if (!admitted) { showBox(refreshNotice); return; }
    if (content.value === "") { showBox("\u56de\u590d\u4e0d\u80fd\u4e3a\u7a7a\uff01"); return; }
    let body;
    try {
      const live = readContext(form);
      if (keys.some(key => live[key] !== context[key]) || targetURL(form, live).href !== target.href)
        throw new Error("reply changed context");
      body = new URLSearchParams();
      const seen = new Set();
      for (const [key, value] of new FormData(form)) {
        if (!controls.has(key) || seen.has(key) || typeof value !== "string") throw new Error("reply control");
        if ((key === "sendmsg" || key === "sendmsg2") && value !== "1") throw new Error("reply notification");
        seen.add(key);
        body.append(key, value);
      }
      if (keys.some(key => !seen.has(key)) || !seen.has("content") || !seen.has("face"))
        throw new Error("reply missing control");
    } catch (_) {
      admitted = false;
      notice.textContent = refreshNotice;
      notice.hidden = false;
      showBox(refreshNotice);
      return;
    }

    busy = true;
    admitted = false;
    submit.disabled = true;
    submit.value = "\u63d0\u4ea4\u4e2d...";
    notice.hidden = true;
    try {
      const response = await fetch(target.href, {
        method: "POST", credentials: "same-origin", redirect: "error",
        headers: { "Content-Type": "application/x-www-form-urlencoded;charset=UTF-8" },
        body: body.toString()
      });
      if (![200, 401, 403, 404, 503].includes(response.status) || response.redirected || response.url !== target.href ||
          !/^text\/html(?:;|$)/i.test(response.headers.get("Content-Type") || ""))
        throw new Error("reply response boundary");
      const parsed = new DOMParser().parseFromString(await response.text(), "text/html");
      const main = one(parsed, "main[data-replies-outcome]");
      if (!main) throw new Error("reply native response");
      const outcome = main.getAttribute("data-replies-outcome");
      const statusByOutcome = {
        READY: [200], DENIED: [401, 403], LOCKED: [403], PENDING: [503], NOT_FOUND: [404]
      };
      if (!Object.prototype.hasOwnProperty.call(statusByOutcome, outcome) ||
          !statusByOutcome[outcome].includes(response.status)) throw new Error("reply outcome status");
      const shown = main.getAttribute("data-replies-list-presentation");
      const success = one(main, "[data-replies-slot='success-message']");
      const info = one(main, "[data-replies-slot='message']");
      const password = one(main, "[data-replies-slot='password-message']");
      const reward = one(main, "[data-replies-slot='action-success']");
      const messages = main.querySelectorAll("[data-replies-slot='success-message'], [data-replies-slot='message'], [data-replies-slot='password-message'], [data-replies-slot='action-success']");
      if (messages.length !== 1 || !messages[0].textContent.trim()) throw new Error("reply message ambiguity");
      const message = messages[0].textContent;
      let formatted = success ? messageFragment(success) : null;
      if (main.getAttribute("data-replies-site-id") !== context.siteid)
        throw new Error("reply response site");
      if (outcome === "READY") {
        if (main.getAttribute("data-post-id") !== context.id ||
            main.getAttribute("data-replies-class-id") !== context.classid ||
            main.getAttribute("data-replies-original-query") !== form.getAttribute("data-view-original-query") ||
            (shown !== "SHOWN" && shown !== "HIDDEN")) throw new Error("reply response context");
        const freshRecords = main.querySelectorAll("#bbsrelist[data-replies-slot='records']");
        const freshForms = main.querySelectorAll("#book-replies-form");
        if (shown === "SHOWN") {
          if (password || reward || freshRecords.length !== 1 || freshForms.length > 1)
            throw new Error("reply shown response");
          if (!["RECORDS", "EMPTY", "PENDING"].includes(freshRecords[0].getAttribute("data-reply-state")))
            throw new Error("reply record state");
          const replacement = recordFragment(freshRecords[0]);
          if (freshForms.length === 1) {
            const nextForm = freshForms[0];
            if (nextForm.tagName !== "FORM") throw new Error("reply renewed form");
            const next = readContext(nextForm);
            if (nextForm.getAttribute("data-replies-form-purpose") !== "REPLY_SUBMIT" ||
                nextForm.getAttribute("data-original-show-ajax") !== "true" ||
                contextKeys.some(key => next[key] !== context[key]) ||
                targetURL(nextForm, next).href !== target.href) throw new Error("reply renewed admission");
            const csrf = one(form, "input[type='hidden'][name='csrf']");
            if (!csrf) throw new Error("reply lost admission");
            csrf.value = next.csrf;
            context = next;
            admitted = true;
          }
          records.replaceChildren(replacement);
          records.classList.add("kl-book-replies", "kl-book-replies--reference", "kl-replies-records");
          records.setAttribute("data-reply-state", freshRecords[0].getAttribute("data-reply-state") || "");
        } else if (freshRecords.length || freshForms.length) throw new Error("reply hidden response");
      } else {
        if (!["DENIED", "LOCKED", "PENDING", "NOT_FOUND"].includes(outcome) ||
            success || password || reward || main.querySelector("#book-replies-form, [data-replies-slot='records']"))
          throw new Error("reply terminal response");
      }
      showBox(message, formatted);
      notice.textContent = admitted ? message : message + " " + refreshNotice;
      notice.hidden = false;
    } catch (_) {
      // A lost response may follow a committed write: never replay or POST-fallback.
      admitted = false;
      notice.textContent = "\u7f51\u7edc\u95ee\u9898\uff0c\u63d0\u4ea4\u5931\u8d25\uff01 " + refreshNotice;
      notice.hidden = false;
      showBox("\u7f51\u7edc\u95ee\u9898\uff0c\u63d0\u4ea4\u5931\u8d25\uff01");
    } finally {
      busy = false;
      submit.disabled = false;
      submit.value = idleLabel;
    }
  };
  submit.addEventListener("click", send);
  form.addEventListener("submit", event => { event.preventDefault(); send(); });
  const initNote = one(form, "[data-view-quick-init-note]");
  if (initNote) initNote.hidden = true;
})();
