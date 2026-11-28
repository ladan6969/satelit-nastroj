// Úprava kanálů a terminál (17. 11. 2026) – používá T, $, jq, post z index.html
(function () {
  var ED = { druh: 'tv', prehledy: [], soubor: '', nazev: '', pol: [], puv: '', sel: -1, zmena: false };
  function el(t, c, tx) { var e = document.createElement(t); if (c) e.className = c; if (tx != null) e.textContent = tx; return e }
  function stav(t, c) { var s = $('eds'); s.className = c || 's'; s.textContent = t || '' }
  function stavJson() { return JSON.stringify({ n: $('edjm').value, p: ED.pol }) }
  function oznac() { ED.zmena = stavJson() !== ED.puv; $('edu').disabled = !ED.zmena; $('edr').disabled = !ED.zmena; if (ED.zmena) stav('Neuložené změny', 's') }
  function opust() { return !ED.zmena || confirm('V přehledu jsou neuložené změny. Zahodit je?') }

  window.edPrehledy = function (vybrat) {
    
    fetch('/ed/prehledy?t=' + T + '&druh=' + ED.druh).then(function (r) { return r.json() }).then(function (d) {
      var s = $('edp'); s.innerHTML = '';
      if (!d || d.chyba) { s.appendChild(el('option', '', (d && d.chyba) || 'Přehledy se nenačetly')); $('edw').hidden = true; return }
      ED.prehledy = d.prehledy || [];
      ED.prehledy.forEach(function (p) { var o = el('option', '', p.nazev + ' (' + p.pocet + ')'); o.value = p.soubor; s.appendChild(o) });
      if (!ED.prehledy.length) { s.appendChild(el('option', '', 'Žádný přehled')); $('edw').hidden = true; return }
      var c = vybrat || ED.soubor; if (c && ED.prehledy.some(function (p) { return p.soubor === c })) s.value = c;
      nactiPrehled(s.value)
    }).catch(function () { })
  };

  function nactiPrehled(soubor) {
    stav('Načítám…');
    fetch('/ed/prehled?t=' + T + '&soubor=' + encodeURIComponent(soubor)).then(function (r) { return r.json() }).then(function (d) {
      if (!d || d.chyba) { stav((d && d.chyba) || 'Přehled se nenačetl', 'err'); return }
      ED.soubor = d.soubor; ED.pol = d.polozky || []; ED.sel = -1;
      $('edjm').value = d.nazev || ''; ED.puv = stavJson(); $('edw').hidden = false; $('edfs').textContent = d.varovani || ''; $('edfs').hidden = !d.varovani;
      kresli(); oznac(); stav(''); hledej()
    })
  }

  function kresli() {
    var u = $('edl'); u.innerHTML = ''; var n = 0, ukaz = $('edvc').checked;
    ED.pol.forEach(function (p, i) {
      if (p.druh === 'cislo') { n++; if (!ukaz) return }
      var li = el('li', p.druh === 'znacka' ? 'zn' : p.druh === 'cislo' ? 'vc' : ''); if (i === ED.sel) li.className += ' sel';
      var h = el('span', 'h', '⋮⋮'); li.appendChild(h);
      li.appendChild(el('span', 'c', p.druh === 'znacka' ? '' : p.druh === 'cislo' ? String(n) : String(++n)));
      var nz = el('span', 'n', p.druh === 'cislo' ? 'volné číslo' : (p.druh === 'znacka' ? '— ' : '') + p.nazev + (p.druh === 'znacka' ? ' —' : ''));
      if (p.popis && p.puvod && p.popis !== p.puvod && p.druh === 'kanal') nz.appendChild(el('span', 'o', '(' + p.puvod + ')'));
      if (p.chybi) nz.appendChild(el('span', 'x', 'není v seznamu přijímače'));
      if (p.druh === 'iptv') nz.appendChild(el('span', 'o', 'IPTV'));
      li.appendChild(nz);
      [['↑', -1, 'Výš'], ['↓', 1, 'Níž']].forEach(function (b) { var x = el('button', 'ib', b[0]); x.type = 'button'; x.title = b[2]; x.onclick = function (e) { e.stopPropagation(); posun(i, b[1]) }; li.appendChild(x) });
      var re = el('button', 'ib', '✎'); re.type = 'button'; re.title = 'Přejmenovat'; re.onclick = function (e) { e.stopPropagation(); prejmenuj(i) }; li.appendChild(re);
      var de = el('button', 'ib', '✕'); de.type = 'button'; de.title = 'Odebrat z přehledu'; de.style.color = '#b3261e'; de.onclick = function (e) { e.stopPropagation(); ED.pol.splice(i, 1); if (ED.sel >= ED.pol.length) ED.sel = ED.pol.length - 1; kresli(); oznac() }; li.appendChild(de);
      li.onclick = function () { ED.sel = ED.sel === i ? -1 : i; kresli() };
      li.ondblclick = function () { prejmenuj(i) };
      h.draggable = true;
      h.ondragstart = function (e) { e.dataTransfer.setData('text/plain', String(i)); e.dataTransfer.effectAllowed = 'move'; li.classList.add('drag') };
      h.ondragend = function () { li.classList.remove('drag') };
      li.ondragover = function (e) { e.preventDefault(); li.classList.add('nad') };
      li.ondragleave = function () { li.classList.remove('nad') };
      li.ondrop = function (e) { e.preventDefault(); li.classList.remove('nad'); var z = +e.dataTransfer.getData('text/plain'); if (isNaN(z) || z === i) return; var x = ED.pol.splice(z, 1)[0]; var c = z < i ? i - 1 : i; ED.pol.splice(c, 0, x); ED.sel = c; kresli(); oznac() };
      u.appendChild(li)
    });
    var k = ED.pol.filter(function (p) { return p.druh !== 'znacka' && p.druh !== 'cislo' }).length, vc = ED.pol.filter(function (p) { return p.druh === 'cislo' }).length;
    $('edpo').textContent = k + ' kanálů'; $('edvcl').hidden = !vc; $('edvcn').textContent = vc;
    var s = u.querySelector('li.sel'); if (s) s.scrollIntoView({ block: 'nearest' })
  }

  function posun(i, o) { var j = i + o; if (!$('edvc').checked) while (j >= 0 && j < ED.pol.length && ED.pol[j].druh === 'cislo') j += o; if (j < 0 || j >= ED.pol.length) return; var x = ED.pol[i]; ED.pol[i] = ED.pol[j]; ED.pol[j] = x; ED.sel = j; kresli(); oznac() }

  function prejmenuj(i) {
    var p = ED.pol[i];
    var t = prompt(p.druh === 'znacka' ? 'Text oddělovače:' : 'Nový název kanálu (prázdné = původní název' + (p.puvod ? ' „' + p.puvod + '“' : '') + '):', p.nazev);
    if (t === null) return; t = t.trim();
    if (p.druh === 'znacka') {
      if (!t) return; var f = p.ref.split(':'); p.ref = f.slice(0, 10).join(':') + ':' + t; p.popis = t; p.nazev = t
    } else { p.popis = (t && t !== p.puvod) ? t : ''; p.nazev = p.popis || p.puvod || p.ref }
    kresli(); oznac()
  }

  function vloz(p) { var i = ED.sel >= 0 ? ED.sel + 1 : ED.pol.length; ED.pol.splice(i, 0, p); ED.sel = i; kresli(); oznac() }

  var htm = null;
  function hledej() {
    clearTimeout(htm); htm = setTimeout(function () {
      fetch('/ed/hledat?t=' + T + '&druh=' + ED.druh + '&q=' + encodeURIComponent($('edq').value)).then(function (r) { return r.json() }).then(function (d) {
        var u = $('edh'); u.innerHTML = ''; var v = (d && d.sluzby) || [];
        if (!v.length) { u.appendChild(el('li', 's', 'Nic nenalezeno')); return }
        var maji = {}; ED.pol.forEach(function (p) { maji[p.ref.toUpperCase()] = 1 });
        v.forEach(function (s) {
          var li = el('li'); var b = el('button', 'ib', '+'); b.type = 'button'; b.title = 'Přidat do přehledu'; li.appendChild(b);
          var n = el('span', 'n', s.Nazev); if (s.Posk) n.appendChild(el('span', 'o', s.Posk)); if (maji[s.Ref.toUpperCase()]) n.appendChild(el('span', 'o', '✓ v přehledu'));
          li.appendChild(n);
          li.onclick = function () { vloz({ ref: s.Ref, nazev: s.Nazev, puvod: s.Nazev, druh: 'kanal' }); hledej() };
          u.appendChild(li)
        })
      })
    }, 250)
  }

  $('edq').oninput = hledej;
  $('edvc').onchange = kresli;
  $('edjm').oninput = oznac;
  $('edp').onchange = function () { if (!opust()) { this.value = ED.soubor; return } nactiPrehled(this.value) };
  [].forEach.call(document.getElementsByName('edd'), function (r) { r.onchange = function () { if (!opust()) { [].forEach.call(document.getElementsByName('edd'), function (x) { x.checked = x.value === ED.druh }); return } ED.druh = this.value; ED.soubor = ''; ED.zmena = false; $('edor').hidden = true; edPrehledy() } });
  $('edm').onclick = function () {
    var t = prompt('Text oddělovače:', ''); if (!t || !t.trim()) return; t = t.trim();
    var m = 0; ED.pol.forEach(function (p) { if (p.druh === 'znacka') { var x = parseInt(p.ref.split(':')[2], 16); if (x > m) m = x } });
    vloz({ ref: '1:64:' + (m + 1).toString(16).toUpperCase() + ':0:0:0:0:0:0:0::' + t, nazev: t, popis: t, druh: 'znacka' })
  };
  $('edu').onclick = function () {
    var b = this; b.disabled = true; stav('Ukládám…');
    post('/ed/ulozit', { Soubor: ED.soubor, Nazev: $('edjm').value, Polozky: ED.pol }, function (d) {
      if (!d || d.chyba) { b.disabled = false; stav((d && d.chyba) || 'Program neodpovídá.', 'err'); return }
      ED.puv = stavJson(); ED.zmena = false; $('edr').disabled = true; stav(d.zprava, 'ok'); edPrehledy(ED.soubor)
    })
  };
  $('edr').onclick = function () { if (confirm('Zahodit neuložené změny?')) { ED.zmena = false; nactiPrehled(ED.soubor) } };
  $('edn').onclick = function () {
    if (!opust()) return; var t = prompt('Název nového přehledu:', ''); if (!t || !t.trim()) return;
    post('/ed/novy', { Druh: ED.druh, Nazev: t.trim() }, function (d) { if (!d || d.chyba) { stav((d && d.chyba) || 'Program neodpovídá.', 'err'); return } ED.zmena = false; edPrehledy(d.soubor); stav('Přehled vytvořen. Přidej do něj kanály vpravo.', 'ok') })
  };
  $('edx').onclick = function () {
    var p = ED.prehledy.filter(function (x) { return x.soubor === ED.soubor })[0]; if (!p) return;
    if (!confirm('Opravdu smazat přehled „' + p.nazev + '“ (' + p.pocet + ' kanálů)? Zůstane v záloze.')) return;
    post('/ed/smazat', { Druh: ED.druh, Soubor: ED.soubor }, function (d) { if (!d || d.chyba) { stav((d && d.chyba) || 'Program neodpovídá.', 'err'); return } ED.zmena = false; ED.soubor = ''; edPrehledy(); stav(d.zprava, 'ok') })
  };
  $('edz').onclick = function () {
    if (!confirm('Vrátit všechny přehledy do stavu před první úpravou od připojení k přijímači?')) return;
    post('/ed/vratit', {}, function (d) { if (!d || d.chyba) { stav((d && d.chyba) || 'Program neodpovídá.', 'err'); return } ED.zmena = false; edPrehledy(); stav(d.zprava, 'ok') })
  };
  // pořadí přehledů
  var OR = [];
  function kresliOr() {
    var u = $('edol'); u.innerHTML = '';
    OR.forEach(function (p, i) {
      var li = el('li'); var h = el('span', 'h', '⋮⋮'); h.draggable = true; li.appendChild(h); li.appendChild(el('span', 'c', String(i + 1))); li.appendChild(el('span', 'n', p.nazev));
      [['↑', -1], ['↓', 1]].forEach(function (b) { var x = el('button', 'ib', b[0]); x.type = 'button'; x.onclick = function () { var j = i + b[1]; if (j < 0 || j >= OR.length) return; var t = OR[i]; OR[i] = OR[j]; OR[j] = t; kresliOr() }; li.appendChild(x) });
      h.ondragstart = function (e) { e.dataTransfer.setData('text/plain', String(i)) };
      li.ondragover = function (e) { e.preventDefault(); li.classList.add('nad') }; li.ondragleave = function () { li.classList.remove('nad') };
      li.ondrop = function (e) { e.preventDefault(); var z = +e.dataTransfer.getData('text/plain'); if (isNaN(z) || z === i) return; var x = OR.splice(z, 1)[0]; OR.splice(z < i ? i - 1 : i, 0, x); kresliOr() };
      u.appendChild(li)
    })
  }
  $('edo').onclick = function () { OR = ED.prehledy.slice(); $('edor').hidden = false; kresliOr() };
  $('edoz').onclick = function () { $('edor').hidden = true };
  $('edos').onclick = function () {
    post('/ed/poradi', { Druh: ED.druh, Soubory: OR.map(function (p) { return p.soubor }) }, function (d) { if (!d || d.chyba) { stav((d && d.chyba) || 'Program neodpovídá.', 'err'); return } $('edor').hidden = true; edPrehledy(ED.soubor); stav(d.zprava, 'ok') })
  };
  window.addEventListener('beforeunload', function (e) { if (ED.zmena) { e.preventDefault(); e.returnValue = '' } });

  // ── terminál ──
  var TM = { x: null, fit: null, g: 0, od: 0, bezi: false, fronta: '', posila: false };
  function nactiSkript(u, cb) { var s = document.createElement('script'); s.src = u; s.onload = cb; document.head.appendChild(s) }
  function tmStav(t, c) { var s = $('tms'); s.className = c || 's'; s.textContent = t || '' }
  window.tmKonec = function () { if (TM.bezi) { TM.bezi = false; post('/term/zavrit', {}, function () { }) } $('tmx').hidden = true; $('tmo').hidden = false; $('tm').hidden = true; tmStav('') };
  function posli() {
    if (TM.posila || !TM.fronta || !TM.bezi) return; var d = TM.fronta; TM.fronta = ''; TM.posila = true;
    post('/term/pis', { G: TM.g, Data: d }, function () { TM.posila = false; posli() })
  }
  function cti(g) {
    if (!TM.bezi || g !== TM.g) return;
    fetch('/term/cti?t=' + T + '&g=' + g + '&od=' + TM.od).then(function (r) { return r.json() }).then(function (d) {
      if (!TM.bezi || g !== TM.g) return;
      if (d.data) { var b = atob(d.data), u = new Uint8Array(b.length); for (var i = 0; i < b.length; i++) u[i] = b.charCodeAt(i); TM.x.write(u) }
      TM.od = d.od;
      if (d.konec) { TM.bezi = false; tmStav('Relace skončila.', 's'); $('tmx').hidden = true; $('tmo').hidden = false; $('tmo').textContent = 'Otevřít znovu'; return }
      cti(g)
    }).catch(function () { setTimeout(function () { cti(g) }, 1500) })
  }
  function rozmer() { if (!TM.x || !TM.fit) return; try { TM.fit.fit() } catch (e) { } if (TM.bezi) post('/term/rozmer', { G: TM.g, Sloupce: TM.x.cols, Radky: TM.x.rows }, function () { }) }
  function spust() {
    $('tm').hidden = false;
    if (!TM.x) {
      TM.x = new Terminal({ cursorBlink: true, fontSize: 14, fontFamily: 'Consolas, "DejaVu Sans Mono", monospace', scrollback: 5000, theme: { background: '#1e1e1e' } });
      TM.fit = new FitAddon.FitAddon(); TM.x.loadAddon(TM.fit); TM.x.open($('tm'));
      TM.x.onData(function (d) { TM.fronta += d; posli() });
      window.addEventListener('resize', rozmer)
    } else TM.x.reset();
    try { TM.fit.fit() } catch (e) { }
    tmStav('Připojuji…');
    post('/term/start', { Sloupce: TM.x.cols, Radky: TM.x.rows }, function (d) {
      if (!d || d.chyba) { tmStav((d && d.chyba) || 'Program neodpovídá.', 'err'); return }
      TM.g = d.g; TM.od = 0; TM.bezi = true; tmStav(''); $('tmo').hidden = true; $('tmx').hidden = false; TM.x.focus(); cti(d.g)
    })
  }
  $('tmo').onclick = function () {
    if (window.Terminal) return spust();
    var l = document.createElement('link'); l.rel = 'stylesheet'; l.href = '/web/xterm.css'; document.head.appendChild(l);
    nactiSkript('/web/xterm.js', function () { nactiSkript('/web/addon-fit.js', spust) })
  };
  $('tmx').onclick = function () { tmKonec() };
})();
