(function () {
  'use strict';
  var form = document.getElementById('form1');
  if (!form) return;
  var command = document.getElementById('CommandType');
  var selection = document.getElementById('hidHangBiaoShis');
  var csrf = document.getElementById('csrf');
  var action = form.getAttribute('action');
  var pendingButton = null;
  var pendingSort = null;
  var boxes = function () { return Array.from(form.querySelectorAll('input[name="chkSelect"]')); };
  var selected = function () { return boxes().filter(function (box) { return box.checked; }).map(function (box) { return box.value; }); };
  var all = document.getElementById('chkAll');
  var syncAll = function () {
    var count = selected().length, items = boxes();
    all.checked = items.length > 0 && count === items.length;
    all.indeterminate = count > 0 && count < items.length;
  };
  var resetQuery = function () {
    command.value = selection.value = '';
    csrf.value = form.getAttribute('data-query-token');
    form.action = action;
  };
  all.addEventListener('change', function () {
    boxes().forEach(function (box) { box.checked = all.checked; });
    all.indeterminate = false;
  });
  boxes().forEach(function (box) { box.addEventListener('change', syncAll); });
  form.querySelectorAll('[data-navigation]').forEach(function (button) {
    button.addEventListener('click', function () {
      var target = button.getAttribute('data-navigation');
      var input = button.getAttribute('data-navigation-input');
      if (input) target += '?classid=' + encodeURIComponent(document.getElementById(input).value);
      if (target) window.location.href = target;
    });
  });
  form.querySelectorAll('[data-pending]').forEach(function (button) {
    button.addEventListener('click', function () {
      window.alert(button.getAttribute('title'));
    });
  });
  form.querySelectorAll('[data-command]').forEach(function (button) {
    button.addEventListener('click', function () {
      resetQuery();
      var ids = selected();
      if (ids.length === 0) { window.alert(button.getAttribute('data-empty-message')); return; }
      var choice = button.getAttribute('data-choice');
      if (choice && document.getElementById(choice).value === '') {
        window.alert(button.getAttribute('data-choice-empty-message')); return;
      }
      var confirmation = button.getAttribute('data-confirm-message');
      if (confirmation && !window.confirm(confirmation)) return;
      var token = button.getAttribute('data-command-token');
      if (!token || token === form.getAttribute('data-query-token')) {
        window.alert(button.getAttribute('data-pending-reason')); return;
      }
      // Implementation state is not write permission; the service decides pending.
      command.value = button.getAttribute('data-command');
      selection.value = ids.join(',');
      csrf.value = token;
      pendingButton = button;
      try { form.requestSubmit(); } finally { pendingButton = null; resetQuery(); }
    });
  });
  form.addEventListener('submit', function (event) {
    form.querySelectorAll('input[data-enter-submit]').forEach(function (input) { input.remove(); });
    var submitter = event.submitter;
    var querySubmit = submitter && (submitter.id === 'bt_DoSearch' || submitter.id === 'bt_go');
    if (pendingSort && !submitter) {
      resetQuery();
      if (!csrf.value) event.preventDefault();
      return;
    }
    if (pendingButton && !submitter) {
      if (command.value !== pendingButton.getAttribute('data-command') ||
          !selection.value || selection.value !== selected().join(',') ||
          csrf.value !== pendingButton.getAttribute('data-command-token') ||
          csrf.value === form.getAttribute('data-query-token')) {
        event.preventDefault(); return;
      }
    } else {
      resetQuery();
      if (!querySubmit) {
        var enter = document.createElement('input');
        enter.type = 'hidden'; enter.name = 'bt_DoSearch'; enter.value = '1';
        enter.setAttribute('data-enter-submit', '1');
        form.appendChild(enter);
      }
    }
    form.action = action;
    if (!csrf.value) event.preventDefault();
  });
  var pager = document.getElementById('AspNetPager1');
  form.querySelectorAll('[data-sort]').forEach(function (header) {
    header.addEventListener('click', function (event) {
      event.preventDefault();
      resetQuery();
      var sort = document.createElement('input');
      sort.type = 'hidden'; sort.name = 'sort'; sort.value = header.getAttribute('data-sort');
      form.appendChild(sort);
      pendingSort = sort;
      try { form.requestSubmit(); } finally { pendingSort = null; sort.remove(); resetQuery(); }
    });
  });
  if (pager && pager.tagName === 'SELECT') {
    pager.addEventListener('change', function () { if (pager.value) window.location.href = pager.value; });
  } else if (pager) {
    var goPage = function () {
      if (!/^[0-9]+$/.test(pager.value) || Number(pager.value) < 1 || Number(pager.value) > 2147483647) return;
      var target = new URL(pager.getAttribute('data-page-base'), window.location.href);
      target.searchParams.set('page', pager.value);
      window.location.href = target.pathname + target.search;
    };
    pager.addEventListener('change', goPage);
    pager.addEventListener('keydown', function (event) { if (event.key === 'Enter') { event.preventDefault(); goPage(); } });
  }
  syncAll();
}());
