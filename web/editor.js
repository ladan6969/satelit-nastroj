// Úprava kanálů a terminál (17. 11. 2026) – používá T, $, jq, post z index.html
(function () {
  var ED = { druh: 'tv', prehledy: [], soubor: '', nazev: '', pol: [], puv: '', sel: -1, vyb: {}, zmena: false };
  function jen(i) { ED.sel = i; ED.vyb = {}; if (i >= 0) ED.vyb[i] = 1 }
  function vybrane() { return Object.keys(ED.vyb).map(Number).filter(function (i) { return i < ED.pol.length }).sort(function (a, b) { return a - b }) }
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
      ED.prehledy.forEach(function (p) { var o = el('option', '', p.nazev + ' (' + p.pocet + ')'); o.value = p.soubor; s.appendChild(o) }); $('edkr').hidden = true;
      if (!ED.prehledy.length) { s.appendChild(el('option', '', 'Žádný přehled')); $('edw').hidden = true; return }
      var c = vybrat || ED.soubor; if (c && ED.prehledy.some(function (p) { return p.soubor === c })) s.value = c;
      nactiPrehled(s.value)
    }).catch(function () { })
  };

  function nactiPrehled(soubor) {
    stav('Načítám…');
    fetch('/ed/prehled?t=' + T + '&soubor=' + encodeURIComponent(soubor)).then(function (r) { return r.json() }).then(function (d) {
      if (!d || d.chyba) { stav((d && d.chyba) || 'Přehled se nenačetl', 'err'); return }
      ED.soubor = d.soubor; ED.pol = d.polozky || []; jen(-1);
      $('edjm').value = d.nazev || ''; ED.puv = stavJson(); $('edw').hidden = false; $('edfs').textContent = d.varovani || ''; $('edfs').hidden = !d.varovani;
      nabidkaKopie(); nabidkaZdroju(); kresli(); oznac(); stav(''); hledej(true)
    })
  }

  function kresli() {
    var u = $('edl'); u.innerHTML = ''; var n = 0, ukaz = $('edvc').checked;
    ED.pol.forEach(function (p, i) {
      if (p.druh === 'cislo') { n++; if (!ukaz) return }
      var li = el('li', p.druh === 'znacka' ? 'zn' : p.druh === 'cislo' ? 'vc' : ''); if (ED.vyb[i]) li.className += ' sel';
      var h = el('span', 'h', '⋮⋮'); li.appendChild(h);
      li.appendChild(el('span', 'c', p.druh === 'znacka' ? '' : p.druh === 'cislo' ? String(n) : String(++n)));
      var nz = el('span', 'n', p.druh === 'cislo' ? 'volné číslo' : (p.druh === 'znacka' ? '— ' : '') + p.nazev + (p.druh === 'znacka' ? ' —' : ''));
      if (p.popis && p.puvod && p.popis !== p.puvod && p.druh === 'kanal') nz.appendChild(el('span', 'o', '(' + p.puvod + ')'));
      if (p.chybi) nz.appendChild(el('span', 'x', 'není v seznamu přijímače'));
      if (p.druh === 'iptv') nz.appendChild(el('span', 'o', 'IPTV'));
      if (p.vlastni) nz.appendChild(el('span', 'o', '🖼 vlastní picon'));
      li.appendChild(nz);
      [['↑', -1, 'Výš'], ['↓', 1, 'Níž']].forEach(function (b) { var x = el('button', 'ib', b[0]); x.type = 'button'; x.title = b[2]; x.onclick = function (e) { e.stopPropagation(); posun(i, b[1]) }; li.appendChild(x) });
      if (p.druh === 'kanal' || p.druh === 'iptv') { var pv = el('button', 'ib', '▶'); pv.type = 'button'; pv.title = 'Sledovat kanál'; pv.style.color = '#1a7f37'; pv.onclick = function (e) { e.stopPropagation(); sledovat(p) }; pv.onmousedown = function (e) { e.stopPropagation() }; li.appendChild(pv) }
      var re = el('button', 'ib', '✎'); re.type = 'button'; re.title = 'Přejmenovat'; re.onclick = function (e) { e.stopPropagation(); prejmenuj(i) }; li.appendChild(re);
      var de = el('button', 'ib', '✕'); de.type = 'button'; de.title = 'Odebrat z přehledu'; de.style.color = '#b3261e'; de.onclick = function (e) { e.stopPropagation(); ED.pol.splice(i, 1); jen(Math.min(ED.sel, ED.pol.length - 1)); kresli(); oznac() }; li.appendChild(de);
      li.dataset.i = i;
      li.onmousedown = function (e) { tahStart(e, i) };
      li.onclick = function (e) {
        if (tahKlik) return; // konec přetažení není klik
        if (e.shiftKey && ED.sel >= 0) { var a = Math.min(ED.sel, i), b = Math.max(ED.sel, i); ED.vyb = {}; for (var k = a; k <= b; k++) if (ukaz || ED.pol[k].druh !== 'cislo') ED.vyb[k] = 1 }
        else if (e.ctrlKey || e.metaKey) { if (ED.vyb[i]) delete ED.vyb[i]; else ED.vyb[i] = 1; ED.sel = i }
        else if (ED.vyb[i] && vybrane().length === 1) jen(-1); else jen(i);
        kresli()
      };
      li.ondblclick = function () { prejmenuj(i) };
      u.appendChild(li)
    });
    var k = ED.pol.filter(function (p) { return p.druh !== 'znacka' && p.druh !== 'cislo' }).length, vc = ED.pol.filter(function (p) { return p.druh === 'cislo' }).length;
    $('edpo').textContent = pl(k, 'kanál', 'kanály', 'kanálů'); chyby(); $('edvcl').hidden = !vc; $('edvcn').textContent = vc;
    var s = u.querySelector('li.sel'); if (s) s.scrollIntoView({ block: 'nearest' })
  }

  // TAH_V1 (29. 11. 2026, uživatel: „přesun kanálů podržením myši“): přetažení za celý řádek (ne jen za úchyt ⋮⋮),
  // s vybranými (Ctrl/Shift) se přesune celý výběr, u horního/dolního okraje seznamu se seznam sám posouvá
  var TAH = null, tahKlik = false;
  function tahStart(e, i) {
    if (e.button !== 0 || e.shiftKey || e.ctrlKey || e.metaKey || e.target.closest('button')) return;
    TAH = { i: i, y0: e.clientY, y: e.clientY, jede: false, cil: -1 };
    document.addEventListener('mousemove', tahPohyb); document.addEventListener('mouseup', tahKonec);
  }
  function tahPohyb(e) {
    if (!TAH) return;
    TAH.y = e.clientY;
    if (!TAH.jede) {
      if (Math.abs(e.clientY - TAH.y0) < 6) return;
      TAH.jede = true; TAH.pol = ED.vyb[TAH.i] && vybrane().length > 1 ? vybrane() : [TAH.i];
      [].forEach.call($('edl').children, function (li) { if (TAH.pol.indexOf(+li.dataset.i) >= 0) li.classList.add('drag') });
      document.body.classList.add('tahne'); TAH.t = setInterval(tahOkraj, 40)
    }
    e.preventDefault(); tahCil()
  }
  function tahCil() {
    var lis = $('edl').children, cil = ED.pol.length, nad = null, k;
    for (k = 0; k < lis.length; k++) { lis[k].classList.remove('nad'); lis[k].classList.remove('nadp') }
    for (k = 0; k < lis.length; k++) { var r = lis[k].getBoundingClientRect(); if (TAH.y < r.top + r.height / 2) { cil = +lis[k].dataset.i; nad = lis[k]; break } }
    if (nad) nad.classList.add('nad'); else if (lis.length) lis[lis.length - 1].classList.add('nadp');
    TAH.cil = cil
  }
  function tahOkraj() {
    if (!TAH) return; var u = $('edl'), r = u.getBoundingClientRect(), d = 0;
    var hore = Math.max(r.top, 0) + 36, dole = Math.min(r.bottom, window.innerHeight) - 36; // seznam může přesahovat okno
    if (TAH.y < hore) d = -(hore - TAH.y); else if (TAH.y > dole) d = TAH.y - dole;
    if (d) { u.scrollTop += Math.max(-30, Math.min(30, Math.round(d / 2))); tahCil() }
  }
  function tahKonec() {
    document.removeEventListener('mousemove', tahPohyb); document.removeEventListener('mouseup', tahKonec);
    var t = TAH; TAH = null; if (!t || !t.jede) return;
    clearInterval(t.t); document.body.classList.remove('tahne'); tahKlik = true; setTimeout(function () { tahKlik = false }, 0);
    var pol = t.pol, cil = t.cil, kusy = pol.map(function (i) { return ED.pol[i] });
    var c = cil - pol.filter(function (i) { return i < cil }).length;
    var zbytek = ED.pol.filter(function (p, i) { return pol.indexOf(i) < 0 });
    var beze = pol[pol.length - 1] - pol[0] === pol.length - 1 && c === pol[0]; // souvislý blok na stejné místo
    if (cil < 0 || beze) { kresli(); return }
    zbytek.splice.apply(zbytek, [c, 0].concat(kusy)); ED.pol = zbytek;
    ED.vyb = {}; kusy.forEach(function (p, k) { ED.vyb[c + k] = 1 }); ED.sel = c; kresli(); oznac()
  }

  function posun(i, o) { var j = i + o; if (!$('edvc').checked) while (j >= 0 && j < ED.pol.length && ED.pol[j].druh === 'cislo') j += o; if (j < 0 || j >= ED.pol.length) return; var x = ED.pol[i]; ED.pol[i] = ED.pol[j]; ED.pol[j] = x; jen(j); kresli(); oznac() }

  function prejmenuj(i) {
    var p = ED.pol[i];
    var t = prompt(p.druh === 'znacka' ? 'Text oddělovače:' : 'Nový název kanálu (prázdné = původní název' + (p.puvod ? ' „' + p.puvod + '“' : '') + '):', p.nazev);
    if (t === null) return; t = t.trim();
    if (p.druh === 'znacka') {
      if (!t) return; var f = p.ref.split(':'); p.ref = f.slice(0, 10).join(':') + ':' + t; p.popis = t; p.nazev = t
    } else { p.popis = (t && t !== p.puvod) ? t : ''; p.nazev = p.popis || p.puvod || p.ref }
    kresli(); oznac()
  }

  function vloz(p) { var i = ED.sel >= 0 ? ED.sel + 1 : ED.pol.length; ED.pol.splice(i, 0, p); jen(i); kresli(); oznac() }

  // ── převzato z e2 SAT Editoru: kontrola chyb, řazení, kopírování mezi přehledy, picony ──
  function pl(n, a, b, c) { return n + ' ' + (n === 1 ? a : n >= 2 && n <= 4 ? b : c) }
  function klicRef(r) { return r.split(':').slice(0, 10).join(':').toUpperCase() }
  function duplicity() { var b = {}, out = []; ED.pol.forEach(function (p, i) { if (p.druh !== 'kanal' && p.druh !== 'iptv') return; var k = klicRef(p.ref); if (b[k]) out.push(i); else b[k] = 1 }); return out }
  function chyby() {
    var ch = ED.pol.filter(function (p) { return p.chybi }).length, du = duplicity().length, b = $('edch'); b.innerHTML = ''; b.hidden = !ch && !du; if (b.hidden) return;
    if (ch) { b.appendChild(document.createTextNode(pl(ch, 'kanál už není', 'kanály už nejsou', 'kanálů už není') + ' v seznamu přijímače (po novém ladění zmizely) ')); var x = el('button', 'd', 'Odebrat chybějící'); x.type = 'button'; x.onclick = function () { ED.pol = ED.pol.filter(function (p) { return !p.chybi }); jen(-1); kresli(); oznac() }; b.appendChild(x) }
    if (du) { b.appendChild(document.createTextNode((ch ? ' · ' : '') + pl(du, 'kanál je', 'kanály jsou', 'kanálů je') + ' v přehledu dvakrát ')); var y = el('button', 'd', 'Odebrat duplicity'); y.type = 'button'; y.onclick = function () { var d = {}; duplicity().forEach(function (i) { d[i] = 1 }); ED.pol = ED.pol.filter(function (p, i) { return !d[i] }); jen(-1); kresli(); oznac() }; b.appendChild(y) }
  }
  $('edsr').onchange = function () {
    var t = this.value; this.value = ''; if (!t) return;
    if (ED.pol.some(function (p) { return p.druh === 'cislo' }) && !confirm('Přehled má volná čísla Fast Scanu. Seřazení změní čísla kanálů a volná čísla přesune na konec úseků. Pokračovat?')) return;
    var cmp = { az: function (a, b) { return a.nazev.localeCompare(b.nazev, 'cs') }, za: function (a, b) { return b.nazev.localeCompare(a.nazev, 'cs') },
      posk: function (a, b) { return (a.posk || '\uffff').localeCompare(b.posk || '\uffff', 'cs') || a.nazev.localeCompare(b.nazev, 'cs') },
      poz: function (a, b) { return (a.pozn == null ? 99999 : a.pozn) - (b.pozn == null ? 99999 : b.pozn) || a.nazev.localeCompare(b.nazev, 'cs') } }[t];
    var out = [], usek = [], cisla = [];
    var dal = function () { usek.sort(cmp); out = out.concat(usek, cisla); usek = []; cisla = [] };
    ED.pol.forEach(function (p) { if (p.druh === 'znacka') { dal(); out.push(p) } else if (p.druh === 'cislo') cisla.push(p); else usek.push(p) }); dal();
    ED.pol = out; jen(-1); kresli(); oznac(); stav('Seřazeno (oddělovače zůstaly na místě, řadí se mezi nimi). Ulož do přijímače.', 's')
  };
  function nabidkaKopie() {
    var s = $('edkc'); s.innerHTML = ''; s.appendChild(el('option', '', 'Kopírovat vybrané do…')).value = '';
    ED.prehledy.forEach(function (p) { if (p.soubor !== ED.soubor) { var o = el('option', '', p.nazev); o.value = p.soubor; s.appendChild(o) } })
  }
  $('edkc').onchange = function () {
    var c = this.value, jm = this.options[this.selectedIndex].textContent; this.value = ''; if (!c) return;
    var v = vybrane().map(function (i) { return ED.pol[i] }).filter(function (p) { return p.druh !== 'cislo' });
    if (!v.length) { stav('Nejdřív vyber kanály (klik, Ctrl+klik, Shift+klik).', 'err'); return }
    stav('Kopíruji…'); post('/ed/kopirovat', { Cil: c, Polozky: v }, function (d) { if (!d || d.chyba) { stav((d && d.chyba) || 'Program neodpovídá.', 'err'); return } stav(d.zprava, 'ok'); var z = ED.zmena; if (!z) edPrehledy(ED.soubor) })
  };
  $('edxv').onclick = function () { var v = vybrane(); if (!v.length) { stav('Nejdřív vyber kanály.', 'err'); return } var d = {}; v.forEach(function (i) { d[i] = 1 }); ED.pol = ED.pol.filter(function (p, i) { return !d[i] }); jen(-1); kresli(); oznac() };
  var PI = null;
  function piconUkaz() {
    var im = $('edpim'); $('edpib').textContent = ''; im.hidden = false;
    im.onerror = function () { im.hidden = true; $('edpib').textContent = 'Kanál zatím picon nemá.' };
    im.src = '/ed/picon?t=' + T + '&ref=' + encodeURIComponent(PI.ref) + '&r=' + Date.now(); $('edpis').disabled = !PI.vlastni
  }
  $('edpc').onclick = function () {
    var v = vybrane(); var p = v.length === 1 && ED.pol[v[0]];
    if (!p || p.druh !== 'kanal') { stav('Vyber jeden kanál (ne oddělovač ani IPTV).', 'err'); return }
    PI = p; $('edpin').textContent = 'Picon: ' + p.nazev; $('edpiz2').textContent = ''; $('edpi').hidden = false; piconUkaz()
  };
  $('edpiz').onclick = function () { $('edpi').hidden = true };
  $('edpiv').onclick = function () { $('edpif').value = ''; $('edpif').click() };
  $('edpif').onchange = function () {
    var f = this.files[0], z = $('edpiz2'); if (!f || !PI) return; var fd = new FormData(); fd.append('soubor', f); fd.append('ref', PI.ref); z.className = 's'; z.textContent = 'Ukládám picon…';
    fetch('/ed/picon?t=' + T, { method: 'POST', body: fd }).then(function (r) { return r.json() }).then(function (d) { z.className = !d || d.chyba ? 'err' : 'ok'; z.textContent = !d ? 'Program neodpovídá.' : (d.chyba || d.zprava); if (d && !d.chyba) { PI.vlastni = true; piconUkaz(); kresli() } }).catch(function () { z.className = 'err'; z.textContent = 'Program neodpovídá.' })
  };
  $('edpis').onclick = function () {
    if (!PI || !confirm('Odebrat vlastní picon kanálu ' + PI.nazev + '?')) return; var z = $('edpiz2');
    fetch('/ed/picon?t=' + T + '&smazat=1', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ Ref: PI.ref }) }).then(function (r) { return r.json() }).then(function (d) { z.className = !d || d.chyba ? 'err' : 'ok'; z.textContent = !d ? 'Program neodpovídá.' : (d.chyba || d.zprava); if (d && !d.chyba) { PI.vlastni = false; piconUkaz(); kresli() } }).catch(function () { z.className = 'err'; z.textContent = 'Program neodpovídá.' })
  };
  $('edkk').onclick = function () {
    var b = $('edkr'); b.hidden = false; b.textContent = 'Kontroluji všechny přehledy…';
    fetch('/ed/kontrola?t=' + T + '&druh=' + ED.druh).then(function (r) { return r.json() }).then(function (d) {
      b.innerHTML = ''; if (!d || d.chyba) { b.textContent = (d && d.chyba) || 'Program neodpovídá.'; return }
      if (!d.prehledy.length) { b.textContent = 'Všechny přehledy jsou v pořádku – žádné chybějící kanály ani duplicity.'; return }
      b.appendChild(el('b', '', 'Přehledy s chybami (otevři a použij Odebrat chybějící / duplicity):'));
      d.prehledy.forEach(function (p) { var r = el('div', ''); r.style.marginTop = '4px'; var a = el('button', 'd', 'Otevřít'); a.type = 'button'; a.style.padding = '2px 10px'; a.onclick = function () { if (!opust()) return; ED.zmena = false; $('edp').value = p.soubor; nactiPrehled(p.soubor) }; r.appendChild(a); r.appendChild(document.createTextNode(' ' + p.nazev + ' – ' + [p.chybi ? p.chybi + ' chybějících' : '', p.duplicity ? p.duplicity + ' duplicit' : ''].filter(Boolean).join(', ') + ' (z ' + p.kanalu + ')')); b.appendChild(r) })
    }).catch(function () { b.textContent = 'Program neodpovídá.' })
  };

  // POROVNANI_V1 (3. 12. 2026, uživatel: „aby to bylo stejně i v tom druhém“): druhý přijímač – porovnat přehledy, převzít / poslat
  var PZ = { rozdily: [], druhy: '' };
  function pzStav(t, c) { var s = $('pzs'); s.className = c || 's'; s.textContent = t || '' }
  function pzPripojen(n, zal) { $('pzo').hidden = !n; $('pzo').textContent = zal ? 'Zavřít zálohu' : 'Odpojit'; $('pzp').textContent = n && !zal ? 'Porovnat znovu' : 'Připojit a porovnat' }
  $('pzb').onclick = function () {
    var p = $('pz'); p.hidden = !p.hidden; if (p.hidden) return;
    fetch('/ed/druhy/znami?t=' + T).then(function (r) { return r.json() }).then(function (d) {
      var l = $('pzl'); l.innerHTML = '';
      (d.znami || []).forEach(function (z) { var o = el('option'); o.value = z.ip; o.label = z.nazev ? z.ip + ' – ' + z.nazev : z.ip; l.appendChild(o) });
      pzPripojen(d.pripojeny || d.adresa, d.zaloha); if (d.adresa) $('pzip').value = d.adresa; if (d.adresa || d.zaloha) pzPorovnej()
    }).catch(function () { })
  };
  $('pzz').onclick = function () { $('pz').hidden = true };
  $('pzo').onclick = function () {
    post('/ed/druhy/odpojit', {}, function () { pzPripojen(''); $('pzv').hidden = true; $('pzsl').hidden = true; pzStav(PZ.zaloha ? 'Záloha zavřena.' : 'Druhý přijímač odpojen.') })
  };
  $('pzp').onclick = function () {
    var ip = $('pzip').value.trim(), b = this; if (!ip) { pzStav('Zadej IP adresu druhého přijímače.', 'err'); return }
    if (!$('pzo').hidden && ip === PZ.adresa && !PZ.zaloha) { pzPorovnej(); return }
    b.disabled = true; pzStav('Připojuji druhý přijímač…');
    post('/ed/druhy/pripojit', { Adresa: ip, Heslo: $('pzh').value }, function (d) {
      b.disabled = false; if (!d || d.chyba) { pzStav((d && d.chyba) || 'Program neodpovídá.', 'err'); return }
      PZ.adresa = ip; pzPripojen(d.nazev || ip); pzPorovnej()
    })
  };
  $('pzst').onchange = function () { pzKresli() };
  $('pzzf').onclick = function () { $('pzf').value = ''; $('pzf').click() };
  $('pzf').onchange = function () {
    var f = this.files[0], b = $('pzzf'); if (!f) return;
    var fd = new FormData(); fd.append('soubor', f); b.disabled = true; pzStav('Načítám zálohu ' + f.name + '…');
    fetch('/ed/druhy/zaloha?t=' + T, { method: 'POST', body: fd }).then(function (r) { return r.json() }).then(function (d) {
      b.disabled = false; if (!d || d.chyba) { pzStav((d && d.chyba) || 'Program neodpovídá.', 'err'); return }
      PZ.adresa = ''; pzPripojen(d.nazev, true); pzPorovnej()
    }).catch(function () { b.disabled = false; pzStav('Zálohu se nepodařilo nahrát.', 'err') })
  };
  window.pzPorovnej = pzPorovnej;
  function pzPorovnej(po) {
    pzStav('Porovnávám přehledy (' + (ED.druh === 'radio' ? 'rádio' : 'televize') + ')…');
    fetch('/ed/druhy/porovnat?t=' + T + '&druh=' + ED.druh).then(function (r) { return r.json() }).then(function (d) {
      if (!d || d.chyba) { pzStav((d && d.chyba) || 'Program neodpovídá.', 'err'); if (d && /není připojený/.test(d.chyba)) pzPripojen(''); return }
      PZ.rozdily = d.rozdily || []; PZ.druhy = d.druhy || d.adresa; PZ.adresa = d.adresa || ''; PZ.zaloha = !!d.zaloha; pzPripojen(PZ.druhy, PZ.zaloha); pzKresli(); if (po) pzStav(po, 'ok')
    }).catch(function () { pzStav('Program neodpovídá.', 'err') })
  };
  function seznam(n) { return n.slice(0, 6).join(', ') + (n.length > 6 ? ' a ' + (n.length - 6) + ' dalších' : '') }
  function pzKresli() {
    var u = $('pzv'), vse = $('pzst').checked, n = { stejny: 0, lisi: 0, jenA: 0, jenB: 0 };
    u.innerHTML = ''; PZ.rozdily.forEach(function (r) { n[r.stav]++ });
    pzStav((PZ.zaloha ? 'Porovnáno se zálohou: ' + PZ.druhy.replace(/^záloha /, '') : 'Druhý přijímač: ' + PZ.druhy + ' (' + PZ.adresa + ')') + ' – stejné ' + n.stejny + ', liší se ' + n.lisi + ', jen tady ' + n.jenA + (PZ.zaloha ? ', jen v záloze ' : ', jen v druhém ') + n.jenB + '.', n.lisi + n.jenA + n.jenB ? 's' : 'ok');
    $('pzsl').hidden = !n.stejny; u.hidden = false;
    var vid = PZ.rozdily.filter(function (r) { return vse || r.stav !== 'stejny' });
    if (!vid.length) { u.appendChild(el('li', 's', PZ.zaloha ? 'Všechny přehledy jsou stejné jako v záloze.' : 'Všechny přehledy jsou v obou přijímačích stejné.')); return }
    vid.forEach(function (r) {
      var li = el('li'); li.style.cursor = 'default'; li.style.alignItems = 'flex-start';
      var t = el('div'); t.style.flex = '1'; t.style.minWidth = '0';
      var h = el('div'); var nm = el('b', '', r.nazev); nm.setAttribute('data-nepreklad', ''); h.appendChild(nm);
      if (r.nazev2) { var n2 = el('span', 'o', (PZ.zaloha ? '(v záloze: ' : '(v druhém: ') + r.nazevB + ')'); h.appendChild(n2) }
      var st = { stejny: ['stejné', '#0b7a4b'], lisi: ['liší se', '#a15c00'], jenA: ['jen v tomto přijímači', '#1763b8'], jenB: [PZ.zaloha ? 'jen v záloze' : 'jen v druhém přijímači', '#6b3fb3'] }[r.stav];
      var sb = el('span', '', ' ' + st[0]); sb.style.color = st[1]; sb.style.fontSize = '.85rem'; sb.style.marginLeft = '8px'; sb.style.fontWeight = '600'; h.appendChild(sb);
      var poc = el('span', 'o', r.stav === 'jenB' ? r.pocetB + ' kanálů' : r.stav === 'jenA' ? r.pocetA + ' kanálů' : 'tady ' + r.pocetA + ' / tam ' + r.pocetB + ' kanálů'); h.appendChild(poc);
      t.appendChild(h);
      function radek(nad, jm) { var d = el('div', 's'); d.style.fontSize = '.85rem'; d.appendChild(document.createTextNode(nad)); var x = el('span', '', seznam(jm)); x.setAttribute('data-nepreklad', ''); d.appendChild(x); t.appendChild(d) }
      if (r.navicA && r.navicA.length) radek('Jen tady (' + r.navicA.length + '): ', r.navicA);
      if (r.navicB && r.navicB.length) radek((PZ.zaloha ? 'Jen v záloze (' : 'Jen v druhém (') + r.navicB.length + '): ', r.navicB);
      var dal = []; if (r.poradi) dal.push('jiné pořadí kanálů'); if (r.nazvy) dal.push(r.nazvy + ' kanálů s jiným názvem');
      if (r.stav === 'lisi' && !dal.length && !(r.navicA || []).length && !(r.navicB || []).length) dal.push('liší se oddělovače nebo skrytá čísla');
      if (dal.length) { var d2 = el('div', 's', dal.join(', ')); d2.style.fontSize = '.85rem'; t.appendChild(d2) }
      li.appendChild(t);
      var tl = el('div'); tl.style.display = 'flex'; tl.style.gap = '6px'; tl.style.flexShrink = '0';
      if (r.stav !== 'stejny' && r.souborB) tl.appendChild(pzTlac('← Převzít sem', 'sem', r));
      if (r.stav !== 'stejny' && r.souborA && !PZ.zaloha) tl.appendChild(pzTlac('Poslat tam →', 'tam', r));
      li.appendChild(tl); u.appendChild(li)
    })
  }
  function pzTlac(tx, smer, r) {
    var b = el('button', 'd', tx); b.type = 'button'; b.style.padding = '3px 10px';
    b.onclick = function () {
      var cil = smer === 'sem' ? (r.souborA ? 'Přehled „' + r.nazev + '“ v TOMTO přijímači se přepíše podle ' + (PZ.zaloha ? 'zálohy.' : 'druhého přijímače.') : 'Přehled „' + r.nazev + '“ se v tomto přijímači založí.')
        : (r.souborB ? 'Přehled „' + (r.nazevB || r.nazev) + '“ v DRUHÉM přijímači (' + PZ.druhy + ') se přepíše podle tohoto.' : 'Přehled „' + r.nazev + '“ se založí v druhém přijímači (' + PZ.druhy + ').');
      if (smer === 'sem' && ED.zmena && r.souborA === ED.soubor && !confirm('V otevřeném přehledu máš neuložené změny – převzetím se zahodí. Pokračovat?')) return;
      if (!confirm(cil + ' Před zápisem se zazálohují všechny přehledy (Vrátit úpravy). Pokračovat?')) return;
      b.disabled = true; pzStav('Přenáším…');
      post('/ed/druhy/prenest', { Smer: smer, Druh: ED.druh, SouborA: r.souborA || '', SouborB: r.souborB || '' }, function (d) {
        b.disabled = false; if (!d || d.chyba) { pzStav((d && d.chyba) || 'Program neodpovídá.', 'err'); return }
        var z = d.zprava; if (smer === 'sem') { ED.zmena = false; edPrehledy() }
        pzPorovnej(z)
      })
    };
    return b
  }

  // kanály k přidání: ze všech naladěných (lamedb), nebo z jiného přehledu (28. 11. 2026, uživatel: „co když chci do
  // svého bouquetu přidat kanál z jiného bouquetu“) – i s vlastním názvem z toho přehledu
  var htm = null, ZD = { soubor: '', pol: [] };
  function bezDia(t) { return (t || '').normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase() }
  function nabidkaZdroju() {
    var s = $('edzd'), c = s.value; s.innerHTML = ''; s.appendChild(el('option', '', 'Ze všech naladěných kanálů')).value = '';
    ED.prehledy.forEach(function (p) { if (p.soubor !== ED.soubor) { var o = el('option', '', 'Z přehledu: ' + p.nazev + ' (' + p.pocet + ')'); o.value = p.soubor; s.appendChild(o) } });
    s.value = c && ED.prehledy.some(function (p) { return p.soubor === c && c !== ED.soubor }) ? c : ''; if (!s.value) ZD = { soubor: '', pol: [] }
  }
  $('edzd').onchange = function () {
    var c = this.value; ZD = { soubor: '', pol: [] }; if (!c) { hledej(); return }
    $('edh').innerHTML = ''; $('edh').appendChild(el('li', 's', 'Načítám přehled…'));
    fetch('/ed/prehled?t=' + T + '&soubor=' + encodeURIComponent(c)).then(function (r) { return r.json() }).then(function (d) {
      if (!d || d.chyba) { $('edh').innerHTML = ''; $('edh').appendChild(el('li', 's', (d && d.chyba) || 'Přehled se nenačetl')); return }
      ZD = { soubor: c, pol: (d.polozky || []).filter(function (p) { return p.druh === 'kanal' || p.druh === 'iptv' }) }; hledej(true)
    })
  };
  function zobrazene() { var q = bezDia($('edq').value.trim()); return ZD.pol.filter(function (p) { return !q || bezDia(p.nazev).indexOf(q) >= 0 || bezDia(p.posk).indexOf(q) >= 0 }) }
  // kanál už v přehledu je: neduplikovat, jen ho ukázat a vybrat
  function jeTam(ref) {
    var k = klicRef(ref), i = -1; ED.pol.forEach(function (p, j) { if (i < 0 && klicRef(p.ref) === k) i = j }); if (i < 0) return false;
    jen(i); kresli(); stav('Tento kanál už v přehledu je (vybraný řádek ' + (i + 1) + ').', 's'); return true
  }
  function kopie(p) { return { ref: p.ref, nazev: p.nazev, popis: p.popis, puvod: p.puvod, druh: p.druh, posk: p.posk, poz: p.poz, pozn: p.pozn } }
  function hledej(hned) {
    clearTimeout(htm); htm = setTimeout(function () {
      var maji = {}; ED.pol.forEach(function (p) { maji[klicRef(p.ref)] = 1 }); var u = $('edh');
      if (ZD.soubor) {
        var v = zobrazene(); u.innerHTML = ''; $('edpv').hidden = !v.length; var nm = v.filter(function (p) { return !maji[klicRef(p.ref)] }).length; $('edpv').textContent = 'Přidat všechny zobrazené (' + nm + ')'; $('edpv').disabled = !nm;
        if (!v.length) { u.appendChild(el('li', 's', 'Nic nenalezeno')); return }
        v.forEach(function (p) {
          var li = el('li'); var b = el('button', 'ib', '+'); b.type = 'button'; b.title = 'Přidat do přehledu'; li.appendChild(b);
          var n = el('span', 'n', p.nazev); if (p.posk) n.appendChild(el('span', 'o', p.posk)); if (p.druh === 'iptv') n.appendChild(el('span', 'o', 'IPTV')); if (maji[klicRef(p.ref)]) n.appendChild(el('span', 'o', '✓ v přehledu'));
          li.appendChild(n); li.onclick = function () { if (jeTam(p.ref)) return; vloz(kopie(p)); hledej(true) }; u.appendChild(li)
        });
        return
      }
      $('edpv').hidden = true;
      fetch('/ed/hledat?t=' + T + '&druh=' + ED.druh + '&q=' + encodeURIComponent($('edq').value)).then(function (r) { return r.json() }).then(function (d) {
        u.innerHTML = ''; var v = (d && d.sluzby) || [];
        if (!v.length) { u.appendChild(el('li', 's', 'Nic nenalezeno')); return }
        v.forEach(function (s) {
          var li = el('li'); var b = el('button', 'ib', '+'); b.type = 'button'; b.title = 'Přidat do přehledu'; li.appendChild(b);
          var n = el('span', 'n', s.Nazev); if (s.Posk) n.appendChild(el('span', 'o', s.Posk)); if (maji[klicRef(s.Ref)]) n.appendChild(el('span', 'o', '✓ v přehledu'));
          li.appendChild(n);
          li.onclick = function () { if (jeTam(s.Ref)) return; vloz({ ref: s.Ref, nazev: s.Nazev, puvod: s.Nazev, druh: 'kanal', posk: s.Posk }); hledej(true) };
          u.appendChild(li)
        })
      })
    }, hned ? 0 : 250)
  }
  $('edpv').onclick = function () {
    var maji = {}; ED.pol.forEach(function (p) { maji[klicRef(p.ref)] = 1 });
    var v = zobrazene().filter(function (p) { var k = klicRef(p.ref); if (maji[k]) return false; maji[k] = 1; return true });
    if (!v.length) { stav('Všechny zobrazené kanály už v přehledu jsou.', 's'); return }
    var i = ED.sel >= 0 ? ED.sel + 1 : ED.pol.length; Array.prototype.splice.apply(ED.pol, [i, 0].concat(v.map(kopie)));
    ED.vyb = {}; for (var k = i; k < i + v.length; k++) ED.vyb[k] = 1; ED.sel = i + v.length - 1; kresli(); oznac(); hledej(true);
    stav('Přidáno ' + pl(v.length, 'kanál', 'kanály', 'kanálů') + '. Ulož do přijímače.', 's')
  };

  $('edq').oninput = hledej;
  $('edvc').onchange = kresli;
  $('edjm').oninput = oznac;
  $('edp').onchange = function () { if (!opust()) { this.value = ED.soubor; return } nactiPrehled(this.value) };
  [].forEach.call(document.getElementsByName('edd'), function (r) { r.onchange = function () { if (!opust()) { [].forEach.call(document.getElementsByName('edd'), function (x) { x.checked = x.value === ED.druh }); return } ED.druh = this.value; ED.soubor = ''; ED.zmena = false; $('edor').hidden = true; edPrehledy(); if (!$('pz').hidden && !$('pzo').hidden) pzPorovnej() } });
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
  $('edzp').onclick = function () {
    if (!opust()) return; stav('Připravuji ZIP se seznamem kanálů…');
    fetch('/ed/zaloha?t=' + T).then(function (r) {
      if (!r.ok) return r.text().then(function (t) { throw new Error(t) });
      var jm = ((r.headers.get('Content-Disposition') || '').match(/filename="([^"]+)"/) || [])[1] || 'kanaly.zip';
      return r.blob().then(function (b) { var a = document.createElement('a'); a.href = URL.createObjectURL(b); a.download = jm; document.body.appendChild(a); a.click(); setTimeout(function () { URL.revokeObjectURL(a.href); a.remove() }, 2000); stav('Uloženo do stažených souborů: ' + jm, 'ok') })
    }).catch(function (x) { stav((x && x.message ? x.message.trim() : '') || 'Program neodpovídá.', 'err') })
  };
  $('edob').onclick = function () {
    var f = $('edof').files[0]; if (!f) { stav('Vyber ZIP se seznamem kanálů.', 'err'); return }
    if (!opust() || !confirm('Nahradit celý seznam kanálů v přijímači obsahem ' + f.name + '? Současný seznam se předtím zazálohuje (Vrátit obnovu).')) return;
    var fd = new FormData(); fd.append('soubor', f); stav('Nahrávám seznam kanálů…'); var b = this; b.disabled = true;
    fetch('/ed/obnovit?t=' + T, { method: 'POST', body: fd }).then(function (r) { return r.json() }).then(function (d) { b.disabled = false; if (!d || d.chyba) { stav((d && d.chyba) || 'Program neodpovídá.', 'err'); return } ED.zmena = false; ED.soubor = ''; edPrehledy(); stav(d.zprava, 'ok') }).catch(function () { b.disabled = false; stav('Program neodpovídá.', 'err') })
  };
  $('edov').onclick = function () {
    if (!opust() || !confirm('Vrátit seznam kanálů do stavu před poslední obnovou z počítače?')) return;
    post('/ed/vratitobnovu', {}, function (d) { if (!d || d.chyba) { stav((d && d.chyba) || 'Program neodpovídá.', 'err'); return } ED.zmena = false; ED.soubor = ''; edPrehledy(); stav(d.zprava, 'ok') })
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
  // SLEDOVAT_V1 (4. 12. 2026): náhled kanálu – stream z přijímače (port 8001, zvuk převede ffmpeg v přijímači) přes mpegts.js
  var SL = { pl: null, bezi: false, ref: '', hlidac: 0, gen: 0 };
  function slStav(t, c) { var s = $('slst'); s.className = c || 's'; s.textContent = t || '' }
  function slKonec() {
    clearTimeout(SL.hlidac); SL.gen++;
    var v = $('slv'); v.onplaying = v.onerror = v.onloadedmetadata = null;
    if (SL.pl) { try { SL.pl.destroy() } catch (e) { } SL.pl = null }
    if (SL.bezi) { SL.bezi = false; post('/ed/sledovat/zastavit', {}, function () { }) }
    v.removeAttribute('src'); v.load()
  }
  function slChyba(t) {
    // proč obraz nenaběhl: hláška ffmpegu z přijímače, jinak obecné důvody
    var g = SL.gen;
    fetch('/ed/sledovat/stav?t=' + T).then(function (r) { return r.json() }).then(function (d) {
      if (g !== SL.gen) return;
      var f = (d && d.chyba) || '';
      if (/ends prematurely|Bad Request|400/i.test(f)) { t = 'Přijímač nemá volný tuner: kanál je na jiném transpondéru než to, co teď přijímač ukazuje nebo nahrává. Tlačítkem „Přepnout přijímač na tento kanál“ se přepne i televize a náhled se spustí.'; f = '' }
      else if (/Connection refused|Server returned|404|Invalid data|End of file/i.test(f)) t = 'Přijímač kanál nevysílá – nejspíš není volný tuner (nahrává se, nebo se kanál nedá naladit), nebo kanál není dostupný.';
      slStav(t + (f ? ' Přijímač hlásí: ' + f.split('\n')[0].slice(0, 200) : ''), 'err'); slKonec()
    }).catch(function () { if (g === SL.gen) { slStav(t, 'err'); slKonec() } })
  }
  function sledovat(p) {
    slKonec(); SL.ref = p.ref; SL.p = p; $('sln').textContent = p.nazev; $('slp').textContent = ''; $('sl').hidden = false;
    slStav('Ladím kanál v přijímači…');
    var g = SL.gen, v = $('slv'), url = '/ed/sledovat?t=' + T + '&ref=' + encodeURIComponent(p.ref) + '&r=' + Date.now(), obraz = false;
    var hotovo = function () {
      obraz = true; clearTimeout(SL.hlidac);
      $('slp').textContent = v.videoWidth ? v.videoWidth + '×' + v.videoHeight : '';
      if (!v.videoWidth) slStav('Kanál vysílá obraz ve formátu, který prohlížeč neumí (nejspíš MPEG-2 u SD kanálů) – hraje jen zvuk. Na televizi ho ukáže „Přepnout přijímač na tento kanál“.', 'err'); else slStav('')
    };
    var hlidej = function () {
      SL.hlidac = setTimeout(function () { if (!obraz && g === SL.gen) slChyba('Obraz do 20 s nenaběhl. Kanál je možná kódovaný a přijímač ho nedekóduje (chybí karta nebo emulátor), nebo není volný tuner.') }, 20000)
    };
    fetch('/ed/sledovat/info?t=' + T).then(function (r) { return r.json() }).then(function (d) {
      if (g !== SL.gen) return;
      SL.bezi = true; v.onplaying = hotovo;
      if (d && d.ffmpeg) {
        // přijímač pošle fragmentované MP4 (H.264/H.265 + AAC) – přehraje ho přímo prohlížeč
        v.onerror = function () {
          if (g !== SL.gen) return;
          slChyba(v.error && (v.error.code >= 3 || /codec|DECODE/i.test(v.error.message || '')) ? 'Prohlížeč tenhle formát obrazu neumí přehrát (MPEG-2 u SD kanálů, nebo H.265/4K bez podpory v počítači).' : 'Stream se nespustil.')
        };
        v.src = url; var pr = v.play(); if (pr && pr.catch) pr.catch(function () { v.muted = true; v.play().catch(function () { }) });
        hlidej(); return
      }
      // bez ffmpeg: surový TS přes mpegts.js (zvuk AC3/MP2 prohlížeč nepřehraje)
      $('slp').textContent = 'přijímač nemá ffmpeg – zvuk nemusí hrát';
      var spust = function () {
        if (g !== SL.gen) return;
        if (!window.mpegts || !mpegts.getFeatureList().mseLivePlayback) { slStav('Tento prohlížeč neumí přehrávat živé video (chybí Media Source Extensions).', 'err'); return }
        var pl = mpegts.createPlayer({ type: 'mpegts', isLive: true, url: location.origin + url }, { enableWorker: false, lazyLoad: false });
        SL.pl = pl; pl.attachMediaElement(v); pl.load();
        pl.on(mpegts.Events.ERROR, function () { if (SL.pl === pl) slChyba('Stream se přerušil.') });
        pl.on(mpegts.Events.LOADING_COMPLETE, function () { if (SL.pl === pl) slChyba(obraz ? 'Stream skončil.' : 'Stream se nespustil.') });
        var pr = pl.play(); if (pr && pr.catch) pr.catch(function () { v.muted = true; pl.play() });
        hlidej()
      };
      if (window.mpegts) spust(); else nactiSkript('/web/mpegts.js', spust)
    }).catch(function () { slStav('Program neodpovídá.', 'err') })
  }
  $('slz').onclick = function () { slKonec(); $('sl').hidden = true };
  $('slpr').onclick = function () {
    var b = $('slpr'); b.disabled = true;
    post('/ed/sledovat/prepnout', { Ref: SL.ref }, function (d) {
      b.disabled = false; slStav((d && (d.chyba || d.zprava)) || 'Program neodpovídá.', !d || d.chyba ? 'err' : 'ok');
      if (d && !d.chyba && !SL.bezi) setTimeout(function () { if (!$('sl').hidden && !SL.bezi) sledovat(SL.p) }, 2500) // náhled neběžel (tuner) – teď už tuner kanál má
    })
  };
  document.addEventListener('keydown', function (e) { if (e.key === 'Escape' && !$('sl').hidden) $('slz').onclick() });
})();
