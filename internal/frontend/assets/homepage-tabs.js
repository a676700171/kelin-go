(function () {
  'use strict';

  function uniqueID(id) {
    return document.querySelectorAll('[id="' + id + '"]');
  }

  function completeChildren(node, expected) {
    var children = Array.from(node.children);
    return children.length === expected.length && children.every(function (child, i) {
      return child === expected[i];
    }) && Array.from(node.childNodes).every(function (child) {
      return child.nodeType === 1 || child.nodeType === 8 ||
        child.nodeType === 3 && !child.textContent.trim();
    });
  }

  function plainText(node) {
    return Array.from(node.childNodes).every(function (child) {
      return child.nodeType === 3 || child.nodeType === 8;
    });
  }

  var mains = document.querySelectorAll('main.kl-native-homepage--reference');
  var boxes = uniqueID('tabBox1');
  var bodies = uniqueID('tabBox1-bd');
  if (mains.length !== 1 || boxes.length !== 1 || bodies.length !== 1) return;
  var main = mains[0], box = boxes[0], body = bodies[0];
  if (!main.contains(box) || !box.classList.contains('tabBox') || box.dataset.nativeTabs === '1') return;
  var head = box.children[0];
  if (!head || !head.classList.contains('hd') || body.parentNode !== box ||
      !body.classList.contains('bd') || !completeChildren(box, [head, body])) return;
  var title = head.children[0], list = head.children[1];
  if (!title || title.tagName !== 'H3' || !list || list.tagName !== 'UL' ||
      !completeChildren(head, [title, list])) return;
  var items = Array.from(list.children), panels = Array.from(body.children), labels = [];
  if (items.length !== 2 || panels.length !== 2 || !completeChildren(list, items) ||
      !completeChildren(body, panels)) return;
  for (var i = 0; i < 2; i++) {
    var item = items[i], span = item.children[0];
    if (item.tagName !== 'LI' || !span || span.tagName !== 'SPAN' ||
        span.getAttribute('class') !== 'native-module-pending' || !completeChildren(item, [span]) ||
        span.children.length !== 1 || span.children[0].tagName !== 'SMALL' || !plainText(span.children[0]) ||
        !Array.from(span.childNodes).every(function (child) {
          return child === span.children[0] || child.nodeType === 3 || child.nodeType === 8;
        }) || panels[i].tagName !== 'DIV' || !panels[i].classList.contains('con') ||
        panels[i].hasAttribute('id') || uniqueID('tabBox1-native-tab-' + i).length ||
        uniqueID('tabBox1-native-panel-' + i).length) return;
    var spanNodes = Array.from(span.childNodes);
    if (spanNodes.slice(spanNodes.indexOf(span.children[0]) + 1).some(function (child) {
      return child.nodeType === 3 && child.textContent.trim();
    })) return;
    var label = spanNodes.filter(function (child) {
      return child.nodeType === 3;
    }).map(function (child) { return child.textContent; }).join('').trim();
    if (!label || !span.children[0].textContent.trim()) return;
    labels.push(label);
  }

  // Validation above is read-only; only this reviewed two-tab shape is enhanced.
  var tabs = items.map(function (item, index) {
    var tab = document.createElement('a');
    tab.id = 'tabBox1-native-tab-' + index;
    tab.href = '#tabBox1-native-panel-' + index;
    tab.textContent = labels[index];
    tab.setAttribute('role', 'tab');
    tab.setAttribute('aria-controls', 'tabBox1-native-panel-' + index);
    item.replaceChild(tab, item.children[0]);
    panels[index].id = 'tabBox1-native-panel-' + index;
    panels[index].setAttribute('role', 'tabpanel');
    panels[index].setAttribute('aria-labelledby', tab.id);
    panels[index].setAttribute('tabindex', '0');
    return tab;
  });
  list.setAttribute('role', 'tablist');
  list.setAttribute('aria-label', title.textContent.trim());
  box.dataset.nativeTabs = '1';
  var selected = 0;
  function select(index, focus) {
    selected = index;
    tabs.forEach(function (tab, current) {
      var active = current === index;
      items[current].classList.toggle('on', active);
      tab.setAttribute('aria-selected', String(active));
      tab.setAttribute('tabindex', active ? '0' : '-1');
      panels[current].hidden = !active;
    });
    if (focus) tabs[index].focus();
  }
  tabs.forEach(function (tab, index) {
    tab.addEventListener('click', function (event) {
      event.preventDefault();
      select(index, false);
    });
    tab.addEventListener('keydown', function (event) {
      var next;
      if (event.key === 'ArrowRight') next = (index + 1) % 2;
      else if (event.key === 'ArrowLeft') next = (index + 1) % 2;
      else if (event.key === 'Home') next = 0;
      else if (event.key === 'End') next = 1;
      else if (event.key === 'Enter' || event.key === ' ') next = index;
      else return;
      event.preventDefault();
      select(next, true);
    });
  });
  var start = null;
  body.addEventListener('touchstart', function (event) {
    start = event.touches.length === 1 ? {
      id: event.touches[0].identifier, x: event.touches[0].clientX, y: event.touches[0].clientY
    } : null;
  }, {passive: true});
  body.addEventListener('touchmove', function (event) {
    if (event.touches.length !== 1) start = null;
  }, {passive: true});
  body.addEventListener('touchcancel', function () { start = null; }, {passive: true});
  body.addEventListener('touchend', function (event) {
    var origin = start;
    start = null;
    if (!origin || event.touches.length) return;
    var touch = Array.from(event.changedTouches).find(function (point) { return point.identifier === origin.id; });
    if (!touch) return;
    var dx = touch.clientX - origin.x, dy = touch.clientY - origin.y;
    if (Math.abs(dx) < 40 || Math.abs(dx) <= Math.abs(dy) * 1.3) return;
    var next = Math.max(0, Math.min(1, selected + (dx < 0 ? 1 : -1)));
    if (next === selected) return;
    if (event.cancelable) event.preventDefault();
    select(next, false);
  }, {passive: false});
  select(0, false);
  var pending = box.nextElementSibling;
  if (pending && pending.tagName === 'P' && pending.classList.contains('native-widget-pending') &&
      pending.getAttribute('data-native-homepage-pending') === 'tabBox1') pending.remove();
})();
