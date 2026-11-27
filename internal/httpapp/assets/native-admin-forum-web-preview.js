function bt_return_onclick() {
  history.go(-1);
  return false;
}

document.addEventListener('DOMContentLoaded', function () {
  var form = document.getElementById('form1');
  var page = document.getElementById('AspNetPager1_page');
  if (!form || !page) return;
  var input = form.elements.namedItem('AspNetPager1_input');
  var go = form.elements.namedItem('AspNetPager1');
  var submitPage = function (value) {
    page.value = value;
    page.disabled = false;
    form.requestSubmit();
  };
  form.querySelectorAll('#AspNetPager1 a[data-page]').forEach(function (link) {
    link.addEventListener('click', function (event) {
      event.preventDefault();
      submitPage(link.getAttribute('data-page'));
    });
  });
  if (!input || !go) return;
  var submitInput = function () {
    var match = /^\s*(\d+)\s*$/.exec(input.value);
    if (!match) { window.alert('\u8f93\u5165\u7684\u9875\u7d22\u5f15\u65e0\u6548\uff01'); return; }
    var number = Number(match[1]);
    var maximum = Number(form.getAttribute('data-page-count'));
    if (number < 1 || number > maximum) {
      window.alert('\u9875\u6570\u5fc5\u987b\u4ecb\u4e8e1\u548c' + maximum + '\u4e4b\u95f4\uff01'); return;
    }
    // GO preserves its original submitter and omits the numeric-event page.
    // The backend reads the untouched input string and owns saved input state.
    page.disabled = true;
    form.requestSubmit(go);
  };
  go.addEventListener('click', function (event) { event.preventDefault(); submitInput(); });
  input.addEventListener('keydown', function (event) {
    if (event.key === 'Enter') { event.preventDefault(); submitInput(); }
  });
});
