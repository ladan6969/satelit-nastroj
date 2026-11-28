// Soubory (PC ↔ přijímač), pluginy a softcamy, nastavení emulátorů (28. 11. 2026).
(function () {
  function get(u, par, cb) {
    var q = '?t=' + T; for (var k in par) q += '&' + k + '=' + encodeURIComponent(par[k]);
    fetch(u + q).then(function (r) { return r.json() }).then(cb).catch(function () { cb(null) })
  }
  function hlaska(el, d, ok) { el.className = (!d || d.chyba) ? 'err' : 'ok'; el.textContent = !d ? 'Program neodpovídá.' : (d.chyba || ok || d.zprava || 'Hotovo.') }
  function vel(b) { return b >= 1073741824 ? (b / 1073741824).toFixed(1) + ' GB' : b >= 1048576 ? (b / 1048576).toFixed(1) + ' MB' : b >= 1024 ? Math.round(b / 1024) + ' kB' : b + ' B' }
  function datum(t) { if (!t) return ''; var d = new Date(t * 1000); return d.getDate() + '. ' + (d.getMonth() + 1) + '. ' + d.getFullYear() + ' ' + ('0' + d.getHours()).slice(-2) + ':' + ('0' + d.getMinutes()).slice(-2) }
  function el(tag, cls, text) { var e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e }

  // ── textový editor v okně ─────────────────────────────────────────────
  var TX = null;
  function upravText(strana, cesta) {
    get('/fs/cti', { strana: strana, cesta: cesta }, function (d) {
      if (!d || d.chyba) { hlaska($('fsz'), d); return }
      TX = { strana: strana, cesta: cesta }; $('txn').textContent = (strana === 'box' ? 'Přijímač: ' : 'Počítač: ') + cesta;
      $('txt').value = d.text; $('txs').textContent = ''; $('tx').hidden = false; $('txt').focus()
    })
  }
  $('txz').onclick = function () { $('tx').hidden = true };
  $('txu').onclick = function () {
    var s = $('txs'); s.className = 's'; s.textContent = 'Ukládám…';
    post('/fs/ulozit', { Strana: TX.strana, Cesta: TX.cesta, Obsah: $('txt').value }, function (d) { hlaska(s, d, 'Uloženo.'); if (d && !d.chyba) FS[TX.strana === 'box' ? 'R' : 'L'].nacti() })
  };

  // ── správce souborů ──────────────────────────────────────────────────
  var FS = {};
  function panel(id, strana, druhy) {
    var root = $(id), P = { strana: strana, cesta: '', data: null };
    var vstup = root.querySelector('.fsc'), seznam = root.querySelector('.fsl');
    P.vybrane = function () { return [].map.call(seznam.querySelectorAll('input:checked'), function (c) { return c.value }) };
    P.cela = function (jm) { var c = P.data.cesta, sep = strana === 'pc' && c.indexOf('\\') >= 0 ? '\\' : '/'; return c === '' ? jm : (c.slice(-1) === sep ? c + jm : c + sep + jm) };
    P.nacti = function (c) {
      if (c != null) P.cesta = c;
      seznam.innerHTML = '<li class="s">Načítám…</li>';
      get('/fs/seznam', { strana: strana, cesta: P.cesta }, function (d) {
        seznam.innerHTML = '';
        if (!d || d.chyba) { seznam.appendChild(el('li', 'x', (d && d.chyba) || 'Program neodpovídá.')); return }
        P.data = d; P.cesta = d.cesta; vstup.value = d.cesta || '(disky)';
        var ns = d.polozky.filter(function (x) { return x.dir }).length; root.querySelector('.fsn').textContent = ns + ' složek, ' + (d.polozky.length - ns) + ' souborů';
        if (!d.polozky.length) seznam.appendChild(el('li', 's', 'Složka je prázdná.'));
        var max = 3000;
        d.polozky.slice(0, max).forEach(function (x) {
          var li = el('li'), ch = el('input'); ch.type = 'checkbox'; ch.value = P.cela(x.jm); ch.onclick = function (e) { e.stopPropagation() };
          li.appendChild(ch); li.appendChild(el('span', '', x.dir ? '📁' : '📄'));
          var n = el('span', 'n', x.jm + (x.odkaz ? ' →' : '')); li.appendChild(n);
          li.appendChild(el('span', 'v2', x.dir ? '' : vel(x.vel))); li.appendChild(el('span', 'v2', datum(x.cas)));
          li.onclick = function () { ch.checked = !ch.checked };
          li.ondblclick = function () { if (x.dir) P.nacti(P.cela(x.jm)); else upravText(strana, P.cela(x.jm)) };
          seznam.appendChild(li)
        });
        if (d.polozky.length > max) seznam.appendChild(el('li', 's', 'Zobrazeno prvních ' + max + ' z ' + d.polozky.length + ' položek.'))
      })
    };
    vstup.onkeydown = function (e) { if (e.key === 'Enter') P.nacti(vstup.value.trim()) };
    root.querySelector('[data-a=nahoru]').onclick = function () { if (P.data && P.data.nadrazena !== '') P.nacti(P.data.nadrazena) };
    root.querySelector('[data-a=obnov]').onclick = function () { P.nacti() };
    root.querySelector('[data-a=upravit]').onclick = function () { var v = P.vybrane(); if (v.length !== 1) return hlaska($('fsz'), { chyba: 'Vyber jeden textový soubor.' }); upravText(strana, v[0]) };
    root.querySelector('[data-a=prejm]').onclick = function () {
      var v = P.vybrane(); if (v.length !== 1) return hlaska($('fsz'), { chyba: 'Vyber jednu položku.' });
      var stare = v[0].split(/[\\/]/).pop(), j = prompt('Nové jméno pro ' + stare, stare); if (!j || j === stare) return;
      post('/fs/prejmenovat', { Strana: strana, Cesta: v[0], Jmeno: j }, function (d) { hlaska($('fsz'), d, 'Přejmenováno.'); P.nacti() })
    };
    root.querySelector('[data-a=slozka]').onclick = function () {
      var j = prompt('Název nové složky'); if (!j) return;
      post('/fs/slozka', { Strana: strana, Kde: P.cesta, Jmeno: j }, function (d) { hlaska($('fsz'), d, 'Složka vytvořena.'); P.nacti() })
    };
    root.querySelector('[data-a=smaz]').onclick = function () {
      var v = P.vybrane(); if (!v.length) return hlaska($('fsz'), { chyba: 'Nic není vybrané.' });
      if (!confirm('Opravdu smazat ' + (v.length === 1 ? v[0] : v.length + ' položek') + (strana === 'box' ? ' v přijímači' : ' v počítači') + '? Složky se smažou i s obsahem.')) return;
      post('/fs/smazat', { Strana: strana, Cesty: v }, function (d) { hlaska($('fsz'), d, 'Smazáno.'); P.nacti() })
    };
    return P
  }
  var fsTm = null;
  function kopiruj(Z, Na, prepsat) {
    var v = Z.vybrane(); if (!v.length) return hlaska($('fsz'), { chyba: 'Zaškrtni, co zkopírovat.' });
    if (!Na.data || Na.cesta === '') return hlaska($('fsz'), { chyba: 'Na druhé straně otevři cílovou složku.' });
    $('fsz').textContent = '';
    post('/fs/kopiruj', { Z: Z.strana, Na: Na.strana, Cesty: v, Cil: Na.cesta, Prepsat: prepsat }, function (d) {
      if (d && d.prepsat) { if (confirm(d.chyba)) kopiruj(Z, Na, true); return }
      if (!d || d.chyba) return hlaska($('fsz'), d);
      $('fspr').hidden = false; fsStav(Na)
    })
  }
  function fsStav(Na) {
    clearTimeout(fsTm);
    get('/fs/stav', {}, function (d) {
      if (!d) return;
      var pct = d.celkem ? Math.round(100 * d.hotovo / d.celkem) : 0;
      $('fspc').style.width = pct + '%';
      $('fspk').textContent = d.bezi ? ('Kopíruji ' + (d.pocet + 1) + '/' + d.pocetCelkem + ': ' + d.soubor + ' · ' + vel(d.hotovo) + ' z ' + vel(d.celkem) + (d.rychlost ? ' · ' + vel(d.rychlost) + '/s' : '')) : '';
      if (d.bezi) { fsTm = setTimeout(function () { fsStav(Na) }, 600); return }
      $('fspr').hidden = true; hlaska($('fsz'), d.chyba ? d : { zprava: d.zprava }); Na.nacti()
    })
  }
  $('fspz').onclick = function () { post('/fs/zrusit', {}, function () { }) };
  FS.L = panel('fsL', 'pc', function () { return FS.R }); FS.R = panel('fsR', 'box', function () { return FS.L });
  $('fsKopR').onclick = function () { kopiruj(FS.L, FS.R, false) };
  $('fsKopL').onclick = function () { kopiruj(FS.R, FS.L, false) };
  var fsHotovo = false;
  window.otevri_soubory = function () { if (fsHotovo) return; fsHotovo = true; FS.L.nacti(''); FS.R.nacti('/') };

  // ── pluginy a softcamy ───────────────────────────────────────────────
  var bTm = null, bQ = null;
  function bStav() {
    get('/bal/stav', {}, function (d) {
      if (!d || d.chyba) { $('bsi').textContent = (d && d.chyba) || 'Program neodpovídá.'; return }
      $('bsi').textContent = 'Image ' + (d.distro || '?') + ' ' + (d.verze || '') + ', procesor ' + d.arch + '. Aktivní softcam: ' + (d.aktivni || 'žádný') + '.';
      var s = $('bsc'); s.innerHTML = ''; (d.softcamy || []).forEach(function (c) { var o = el('option', '', c + (c === d.aktivni ? ' (aktivní)' : '')); o.value = c; if (c === d.aktivni) o.selected = true; s.appendChild(o) });
      $('bsf').textContent = d.feed ? 'Přeinstalovat softcam feed' : 'Nainstalovat softcam feed';
      $('bsfs').textContent = d.feed ? 'Softcam feed je v přijímači.' : 'Softcam feed chybí – bez něj ve feedu softcamy nejsou.';
      var u = $('bnl'); u.innerHTML = '';
      if ((d.nahrane || []).length) {
        u.appendChild(el('b', '', 'Nahrané programy'));
        d.nahrane.forEach(function (x) {
          var r = el('div', 'bar2'); r.style.marginTop = '6px'; r.appendChild(el('span', '', '/usr/bin/' + x.jmeno + (x.zaloha ? ' (původní je v záloze)' : '')));
          var b = el('button', 'd', x.zaloha ? 'Smazat a vrátit původní' : 'Smazat'); b.type = 'button';
          b.onclick = function () { if (!confirm('Smazat /usr/bin/' + x.jmeno + '?')) return; post('/bal/smazat', { Jmeno: x.jmeno }, function (d) { hlaska($('bfz'), d); bStav() }) };
          r.appendChild(b); u.appendChild(r)
        })
      }
      if (d.uloha && d.uloha.bezi) { $('bpr').hidden = false; bUloha() }
    })
  }
  function bHledej() {
    clearTimeout(bQ);
    bQ = setTimeout(function () {
      var l = $('bl'); l.innerHTML = '<li class="s">Načítám seznam balíků…</li>';
      get('/bal/hledat', { q: $('bq').value, druh: $('bd').value }, function (d) {
        l.innerHTML = '';
        if (!d || d.chyba) { l.appendChild(el('li', 'x', (d && d.chyba) || 'Program neodpovídá.')); return }
        $('bn').textContent = d.celkem > d.baliky.length ? 'Zobrazeno ' + d.baliky.length + ' z ' + d.celkem + ', upřesni hledání.' : d.celkem + ' balíků';
        if (!d.baliky.length) l.appendChild(el('li', 's', 'Nic nenalezeno.'));
        d.baliky.forEach(function (b) {
          var li = el('li'), ch = el('input'); ch.type = 'checkbox'; ch.value = b.nazev; ch.onclick = function (e) { e.stopPropagation() };
          li.appendChild(ch); var n = el('span', 'n'); n.appendChild(el('b', '', b.nazev.replace(/^enigma2-plugin-/, ''))); if (b.popis) n.appendChild(el('span', 'o', b.popis)); li.appendChild(n);
          li.appendChild(el('span', b.nainstalovan ? 'ok' : 'v2', b.nainstalovan ? ('nainstalováno ' + b.nainstalovan + (b.verze && b.verze !== b.nainstalovan ? ' → ' + b.verze : '')) : b.verze));
          li.title = b.nazev; li.onclick = function () { ch.checked = !ch.checked }; l.appendChild(li)
        })
      })
    }, 300)
  }
  function bAkce(co, par) {
    par = par || {}; par.Co = co;
    $('bpv').textContent = '';
    post('/bal/akce', par, function (d) { if (!d || d.chyba) { $('bpr').hidden = false; return hlaska($('bpv'), d) } $('bpr').hidden = false; bUloha() })
  }
  function bUloha() {
    clearTimeout(bTm);
    get('/bal/uloha', {}, function (d) {
      if (!d) return;
      $('bpk').textContent = d.krok || ''; $('bpc').style.width = (d.pct || 0) + '%';
      var u = $('bpl'); u.innerHTML = ''; (d.log || []).forEach(function (t) { u.appendChild(el('li', '', t)) }); u.scrollTop = u.scrollHeight;
      if (d.bezi) { bTm = setTimeout(bUloha, 800); return }
      if (d.chyba) hlaska($('bpv'), d); else if (d.hotovo) hlaska($('bpv'), { zprava: 'Hotovo.' });
      bStav(); bHledej()
    })
  }
  function vybraneBal() { return [].map.call($('bl').querySelectorAll('input:checked'), function (c) { return c.value }) }
  $('bq').oninput = bHledej; $('bd').onchange = bHledej;
  $('bu').onclick = function () { bAkce('update') };
  $('bg').onclick = function () { if (confirm('Restartovat GUI přijímače? Sledování se asi na minutu přeruší.')) bAkce('gui') };
  $('bi').onclick = function () { var v = vybraneBal(); if (!v.length) return hlaska($('bpv'), { chyba: 'Zaškrtni balíky.' }); $('bpr').hidden = false; bAkce('instalovat', { Baliky: v }) };
  $('bo').onclick = function () { var v = vybraneBal(); if (!v.length) return hlaska($('bpv'), { chyba: 'Zaškrtni balíky.' }); if (confirm('Odinstalovat ' + v.join(', ') + '?')) { $('bpr').hidden = false; bAkce('odinstalovat', { Baliky: v }) } };
  $('bsf').onclick = function () { if (confirm('Nainstalovat softcam feed? Přidá do přijímače zdroj balíků se softcamy (oe-alliance secret feed, github.com/SusanOV/softcamfeed).')) { $('bpr').hidden = false; bAkce('feed') } };
  $('bsa').onclick = function () { var c = $('bsc').value; if (c) { $('bpr').hidden = false; bAkce('aktivovat', { Cam: c }) } };
  $('bsr').onclick = function () { $('bpr').hidden = false; bAkce('restart') };
  $('bfn').onclick = function () {
    var f = $('bf').files[0], z = $('bfz'); if (!f) return hlaska(z, { chyba: 'Vyber soubor.' });
    var fd = new FormData(); fd.append('soubor', f); z.className = 's'; z.textContent = 'Nahrávám ' + f.name + '…'; var b = this; b.disabled = true;
    fetch('/bal/nahrat?t=' + T, { method: 'POST', body: fd }).then(function (r) { return r.json() }).then(function (d) { b.disabled = false; hlaska(z, d); bStav() }).catch(function () { b.disabled = false; hlaska(z, null) })
  };
  // ── Archiv CZSK ──
  var aTm = null, AC = [['aca', 'enigma2-plugin-extensions-archivczsk'], ['acsv', 'enigma2-plugin-systemplugins-serviceapp'], ['acsu', 'enigma2-plugin-extensions-subssupport'], ['acex', 'exteplayer3'], ['accu', 'curl']];
  function aStav() {
    get('/bal/archiv', {}, function (d) {
      if (!d || d.chyba) { $('acs').textContent = (d && d.chyba) || 'Program neodpovídá.'; return }
      var n = d.nainstalovano || {}, a = n['enigma2-plugin-extensions-archivczsk'];
      $('acs').textContent = (a ? 'Archiv CZSK ' + a + ' je nainstalovaný' : 'Archiv CZSK v přijímači není') + (d.posledni ? ', poslední verze ' + d.posledni + '.' : '.') + (d.dreamos ? ' DreamOS (dpkg).' : '');
      AC.forEach(function (x) { var v = n[x[1]]; $(x[0] + '2').textContent = v ? '(nainstalováno ' + v + ')' : '(není)' });
      $('aca').checked = !a || (d.posledni && a.indexOf(d.posledni) !== 0);
      $('acsv').checked = !n['enigma2-plugin-systemplugins-serviceapp'] || !n['exteplayer3'];
      $('acsu').checked = !n['enigma2-plugin-extensions-subssupport'];
      $('acex').checked = false; $('accu').checked = false
    })
  }
  function aUloha() {
    clearTimeout(aTm);
    get('/bal/uloha', {}, function (d) {
      if (!d) return;
      $('apk').textContent = d.krok || ''; $('apc').style.width = (d.pct || 0) + '%';
      var u = $('apl'); u.innerHTML = ''; (d.log || []).forEach(function (t) { u.appendChild(el('li', '', t)) }); u.scrollTop = u.scrollHeight;
      if (d.bezi) { aTm = setTimeout(aUloha, 800); return }
      if (d.chyba) hlaska($('apv'), d); else if (d.hotovo) hlaska($('apv'), { zprava: 'Hotovo.' });
      aStav(); bStav()
    })
  }
  $('acb').onclick = function () {
    var v = { Archiv: $('aca').checked, ServiceApp: $('acsv').checked, SubsSupport: $('acsu').checked, ExtePlayer: $('acex').checked, Curl: $('accu').checked, Restart: $('acr').checked };
    $('apr').hidden = false; $('apv').textContent = '';
    post('/bal/archiv', v, function (d) { if (!d || d.chyba) return hlaska($('apv'), d); aUloha() })
  };
  var feedOveren = false;
  window.otevri_baliky = function () {
    bStav(); bHledej(); aStav();
    if (feedOveren) return; feedOveren = true;
    // seznam balíků starší než den (nebo žádný) se při prvním otevření po připojení sám obnoví
    get('/bal/stav', {}, function (d) {
      if (!d || d.chyba || (d.uloha && d.uloha.bezi)) return;
      if (d.stariFeedu >= 0 && d.stariFeedu <= 86400) return;
      $('bpr').hidden = false;
      $('bpv').className = 's'; $('bpv').textContent = d.stariFeedu < 0 ? 'Přijímač nemá seznam balíků, načítám ho…' : 'Seznam balíků je starý ' + Math.round(d.stariFeedu / 86400) + ' dní, načítám aktuální…';
      bAkce('update')
    })
  };

  // ── nastavení emulátorů ──────────────────────────────────────────────
  var EMU = [], EC = null;
  function eNacti() {
    get('/emu/seznam', {}, function (d) {
      var s = $('eds2'); s.innerHTML = '';
      if (!d || d.chyba) { $('esb').textContent = (d && d.chyba) || 'Program neodpovídá.'; return }
      EMU = d; if (!d.length) { $('esb').textContent = 'Konfigurace OSCamu ani NCamu se v přijímači nenašla.'; return }
      d.forEach(function (x, i) { var o = el('option', '', x.cesta + (x.bezi ? ' (běží)' : '')); o.value = i; s.appendChild(o) });
      eSoubory()
    })
  }
  function eSoubory() {
    var x = EMU[+$('eds2').value], b = $('esb'); b.innerHTML = ''; if (!x) return;
    x.soubory.forEach(function (f) { var k = el('button', 'd', f); k.type = 'button'; k.style.padding = '5px 10px'; k.onclick = function () { eOtevri(x.cesta + '/' + f) }; b.appendChild(k) });
    $('elog').disabled = !x.log; $('elog').title = x.log ? x.log : 'Log je v oscam.conf vypnutý (logfile = 0)'
  }
  function eOtevri(c) {
    $('elogt').hidden = true;
    get('/emu/cti', { cesta: c }, function (d) {
      if (!d || d.chyba) { $('eedw').hidden = false; $('eedn').textContent = c; return hlaska($('eedz'), d) }
      EC = c; $('eedn').textContent = c; $('eedt').value = d.text; $('eedz').textContent = ''; $('eedw').hidden = false
    })
  }
  $('eds2').onchange = eSoubory; $('eobn').onclick = eNacti;
  $('eedu').onclick = function () { $('eedz').className = 's'; $('eedz').textContent = 'Ukládám…'; post('/emu/ulozit', { Cesta: EC, Obsah: $('eedt').value }, function (d) { hlaska($('eedz'), d) }) };
  $('eedv').onclick = function () { if (!confirm('Vrátit ' + EC + ' do stavu před první změnou z tohoto programu?')) return; post('/emu/vratit', { Cesta: EC }, function (d) { hlaska($('eedz'), d); if (d && !d.chyba) eOtevri(EC) }) };
  $('erst').onclick = function () { var z = $('eedz'); $('eedw').hidden = false; z.className = 's'; z.textContent = 'Restartuji softcam…'; post('/bal/akce', { Co: 'restart' }, function (d) { if (!d || d.chyba) return hlaska(z, d); setTimeout(function () { get('/bal/uloha', {}, function (u) { hlaska(z, u && u.chyba ? u : { zprava: 'Softcam je restartovaný.' }) }) }, 3500) }) };
  $('elog').onclick = function () { var x = EMU[+$('eds2').value]; if (!x || !x.log) return; get('/emu/log', { cesta: x.log }, function (d) { var p = $('elogt'); p.hidden = false; p.textContent = !d ? 'Program neodpovídá.' : (d.chyba || d.text || '(log je prázdný)'); p.scrollTop = p.scrollHeight }) };
  window.otevri_emu = function () { if (!EMU.length) eNacti() };
  window.spravaReset = function () { feedOveren = false; fsHotovo = false; EMU = []; $('eedw').hidden = true; $('elogt').hidden = true };
})();
