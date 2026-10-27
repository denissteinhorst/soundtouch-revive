// Login: 8 Ziffernfelder – Eingabe springt weiter, Backspace springt zurück, Einfügen verteilt.
// Beim Absenden wird dieser Tab markiert (sessionStorage): die Sitzung gilt nur in diesem Tab
// und übersteht Neuladen, endet aber mit dem Schließen (siehe app.js).
(function () {
  var f = document.getElementById('login');
  if (!f) return;
  var d = Array.prototype.slice.call(f.querySelectorAll('input.code-digit'));
  function mark(el) { el.classList.toggle('is-filled', el.value !== ''); }
  function put(i, s) {
    s = (s || '').replace(/\D/g, '');
    for (var k = 0; k < s.length && i + k < d.length; k++) { d[i + k].value = s[k]; mark(d[i + k]); }
    var next = Math.min(i + s.length, d.length - 1);
    d[next].focus();
    if (d[next].value) d[next].select();
  }
  d.forEach(function (el, i) {
    el.addEventListener('input', function () {
      var v = el.value.replace(/\D/g, '');
      el.value = '';
      mark(el);
      if (v) put(i, v);
    });
    el.addEventListener('keydown', function (e) {
      if (e.key === 'Backspace') {
        e.preventDefault();
        if (el.value) { el.value = ''; mark(el); }
        else if (i > 0) { d[i - 1].value = ''; mark(d[i - 1]); d[i - 1].focus(); }
      } else if (e.key === 'ArrowLeft' && i > 0) { e.preventDefault(); d[i - 1].focus(); }
      else if (e.key === 'ArrowRight' && i < d.length - 1) { e.preventDefault(); d[i + 1].focus(); }
      else if (e.key.length === 1 && !/[0-9]/.test(e.key) && !e.ctrlKey && !e.metaKey) { e.preventDefault(); }
    });
    el.addEventListener('paste', function (e) {
      e.preventDefault();
      put(i, (e.clipboardData || window.clipboardData).getData('text'));
    });
    el.addEventListener('focus', function () { el.select(); });
  });
  var sent = false;
  f.addEventListener('submit', function (e) {
    if (sent) { e.preventDefault(); return; } // Doppelklick schickt nicht zweimal
    sent = true;
    try { sessionStorage.setItem('strev-tab', '1'); } catch (err) {}
  });
  window.addEventListener('pageshow', function (e) { if (e.persisted) sent = false; });
  d[0].focus();
})();
