// Nahrání image ze ZIPu (28. 11. 2026).
(function () {
  var IP = null, RO = null, tm = null;
  function el(tag, cls, text) { var e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e }
  function mb(b) { return Math.round(b / 1048576) + ' MB' }
  function chyba(elm, t) { elm.className = 'err'; elm.textContent = t }
  function zdroj() { var b = document.querySelector('input[name=iz]:checked').value === 'box'; $('izbox').hidden = !b; $('izpc').hidden = b }
  [].forEach.call(document.querySelectorAll('input[name=iz]'), function (r) { r.onchange = zdroj });
  function info() { jq('/img/info', null, vypln) }
  function vypln(d) {
    {
      if (!d || d.chyba) { $('ipi').textContent = (d && d.chyba) || 'Program neodpovídá.'; return }
      IP = d.prijimac;
      $('ipi').textContent = 'Přijímač ' + (IP.model || '?') + (IP.multi ? ', multiboot se ' + IP.sloty.length + ' sloty' : ', bez multibootu') + '. Volno: ' + (IP.disky.map(function (x) { return x.cesta + ' ' + Math.round(x.volnoMB / 1024) + ' GB' }).join(', ') || 'žádný disk ani USB') + '.';
      var s = $('izs'); s.innerHTML = '';
      IP.zipy.forEach(function (z) { var o = el('option', '', z.jmeno + ' (' + mb(z.vel) + ')'); o.value = z.jmeno; s.appendChild(o) });
      if (!IP.zipy.length) { var o = el('option', '', 'V přijímači žádný ZIP není (hledám v /media/*/images)'); o.value = ''; s.appendChild(o) }
      if (d.uloha && d.uloha.bezi) { $('iro').hidden = false; $('ipr').hidden = false; stav() }
      sloty(); onSloty(); onDistribuce(); zaloha(); nast()
    }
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
      IP.sloty.forEach(function (x) { var o = el('option', '', 'Slot ' + x.cislo + ' – ' + (x.aktualni ? 'běžící: ' : '') + popisSlotu(x) + (x.image && !x.aktualni ? ' (přepíše se)' : '')); o.value = x.cislo; sl.appendChild(o) });
      // předvolit volný slot, jinak první neběžící
      var jiny = IP.sloty.filter(function (x) { return !x.aktualni && !x.image })[0] || IP.sloty.filter(function (x) { return !x.aktualni })[0]; if (jiny) sl.value = jiny.cislo; slot()
    }
  }
  function popisSlotu(x) { return x.image ? x.image + (x.sestaveni ? ' (' + x.sestaveni + ')' : '') : 'prázdný' }
  function vykresliSloty(u, zpr, sl) {
    u.innerHTML = '';
    sl.forEach(function (x) {
      var r = el('div', 'slr'); r.appendChild(el('b', '', 'Slot ' + x.cislo));
      var i = el('span', 'si', popisSlotu(x)); if (!x.image) i.className = 'si s'; r.appendChild(i);
      if (x.aktualni) r.appendChild(el('span', 'tag', 'běží'));
      else if (!x.image) r.appendChild(el('span', 'tag pr', 'volný'));
      if (!x.aktualni) { var n = el('button', x.image ? 'm' : 'm', 'Nahrát image…'); n.type = 'button'; n.onclick = function () { doSlotu(x.cislo) }; r.appendChild(n) }
      if (!x.aktualni && x.image) {
        var b = el('button', 'd', 'Spustit tento slot'); b.type = 'button';
        b.onclick = function () {
          if (!confirm('Restartovat přijímač do slotu ' + x.cislo + ' (' + popisSlotu(x) + ')? Spojení se přeruší.')) return;
          post('/img/slot', { Slot: x.cislo }, function (d) { zpr.className = (!d || d.chyba) ? 'err' : 'ok'; zpr.textContent = !d ? 'Program neodpovídá.' : (d.chyba || d.zprava) })
        };
        r.appendChild(b)
      }
      u.appendChild(r)
    })
  }
  function sloty() {
    $('isk').hidden = !(IP && IP.multi); if (!IP || !IP.multi) return;
    vykresliSloty($('isl2'), $('isz'), IP.sloty)
  }
  // přehled hned po připojení (obrazovka Přijímač): model, image, disky, sloty
  window.prehledPrijimace = function (d, ip) {
    $('pp').hidden = false; $('ppz').textContent = '';
    $('ppi').innerHTML = ''; $('pps').innerHTML = '';
    var radek = function (k, v) { var r = el('div', 'slr'); r.appendChild(el('b', '', k)); r.appendChild(el('span', 'si', v)); $('ppi').appendChild(r); return r };
    radek('Model', (d.model || '?') + ' · ' + ip);
    radek('Image', d.image || '?');
    var dr = radek('Disky', 'Načítám…'), mb = radek('Multiboot', 'Zjišťuji, co je ve slotech…');
    jq('/img/info', null, function (x) {
      if (!x || x.chyba) { mb.lastChild.textContent = (x && x.chyba) || 'Nepodařilo se zjistit.'; dr.lastChild.textContent = ''; return }
      IP = x.prijimac;
      dr.lastChild.textContent = IP.disky.length ? IP.disky.map(function (k) { return k.cesta + ' – volno ' + (k.volnoMB >= 1024 ? Math.round(k.volnoMB / 1024) + ' GB' : k.volnoMB + ' MB') }).join(', ') : 'žádný disk ani USB';
      if (!IP.multi) { mb.lastChild.textContent = 'ne – jeden systém (nový image přepíše běžící)'; return }
      mb.lastChild.textContent = IP.sloty.length + ' sloty:'; vykresliSloty($('pps'), $('ppz'), IP.sloty);
      hotovo = true; vypln(x)
    })
  };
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
    var nn = $('inn').checked, v = { Slot: IP && IP.multi ? +$('iss').value : 0, Restart: $('irs').checked && !$('irs').disabled, Nanecisto: nn, CiziModel: $('irp').checked, Obnovit: $('izob').checked, ObnovitPluginy: $('izobp').checked };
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
      if (d.hotovo) info()
    })
  }
  // ── image z internetu ──
  var ON = null, onDist = false;
  function velMB(b) { return b ? Math.round(b / 1048576) + ' MB' : '' }
  function datumOn(t) { if (!t) return ''; var d = new Date(t * 1000); return d.getDate() + '. ' + (d.getMonth() + 1) + '. ' + d.getFullYear() }
  function onSloty() {
    var s = $('ios'); s.innerHTML = '';
    $('ioss').hidden = !(IP && IP.multi);
    if (!IP || !IP.multi) { $('iorsl').hidden = true; return }
    IP.sloty.forEach(function (x) { var o = el('option', '', 'Slot ' + x.cislo + ' – ' + (x.aktualni ? 'běžící: ' : '') + popisSlotu(x) + (x.image && !x.aktualni ? ' (přepíše se)' : '')); o.value = x.cislo; s.appendChild(o) });
    var v = IP.sloty.filter(function (x) { return !x.aktualni && !x.image })[0] || IP.sloty.filter(function (x) { return !x.aktualni })[0]; if (v) s.value = v.cislo; onSlot()
  }
  function onSlot() { var x = IP && IP.sloty.filter(function (s) { return s.cislo === +$('ios').value })[0]; $('iors').disabled = !x || x.aktualni; $('iorsl').hidden = !IP || !IP.multi }
  $('ios').onchange = onSlot;
  function onDistribuce() {
    if (onDist) return; onDist = true;
    jq('/img/online/distribuce', null, function (d) {
      var s = $('iod'); s.innerHTML = '';
      if (!d || d.chyba) { onDist = false; var o = el('option', '', (d && d.chyba) || 'Program neodpovídá.'); o.value = ''; s.appendChild(o); return }
      d.distribuce.forEach(function (n) { var o = el('option', '', n); o.value = n; s.appendChild(o) }); onSeznam()
    })
  }
  function onSeznam() {
    var v = $('iov'), f = $('iof'); v.innerHTML = '<option>Načítám…</option>'; f.innerHTML = ''; $('iom').textContent = '';
    fetch('/img/online/seznam?t=' + T + '&dist=' + encodeURIComponent($('iod').value)).then(function (r) { return r.json() }).then(function (d) {
      v.innerHTML = ''; if (!d || d.chyba) { v.appendChild(el('option', '', (d && d.chyba) || 'Seznam se nenačetl.')); return }
      ON = d.verze; if (!ON.length) { v.appendChild(el('option', '', 'Pro tento přijímač tu žádný image není.')); return }
      ON.forEach(function (x, i) { var o = el('option', '', x.verze + ' (' + x.soubory.length + ')'); o.value = i; v.appendChild(o) }); onVerze()
    }).catch(function () { v.innerHTML = '<option>Program neodpovídá.</option>' })
  }
  function onVerze() {
    var f = $('iof'); f.innerHTML = ''; var x = ON && ON[+$('iov').value]; if (!x) return;
    x.soubory.forEach(function (s, i) { var o = el('option', '', s.nazev + (s.datum ? ' · ' + datumOn(s.datum) : '') + (s.vel ? ' · ' + velMB(s.vel) : '') + (i === 0 ? ' · nejnovější' : '')); o.value = i; f.appendChild(o) }); onMisto()
  }
  function vybrany() { var x = ON && ON[+$('iov').value]; return x && x.soubory[+$('iof').value] }
  function onMisto() {
    var s = vybrany(), m = $('iom'); if (!s) return; m.className = 's'; m.textContent = 'Kontroluji místo v přijímači…';
    fetch('/img/online/misto?t=' + T + '&vel=' + (s.vel || 0)).then(function (r) { return r.json() }).catch(function () { return null }).then(function (d) {
      if (!d || d.chyba) { m.className = 'err'; m.textContent = (d && d.chyba) || 'Program neodpovídá.'; return }
      if (d.disk) { m.className = 'ok'; m.textContent = 'Místo je: image se rozbalí na ' + d.disk + ' (potřeba asi ' + d.potrebaMB + ' MB).'; $('ionb').disabled = false }
      else { m.className = 'err'; m.textContent = 'V přijímači není místo (potřeba asi ' + d.potrebaMB + ' MB' + (d.disky.length ? ', volno jen ' + d.disky.map(function (k) { return k.cesta + ' ' + k.volnoMB + ' MB' }).join(', ') : ', žádný disk ani USB') + '). Vlož do přijímače USB flashku s aspoň ' + d.potrebaMB + ' MB volného místa a klikni na Zkontrolovat místo znovu.'; $('ionb').disabled = true }
    })
  }
  $('iod').onchange = onSeznam; $('iov').onchange = onVerze; $('iof').onchange = onMisto; $('iomz').onclick = onMisto;
  $('ionb').onclick = function () {
    var s = vybrany(), z = $('ionz'); if (!s) return chyba(z, 'Vyber image.');
    var nn = $('ionn').checked, multi = IP && IP.multi, slot = multi ? +$('ios').value : 0;
    var x = multi && IP.sloty.filter(function (q) { return q.cislo === slot })[0];
    var kam = multi ? 'slotu ' + slot + (x && x.image ? ' (teď ' + popisSlotu(x) + ' – přepíše se)' : '') + (x && x.aktualni ? ' – BĚŽÍCÍ SYSTÉM' : '') : 'přijímače (přepíše běžící systém)';
    if (!nn && !confirm('Stáhnout ' + s.nazev + ' a nahrát ho do ' + kam + '?')) return;
    z.textContent = ''; $('ipr').hidden = false; $('ipv').textContent = '';
    post('/img/online/flash', { Odkaz: s.odkaz, Slot: slot, Restart: $('iors').checked && !$('iors').disabled, Nanecisto: nn, Obnovit: $('ioob').checked, ObnovitPluginy: $('ioobp').checked }, function (d) { if (!d || d.chyba) { $('ipr').hidden = true; return chyba(z, (d && d.chyba) || 'Program neodpovídá.') } stav(); $('ipr').scrollIntoView({ behavior: 'smooth' }) })
  };
  function doSlotu(n) {
    ukazView('image');
    setTimeout(function () { if (IP && IP.multi) { $('ios').value = n; onSlot() } $('ion').scrollIntoView({ behavior: 'smooth' }) }, 50)
  }
  // ── záloha image ──
  function zaloha() {
    var s = $('izsl'); s.innerHTML = '';
    $('izss').hidden = !(IP && IP.multi);
    if (IP && IP.multi) IP.sloty.filter(function (x) { return x.image }).forEach(function (x) { var o = el('option', '', 'Slot ' + x.cislo + ' – ' + popisSlotu(x) + (x.aktualni ? ' (běží)' : '')); o.value = x.cislo; if (x.aktualni) o.selected = true; s.appendChild(o) });
    var l = $('izl'); l.innerHTML = ''; l.className = '';
    if (!IP || !IP.zipy.length) { l.className = 's'; l.textContent = 'Na disku přijímače (/media/*/images) žádný ZIP není.'; return }
    IP.zipy.slice().sort(function (a, b) { return a.jmeno < b.jmeno ? 1 : -1 }).forEach(function (z) {
      var r = el('div', 'slr'); var jm = z.jmeno.split('/').pop();
      r.appendChild(el('span', 'si', jm)); r.appendChild(el('span', 's', Math.round(z.vel / 1048576) + ' MB'));
      var a = el('a', 'm', 'Stáhnout'); a.href = '/img/zip/stahnout?t=' + T + '&cesta=' + encodeURIComponent(z.jmeno); a.setAttribute('download', jm);
      a.style.cssText = 'text-decoration:none;border:1px solid #c3cfde;border-radius:6px;padding:4px 10px;font-size:.85rem;color:#1d3554;background:#fff'; r.appendChild(a);
      var d = el('button', 'm mx', 'Smazat'); d.type = 'button';
      d.onclick = function () { if (!confirm('Smazat ' + jm + ' z přijímače?')) return; post('/img/zip/smazat', { Cesta: z.jmeno }, function (x) { if (!x || x.chyba) return chyba($('izz'), (x && x.chyba) || 'Program neodpovídá.'); $('izz').className = 'ok'; $('izz').textContent = 'Smazáno.'; info() }) };
      r.appendChild(d); l.appendChild(r)
    })
  }
  $('izb').onclick = function () {
    var slot = IP && IP.multi ? +$('izsl').value : 0;
    $('izz').textContent = ''; $('ipr').hidden = false; $('ipv').textContent = '';
    post('/img/zaloha', { Slot: slot }, function (d) { if (!d || d.chyba) { $('ipr').hidden = true; return chyba($('izz'), (d && d.chyba) || 'Program neodpovídá.') } stav(); $('ipr').scrollIntoView({ behavior: 'smooth' }) })
  };
  // ── záloha nastavení a pluginů ──
  function nast() {
    jq('/img/nast/seznam', null, function (d) {
      var l = $('inl'); l.innerHTML = ''; l.className = '';
      if (!d || d.chyba) { l.className = 'err'; l.textContent = (d && d.chyba) || 'Program neodpovídá.'; return }
      var ma = d.zalohy.some(function (z) { return z.hlavni });
      ['io', 'iz'].forEach(function (p) { $(p + 'ob').disabled = !ma; if (!ma) $(p + 'ob').checked = false; $(p + 'ob').parentNode.title = ma ? '' : 'Nejdřív vytvoř zálohu nastavení' });
      if (!d.zalohy.length) { l.className = 's'; l.textContent = 'V přijímači zatím žádná záloha nastavení není.'; return }
      d.zalohy.forEach(function (z) {
        var r = el('div', 'slr'), cs = z.cesta.split('/'), jm = cs[2] + ' · ' + cs[4];
        var t = el('span', 'si', jm); t.title = z.cesta; r.appendChild(t);
        var dv = el('span', 's', datumOn(z.cas) + ' · ' + (z.vel >= 1048576 ? Math.round(z.vel / 1048576) + ' MB' : Math.max(1, Math.round(z.vel / 1024)) + ' kB')); dv.style.whiteSpace = 'nowrap'; r.appendChild(dv);
        if (z.hlavni) r.appendChild(el('span', 'tag', 'aktuální'));
        var a = el('a', 'm', 'Stáhnout'); a.href = '/img/zip/stahnout?t=' + T + '&cesta=' + encodeURIComponent(z.cesta); a.setAttribute('download', z.cesta.split('/').pop());
        a.style.cssText = 'text-decoration:none;border:1px solid #c3cfde;border-radius:6px;padding:4px 10px;font-size:.85rem;color:#1d3554;background:#fff'; r.appendChild(a);
        var o = el('button', 'm', 'Obnovit'); o.type = 'button';
        o.onclick = function () {
          var pl = $('inpl').checked;
          if (!confirm('Obnovit nastavení' + (pl ? ' a pluginy' : '') + ' ze zálohy ' + jm + '? GUI se zastaví, nastavení se přepíše a přijímač se restartuje.')) return;
          $('ipr').hidden = false; $('ipv').textContent = '';
          post('/img/nast/obnovit', { Cesta: z.cesta, Pluginy: pl }, function (x) { if (!x || x.chyba) { $('ipr').hidden = true; return chyba($('inz'), (x && x.chyba) || 'Program neodpovídá.') } stav(); $('ipr').scrollIntoView({ behavior: 'smooth' }) })
        };
        r.appendChild(o);
        var m = el('button', 'm mx', 'Smazat'); m.type = 'button';
        m.onclick = function () { if (!confirm('Smazat zálohu ' + jm + '?')) return; post('/img/nast/smazat', { Cesta: z.cesta }, function (x) { if (!x || x.chyba) return chyba($('inz'), (x && x.chyba) || 'Program neodpovídá.'); $('inz').className = 'ok'; $('inz').textContent = 'Smazáno.'; nast() }) };
        r.appendChild(m); l.appendChild(r)
      })
    })
  }
  $('inb').onclick = function () {
    $('inz').textContent = ''; $('ipr').hidden = false; $('ipv').textContent = '';
    post('/img/nast/zaloha', {}, function (d) { if (!d || d.chyba) { $('ipr').hidden = true; return chyba($('inz'), (d && d.chyba) || 'Program neodpovídá.') } stav() })
  };
  $('infn').onclick = function () {
    var f = $('inf').files[0], z = $('inz'); if (!f) return chyba(z, 'Vyber soubor enigma2settingsbackup.tar.gz.');
    var fd = new FormData(); fd.append('soubor', f); z.className = 's'; z.textContent = 'Nahrávám ' + f.name + '…';
    fetch('/img/nast/nahrat?t=' + T, { method: 'POST', body: fd }).then(function (r) { return r.json() }).then(function (d) { if (!d || d.chyba) return chyba(z, (d && d.chyba) || 'Program neodpovídá.'); z.className = 'ok'; z.textContent = d.zprava; nast() }).catch(function () { chyba(z, 'Program neodpovídá.') })
  };
  ['io', 'iz'].forEach(function (p) { $(p + 'ob').onchange = function () { $(p + 'obpl').hidden = !$(p + 'ob').checked }; $(p + 'obpl').hidden = true });
  var hotovo = false;
  window.otevri_image = function () { if (!hotovo) { hotovo = true; info() } };
  var puv = window.spravaReset;
  window.spravaReset = function () { if (puv) puv(); hotovo = false; RO = null; $('iro').hidden = true; onDist = false; ON = null };
})();
