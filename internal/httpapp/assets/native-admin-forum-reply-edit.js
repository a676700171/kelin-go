(function () {
  'use strict';
  var form = document.getElementById('form1');
  var action = document.getElementById('native-reply-edit-action');
  var content = document.getElementById('FreeTextBox1');
  var csrf = document.getElementById('csrf');
  if (!form || !action || !content || !csrf) return;
  form.addEventListener('submit', function (event) {
    if (event.defaultPrevented) return;
    var submitter = event.submitter;
    var command = !submitter || submitter.id === 'bt_ok' ? 'save' : submitter.id === 'Button1' ? 'return' : '';
    if (!command || !csrf.value) {
      action.value = '';
      action.disabled = true;
      event.preventDefault();
      return;
    }
    action.value = command;
    action.disabled = false;
    // Return is the original server event, with no textarea payload/filtering.
    content.disabled = command === 'return';
  });
}());
