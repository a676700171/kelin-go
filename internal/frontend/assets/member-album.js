(function () {
  'use strict';
  var root = document.querySelector('.kl-member-album');
  if (!root) return;
  function sortClass(form) {
    if (!form || form.name !== 'sort') return false;
    var select = form.querySelector('select[name="sort"]');
    var site = form.querySelector('input[name="siteid"]');
    if (!select || !site || !/^(0|[1-9][0-9]*)$/.test(select.value) || !/^[1-9][0-9]*$/.test(site.value)) return false;
    var target = new URL(form.action, window.location.href);
    if (target.origin !== window.location.origin || target.username || target.password || target.pathname !== '/album/book_list.html') return false;
    target.search = new URLSearchParams({siteid: site.value, classid: select.value}).toString();
    target.hash = '';
    window.location.assign(target.href);
    return true;
  }
  root.addEventListener('change', function (event) {
    var select = event.target.closest('select[name="sort"]');
    if (select && root.contains(select)) sortClass(select.closest('form'));
  });
  root.addEventListener('submit', function (event) {
    if (sortClass(event.target)) event.preventDefault();
  });
  root.addEventListener('click', async function (event) {
    var button = event.target.closest('[data-album-copy]');
    if (!button || !root.contains(button)) return;
    var address = button.getAttribute('data-album-copy');
    var input = button.parentElement.querySelector('input[readonly]');
    if (!address || !input || input.value !== address) return;
    var copied = false;
    try {
      if (navigator.clipboard && window.isSecureContext) {
        await navigator.clipboard.writeText(address);
        copied = true;
      } else {
        input.focus(); input.select();
        copied = document.execCommand('copy') === true;
      }
    } catch (_) {}
    var status = root.querySelector('.kl-album-copy-status');
    if (status) status.textContent = copied ? '已复制相片地址' : '复制失败，请选中地址手动复制';
  });
}());
