(function () {
  'use strict';
  var form = document.getElementById('form1');
  if (!form) return;
  var command = document.getElementById('CommandType');
  var selection = document.getElementById('hidHangBiaoShis');
  var csrf = document.getElementById('csrf');
  var queryAction = form.getAttribute('action');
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
    button.addEventListener('click', function () { var target = button.getAttribute('data-navigation'); if (target && !button.disabled) window.location.href = target; });
  });
  form.querySelectorAll('[data-review-command]').forEach(function (button) {
    button.addEventListener('click', function () {
      if (button.disabled) return;
      var action = button.getAttribute('data-review-command');
      var ids = selected();
      if (ids.length === 0) { window.alert(button.getAttribute('data-empty-message')); return; }
      var token = action === 'Del' ? form.getAttribute('data-delete-token') : form.getAttribute('data-review-token');
      if (!token) return;
      if (action === 'Del' && !window.confirm(button.getAttribute('data-confirm-message'))) return;
      command.value = action;
      selection.value = ids.join(',');
      csrf.value = token;
      form.action = action === 'Del' ? form.getAttribute('data-delete-action') : queryAction;
      form.requestSubmit();
    });
  });
  form.addEventListener('submit', function (event) {
    var submitter = event.submitter;
    form.querySelectorAll('input[data-enter-submit]').forEach(function (input) { input.remove(); });
    if (submitter && (submitter.id === 'bt_DoSearch' || submitter.id === 'bt_go')) {
      command.value = '';
      selection.value = '';
      csrf.value = form.getAttribute('data-query-token');
      form.action = queryAction;
    } else if (command.value === '') {
      // Enter with no submitter is the original search event, not a write.
      selection.value = '';
      csrf.value = form.getAttribute('data-query-token');
      form.action = queryAction;
      var enter = document.createElement('input');
      enter.type = 'hidden'; enter.name = 'bt_DoSearch'; enter.value = '1';
      enter.setAttribute('data-enter-submit', '1');
      form.appendChild(enter);
    }
    if (!csrf.value) { event.preventDefault(); return; }
  });
  var pager = document.getElementById('AspNetPager1');
  pager.addEventListener('change', function () { if (pager.value) window.location.href = pager.value; });
  syncAll();
}());
