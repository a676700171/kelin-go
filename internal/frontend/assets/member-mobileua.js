(function () {
  'use strict';
  var slots = document.querySelectorAll('main.kl-member-mobileua [data-mobileua-timer-url]');
  if (slots.length !== 1) return;
  var slot = slots[0], target;
  if (slot.getAttribute('data-mobileua-timer-seconds') !== '30') return;
  try { target = new URL(slot.getAttribute('data-mobileua-timer-url'), location.href); }
  catch (error) { return; }
  if (target.origin !== location.origin || target.username || target.password || target.hash ||
      !target.pathname.endsWith('.html') || target.searchParams.getAll('siteid').length !== 1 ||
      target.searchParams.get('siteid') !== slot.getAttribute('data-mobileua-site')) return;
  window.setTimeout(function () { location.assign(target.href); }, 30000);
})();
