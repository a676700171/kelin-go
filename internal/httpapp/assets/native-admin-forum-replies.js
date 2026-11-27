(function () {
  'use strict';
  var form = document.getElementById('form1');
  if (!form) return;
  var command = document.getElementById('CommandType');
  var selection = document.getElementById('hidHangBiaoShis');
  var csrf = document.getElementById('csrf');
  var queryAction = form.getAttribute('action');
  var reviewing = false;
  var deleting = false;
  var boxes = function () { return Array.from(form.querySelectorAll('input[name="chkSelect"]')); };
  var all = document.getElementById('chkAll');
  var selected = function () { return boxes().filter(function (box) { return box.checked; }).map(function (box) { return box.value; }); };
  var syncAll = function () {
    var items = boxes(), count = selected().length;
    all.checked = items.length > 0 && count === items.length;
    all.indeterminate = count > 0 && count < items.length;
  };
  all.addEventListener('change', function () { boxes().forEach(function (box) { box.checked = all.checked; }); all.indeterminate = false; });
  boxes().forEach(function (box) { box.addEventListener('change', syncAll); });
  form.querySelectorAll('[data-navigation]').forEach(function (button) {
    button.addEventListener('click', function () {
      if (button.disabled || button.getAttribute('aria-disabled') === 'true') return;
      var target = button.getAttribute('data-navigation');
      var input = button.getAttribute('data-navigation-input');
      if (input) target += '?classid=' + encodeURIComponent(document.getElementById(input).value);
      if (target) window.location.href = target;
    });
  });
  form.querySelectorAll('[data-modify]').forEach(function (button) {
    button.addEventListener('click', function () {
      if (button.disabled) return;
      var ids = selected();
      if (ids.length === 0) { window.alert(button.getAttribute('data-empty-message')); return; }
      if (ids.length > 1) { window.alert(button.getAttribute('data-multiple-message')); return; }
      var target = button.getAttribute('data-modify');
      if (target) window.location.href = target + '?bookid=' + encodeURIComponent(ids[0]);
    });
  });
  form.querySelectorAll('[data-review-command]').forEach(function (button) {
    button.addEventListener('click', function () {
      if (button.disabled) return;
      var action = button.getAttribute('data-review-command');
      if (action !== 'Check' && action !== 'UnCheck') return;
      var ids = selected();
      if (ids.length === 0) { window.alert(button.getAttribute('data-empty-message')); return; }
      var token = form.getAttribute('data-review-token');
      if (!token || token === form.getAttribute('data-query-token') || token === form.getAttribute('data-delete-token')) return;
      command.disabled = selection.disabled = false;
      command.value = action;
      selection.value = ids.join(',');
      csrf.value = token;
      form.action = queryAction;
      reviewing = true;
      try { form.requestSubmit(); } finally { reviewing = false; }
    });
  });
  form.querySelectorAll('[data-delete-command]').forEach(function (button) {
    button.addEventListener('click', function () {
      if (button.disabled) return;
      var action = button.getAttribute('data-delete-command');
      if (action !== 'Del') return;
      var ids = selected();
      if (ids.length === 0) { window.alert(button.getAttribute('data-empty-message')); return; }
      var token = form.getAttribute('data-delete-token');
      if (!token || token === form.getAttribute('data-query-token') || token === form.getAttribute('data-review-token')) return;
      if (!window.confirm(button.getAttribute('data-confirm-message'))) return;
      command.disabled = selection.disabled = false;
      command.value = 'Del';
      selection.value = ids.join(',');
      csrf.value = token;
      form.action = queryAction;
      deleting = true;
      try { form.requestSubmit(); } finally { deleting = false; }
    });
  });
  form.addEventListener('submit', function (event) {
    var submitter = event.submitter;
    form.querySelectorAll('input[data-enter-submit]').forEach(function (input) { input.remove(); });
    var querySubmit = submitter && (submitter.id === 'bt_DoSearch' || submitter.id === 'bt_go');
    if (reviewing && !deleting && !submitter && !querySubmit) {
      if ((command.value !== 'Check' && command.value !== 'UnCheck') || !selection.value ||
          !csrf.value || csrf.value !== form.getAttribute('data-review-token') ||
          csrf.value === form.getAttribute('data-query-token') || csrf.value === form.getAttribute('data-delete-token')) {
        event.preventDefault(); return;
      }
    } else if (deleting && !reviewing && !submitter && !querySubmit) {
      if (command.value !== 'Del' || !selection.value || !csrf.value ||
          csrf.value !== form.getAttribute('data-delete-token') || csrf.value === form.getAttribute('data-query-token') ||
          csrf.value === form.getAttribute('data-review-token')) {
        event.preventDefault(); return;
      }
    } else {
      // Enter is a query, even after a cancelled or interrupted command submit.
      command.value = selection.value = '';
      command.disabled = selection.disabled = true;
      csrf.value = form.getAttribute('data-query-token');
      if (!querySubmit) {
        var enter = document.createElement('input');
        enter.type = 'hidden'; enter.name = 'bt_DoSearch'; enter.value = '1';
        enter.setAttribute('data-enter-submit', '1');
        form.appendChild(enter);
      }
    }
    form.action = queryAction;
    if (!csrf.value) event.preventDefault();
  });
  var pager = document.getElementById('AspNetPager1');
  pager.addEventListener('change', function () { if (pager.value) window.location.href = pager.value; });
  syncAll();
}());
