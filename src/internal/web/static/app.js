// Einstellungsseite: nur Komfort, ohne JavaScript funktioniert alles genauso (Formulare mit Post/Redirect/Get).
//
// Sitzung pro Tab: login.js setzt beim Anmelden eine Markierung im sessionStorage. Sie übersteht
// Neuladen (F5) und jede Navigation im selben Tab, verschwindet aber mit dem Tab bzw. Fenster.
// Fehlt sie, wurde die Seite in einem neuen Tab geöffnet → abmelden. Das Lebenszeichen (/ping) hält
// die Sitzung, solange der Tab offen ist; nach dem Schließen läuft sie serverseitig nach 15 min ab.
(function () {
  var KEY = 'strev-tab';
  var store = null;
  try { store = window.sessionStorage; store.getItem(KEY); } catch (e) { store = null; }
  // ohne nutzbaren sessionStorage gilt die Sitzung wie bisher bis zum Schließen des Browsers
  var signOut = store !== null && store.getItem(KEY) !== '1';
  if (signOut) document.documentElement.classList.add('signing-out');

  document.addEventListener('DOMContentLoaded', function () {
    var logout = document.getElementById('logout');
    if (signOut) {
      if (logout) logout.submit();
      return;
    }
    if (logout) logout.addEventListener('submit', function () {
      try { store && store.removeItem(KEY); } catch (e) {}
    });
    heartbeat();
    var toast = setupToast();
    setupForms(toast);
    setupSaveBar();
    setupPasswordToggle();
    setupNav();
  });

  function heartbeat() {
    function ping() {
      fetch('/ping', { credentials: 'same-origin', cache: 'no-store' }).then(function (r) {
        if (r.status === 401) location.replace('/login'); // Sitzung weg (z. B. Gerät neu gestartet)
      }, function () {}); // nicht erreichbar (z. B. WLAN-Test): später erneut
    }
    setInterval(ping, 2 * 60 * 1000);
    document.addEventListener('visibilitychange', function () { if (!document.hidden) ping(); });
  }

  // Hinweisfenster: Ergebnis vom Server (Post/Redirect/Get) oder „läuft …“ beim Absenden.
  function setupToast() {
    var el = document.getElementById('toast');
    if (!el) return null;
    var kicker = el.querySelector('.toast-kicker');
    var title = el.querySelector('.toast-title');
    var content = el.querySelector('.toast-content');
    var close = el.querySelector('.toast-close');
    var timer;
    var waiting = false;
    function hide() { clearTimeout(timer); el.hidden = true; }
    // Ergebnisse verschwinden nach 10 s, solange der Mauszeiger (oder der Fokus) nicht darauf liegt
    function arm() {
      clearTimeout(timer);
      if (el.hidden || waiting || el.matches(':hover') || el.contains(document.activeElement)) return;
      timer = setTimeout(hide, 10000);
    }
    close.hidden = false;
    close.addEventListener('click', hide);
    document.addEventListener('keydown', function (e) { if (e.key === 'Escape') hide(); });
    el.addEventListener('mouseenter', function () { clearTimeout(timer); });
    el.addEventListener('mouseleave', arm);
    el.addEventListener('focusin', function () { clearTimeout(timer); });
    el.addEventListener('focusout', function () { setTimeout(arm, 0); });
    arm();
    return {
      wait: function (k, t, head, sub) {
        clearTimeout(timer);
        waiting = true; // „läuft …“ bleibt stehen, bis die nächste Seite kommt
        kicker.textContent = k;
        title.textContent = t;
        var box = document.createElement('div');
        box.className = 'toast-loading';
        var spin = document.createElement('span');
        spin.className = 'spinner';
        var text = document.createElement('div');
        var strong = document.createElement('strong');
        strong.textContent = head;
        var small = document.createElement('small');
        small.textContent = sub;
        text.append(strong, small);
        box.append(spin, text);
        content.replaceChildren(box);
        el.hidden = false;
        return { head: strong, sub: small, box: box };
      },
      hide: hide
    };
  }

  // Formulare: Hinweis beim Absenden und kein doppeltes Absenden durch erneutes Klicken.
  function setupForms(toast) {
    var busy = false;
    var texts = {
      'wlan-scan': ['WLAN', 'WLAN-Suche', 'Suche läuft …', 'Das dauert einige Sekunden.'],
      'wlan-connect': ['WLAN-Test', 'Verbindung testen', 'Test wird gestartet …', 'Danach ist die Oberfläche etwa 1–2 Minuten nicht erreichbar.']
    };
    Array.prototype.forEach.call(document.querySelectorAll('main form'), function (f) {
      f.addEventListener('submit', function (e) {
        if (busy) { e.preventDefault(); return; }
        busy = true;
        if (!toast) return;
        var b = e.submitter;
        if (f.id === 'presets' && b && b.name === 'apply_network') {
          var aw = toast.wait('Übernehmen', 'Sender und Netzwerk', 'Wird gespeichert …', 'Danach startet das Gerät neu.');
          if (window.fetch && window.URLSearchParams) {
            e.preventDefault();
            sendAsync(f, aw, true, 'apply_network');
          }
        } else if (f.id === 'presets' && b && b.name === 'test') {
          var name = document.getElementById('name' + b.value).value.trim();
          toast.wait('Stream-Test', 'Taste ' + b.value + (name ? ' · ' + name : ''), 'Stream wird getestet …', 'Verbindung und Audioformat werden geprüft.');
        } else if (f.id === 'presets') {
          toast.wait('Sender', 'Tasten 1–6', 'Wird gespeichert …', 'Die Belegung wird auf das Gerät übertragen.');
        } else if (texts[f.id]) {
          var t = texts[f.id];
          var w = toast.wait(t[0], t[1], t[2], t[3]);
          if (f.id === 'wlan-connect' && window.fetch && window.URLSearchParams) {
            e.preventDefault();
            sendAsync(f, w, false);
          }
        }
      });
    });
    // Zurück-Taste (Seite aus dem bfcache): wieder bedienbar
    window.addEventListener('pageshow', function (e) {
      if (e.persisted) { busy = false; if (toast) toast.hide(); }
    });
  }

  // WLAN-Test und Entfernen: Während des Tests ist LAN getrennt, beim Entfernen startet das Gerät
  // neu. Statt der Weiterleitung (die im Ausfall hängen bleiben kann) fragt die Seite /wlan/status
  // ab und lädt erst neu, wenn das Gerät zweimal hintereinander antwortet und nichts mehr läuft,
  // danach noch ein kurzer Puffer. reboot: erst zählen, nachdem das Gerät einmal weg war.
  function sendAsync(form, w, reboot, button) {
    var body = new URLSearchParams(new FormData(form));
    if (button) body.append(button, '1'); // FormData enthält den geklickten Button nicht
    // WLAN-Schlüssel sofort aus dem Feld nehmen: Browser bieten sonst beim Neuladen an, das
    // maskierte Feld als Passwort zu speichern
    Array.prototype.forEach.call(form.querySelectorAll('input.masked'), function (i) { i.value = ''; });
    fetch(form.action, {
      method: 'POST', body: body, credentials: 'same-origin', cache: 'no-store',
      headers: { 'X-Strev-Async': '1' }
    }).then(function (r) { return r.json(); }).then(function (res) {
      if (res.started) waitForDevice(w, res.location, reboot);
      else reloadTo(res.location || '/wlan#netzwerk'); // Fehler: Meldung auf der Seite
    }, function () {
      waitForDevice(w, reboot ? '/presets' : '/wlan#wlan-test', reboot); // Antwort verloren, läuft vermutlich
    });
  }

  function waitForDevice(w, target, reboot) {
    var start = Date.now();
    var ok = 0;
    var gone = !reboot;
    var done = false;
    var MAX = 6 * 60 * 1000;
    w.head.textContent = reboot ? 'Gerät startet neu …' : 'Test läuft – LAN ist getrennt …';
    function tick() {
      var s = Math.round((Date.now() - start) / 1000);
      if (!done) w.sub.textContent = 'Seit ' + s + ' s. Üblich sind 1–2 Minuten. Die Seite lädt sich neu, sobald das Gerät wieder antwortet.';
    }
    var clock = setInterval(tick, 1000);
    tick();
    function poll() {
      if (done) return;
      if (Date.now() - start > MAX) { giveUp(); return; }
      var ctl = window.AbortController ? new AbortController() : null;
      var t = ctl ? setTimeout(function () { ctl.abort(); }, 4000) : null;
      fetch('/wlan/status', { credentials: 'same-origin', cache: 'no-store', signal: ctl ? ctl.signal : undefined }).then(function (r) {
        clearTimeout(t);
        if (r.redirected || r.status === 401 || r.status === 403) return { running: false }; // Sitzung weg: Seite führt zur Anmeldung
        if (!r.ok) throw new Error('status ' + r.status);
        return r.json();
      }).then(function (st) {
        ok = st.running || !gone ? 0 : ok + 1;
        if (ok >= 2) finish(); else setTimeout(poll, 4000);
      }, function () {
        clearTimeout(t);
        ok = 0;
        gone = true;
        setTimeout(poll, 4000);
      });
    }
    function finish() {
      done = true;
      clearInterval(clock);
      w.head.textContent = 'Gerät wieder erreichbar';
      w.sub.textContent = 'Seite wird geladen …';
      setTimeout(function () { reloadTo(target); }, 3000); // Puffer, bis Netz und Dienste stabil sind
    }
    function giveUp() {
      done = true;
      clearInterval(clock);
      w.head.textContent = 'Gerät noch nicht erreichbar';
      w.sub.textContent = 'LAN-Kabel prüfen oder ein paar Minuten warten, dann neu laden.';
      var b = document.createElement('button');
      b.type = 'button';
      b.className = 'secondary-button';
      b.textContent = 'Jetzt neu laden';
      b.addEventListener('click', function () { reloadTo(target); });
      w.box.after(b);
    }
    setTimeout(poll, reboot ? 4000 : 8000); // LAN geht erst nach ~5 s weg, bis dahin meldet der Status „läuft“
  }

  function reloadTo(target) {
    var path = target.split('#')[0];
    if (location.pathname === path) {
      history.replaceState(null, '', target);
      location.reload();
    } else {
      location.assign(target);
    }
  }

  // Leiste unten: bei geänderten Sendern und bei vorgemerkten Netzwerkänderungen (die brauchen einen
  // Neustart; „Übernehmen & neu starten“ speichert geänderte Sender mit).
  function setupSaveBar() {
    var bar = document.getElementById('save-bar');
    var form = document.getElementById('presets');
    if (!bar || !form) return;
    var inputs = form.querySelectorAll('input[data-saved]');
    var head = bar.querySelector('p strong');
    var sub = bar.querySelector('p small');
    var save = document.getElementById('save-presets');
    var pending = parseInt(bar.getAttribute('data-pending'), 10) || 0;
    function update() {
      var dirty = false;
      Array.prototype.forEach.call(inputs, function (i) {
        var d = i.value !== i.getAttribute('data-saved');
        i.classList.toggle('is-dirty', d);
        dirty = dirty || d;
      });
      bar.hidden = !dirty && !pending;
      bar.classList.toggle('is-dirty', dirty || pending > 0);
      if (save) save.hidden = pending > 0 && !dirty;
      if (pending) {
        head.textContent = 'Netzwerkänderungen werden erst nach einem Neustart übernommen.';
        sub.textContent = pending + ' WLAN(s) zum Entfernen vorgemerkt.' + (dirty ? ' Geänderte Sender werden dabei mitgespeichert.' : '');
      } else {
        head.textContent = 'Nicht gespeicherte Änderungen!';
        sub.textContent = 'Erst nach „Sender speichern“ gelten sie am Gerät – sonst gehen sie verloren.';
      }
    }
    Array.prototype.forEach.call(inputs, function (i) { i.addEventListener('input', update); });
    update();
  }

  // WLAN-Passwort anzeigen/verbergen (Feld bleibt type=text, damit kein Browser „Passwort speichern?“ fragt).
  function setupPasswordToggle() {
    var b = document.getElementById('wpw-toggle');
    var input = document.getElementById('wpw');
    if (!b || !input) return;
    var label = b.querySelector('span');
    b.hidden = false;
    b.addEventListener('click', function () {
      var shown = input.classList.toggle('masked') === false;
      b.setAttribute('aria-pressed', shown ? 'true' : 'false');
      label.textContent = shown ? 'Verbergen' : 'Anzeigen';
      input.focus();
    });
  }

  // Reiter „Sender“/„Netzwerk“ folgen dem sichtbaren Bereich.
  function setupNav() {
    var links = document.querySelectorAll('.section-nav a');
    var net = document.getElementById('netzwerk');
    if (!links.length || !net) return;
    function update() {
      var onNet = net.getBoundingClientRect().top < window.innerHeight / 2;
      Array.prototype.forEach.call(links, function (a) {
        var on = (a.getAttribute('href') === '#netzwerk') === onNet;
        a.classList.toggle('active', on);
        if (on) a.setAttribute('aria-current', 'page'); else a.removeAttribute('aria-current');
      });
    }
    window.addEventListener('scroll', update, { passive: true });
    update();
  }
})();
