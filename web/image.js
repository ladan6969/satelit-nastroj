// Nahrání image ze ZIPu (28. 11. 2026).
(function () {
  var IP = null, RO = null, tm = null;
  function el(tag, cls, text) { var e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e }
  function mb(b) { return Math.round(b / 1048576) + ' MB' }
  function chyba(elm, t) { elm.className = 'err'; elm.textContent = t }
  function zdroj() { var b = document.querySelector('input[name=iz]:checked').value === 'box'; $('izbox').hidden = !b; $('izpc').hidden = b }
  [].forEach.call(document.querySelectorAll('input[name=iz]'), function (r) { r.onchange = zdroj });
  function info() {
    jq('/img/info', null, function (d) {
      if (!d || d.chyba) { $('ipi').textContent = (d && d.chyba) || 'Program neodpovídá.'; return }
      IP = d.prijimac;
      $('ipi').textContent = 'Přijímač ' + (IP.model || '?') + (IP.multi ? ', multiboot se ' + IP.sloty.length + ' sloty' : ', bez multibootu') + '. Volno: ' + (IP.disky.map(function (x) { return x.cesta + ' ' + Math.round(x.volnoMB / 1024) + ' GB' }).join(', ') || 'žádný disk ani USB') + '.';
      var s = $('izs'); s.innerHTML = '';
      IP.zipy.forEach(function (z) { var o = el('option', '', z.jmeno + ' (' + mb(z.vel) + ')'); o.value = z.jmeno; s.appendChild(o) });
      if (!IP.zipy.length) { var o = el('option', '', 'V přijímači žádný ZIP není (hledám v /media/*/images)'); o.value = ''; s.appendChild(o) }
      if (d.uloha && d.uloha.bezi) { $('iro').hidden = false; $('ipr').hidden = false; stav() }
    })
  }
  function ukaz(r) {
    RO = r; $('iro').hidden = false; $('ipr').hidden = true; $('ipv').textContent = '';
    var t = $('irt'); t.innerHTML = '';
    t.appendChild(el('div', '', r.nazev)); t.appendChild(el('div', 's', 'Složka ' + r.slozka + ': ' + r.kernel + ' + ' + r.rootfs + ' (' + mb(r.velikost) + ')' + (r.verze ? ' · ' + r.verze : '')));
    if (r.slozky && r.slozky.length > 1) t.appendChild(el('div', 'err', 'ZIP obsahuje image pro víc modelů (' + r.slozky.join(', ') + '), použije se ' + r.slozka + '.'));
    var m = $('irm'); m.className = r.modelSedi ? 'ok' : 'err'; m.textContent = r.modelText;
    $('irpl').hidden = r.modelSedi; $('irp').checked = false;
    var sl = $('iss'); sl.innerHTML = ''; $('isl').hidden = !(IP && IP.multi);
    if (IP && IP.multi) {
      IP.sloty.forEach(function (x) { var o = el('option', '', 'Slot ' + x.cislo + (x.aktualni ? ' – běžící systém' : '') + ' (' + x.popis + ')'); o.value = x.cislo; sl.appendChild(o) });
      var jiny = IP.sloty.filter(function (x) { return !x.aktualni })[0]; if (jiny) sl.value = jiny.cislo; slot()
    }
  }
  function slot() { var x = IP && IP.sloty.filter(function (s) { return s.cislo === +$('iss').value })[0]; $('irs').disabled = !x || x.aktualni }
  $('iss').onchange = slot;
  $('ifn').onclick = function () {
    var f = $('if').files[0], z = $('iz2'); if (!f) return chyba(z, 'Vyber ZIP s image.');
    var x = new XMLHttpRequest(), fd = new FormData(); fd.append('soubor', f);
    z.className = 's'; z.textContent = 'Načítám ' + f.name + '…'; $('ifb').hidden = false; $('iro').hidden = true;
    x.upload.onprogress = function (e) { if (e.lengthComputable) $('ifc').style.width = Math.round(100 * e.loaded / e.total) + '%' };
    x.onload = function () { $('ifb').hidden = true; var d = null; try { d = JSON.parse(x.responseText) } catch (e) { } if (!d || d.chyba) return chyba(z, (d && d.chyba) || 'Program neodpovídá.'); z.textContent = ''; ukaz(d) };
    x.onerror = function () { $('ifb').hidden = true; chyba(z, 'Program neodpovídá.') };
    x.open('POST', '/img/nahrat?t=' + T); x.send(fd)
  };
  $('izn').onclick = function () {
    var c = $('izs').value, z = $('iz2'); if (!c) return chyba(z, 'Vyber ZIP.');
    z.className = 's'; z.textContent = 'Čtu ZIP v přijímači…';
    post('/img/zbox', { Cesta: c }, function (d) { if (!d || d.chyba) return chyba(z, (d && d.chyba) || 'Program neodpovídá.'); z.textContent = ''; ukaz(d) })
  };
  $('ifl').onclick = function () {
    if (!RO) return;
    var nn = $('inn').checked, v = { Slot: IP && IP.multi ? +$('iss').value : 0, Restart: $('irs').checked && !$('irs').disabled, Nanecisto: nn, CiziModel: $('irp').checked };
    if (!RO.modelSedi && !v.CiziModel) return chyba($('ipv'), 'Image se nepodařilo ověřit pro tento přijímač. Zaškrtni potvrzení, jen když víš, že je správný.');
    var kam = IP && IP.multi ? 'slotu ' + v.Slot : 'přijímače (přepíše běžící systém)';
    if (!nn && !confirm('Opravdu nahrát ' + RO.nazev + ' do ' + kam + '? Všechno v něm se přepíše.')) return;
    $('ipr').hidden = false; $('ipv').textContent = '';
    post('/img/flash', v, function (d) { if (!d || d.chyba) return chyba($('ipv'), (d && d.chyba) || 'Program neodpovídá.'); stav() })
  };
  function stav() {
    clearTimeout(tm);
    jq('/img/uloha', null, function (d) {
      if (!d) return;
      $('ipk').textContent = d.krok || ''; $('ipc').style.width = (d.pct || 0) + '%';
      var u = $('ipl'); u.innerHTML = ''; (d.log || []).forEach(function (t) { u.appendChild(el('li', '', t)) }); u.scrollTop = u.scrollHeight;
      if (d.bezi) { tm = setTimeout(stav, 1000); return }
      var v = $('ipv'); if (d.chyba) chyba(v, d.chyba); else if (d.hotovo) { v.className = 'ok'; v.textContent = 'Hotovo.' }
    })
  }
  var hotovo = false;
  window.otevri_image = function () { if (!hotovo) { hotovo = true; info() } };
  var puv = window.spravaReset;
  window.spravaReset = function () { if (puv) puv(); hotovo = false; RO = null; $('iro').hidden = true };
})();
