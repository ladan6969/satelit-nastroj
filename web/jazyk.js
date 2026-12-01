// JAZYKY_V1 (30. 11. 2026, uživatel: „jazykové verze – možnost cz a sk“): okno i hlášky programu jsou česky; ve slovenštině
// se texty přeloží až v okně podle slovníku sk.json (klíč = český text nebo jeho část, jak ho skládá kód programu).
// Vlastní data (názvy kanálů, přehledů, souborů, výpisy) se nepřekládají – viz NEPREKLAD.
// JAZYK_ZA_BEHU_V1 (uživatel: „když změním jazyk během editace satelitu, vrátí mě to na přihlášení“): přepnutí bez
// znovunačtení stránky – původní české texty se pamatují u každého uzlu a při návratu do češtiny se vrátí.
(function () {
  var JAZYKY = { cs: 'Čeština', sk: 'Slovenčina' };
  var j = null;
  try { j = localStorage.getItem('e2s-jazyk') } catch (e) { }
  if (!JAZYKY[j]) j = /^sk/i.test(navigator.language || '') ? 'sk' : 'cs';
  window.JAZYK = j;
  window.JAZYKY = JAZYKY;
  window.preloz = function (s) { return s };   // pozor: T je v okně přístupový klíč (token) – nepřepisovat

  var slovniky = {}, re = null, slovnik = null;
  function nacti(jaz) {
    if (slovniky[jaz]) return slovniky[jaz];
    var sl = {};
    try {
      var x = new XMLHttpRequest(); x.open('GET', '/web/' + jaz + '.json', false); x.send();
      if (x.status === 200) sl = JSON.parse(x.responseText);
    } catch (e) { }
    var klice = Object.keys(sl).filter(function (k) { return sl[k] !== k && k.length >= 3 });
    if (!klice.length) return null;
    klice.sort(function (a, b) { return b.length - a.length });   // nejdelší shoda vyhrává
    // jen celá slova: kousek, který začíná/končí písmenem, nesmí navazovat na další písmeno (jinak by „Stav“ přepsal začátek
    // jiného slova); kousky začínající/končící mezerou či interpunkcí se skládají s proměnnými, ty hranici nehlídají
    var pis = /\p{L}/u, esc = function (k) { return k.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') };
    var r = new RegExp(klice.map(function (k) { return (pis.test(k.charAt(0)) ? '(?<!\\p{L})' : '') + esc(k) + (pis.test(k.charAt(k.length - 1)) ? '(?!\\p{L})' : '') }).join('|'), 'gu');
    return (slovniky[jaz] = { sl: sl, re: r })
  }
  function preloz(s) {
    if (!re || !s) return s;
    re.lastIndex = 0; if (!re.test(s)) { re.lastIndex = 0; return s }
    re.lastIndex = 0; return s.replace(re, function (m) { return slovnik[m] })
  }

  // názvy kanálů, přehledů, souborů, výpisy z přijímače, terminál – jen zobrazit tak, jak jsou
  var NEPREKLAD = 'script,style,textarea,pre,.xterm,#edl,#edh,#edol,#edp,#edzd,.fsl,.fsc,[data-nepreklad]';
  var ATR = ['title', 'placeholder', 'alt', 'aria-label'];
  var cesky = new WeakMap();    // uzel → původní český text (u prvků {atribut: text})
  var naposled = new WeakMap(); // uzel → text, který tam dal překlad (ať se nebere jako nový český)
  function uzel(n) {
    if (n.nodeType === 3) {
      var p = n.parentNode; if (!p || (p.closest && p.closest(NEPREKLAD))) return;
      var t = n.nodeValue;
      if (!cesky.has(n) || naposled.get(n) !== t) cesky.set(n, t);   // nový text od programu (česky)
      var u = preloz(cesky.get(n)); naposled.set(n, u); if (u !== t) n.nodeValue = u;
      return
    }
    if (n.nodeType !== 1 || n.matches(NEPREKLAD)) return;
    var a = cesky.get(n) || {}, nap = naposled.get(n) || {};
    ATR.forEach(function (k) {
      var v = n.getAttribute(k); if (!v) return;
      if (!(k in a) || nap[k] !== v) a[k] = v;
      var u = preloz(a[k]); nap[k] = u; if (u !== v) n.setAttribute(k, u)
    });
    cesky.set(n, a); naposled.set(n, nap);
    for (var c = n.firstChild; c; c = c.nextSibling) uzel(c);
  }
  var titulek = document.title;
  function vse() { uzel(document.body); document.title = preloz(titulek) }
  function nastav(jaz) {
    var d = jaz === 'cs' ? null : nacti(jaz);
    if (jaz !== 'cs' && !d) return false;
    re = d ? d.re : null; slovnik = d ? d.sl : null;
    window.JAZYK = jaz; window.preloz = preloz; document.documentElement.lang = jaz;
    return true
  }
  // přepnutí za běhu – okno, připojení i rozdělaná práce zůstávají
  window.nastavJazyk = function (jaz) {
    try { localStorage.setItem('e2s-jazyk', jaz) } catch (e) { }
    try { if (nastav(jaz)) vse() } catch (e) { }
  };
  ['alert', 'confirm', 'prompt'].forEach(function (f) {
    var puv = window[f];
    window[f] = function (zprava, vychozi) { return f === 'prompt' ? puv.call(window, preloz(String(zprava)), vychozi) : puv.call(window, preloz(String(zprava))) }
  });

  var skryt = null;
  try { if (j !== 'cs' && nastav(j)) { skryt = document.createElement('style'); skryt.textContent = 'body{visibility:hidden}'; document.head.appendChild(skryt) } }
  catch (e) { re = null; slovnik = null; window.JAZYK = 'cs' }   // starý prohlížeč (bez \p{L}) – zůstane česky
  document.addEventListener('DOMContentLoaded', function () {
    if (re) vse();
    if (skryt) skryt.remove();
    new MutationObserver(function (zm) {
      if (!re) return;
      zm.forEach(function (m) {
        if (m.type === 'characterData' || m.type === 'attributes') uzel(m.target);
        else m.addedNodes.forEach(uzel)
      })
    }).observe(document.body, { childList: true, subtree: true, characterData: true, attributes: true, attributeFilter: ATR })
  });
})();
