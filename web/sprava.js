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

  // ── náhled obrázku (NAHLED_OBR_V1) ───────────────────────────────────
  function jeObr(c) { return /\.(png|jpe?g|gif|bmp|webp|ico)$/i.test(c) }
  var OB = null;
  function nahled(strana, cesty, i) { OB = { strana: strana, cesty: cesty, i: Math.max(0, i) }; ukazOb() }
  function ukazOb() {
    var c = OB.cesty[OB.i], s = $('obs'), im = $('obi');
    $('obn').textContent = (OB.strana === 'box' ? 'Přijímač: ' : 'Počítač: ') + c;
    s.className = 's'; s.textContent = 'Načítám…';
    im.onload = function () { s.className = 's'; s.textContent = im.naturalWidth + ' × ' + im.naturalHeight + ' px' + (OB.cesty.length > 1 ? ' · ' + (OB.i + 1) + ' z ' + OB.cesty.length : '') };
    im.onerror = function () {
      get('/fs/obrazek', { strana: OB.strana, cesta: c }, function (d) { s.className = 'err'; s.textContent = (d && d.chyba) || 'Obrázek nejde zobrazit (poškozený nebo nepodporovaný formát).' })
    };
    im.src = '/fs/obrazek?t=' + T + '&strana=' + encodeURIComponent(OB.strana) + '&cesta=' + encodeURIComponent(c);
    $('obp').disabled = $('obd').disabled = OB.cesty.length < 2; $('ob').hidden = false
  }
  function obPosun(k) { if (!OB || OB.cesty.length < 2) return; OB.i = (OB.i + k + OB.cesty.length) % OB.cesty.length; ukazOb() }
  $('obp').onclick = function () { obPosun(-1) }; $('obd').onclick = function () { obPosun(1) };
  $('obz').onclick = function () { $('ob').hidden = true; $('obi').removeAttribute('src') };
  $('obt').onclick = function () { var t = $('obr').classList.toggle('tm'); $('obt').textContent = t ? 'Světlé pozadí' : 'Tmavé pozadí' };
  document.addEventListener('keydown', function (e) {
    if ($('ob').hidden) return;
    if (e.key === 'ArrowLeft') { obPosun(-1); e.preventDefault() } else if (e.key === 'ArrowRight') { obPosun(1); e.preventDefault() } else if (e.key === 'Escape') $('obz').onclick()
  });
  function otevriSoubor(P, strana, cesta) {
    if (!jeObr(cesta)) return upravText(strana, cesta);
    var obr = P.data ? P.data.polozky.filter(function (x) { return !x.dir && jeObr(x.jm) }).map(function (x) { return P.cela(x.jm) }) : [];
    if (obr.indexOf(cesta) < 0) obr = [cesta];
    nahled(strana, obr, obr.indexOf(cesta))
  }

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
        P.kresli()
      })
    };
    // RAZENI_V1 (30. 11. 2026, uživatel: „soubory – není možno řadit podle sloupců“): klik na Název / Velikost / Změněno,
    // druhý klik obrátí pořadí; složky vždy nahoře (jako Total Commander); volba se pamatuje pro každý panel zvlášť
    var hl = root.querySelectorAll('.fshl span'), SL = { 1: 'jm', 2: 'vel', 3: 'cas' };
    try { P.raz = JSON.parse(localStorage.getItem('fsRaz-' + strana)) } catch (e) { }
    if (!P.raz || !P.raz.k) P.raz = { k: 'jm', s: 1 };
    var porJm = new Intl.Collator('cs', { numeric: true, sensitivity: 'base' });
    function znacky() { [].forEach.call(hl, function (h, i) { if (!SL[i]) return; h.dataset.t = h.dataset.t || h.textContent; h.textContent = h.dataset.t + (P.raz.k === SL[i] ? (P.raz.s > 0 ? ' ▲' : ' ▼') : '') }) }
    [].forEach.call(hl, function (h, i) {
      if (!SL[i]) return; h.style.cursor = 'pointer'; h.title = 'Seřadit (znovu klikni = obráceně)';
      h.onclick = function () {
        P.raz = P.raz.k === SL[i] ? { k: SL[i], s: -P.raz.s } : { k: SL[i], s: SL[i] === 'jm' ? 1 : -1 };   // velikost a datum nejdřív největší / nejnovější
        try { localStorage.setItem('fsRaz-' + strana, JSON.stringify(P.raz)) } catch (e) { }
        if (P.data) P.kresli(); else znacky()
      }
    });
    znacky();
    P.kresli = function () {
      var d = P.data, k = P.raz.k, sm = P.raz.s;
      znacky(); seznam.innerHTML = '';
      if (!d.polozky.length) seznam.appendChild(el('li', 's', 'Složka je prázdná.'));
      var pol = d.polozky.slice().sort(function (a, b) {
        if (!!a.dir !== !!b.dir) return a.dir ? -1 : 1;
        var r = k === 'jm' || (k === 'vel' && a.dir) ? 0 : (a[k] || 0) - (b[k] || 0);
        return (r || porJm.compare(a.jm, b.jm)) * (r || k === 'jm' ? sm : 1)
      });
        var max = 3000;
        pol.slice(0, max).forEach(function (x) {
          var li = el('li'), ch = el('input'); ch.type = 'checkbox'; ch.value = P.cela(x.jm); ch.onclick = function (e) { e.stopPropagation() };
          li.appendChild(ch); li.appendChild(el('span', '', x.dir ? '📁' : '📄'));
          var n = el('span', 'n', x.jm + (x.odkaz ? ' →' : '')); li.appendChild(n);
          li.appendChild(el('span', 'v2', x.dir ? '' : vel(x.vel))); li.appendChild(el('span', 'v2', datum(x.cas)));
          li.onclick = function () { ch.checked = !ch.checked };
          li.ondblclick = function () { if (x.dir) P.nacti(P.cela(x.jm)); else otevriSoubor(P, strana, P.cela(x.jm)) };
          seznam.appendChild(li)
        });
        if (d.polozky.length > max) seznam.appendChild(el('li', 's', 'Zobrazeno prvních ' + max + ' z ' + d.polozky.length + ' položek.'))
    };
    vstup.onkeydown = function (e) { if (e.key === 'Enter') P.nacti(vstup.value.trim()) };
    root.querySelector('[data-a=nahoru]').onclick = function () { if (P.data && P.data.nadrazena !== '') P.nacti(P.data.nadrazena) };
    root.querySelector('[data-a=obnov]').onclick = function () { P.nacti() };
    root.querySelector('[data-a=upravit]').onclick = function () { var v = P.vybrane(); if (v.length !== 1) return hlaska($('fsz'), { chyba: 'Vyber jeden soubor (text nebo obrázek).' }); otevriSoubor(P, strana, v[0]) };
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
  var fsTm = null, fsCeka = false;   // fsCeka: běží příprava (procházení složek) – PRIPRAVA_V1 29. 11. 2026, dřív bez průběhu
  function kopiruj(Z, Na, prepsat) {
    var v = Z.vybrane(); if (!v.length) return hlaska($('fsz'), { chyba: 'Zaškrtni, co zkopírovat.' });
    if (!Na.data || Na.cesta === '') return hlaska($('fsz'), { chyba: 'Na druhé straně otevři cílovou složku.' });
    $('fsz').textContent = '';
    fsCeka = true; $('fspc').style.width = '0%'; $('fspk').textContent = 'Zjišťuji, co se bude kopírovat…'; $('fspr').hidden = false;
    fsTm = setTimeout(function () { fsStav(Na) }, 400);
    post('/fs/kopiruj', { Z: Z.strana, Na: Na.strana, Cesty: v, Cil: Na.cesta, Prepsat: prepsat }, function (d) {
      fsCeka = false;
      if (!d || d.chyba || d.prepsat) { clearTimeout(fsTm); $('fspr').hidden = true }
      if (d && d.prepsat) { if (confirm(d.chyba)) kopiruj(Z, Na, true); return }
      if (!d || d.chyba) return hlaska($('fsz'), d);
      fsStav(Na)
    })
  }
  function fsStav(Na) {
    clearTimeout(fsTm);
    get('/fs/stav', {}, function (d) {
      if (!d) return;
      if (!d.bezi && (fsCeka || d.pripravuje)) {
        $('fspk').textContent = 'Procházím složky… nalezeno ' + d.nalezeno + ' souborů (' + vel(d.nalezenoVel) + ')';
        fsTm = setTimeout(function () { fsStav(Na) }, 500); return
      }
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
      if (!d || d.chyba) { $('bsi').textContent = (d && d.chyba) || 'Program neodpovídá.'; $('bsf').hidden = true; return }
      $('bsi').textContent = 'Image ' + (d.distro || '?') + ' ' + (d.verze || '') + ', procesor ' + d.arch + '. Aktivní softcam: ' + (d.aktivni || 'žádný') + '.';
      var s = $('bsc'); s.innerHTML = ''; (d.softcamy || []).forEach(function (c) { var o = el('option', '', c + (c === d.aktivni ? ' (aktivní)' : '')); o.value = c; if (c === d.aktivni) o.selected = true; s.appendChild(o) });
      $('bsf').textContent = d.feed ? 'Přeinstalovat softcam feed' : 'Nainstalovat softcam feed';
      $('bsfs').textContent = d.feed ? 'Softcam feed je v přijímači.' : 'Softcam feed chybí – bez něj ve feedu softcamy nejsou.';
      // OBRAZ_V1: softcam feed (oe-alliance) jen do image oe-alliance – podle profilu zjištěného při připojení
      var O = window.OBRAZ || {}, feedAno = O.distro ? !!O.softcamFeed : d.distro !== 'openpli'; $('bsf').hidden = !feedAno;
      if (!feedAno) $('bsfs').textContent = (O.rodina === 'pli' || d.distro === 'openpli') ? 'OpenPLi má softcamy (OSCam, CCcam…) přímo ve svém feedu – vyhledej je níže, softcam feed se do OpenPLi neinstaluje.' : (O.nazev || 'Tento image') + ' nepatří k oe-alliance – softcam feed se do něj neinstaluje, softcamy hledej ve feedu image níže.';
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
      get('/bal/hledat', { q: $('bq').value, druh: $('bd').value, kat: $('bk').value }, function (d) {
        l.innerHTML = '';
        if (!d || d.chyba) { l.appendChild(el('li', 'x', (d && d.chyba) || 'Program neodpovídá.')); return }
        // KATEGORIE_V1 (1. 12. 2026): kategorie pluginů s počty (nainstalované zvlášť), vybraná zůstává i s nulou
        var bk = $('bk'), vyb = bk.value, vse = 0, vseI = 0, ma = false; bk.innerHTML = '';
        (d.kategorie || []).forEach(function (k) { vse += k.pocet; vseI += k.instal });
        var opt = function (v, t) { var o = el('option', '', t); o.value = v; bk.appendChild(o); return o };
        var pop = function (p, i) { return ' (' + p + ($('bd').value !== 'nainstalovane' && i ? ', nainstalováno ' + i : '') + ')' };
        opt('', 'Všechny kategorie' + pop(vse, vseI));
        (d.kategorie || []).forEach(function (k) { opt(k.kat, k.nazev + pop(k.pocet, k.instal)); if (k.kat === vyb) ma = true });
        if (vyb && !ma) opt(vyb, vyb + ' (0)');
        bk.value = vyb;
        $('bn').textContent = d.celkem > d.baliky.length ? 'Zobrazeno ' + d.baliky.length + ' z ' + d.celkem + ', upřesni hledání.' : d.celkem + ' balíků';
        if (!d.baliky.length) l.appendChild(el('li', 's', 'Nic nenalezeno.'));
        d.baliky.forEach(function (b) {
          var li = el('li'), ch = el('input'); ch.type = 'checkbox'; ch.value = b.nazev; ch.onclick = function (e) { e.stopPropagation() };
          li.appendChild(ch); var n = el('span', 'n'); n.appendChild(el('b', '', b.nazev.replace(/^enigma2-plugin-/, ''))); if (b.popis) n.appendChild(el('span', 'o', b.popis)); li.appendChild(n);
          if (b.kat && !$('bk').value) { var kt = $('bk').querySelector('option[value="' + b.kat + '"]'); n.appendChild(el('span', 'o', '📂 ' + (kt ? kt.textContent.replace(/ \(.*$/, '') : b.kat))) }
          li.appendChild(el('span', b.nainstalovan ? 'ok' : 'v2', b.nainstalovan ? ('nainstalováno ' + b.nainstalovan + (b.verze && b.verze !== b.nainstalovan ? ' → ' + b.verze : '')) : b.verze));
          li.title = b.nazev; li.onclick = function () { ch.checked = !ch.checked }; l.appendChild(li)
        })
      })
    }, 300)
  }
  // průběh hned pod tlačítkem, které akci spustilo (uživatel 28. 11.: „nainstalovat softcam feed – nevidím nikde průběh“)
  function bAkce(co, par, za) {
    par = par || {}; par.Co = co;
    var r = $('bpr'), t = za || $('bu');
    if (t && t.parentNode) { t.parentNode.parentNode.insertBefore(r, t.parentNode.nextSibling); r.hidden = false; setTimeout(function () { r.scrollIntoView({ behavior: 'smooth', block: 'nearest' }) }, 50) }
    $('bpv').textContent = '';
    var pokus = 0;
    var posli = function () {
      post('/bal/akce', par, function (d) {
        if (d && d.chyba && /ještě běží/.test(d.chyba) && pokus++ < 90) { // automatické načtení seznamu balíků ještě běží – počkat a pak pokračovat
          $('bpv').className = 's'; $('bpv').textContent = 'Čekám, až doběhne načítání seznamu balíků, pak pokračuji…'; bUloha(); return setTimeout(posli, 2000)
        }
        if (!d || d.chyba) { $('bpr').hidden = false; return hlaska($('bpv'), d) } $('bpr').hidden = false; $('bpv').textContent = ''; bUloha()
      })
    };
    posli()
  }
  function bUloha() {
    clearTimeout(bTm);
    get('/bal/uloha', {}, function (d) {
      if (!d) return;
      $('bpk').textContent = d.krok || ''; $('bpc').style.width = (d.pct || 0) + '%';
      var u = $('bpl'); u.innerHTML = ''; (d.log || []).forEach(function (t) { u.appendChild(el('li', '', t)) }); u.scrollTop = u.scrollHeight;
      if (d.bezi) { bTm = setTimeout(bUloha, 800); return }
      if (d.chyba) hlaska($('bpv'), d); else if (d.hotovo) hlaska($('bpv'), { zprava: 'Hotovo.' });
      window.infoStare = true; bStav(); bHledej()
    })
  }
  function vybraneBal() { return [].map.call($('bl').querySelectorAll('input:checked'), function (c) { return c.value }) }
  $('bq').oninput = bHledej; $('bd').onchange = bHledej; $('bk').onchange = bHledej; // KATEGORIE_V1
  $('bu').onclick = function () { bAkce('update', null, this) };
  $('bg').onclick = function () { if (confirm('Restartovat GUI přijímače? Sledování se asi na minutu přeruší.')) bAkce('gui', null, $('bg')) };
  $('bi').onclick = function () { var v = vybraneBal(); if (!v.length) return hlaska($('bpv'), { chyba: 'Zaškrtni balíky.' }); $('bpr').hidden = false; bAkce('instalovat', { Baliky: v }, $('bi')) };
  $('bo').onclick = function () { var v = vybraneBal(); if (!v.length) return hlaska($('bpv'), { chyba: 'Zaškrtni balíky.' }); if (confirm('Odinstalovat ' + v.join(', ') + '?')) { $('bpr').hidden = false; bAkce('odinstalovat', { Baliky: v }, $('bo')) } };
  $('bsf').onclick = function () { if (confirm('Nainstalovat softcam feed? Přidá do přijímače zdroj balíků se softcamy (oe-alliance secret feed, github.com/SusanOV/softcamfeed).')) { $('bpr').hidden = false; bAkce('feed', null, this) } };
  $('bsa').onclick = function () { var c = $('bsc').value; if (c) { $('bpr').hidden = false; bAkce('aktivovat', { Cam: c }, this) } };
  $('bsr').onclick = function () { $('bpr').hidden = false; bAkce('restart', null, this) };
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
    var v = { Archiv: $('aca').checked, ServiceApp: $('acsv').checked, SubsSupport: $('acsu').checked, ExtePlayer: $('acex').checked, Curl: $('accu').checked, Restart: $('acr').checked, Odblokovat: $('acod').checked };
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
      var s = $('eds2'); s.innerHTML = ''; eCile([]); pvNaplni([]);
      if (!d || d.chyba) { $('esb').textContent = (d && d.chyba) || 'Program neodpovídá.'; return }
      EMU = d; pvNaplni(d); if (!d.length) { $('esb').textContent = 'Konfigurace OSCamu ani NCamu se v přijímači nenašla.'; return }
      d.forEach(function (x, i) { var o = el('option', '', x.cesta + (x.bezi ? ' (běží)' : '')); o.value = i; s.appendChild(o) });
      eCile(d);
      eSoubory()
    });
    ezSeznam()
  }
  // OBNOVA_CIL_V1: nabídka „Obnovit do“ vždy jen ze složek tohoto přijímače (dřív zůstávala z předchozího)
  function eCile(d) {
    var oc = $('eobc'); oc.innerHTML = ''; d.forEach(function (x) { var o = el('option', '', x.cesta + (x.bezi ? ' (běží)' : '')); o.value = x.cesta; oc.appendChild(o) });
    var o0 = el('option', '', 'původní místa ze zálohy'); o0.value = ''; oc.appendChild(o0);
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
  $('erst').onclick = function () { $('esrs').click(); $('esrs').scrollIntoView({ behavior: 'smooth', block: 'nearest' }) };
  $('elog').onclick = function () { var x = EMU[+$('eds2').value]; if (!x || !x.log) return; get('/emu/log', { cesta: x.log }, function (d) { var p = $('elogt'); p.hidden = false; p.textContent = !d ? 'Program neodpovídá.' : (d.chyba || d.text || '(log je prázdný)'); p.scrollTop = p.scrollHeight }) };
  $('ezal').onclick = function (e) {
    e.preventDefault(); var z = $('eobz'); z.className = 's'; z.textContent = 'Připravuji ZIP…';
    fetch('/emu/zaloha?t=' + T).then(function (r) {
      if (!r.ok) return r.text().then(function (t) { throw new Error(t) });
      var jm = ((r.headers.get('Content-Disposition') || '').match(/filename="([^"]+)"/) || [])[1] || 'softcam.zip';
      return r.blob().then(function (b) { var a = document.createElement('a'); a.href = URL.createObjectURL(b); a.download = jm; document.body.appendChild(a); a.click(); setTimeout(function () { URL.revokeObjectURL(a.href); a.remove() }, 2000); z.className = 'ok'; z.textContent = 'Uloženo do stažených souborů: ' + jm })
    }).catch(function (x) { z.className = 'err'; z.textContent = (x && x.message ? x.message.trim() : '') || 'Program neodpovídá.' })
  };
  // ZALOHA_ARCHIVY_V1 (uživatel: „aby dostal zálohu zip/rar/tar/tar.gz a vyčetl bin i conf emulátorů“): záloha z počítače
  //   nebo z disku přijímače → náhled (nastavení, programy, balíky) → obnova vybraného + restart softcamu
  var EZ = null;
  // ZALOHA_SKUPINY_V1 (uživatel: „nabídnout podle emulátoru – 21 souborů bez výběru“): skupina = emulátor (nastavení, program, skript,
  //   balík), zaškrtnout celou nebo po rozbalení jednotlivé soubory; „Společné“ = klíče a jména kanálů
  function ezUkaz(d) {
    var z = $('eobz'); if (!d || d.chyba) { $('ezn').hidden = true; EZ = null; return hlaska(z, d) }
    EZ = d; z.textContent = ''; $('ezn').hidden = false; $('eznj').textContent = 'Záloha: ' + d.Jmeno;
    var sk = {}, poradi = [];
    (d.Polozky || []).forEach(function (p) { var k = p.Emu || ''; if (!sk[k]) { sk[k] = []; poradi.push(k) } sk[k].push(p) });
    poradi.sort(function (a, b) { return (a === '') - (b === '') || a.toLowerCase().localeCompare(b.toLowerCase()) });
    var b = $('eznb'); b.innerHTML = '';
    var druhJm = { program: 'Program', skript: 'Skript', balik: 'Balík' };
    poradi.forEach(function (k) {
      var pol = sk[k], g = el('div'); g.style.cssText = 'margin:6px 0;padding:6px 8px;border:1px solid #e3e7ee;border-radius:6px';
      var spatnyProg = pol.some(function (p) { return p.Druh == 'program' && !p.Ok });
      var hl = el('label', 'v'); hl.style.margin = '0'; var hc = el('input'); hc.type = 'checkbox'; hl.appendChild(hc);
      var konf = pol.filter(function (p) { return p.Druh == 'konf' }), por = { program: 1, skript: 2, balik: 3 }, ost = pol.filter(function (p) { return p.Druh != 'konf' }).sort(function (a, b) { return por[a.Druh] - por[b.Druh] });
      var popis = []; if (konf.length) popis.push(konf.length == 1 ? '1 soubor nastavení' : konf.length + (konf.length < 5 ? ' soubory nastavení' : ' souborů nastavení')); ost.forEach(function (p) { popis.push((druhJm[p.Druh] || '').toLowerCase()) });
      var t = el('b', '', ' ' + (k || 'Společné (klíče, jména kanálů)')); hl.appendChild(t); hl.appendChild(el('span', 's', ' – ' + popis.join(', '))); g.appendChild(hl);
      var cbs = [];
      function radek(p, rodic, text) {
        var l = el('label', 'v'); l.style.cssText = 'margin:2px 0 2px 22px;font-size:.9rem'; var c = el('input'); c.type = 'checkbox'; c.value = p.Id;
        c.checked = p.Ok && !(spatnyProg && p.Druh == 'skript'); c.disabled = !p.Ok; l.appendChild(c); l.appendChild(document.createTextNode(' ' + text));
        if (!p.Ok) l.style.color = '#b3261e'; rodic.appendChild(l); cbs.push(c); c.onchange = stav
      }
      if (konf.length) {
        var det = el('details'); det.style.margin = '2px 0 2px 22px';
        var sm = el('summary', 's', 'Nastavení (' + konf.length + ') – rozbal a vyber jednotlivé soubory'); sm.style.cssText = 'cursor:pointer;font-size:.9rem'; det.appendChild(sm);
        konf.forEach(function (p) { radek(p, det, p.Cesta + ' (' + vel(p.Vel) + ')') }); g.appendChild(det)
      }
      ost.forEach(function (p) { radek(p, g, druhJm[p.Druh] + ' ' + p.Cesta + ' (' + vel(p.Vel) + ', ' + p.Duvod + ')') });
      function stav() { var zap = cbs.filter(function (c) { return !c.disabled }), n = zap.filter(function (c) { return c.checked }).length; hc.checked = n > 0 && n == zap.length; hc.indeterminate = n > 0 && n < zap.length; hc.disabled = !zap.length }
      hc.onchange = function () { cbs.forEach(function (c) { if (!c.disabled) c.checked = hc.checked }); stav() };
      stav(); b.appendChild(g)
    });
    $('eznp').textContent = d.Preskoceno ? 'Přeskočeno ' + d.Preskoceno + ' souborů, které se softcamem nesouvisí (' + (d.Ukazka || []).join(', ') + ').' : '';
    $('ezn').scrollIntoView({ behavior: 'smooth', block: 'nearest' })
  }
  $('eobb').onclick = function () {
    var f = $('eobf').files[0], z = $('eobz'); if (!f) return;
    if (f.size > 2048 * 1048576) return hlaska(z, { chyba: 'Záloha je moc velká (max. 2 GB).' });
    var fd = new FormData(); fd.append('soubor', f); z.className = 's'; z.textContent = f.size > 50 * 1048576 ? 'Načítám zálohu – záloha image se prohledává i pár minut…' : 'Načítám zálohu…'; $('ezn').hidden = true; $('ezp').value = '';
    fetch('/emu/zaloha/nacti?t=' + T, { method: 'POST', body: fd }).then(function (r) { return r.json() }).then(ezUkaz).catch(function () { ezUkaz(null) })
  };
  function ezSeznam() {
    get('/emu/zaloha/seznam', {}, function (d) {
      var s = $('ezp'); s.length = 1; s.hidden = !d || d.chyba || !d.length;
      (d && !d.chyba ? d : []).forEach(function (x) { var o = el('option', '', x.cesta + ' (' + vel(x.vel) + ', ' + datum(x.cas) + ')'); o.value = x.cesta; s.appendChild(o) })
    })
  }
  $('ezp').onchange = function () {
    var c = this.value, z = $('eobz'); if (!c) return; z.className = 's'; z.textContent = /\/images\/|\.zip$/i.test(c) ? 'Čtu zálohu z přijímače – záloha image se prohledává i pár minut…' : 'Čtu zálohu z přijímače…'; $('ezn').hidden = true;
    post('/emu/zaloha/prijimac', { Cesta: c }, ezUkaz)
  };
  $('ezx').onclick = function () { EZ = null; $('ezn').hidden = true; $('ezp').value = ''; $('eobz').textContent = '' };
  $('ezo').onclick = function () {
    if (!EZ) return; var z = $('eobz'), cil = $('eobc').value, vyber = [];
    [].forEach.call($('eznb').querySelectorAll('input[value]:checked'), function (c) { vyber.push(+c.value) });
    if (!vyber.length) return hlaska(z, { chyba: 'Vyber, co obnovit.' });
    var emu = {}, nk = 0, np = 0;
    (EZ.Polozky || []).forEach(function (p) { if (vyber.indexOf(p.Id) < 0) return; if (p.Druh == 'konf') nk++; else np++; emu[p.Emu || 'společné'] = 1 });
    var co = [];
    if (nk) co.push(nk + ' souborů nastavení do ' + (cil || 'původních složek ze zálohy'));
    if (np) co.push(np + ' programů / skriptů / balíků');
    if (!confirm('Obnovit ze zálohy ' + EZ.Jmeno + ' (' + Object.keys(emu).join(', ') + '): ' + co.join(' a ') + '? Přepsané soubory zůstanou jako .pred-e2studio a softcam se restartuje.')) return;
    z.className = 's'; z.textContent = 'Obnovuji…'; var b = this; b.disabled = true;
    post('/emu/zaloha/obnovit', { Id: EZ.Id, Cil: cil, Vyber: vyber }, function (d) {
      b.disabled = false; hlaska(z, d); z.style.whiteSpace = 'pre-line'; eNacti(); if (!d || d.chyba) return;
      $('ezn').hidden = true; EZ = null; z.textContent = d.zprava + ' Restartuji softcam…';
      post('/bal/akce', { Co: 'restart' }, function (x) { var c = function () { get('/bal/uloha', {}, function (u) { if (u && u.bezi) return setTimeout(c, 1000); z.className = u && u.chyba ? 'err' : 'ok'; z.textContent = d.zprava + ' ' + (u && u.chyba ? 'Restart: ' + u.chyba : 'Softcam je restartovaný.'); esNacti() }) }; c() })
    })
  };
  $('eeds').onclick = function () { if (!EC || !confirm('Smazat ' + EC + ' z přijímače? Obsah zůstane v záloze .pred-e2studio.')) return; post('/emu/smazat', { Cesta: EC }, function (d) { hlaska($('eedz'), d); if (d && !d.chyba) { $('eedt').value = ''; eNacti() } }) };
  // ── PREVOD_EMU_V1: převod mezi emulátory (CCcam.cfg, oscam/ncam.server/.user, newcamd.list) ──
  var PV = null; // {cesta, text} posledního převodu
  function pvNaplni(d) {
    var s = $('pvs'), c = $('pvc'); s.length = 1; c.innerHTML = '';
    (d || []).forEach(function (x) {
      x.soubory.forEach(function (f) { if (/^(oscam|ncam)\.(server|user)$|^CCcam\.cfg$|^newcamd\.list$/i.test(f)) { var o = el('option', '', x.cesta + '/' + f); o.value = x.cesta + '/' + f; s.appendChild(o) } });
      var o = el('option', '', x.cesta + (x.bezi ? ' (běží)' : '')); o.value = x.cesta; c.appendChild(o)
    });
    var o0 = el('option', '', 'jen převést, neukládat do přijímače'); o0.value = ''; c.appendChild(o0);
    pvVychoziSlozka()
  }
  function pvVychoziSlozka() {
    var f = $('pvd').value, c = $('pvc');
    for (var i = 0; i < EMU.length; i++) if (EMU[i].soubory.indexOf(f) >= 0) { c.value = EMU[i].cesta; return }
    var cc = f == 'CCcam.cfg' ? /^\/etc$|CCcam/i : f == 'newcamd.list' ? /keys/i : /ncam/i.test(f) ? /ncam/i : /oscam|tuxbox/i;
    for (i = 0; i < EMU.length; i++) if (cc.test(EMU[i].cesta)) { c.value = EMU[i].cesta; return }
  }
  function pvZrus() { PV = null; PV2 = null; $('pvow').hidden = true; $('pvow2').hidden = true; $('pvi').textContent = ''; $('pvw').innerHTML = '' }
  $('pvd').onchange = function () { pvVychoziSlozka(); pvZrus() };
  $('pvc').onchange = $('pvp').onchange = pvZrus;
  // PREVOD_NAJEDNOU_V1 (uživatel: „oscam → cccam vyřešit, aby to šlo najednou – cccam → oscam by se měl zeptat“):
  //   do CCcam.cfg (servery C: i uživatelé F: v jednom souboru) se k oscam/ncam.server načteném z přijímače přibere i .user (a naopak);
  //   do oscam/ncam se zeptá, jestli převést i druhou půlku (uživatele do .user / servery do .server) a uloží oba soubory najednou.
  var PVZ = null, PV2 = null; // PVZ: soubor načtený z přijímače {cesta, text}; PV2: druhý výsledek {cesta, jmeno}
  function pvDruhy(c) { var m = /^(.*\/(?:oscam|ncam))\.(server|user)$/i.exec(c || ''); return m ? m[1] + '.' + (m[2].toLowerCase() == 'server' ? 'user' : 'server') : '' }
  function pvJeVSeznamu(c) { var o = $('pvs').options; for (var i = 0; i < o.length; i++) if (o[i].value == c) return true; return false }
  $('pvs').onchange = function () {
    var c = this.value; if (!c) return;
    get('/emu/cti', { cesta: c }, function (d) { if (!d || d.chyba) return hlaska($('pvi'), d); $('pvz').value = d.text; PVZ = { cesta: c, text: d.text }; pvZrus() })
  };
  $('pvfb').onclick = function () { $('pvf').value = ''; $('pvf').click() };
  $('pvf').onchange = function () {
    var f = this.files[0]; if (!f) return; if (f.size > 2e6) return hlaska($('pvi'), { chyba: 'Soubor je moc velký.' });
    var r = new FileReader(); r.onload = function () { $('pvz').value = r.result; PVZ = null; pvZrus() }; r.readAsText(f)
  };
  function pvDotaz(text, f, sl) {
    var cil = sl && $('pvp').checked ? sl + '/' + f : '';
    return { Text: text, Do: f, Cil: cil, Slozka: sl, Skupina: +$('pvg').value || 1, Neaktivita: +$('pvn').value || 0, Verze: $('pvv').value, Keepalive: $('pvka').checked }
  }
  function pvVarovani(v, bezCile) {
    (v || []).forEach(function (t) { if (bezCile && /vyber jako cíl ten/.test(t)) return; var li = el('li', '', t); li.style.whiteSpace = 'pre-line'; $('pvw').appendChild(li) })
  }
  function pvNadpis(sl, f, cil, existuje) { return sl ? sl + '/' + f + (cil && existuje ? ' (celý soubor i s původním obsahem)' : (sl && !$('pvp').checked ? ' – přepíše celý soubor!' : '')) : f }
  $('pvb').onclick = function () {
    var f = $('pvd').value, sl = $('pvc').value, text = $('pvz').value;
    if (!text.trim()) return hlaska($('pvi'), { chyba: 'Vlož nebo načti, co se má převést.' });
    $('pvi').className = 's'; $('pvi').textContent = 'Převádím…'; $('pvw').innerHTML = '';
    var druhy = f == 'CCcam.cfg' && PVZ && text === PVZ.text ? pvDruhy(PVZ.cesta) : '';
    if (druhy && pvJeVSeznamu(druhy))
      return get('/emu/cti', { cesta: druhy }, function (d) { pvPreved(f, sl, d && !d.chyba && d.text ? text + '\n' + d.text : text, d && !d.chyba && d.text ? druhy : '') });
    pvPreved(f, sl, text, '')
  };
  function pvPreved(f, sl, text, pribrano) {
    var q = pvDotaz(text, f, sl);
    post('/emu/prevod', q, function (d) {
      if (!d || d.chyba) return hlaska($('pvi'), d);
      var zdr = { oscam: 'oscam/ncam', 'CCcam.cfg': 'CCcam.cfg', 'newcamd.list': 'newcamd.list' }[d.zdroj] || '?';
      $('pvi').className = d.nove ? 'ok' : 'err';
      $('pvi').textContent = 'Zdroj: ' + zdr + (pribrano ? ' (i ' + pribrano + ')' : '') + ' – ' + d.ctecky + ' spojení, ' + d.ucty + ' uživatelů. Nových položek: ' + d.nove + (q.Cil && d.existuje ? ' (přidány k ' + q.Cil + ')' : '') + '.';
      PV = { cesta: sl ? sl + '/' + f : '', jmeno: f }; PV2 = null; $('pvow2').hidden = true;
      $('pvon').textContent = pvNadpis(sl, f, q.Cil, d.existuje);
      $('pvo').value = d.text; $('pvow').hidden = false; if (q.Cil && d.existuje) $('pvo').scrollTop = $('pvo').scrollHeight; $('pvuz').textContent = '';
      var m = /^(oscam|ncam)\.(server|user)$/.exec(f), f2 = m ? m[1] + '.' + (m[2] == 'server' ? 'user' : 'server') : '', n2 = m ? (m[2] == 'server' ? d.ucty : d.ctecky) : 0;
      var dal = n2 && confirm(m[2] == 'server'
        ? 'Ve zdroji jsou i uživatelé (F: / [account]): ' + n2 + '. Ti patří do ' + f2 + '. Převést je zároveň, ať se uloží oba soubory najednou?'
        : 'Ve zdroji jsou i spojení na servery: ' + n2 + '. Ta patří do ' + f2 + '. Převést je zároveň, ať se uloží oba soubory najednou?');
      pvVarovani(d.varovani, dal);
      $('pvu').disabled = !sl || !d.nove && !!q.Cil;
      if (!dal) return;
      var q2 = pvDotaz(text, f2, sl);
      post('/emu/prevod', q2, function (e) {
        if (!e || e.chyba) return hlaska($('pvi'), e);
        PV2 = { cesta: sl ? sl + '/' + f2 : '', jmeno: f2 };
        $('pvi').textContent += ' ' + f2 + ': nových položek ' + e.nove + (q2.Cil && e.existuje ? ' (přidány k ' + q2.Cil + ')' : '') + '.';
        if (e.nove) $('pvi').className = 'ok';
        pvVarovani(e.varovani, true);
        $('pvon2').textContent = pvNadpis(sl, f2, q2.Cil, e.existuje);
        $('pvo2').value = e.text; $('pvow2').hidden = false; if (q2.Cil && e.existuje) $('pvo2').scrollTop = $('pvo2').scrollHeight;
        $('pvu').disabled = !sl || !d.nove && !e.nove && !!q.Cil
      })
    })
  }
  $('pvu').onclick = function () {
    if (!PV || !PV.cesta) return;
    var kam = PV.cesta + (PV2 && PV2.cesta ? ' a ' + PV2.cesta : '');
    if (!confirm('Uložit do ' + kam + '?' + ($('pvp').checked ? '' : ' Soubory se celé přepíšou.') + ' Původní se zazálohují jako .pred-e2studio.')) return;
    $('pvuz').className = 's'; $('pvuz').textContent = 'Ukládám…';
    post('/emu/ulozit', { Cesta: PV.cesta, Obsah: $('pvo').value }, function (d) {
      if (!d || d.chyba || !PV2 || !PV2.cesta) { hlaska($('pvuz'), d); if (d && !d.chyba) { $('pvu').disabled = true; eNacti() } return }
      post('/emu/ulozit', { Cesta: PV2.cesta, Obsah: $('pvo2').value }, function (e) {
        hlaska($('pvuz'), e && !e.chyba ? { zprava: 'Uloženo do ' + kam + '.' } : e); if (e && !e.chyba) { $('pvu').disabled = true } eNacti()
      })
    })
  };
  function pvStahni(jmeno, text) { var a = document.createElement('a'); a.href = URL.createObjectURL(new Blob([text], { type: 'text/plain' })); a.download = jmeno; document.body.appendChild(a); a.click(); setTimeout(function () { URL.revokeObjectURL(a.href); a.remove() }, 2000) }
  $('pvpc').onclick = function () {
    if (!PV) return; pvStahni(PV.jmeno, $('pvo').value); if (PV2) setTimeout(function () { pvStahni(PV2.jmeno, $('pvo2').value) }, 500);
    $('pvuz').className = 'ok'; $('pvuz').textContent = 'Uloženo do stažených souborů: ' + PV.jmeno + (PV2 ? ', ' + PV2.jmeno : '')
  };
  $('pvr').onclick = function () { $('esrs').click(); $('esrs').scrollIntoView({ behavior: 'smooth', block: 'nearest' }) };
  // ── uvolnění vnitřní paměti: pluginy a picony na disk/USB s odkazem (presun/) ──
  var PM = null, pmTm = null;
  function mb(kb) { return kb >= 1048576 ? (kb / 1048576).toFixed(1).replace('.', ',') + ' GB' : Math.round(kb / 1024) + ' MB' }
  window.pmNacti = function () {
    get('/pm/stav', {}, function (d) {
      var s = $('pm'); if (!d || d.chyba) { s.hidden = true; return } PM = d; s.hidden = false;
      $('pmi').textContent = 'Vnitřní paměť: obsazeno ' + mb(d.obsazKB) + ' z ' + mb(d.flashKB) + ', volno ' + mb(d.volnoKB) + '.';
      var sel = $('pmd'), c = sel.value; sel.innerHTML = '';
      d.disky.forEach(function (x) { var o = el('option', '', 'Na ' + x.cesta + ' (' + x.typ + ', volno ' + mb(x.volnoKB) + ')' + (x.linux ? '' : ' – jen picony')); o.value = x.cesta; sel.appendChild(o) });
      if (c) sel.value = c; if (!sel.value && sel.options.length) sel.selectedIndex = 0;
      var zadny = !d.disky.length; sel.hidden = zadny; $('pmv').hidden = zadny || !d.polozky.some(function (p) { return !p.kam });
      if (zadny) { $('pmz').className = 'err'; $('pmz').textContent = 'Není připojený žádný disk ani USB flashka. Vlož flashku (nejlépe naformátovanou v přijímači na ext4) a klikni znovu na Přijímač.' }
      var u = $('pml'); u.innerHTML = '';
      if (!d.polozky.length) u.appendChild(el('li', 's', 'Nic k přesunu – žádné větší pluginy ani picony ve vnitřní paměti.'));
      d.polozky.forEach(function (p) {
        var li = el('li'); var n = el('span', 'n', p.nazev); n.appendChild(el('span', 'o', (p.druh === 'picony' ? 'picony' : 'plugin') + ' · ' + mb(p.kb)));
        if (p.kam) n.appendChild(el('span', p.chybi ? 'x' : 'o', p.chybi ? 'disk s ním není připojený!' : '→ ' + p.kam.replace(/\/e2studio-presun\/.*/, '')));
        li.appendChild(n);
        var b = el('button', 'd', p.kam ? 'Vrátit do paměti' : 'Přesunout'); b.type = 'button'; b.style.padding = '3px 12px';
        b.disabled = !p.kam && zadny;
        b.onclick = function () { pmAkce(p.kam ? 'vratit' : 'presun', p.cesta, p.kam ? 'Vrátit ' + p.nazev + ' zpět do vnitřní paměti?' : 'Přesunout ' + p.nazev + ' (' + mb(p.kb) + ') na ' + $('pmd').value + '?') };
        li.appendChild(b); u.appendChild(li)
      })
    })
  };
  function pmAkce(co, cesta, otazka) {
    if (!confirm(otazka)) return; var z = $('pmz'); z.className = 's'; z.textContent = 'Spouštím…'; $('pmv').disabled = true;
    post('/pm/akce', { Co: co, Cesta: cesta, Disk: $('pmd').value }, function (d) { if (!d || d.chyba) { $('pmv').disabled = false; return hlaska(z, d) } pmSleduj() })
  }
  function pmSleduj() {
    clearTimeout(pmTm); get('/pm/uloha', {}, function (d) {
      var z = $('pmz'); if (!d) return;
      if (d.bezi) { z.className = 's'; z.textContent = d.krok || 'Pracuji…'; pmTm = setTimeout(pmSleduj, 800); return }
      $('pmv').disabled = false;
      z.className = d.chyba ? 'err' : 'ok'; z.textContent = d.chyba ? 'Nepovedlo se: ' + d.chyba : (d.log || []).slice(-2).join(' ');
      if (!d.chyba) $('pmg').hidden = false;
      pmNacti()
    })
  }
  $('pmv').onclick = function () {
    var co = (PM && PM.polozky || []).filter(function (p) { return !p.kam }), kb = co.reduce(function (a, p) { return a + p.kb }, 0);
    pmAkce('presun', '*', 'Přesunout všechny nabízené položky (' + co.length + ', celkem ' + mb(kb) + ') na ' + $('pmd').value + '?\n\nPluginy se z nového místa načtou po restartu GUI.')
  };
  $('pmg').onclick = function () { var z = $('pmz'); z.className = 's'; z.textContent = 'Restartuji GUI…'; post('/bal/akce', { Co: 'gui' }, function (d) { hlaska(z, d && d.chyba ? d : { zprava: 'GUI se restartuje, za chvíli bude zpátky.' }); $('pmg').hidden = true }) };
  // ── tunery a družice (tunery/) ──
  var TUN = null, REZ = [['nothing', 'Nepoužito'], ['single', 'Jedna družice'], ['toneburst_a_b', 'Toneburst A/B'], ['diseqc_a_b', 'DiSEqC A/B'], ['diseqc_a_b_c_d', 'DiSEqC A/B/C/D'], ['equal', 'Stejné jako tuner…'], ['loopthrough', 'Propojeno s tunerem…']], NVST = { single: 1, toneburst_a_b: 2, diseqc_a_b: 2, diseqc_a_b_c_d: 4, nothing: 0 };
  function pismeno(n) { return String.fromCharCode(65 + n) }
  window.tunNacti = function () {
    get('/tun/stav', {}, function (d) {
      var s = $('tun'); if (!d || d.chyba || !d.tunery || !d.tunery.length) { s.hidden = true; return } TUN = d; s.hidden = false;
      var u = $('tunl'); u.innerHTML = ''; var nic = true, skup = null; // VZHLED_V2: stejné needitovatelné tunery za sebou (FBC C–H) v jednom řádku
      d.tunery.forEach(function (t) {
        if (!t.upravit && skup && skup.proc === t.proc && skup.nazev === t.nazev && skup.do === t.cislo - 1) { skup.do = t.cislo; skup.h.textContent = 'Tunery ' + pismeno(skup.od) + '–' + pismeno(t.cislo); return }
        var box = el('div'); box.style.cssText = 'border-top:1px solid #e3e8ef;padding:8px 0';
        var h = el('b', '', 'Tuner ' + pismeno(t.cislo)); box.appendChild(h); box.appendChild(el('span', 's', '  ' + t.nazev));
        if (!t.upravit) { box.appendChild(el('div', 's', t.proc)); box.style.opacity = '.7'; u.appendChild(box); skup = { proc: t.proc, nazev: t.nazev, od: t.cislo, do: t.cislo, h: h }; return }
        skup = null;
        nic = false;
        if (t.ct) { tunCT(box, t, d); box.dataset.cislo = t.cislo; box.className = 'tunu'; u.appendChild(box); return }
        var rez = t.rezim === 'nothing' || t.rezim === 'equal' || t.rezim === 'loopthrough' ? t.rezim : t.diseqc, sel = el('select', 's2'); sel.style.cssText = 'margin:6px 0;width:auto;min-width:200px';
        REZ.forEach(function (r) { var o = el('option', '', r[1]); o.value = r[0]; sel.appendChild(o) }); sel.value = rez;
        var vst = el('div'); box.appendChild(sel); box.appendChild(vst);
        var kresli = function () {
          vst.innerHTML = ''; var n = NVST[sel.value] || 0;
          if (sel.value === 'equal' || sel.value === 'loopthrough') {
            var r0 = el('div', ''); r0.style.cssText = 'display:flex;gap:8px;align-items:center;margin:3px 0'; r0.appendChild(el('span', '', sel.value === 'equal' ? 'Stejné jako' : 'Propojeno s'));
            var sp = el('select', 's2'); sp.style.cssText = 'width:auto'; sp.dataset.spojeno = 1;
            d.tunery.forEach(function (x) { if (x.cislo !== t.cislo && x.upravit && x.rezim === 'simple') { var o = el('option', '', 'Tuner ' + pismeno(x.cislo)); o.value = x.cislo; sp.appendChild(o) } });
            if (t.rezim === sel.value) sp.value = t.spojeno; r0.appendChild(sp); vst.appendChild(r0); return
          }
          for (var i = 0; i < n; i++) {
            var r = el('div', ''); r.style.cssText = 'display:flex;gap:8px;align-items:center;margin:3px 0';
            r.appendChild(el('span', '', n === 1 ? 'Družice' : 'Vstup ' + pismeno(i)));
            var s2 = el('select', 's2'); s2.style.cssText = 'flex:1;width:auto'; s2.dataset.vstup = i;
            var o0 = el('option', '', i === 0 ? '– vyber družici –' : '– žádná –'); o0.value = i === 0 ? 0 : 3601; s2.appendChild(o0);
            // AUTODISEQC_V1: jako v přijímači – „automaticky“ (3600) = přijímač sám zjistí družice na všech vstupech
            if (sel.value !== 'toneburst_a_b') { var oa = el('option', '', 'Automaticky – přijímač zjistí sám'); oa.value = 3600; s2.appendChild(oa) }
            d.druzice.forEach(function (x) { var o = el('option', '', x.nazev); o.value = x.poz; s2.appendChild(o) });
            var v = t.vstupy[i]; s2.value = v && v !== 3601 ? v : (i === 0 ? 0 : 3601); if (!s2.value) s2.value = i === 0 ? 0 : 3601;
            s2.onchange = function () { var a = this.value === '3600', vse = vst.querySelectorAll('select[data-vstup]'); if (a || [].some.call(vse, function (x) { return x.value === '3600' })) [].forEach.call(vse, function (x) { if (a) x.value = 3600; else if (x !== this && x.value === '3600') x.value = +x.dataset.vstup ? 3601 : 0 }, this); pozn.hidden = !a; if (a) pomVyzva(pozn.pv, 6, 'Automatické zjištění družic spouští v přijímači pomocník E2 Studia.') };
            r.appendChild(s2); vst.appendChild(r)
          }
          var pozn = el('div', 's', 'Přijímač po uložení na každém vstupu vyzkouší známé družice (Astra 19,2°E, 23,5°E, 28,2°E, Hotbird 13°E…) a nalezené sám nastaví – asi půl minuty na vstup, sledování se na tu dobu přeruší. Potřebuje Pomocníka E2 Studia.');
          pozn.style.cssText = 'font-size:.85rem;margin:4px 0'; pozn.hidden = !n || (t.vstupy[0] !== 3600); vst.appendChild(pozn);
          var pv = el('div'); pv.hidden = true; pozn.appendChild(pv); pozn.pv = pv;
        };
        sel.onchange = kresli; kresli(); box.dataset.cislo = t.cislo; box.className = 'tunu'; u.appendChild(box)
      });
      $('tunb').hidden = nic
    })
  };
  // HLEDANI_V1: Automatické hledání kanálů jako v přijímači (přes pomocníka)
  var HL = null, hlTm = null;
  window.hlNacti = function () {
    if (hlTm) return;   // hledání běží – nepřekreslovat
    var p = $('hlp'); p.className = 's'; p.textContent = 'Načítám, co přijímač nabízí…'; $('hlv').hidden = true;
    pomVyzva($('hlpv'), 7, 'Hledání kanálů spouští v přijímači pomocník E2 Studia.', hlNacti, nactiNabidku);
    setTimeout(function () { if (!$('hlpv').hidden) p.textContent = '' }, 1500);
  };
  function nactiNabidku() {
    var p = $('hlp');
    get('/hl/info', {}, function (d) {
      if (!d || d.chyba) { p.className = 'err'; p.textContent = (d && d.chyba) || 'Program neodpovídá.'; return }
      HL = d; p.innerHTML = '';
      if (!d.polozky.length) { p.textContent = 'Přijímač nemá žádný tuner nastavený k hledání – nastav ho v Ladění → Tunery a družice.'; return }
      p.className = '';
      d.polozky.forEach(function (x, i) {
        var l = el('label', 'v'), c = el('input'); c.type = 'checkbox'; c.checked = true; c.dataset.i = i; l.appendChild(c);
        l.appendChild(el('span', '', 'Tuner ' + pismeno(x.slot) + ' · ' + ({ 'DVB-S': 'družice', 'DVB-S2': 'družice', 'DVB-T': 'pozemní', 'DVB-T2': 'pozemní', 'DVB-C': 'kabel' }[x.typ] || x.typ) + ': ' + x.nazev)); p.appendChild(l)
      });
      $('hlsi').checked = d.sitove; $('hlv').hidden = false
    })
  }
  function hlStav() {
    get('/hl/stav', {}, function (d) {
      var z = $('hlz');
      if (!d || d.chyba) { hlTm = setTimeout(hlStav, 3000); return }   // GUI může chvíli neodpovídat
      $('hlpc').style.width = (d.pct || 0) + '%'; $('hlt').textContent = d.text || ('Nalezeno ' + d.nalezeno + ' kanálů');
      if (d.stav === 'bezi') { hlTm = setTimeout(hlStav, 1500); return }
      hlTm = null; $('hlb').disabled = false; window.infoStare = true;
      if (d.chyba) { z.className = 'err'; z.textContent = 'Hledání skončilo chybou: ' + d.chyba }
      else { z.className = 'ok'; z.textContent = 'Hotovo – nalezeno ' + d.nalezeno + ' kanálů. Nové kanály najdeš v Editoru kanálů (Přidat kanál) a v přijímači.' }
    })
  }
  $('hlb').onclick = function () {
    var z = $('hlz'), vyb = [].filter.call(document.querySelectorAll('#hlp input:checked'), function () { return true }).map(function (c) { var x = HL.polozky[+c.dataset.i]; return { slot: x.slot, sit: x.sit } });
    if (!vyb.length) { z.className = 'err'; z.textContent = 'Zaškrtni, co hledat.'; return }
    var sm = $('hlsm').value;
    if (!confirm('Spustit hledání kanálů?' + (sm !== 'no' ? ' POZOR: předtím se smažou naladěné kanály' + (sm === 'yes' ? ' (všechny)' : '') + ' – přehledy pak budou prázdné, dokud je hledání nebo Fast Scan znovu nenaplní.' : '') + ' Sledování se přeruší, hledání trvá podle počtu družic několik minut.')) return;
    $('hlb').disabled = true; z.className = 's'; z.textContent = 'Spouštím…'; $('hlpr').hidden = false; $('hlpc').style.width = '0%'; $('hlt').textContent = '';
    post('/hl/spust', { Polozky: vyb, Smazat: sm, Sitove: $('hlsi').checked }, function (d) {
      if (!d || d.chyba) { $('hlb').disabled = false; z.className = 'err'; z.textContent = (d && d.chyba) || 'Program neodpovídá.'; return }
      z.className = 's'; z.textContent = 'Hledám…'; hlTm = setTimeout(hlStav, 1500)
    })
  };
  // DVBCT_V1: kabelový / pozemní tuner – jako Nastavení → Tunery v přijímači
  var HLED = [['provider', 'Podle poskytovatele'], ['bands', 'Frekvenční pásma (prohledá vše)'], ['steps', 'Frekvenční kroky']];
  function radek(popis, prvek) { var r = el('div', ''); r.style.cssText = 'display:flex;gap:8px;align-items:center;margin:3px 0'; var l = el('span', '', popis); l.style.minWidth = '170px'; r.appendChild(l); prvek.style.cssText = 'flex:1;width:auto'; r.appendChild(prvek); return r }
  function volby(sel, seznam, hodnota) { sel.innerHTML = ''; seznam.forEach(function (x) { var o = el('option', '', x[1]); o.value = x[0]; sel.appendChild(o) }); if (hodnota != null) sel.value = hodnota }
  function tunCT(box, t, d) {
    var c = t.ct, w = el('div'); w.style.margin = '6px 0'; box.appendChild(w);
    var mod = el('select', 's2'); mod.dataset.ct = 'mod'; volby(mod, c.mody.map(function (m) { return [m.cislo, m.typ] }), c.mod);
    if (c.mody.length > 1) w.appendChild(radek('Režim tuneru', mod));
    var zap = el('select', 's2'); zap.dataset.ct = 'zap'; volby(zap, [['1', 'Používat'], ['0', 'Nepoužito']], c.zap ? '1' : '0'); w.appendChild(radek('Tuner', zap));
    var det = el('div'); w.appendChild(det);
    var druh = function () { if (c.mody.length < 2) return c.druh; var m = c.mody.filter(function (x) { return x.cislo === +mod.value })[0]; return /^DVB-C/.test(m.typ) ? 'dvbc' : 'dvbt' };
    var kresli = function () {
      det.innerHTML = ''; if (zap.value !== '1') return;
      if (druh() === 'dvbt') {
        var nap = el('select', 's2'); nap.dataset.ct = 'napajeni'; volby(nap, [['0', 'Vypnuto'], ['1', 'Zapnuto (aktivní anténa)']], c.napajeni ? '1' : '0'); det.appendChild(radek('Napájení antény 5 V', nap));
        if (d.oblasti.length) { var ob = el('select', 's2'); ob.dataset.ct = 'oblast'; volby(ob, [['', '– výchozí –']].concat(d.oblasti.map(function (x) { return [x.nazev, x.nazev] })), c.oblast); det.appendChild(radek('Oblast (vysílače)', ob)) }
        else det.appendChild(el('div', 's', 'Seznam oblastí (terrestrial.xml) v přijímači není – kanály najde automatické hledání v přijímači.'));
        return
      }
      var hl = el('select', 's2'); hl.dataset.ct = 'hledani'; volby(hl, HLED, c.hledani); det.appendChild(radek('Hledání kanálů', hl));
      var po = el('select', 's2'); po.dataset.ct = 'posk';
      volby(po, [['', '– vyber –']].concat(d.kabely.map(function (x) { return [x.nazev, x.nazev + (x.zeme ? ' (' + x.zeme + ')' : '')] })), c.posk);
      var rp = radek('Poskytovatel', po); det.appendChild(rp);
      hl.onchange = function () { rp.hidden = hl.value !== 'provider' }; hl.onchange()
    };
    mod.onchange = zap.onchange = kresli; kresli()
  }
  function ctHodnoty(b, t) {
    var g = function (k) { var x = b.querySelector('[data-ct=' + k + ']'); return x ? x.value : null }, c = t.ct;
    var z = { Mod: g('mod') != null ? +g('mod') : c.mod, Zap: g('zap') === '1', Napajeni: g('napajeni') != null ? g('napajeni') === '1' : c.napajeni, Oblast: g('oblast') != null ? g('oblast') : c.oblast, Hledani: g('hledani') || c.hledani, Posk: g('posk') != null ? g('posk') : c.posk };
    var zm = z.Mod !== c.mod || z.Zap !== c.zap || (z.Zap && (z.Napajeni !== c.napajeni || z.Oblast !== c.oblast || z.Hledani !== c.hledani || z.Posk !== c.posk));
    return zm ? z : null
  }
  $('tunb').onclick = function () {
    var z = $('tunz'), zm = [], chyba = '';
    [].forEach.call(document.querySelectorAll('#tunl .tunu'), function (b) {
      var c = +b.dataset.cislo, t = TUN.tunery.filter(function (x) { return x.cislo === c })[0], rez = b.querySelector('select').value;
      if (t.ct) { var hz = ctHodnoty(b, t); if (hz) zm.push({ Cislo: c, CT: hz }); return }
      var v = [3601, 3601, 3601, 3601]; [].forEach.call(b.querySelectorAll('select[data-vstup]'), function (s) { v[+s.dataset.vstup] = +s.value });
      var sp = b.querySelector('select[data-spojeno]'), spoj = sp ? +sp.value : 0, propoj = rez === 'equal' || rez === 'loopthrough';
      if (rez !== 'nothing' && !propoj && !v[0]) chyba = 'Tuner ' + pismeno(c) + ': vyber družici.';
      if (propoj && !sp.options.length) chyba = 'Tuner ' + pismeno(c) + ': není jiný tuner, se kterým by mohl být spojený.';
      var puvRez = t.rezim === 'nothing' || t.rezim === 'equal' || t.rezim === 'loopthrough' ? t.rezim : t.diseqc, n = NVST[rez] || 0, zmena = rez !== puvRez || (propoj && spoj !== t.spojeno);
      for (var i = 0; i < n; i++) if ((t.vstupy[i] || 3601) !== v[i]) zmena = true;
      if (zmena) zm.push({ Cislo: c, Rezim: rez === 'nothing' || propoj ? rez : 'simple', Diseqc: rez === 'nothing' || propoj ? '' : rez, Vstupy: v, Spojeno: spoj })
    });
    if (chyba) return hlaska(z, { chyba: chyba });
    // AUTODISEQC_V1: tunery s „automaticky“ zvlášť – nejdřív běžné uložení (restart GUI), pak zjištění v přijímači po jednom
    var auto = zm.filter(function (x) { return x.Vstupy && x.Vstupy[0] === 3600 }); zm = zm.filter(function (x) { return !x.Vstupy || x.Vstupy[0] !== 3600 });
    if (!zm.length && !auto.length) return hlaska(z, { zprava: 'Nic se nezměnilo.' });
    var otazka = (zm.length ? 'Uložit nastavení tunerů (' + zm.map(function (x) { return pismeno(x.Cislo) }).join(', ') + ')? GUI se na chvíli restartuje a sledování se přeruší.' : '') +
      (auto.length ? (zm.length ? '\n\n' : '') + 'Automaticky zjistit družice na tuneru ' + auto.map(function (x) { return pismeno(x.Cislo) }).join(', ') + '? Přijímač bude asi půl minuty na každý vstup ladit, sledování se přeruší.' : '');
    if (!confirm(otazka)) return;
    var b = this, zpravy = []; b.disabled = true;
    function konec(d) { b.disabled = false; window.infoStare = true; if (window.hlNacti) setTimeout(hlNacti, 500); if (d && d.chyba) { if (zpravy.length) d.chyba = zpravy.join(' ') + ' ' + d.chyba; hlaska(z, d) } else hlaska(z, { zprava: zpravy.join(' ') }); tunNacti() }
    function dalsiAuto(i) {
      if (i >= auto.length) return konec(null);
      z.className = 's'; z.textContent = 'Tuner ' + pismeno(auto[i].Cislo) + ': přijímač zjišťuje družice (asi půl minuty na vstup)…';
      post('/tun/auto', { Cislo: auto[i].Cislo, Diseqc: auto[i].Diseqc }, function (d) { if (!d || d.chyba) return konec(d || { chyba: 'Program neodpovídá.' }); zpravy.push(d.zprava); dalsiAuto(i + 1) })
    }
    if (!zm.length) return dalsiAuto(0);
    z.className = 's'; z.textContent = 'Ukládám, GUI se restartuje (do 2 minut)…';
    post('/tun/ulozit', { Zmeny: zm }, function (d) { if (!d || d.chyba) return konec(d); zpravy.push(d.zprava); dalsiAuto(0) })
  };
  // ── stav softcamu (běží? čtečky z webif OSCamu, CCcam webinfo, mgcamd mgstat/mgshare – EMU_DALSI_V1) ──
  function doba(s) { s = Math.max(0, s || 0); var d = Math.floor(s / 86400), h = Math.floor(s % 86400 / 3600), m = Math.floor(s % 3600 / 60); return d ? d + ' d ' + h + ' h' : h ? h + ' h ' + m + ' min' : m + ' min' }
  // CI_V1: sloty CI – modul, stav, CAID, tuner; ukáže se vždy (CI modul dekóduje i bez softcamu)
  function ciUkaz(d, c) {
    if (!(d.ci || []).length) return;
    var STAV = { 0: 'prázdný (bez modulu)', 1: 'modul se spouští', 2: 'modul připraven', 3: 'modul vypnutý' };
    var b = el('div', ''); b.style.cssText = 'margin:0 0 8px;padding:8px 10px;border:1px solid #d9e0ea;border-radius:6px;background:#f7f9fc';
    d.ci.forEach(function (x) {
      var r = el('div', ''), st = x.stav < 0 ? 'slot je v přijímači' : (STAV[x.stav] || 'stav ' + x.stav);
      r.appendChild(el('b', '', 'CI slot ' + (x.slot + 1) + ': '));
      var t = el('span', '', (x.modul ? x.modul + ' – ' : '') + st); t.style.color = x.stav === 2 ? '#1b7f3b' : x.stav === 0 ? '#7a8696' : '#17202e'; if (x.stav === 2) t.style.fontWeight = '600'; r.appendChild(t);
      var p = [];
      if ((x.caid || []).length) p.push('CAID ' + x.caid.join(', '));
      if (x.tuner) p.push('zapojený za tuner ' + x.tuner);
      if (x.vice) p.push('víc kanálů najednou: ' + ({ no: 'ne', yes: 'ano', auto: 'automaticky' }[x.vice] || x.vice));
      if (x.pin) p.push('pevný PIN zapnutý');
      if (x.kanaly) p.push('přiřazeno ' + x.kanaly + ' položek (kanály/poskytovatelé)');
      if (p.length) r.appendChild(el('div', 's', p.join(' · ')));
      b.appendChild(r)
    });
    if (d.cipom) { if (/nainstaluj|aktualizuj/.test(d.cipom)) { var cv = el('div'); b.appendChild(cv); pomVyzva(cv, 5, 'Podrobnosti modulu CI (název, CAID) ukáže pomocník E2 Studia.', esNacti) } else b.appendChild(el('div', 's', d.cipom.charAt(0).toUpperCase() + d.cipom.slice(1) + '.')) }
    c.appendChild(b)
  }
  function esNacti() {
    var s = $('ess'); s.className = 's'; s.textContent = 'Zjišťuji…';
    get('/emu/stav', {}, function (d) {
      var c = $('esc'); c.innerHTML = '';
      if (!d || d.chyba) { s.className = 'err'; s.textContent = (d && d.chyba) || 'Program neodpovídá.'; return }
      ciUkaz(d, c);
      if (!d.procesy.length) { s.className = (d.ci || []).some(function (x) { return x.stav === 2 }) ? 's' : 'err'; s.textContent = 'Žádný softcam neběží' + (d.aktivni && d.aktivni !== 'None' ? ' (v přijímači je zvolený ' + d.aktivni + ') – zkus ho restartovat.' : ' – vyber ho v sekci Pluginy a softcamy.'); return }
      var t = 'Běží: ' + d.procesy.map(function (p) { return p.nazev + ' (' + doba(p.bezi) + ')' }).join(', ');
      if (d.verze) t += ' · verze ' + d.verze;
      if (d.aktivni && d.aktivni !== 'None') t += ' · v přijímači zvolený: ' + d.aktivni;
      s.className = 'ok'; s.textContent = t;
      // EMU_DALSI_V1: poslední ECM (/tmp/ecm.info, bez řídicích slov) u každého emulátoru
      if ((d.ecminfo || []).length) {
        var e = el('div', 's', 'Poslední ECM: ' + d.ecminfo.map(function (x) { return x.klic + ' ' + x.hodnota }).join(' · ')); e.style.marginBottom = '6px'; c.appendChild(e)
      }
      if (d.webif && !d.ctecky.length) { c.appendChild(el('div', 's', 'Podrobnosti nejsou: ' + d.webif + '.')); return }
      if (d.webif) c.appendChild(el('div', 's', 'Pozor: ' + d.webif + '.'));
      if (!d.ctecky.length) { c.appendChild(el('div', 's', d.zdroj === 'mgcamd' ? 'mgcamd zatím nemá žádný server (newcamd.list, cccamd.list…).' : 'Žádné čtečky ani servery.')); return }
      var ok = d.ctecky.filter(function (x) { return /CONNECTED|^OK|CARDOK/i.test(x.stav) }).length;
      var zdr = { cccam: ' (CCcam)', mgcamd: ' (mgcamd)' }[d.zdroj] || '';
      c.appendChild(el('div', '', 'Čtečky a servery' + zdr + ': připojeno ' + ok + ' z ' + d.ctecky.length + (d.klienti.length ? ' · klientů ' + d.klienti.length : '')));
      var cz = function (v) { return d.zdroj === 'oscam' ? (v || '?') : ({ CONNECTED: 'připojeno', OFFLINE: 'nepřipojeno' }[v] || v || '?') };
      var podr = function (x) { return [x.karty ? x.karty + ' karet' : '', x.caid ? 'CAID ' + x.caid : '', x.info || ''].filter(Boolean).join(' · ') };
      var sKan = d.ctecky.some(function (x) { return x.kanal }), sPod = d.ctecky.some(function (x) { return podr(x) });
      var sl = [['Název', function (x) { return x.nazev }], ['Protokol', function (x) { return x.protokol }], ['Stav', function (x) { return cz(x.stav) }]];
      if (sPod) sl.push(['Podrobnosti', podr]);
      if (sKan) sl.push(['Kanál', function (x) { return x.kanal }]);
      sl.push(['ECM', function (x) { return x.ecm ? x.ecm + ' ms' : '' }]);
      var tb = el('table'); tb.style.cssText = 'width:100%;border-collapse:collapse;font-size:.88rem;margin-top:6px';
      var hl = el('tr'); sl.forEach(function (x) { var th = el('th', '', x[0]); th.style.cssText = 'text-align:left;padding:3px 6px;border-bottom:1px solid #d9e0ea'; hl.appendChild(th) }); tb.appendChild(hl);
      d.ctecky.forEach(function (x) {
        var tr = el('tr'), barva = /CONNECTED|^OK|CARDOK/i.test(x.stav) ? '#1b7f3b' : /ERROR|OFF|NEEDINIT|DISABLED/i.test(x.stav) ? '#b3261e' : '#7a8696';
        sl.forEach(function (k, i) { var td = el('td', '', k[1](x)); td.style.cssText = 'padding:3px 6px;border-bottom:1px solid #eef1f5' + (i === 2 ? ';font-weight:600;color:' + barva : ''); tr.appendChild(td) });
        tb.appendChild(tr)
      });
      c.appendChild(tb);
      if ((d.sdileni || []).length) {
        var sh = el('div', 's', 'Sdílené karty (CCcam): ' + d.pocetsd + ' – ' + d.sdileni.map(function (x) { return x.caid + ' ' + x.system + ' ' + x.pocet + '×' + (x.minhop < 99 ? ' (hop ' + x.minhop + ')' : '') }).join(' · '));
        sh.style.marginTop = '6px'; c.appendChild(sh)
      }
    })
  }
  $('esob').onclick = esNacti;
  $('esrs').onclick = function () { var z = $('esz'); z.className = 's'; z.textContent = 'Restartuji softcam…'; post('/bal/akce', { Co: 'restart' }, function (d) { if (!d || d.chyba) return hlaska(z, d); var c = function () { get('/bal/uloha', {}, function (u) { if (u && u.bezi) return setTimeout(c, 1000); hlaska(z, u && u.chyba ? u : { zprava: (u && u.log && u.log.slice(-1)[0]) || 'Softcam je restartovaný.' }); esNacti() }) }; c() }) };
  window.otevri_emu = function () { esNacti(); if (!EMU.length) eNacti() };

  // ── disky: připojení, odpojení, fstab, formátování, kontrola, SMART (disky/, DISKY_V1 29. 11. 2026) ──
  var DK = null, dkTm = null;
  var FSN = { ext4: 'ext4', vfat: 'FAT32', exfat: 'exFAT', ntfs: 'NTFS', swap: 'swap', ext3: 'ext3', ext2: 'ext2', iso9660: 'CD/DVD' };
  var KAMY = ['/media/hdd', '/media/usb', '/media/usb2', '/media/sdcard', '/media/mmc'];
  function dkNacti() {
    if (!DK) { $('dkl').innerHTML = ''; $('dkl').appendChild(el('div', 'nacitam', 'Načítám disky z přijímače…')) } // VZHLED_V2
    get('/disky/stav', {}, function (d) {
      var l = $('dkl'); l.innerHTML = '';
      if (!d || d.chyba) { hlaska($('dkz'), d); return }
      DK = d;
      if (!d.disky.length) { l.appendChild(el('div', 's', 'V přijímači není žádný disk.')); return }
      d.disky.slice().sort(function (a, b) { return (a.system ? 1 : 0) - (b.system ? 1 : 0) }).forEach(function (x) {
        var k = el('div', 'dkd' + (x.system ? ' sys' : '')), h = el('div', 'dkh');
        h.appendChild(el('b', '', x.jmeno)); h.appendChild(el('span', '', (x.popis || (x.sd ? 'paměťová karta' : 'disk')) + ' · ' + vel(x.bajty)));
        h.appendChild(el('span', 'tag' + (x.usb ? ' usb' : ''), x.usb ? 'USB' : x.sd ? (x.system ? 'vnitřní paměť' : 'SD karta') : (x.rotacni ? 'pevný disk' : 'SSD')));
        if (x.system) { var t = el('span', 'tag sys', 'systémový – jen pro čtení'); t.title = x.duvod || ''; h.appendChild(t) }
        h.appendChild(el('span', 'sp'));
        if (x.system) h.appendChild(tl('Ukázat oddíly (' + x.oddily.length + ')', function () { tb.hidden = !tb.hidden; this.textContent = (tb.hidden ? 'Ukázat' : 'Skrýt') + ' oddíly (' + x.oddily.length + ')' }));
        if (!x.system) {
          h.appendChild(tl('Stav disku (SMART)', function () { dkSmart(x) }));
          h.appendChild(tl('Formátovat celý disk…', function () { dkFormular('format', x, null) }, true))
        }
        k.appendChild(h);
        var tb = el('table', 'dkt'), hr = el('tr'); tb.hidden = x.system;
        ['Oddíl', 'Systém', 'Štítek', 'Velikost', 'Připojeno', 'Po startu', ''].forEach(function (c) { hr.appendChild(el('th', '', c)) }); tb.appendChild(hr);
        x.oddily.forEach(function (o) {
          var tr = el('tr');
          tr.appendChild(el('td', '', o.dev.replace('/dev/', '')));
          tr.appendChild(el('td', '', o.typ ? (FSN[o.typ] || o.typ) : '—'));
          tr.appendChild(el('td', '', o.stitek || ''));
          tr.appendChild(el('td', '', vel(o.bajty)));
          var p = el('td'); if (o.pripojen.length) { p.appendChild(el('div', '', o.pripojen.join(', '))); if (o.celkemKB) p.appendChild(el('div', 'mal', 'volno ' + vel(o.volnoKB * 1024) + ' z ' + vel(o.celkemKB * 1024))) } else p.appendChild(el('span', 'mal', 'nepřipojeno')); tr.appendChild(p);
          tr.appendChild(el('td', o.fstab && o.fstab !== 'none' ? '' : 'mal', o.fstab === 'none' ? '—' : (o.fstab || 'automaticky')));
          var a = el('td'), ak = el('div', 'ak');
          if (!x.system && !o.system) {
            if (o.typ && o.typ !== 'swap') ak.appendChild(tl('Připojit…', function () { dkFormular('pripojit', x, o) }));
            if (o.pripojen.length) ak.appendChild(tl('Odpojit', function () { dkAkce({ Co: 'odpojit', Dev: o.dev }, 'Odpojit ' + o.dev + ' (' + o.pripojen.join(', ') + ')?') }));
            if (o.fstab) ak.appendChild(tl('Zrušit připojení po startu', function () { dkAkce({ Co: 'zrusit-trvale', Dev: o.dev }, 'Přestat ' + o.dev + ' připojovat napevno na ' + o.fstab + '? Teď zůstane připojený.') }));
            if (/^(ext[234]|vfat|exfat)$/.test(o.typ)) ak.appendChild(tl('Kontrola', function () { dkAkce({ Co: 'kontrola', Dev: o.dev }, 'Zkontrolovat a opravit ' + o.dev + '? Disk se na chvíli odpojí; u velkého disku to trvá i několik minut.') }));
            if (o.dev !== '/dev/' + x.jmeno) ak.appendChild(tl('Formátovat…', function () { dkFormular('format', x, o) }, true))
          }
          a.appendChild(ak); tr.appendChild(a); tb.appendChild(tr)
        });
        k.appendChild(tb); l.appendChild(k)
      })
    })
  }
  function tl(t, f, cerv) { var b = el('button', 'm' + (cerv ? ' mx' : ''), t); b.type = 'button'; b.onclick = f; return b }
  function dkFormular(co, x, o) {
    var f = $('dkf'); f.innerHTML = ''; f.hidden = false;
    var cil = o ? o.dev : x.jmeno, cely = !o;
    f.appendChild(el('h3', '', co === 'pripojit' ? 'Připojit ' + o.dev : 'Formátovat ' + (cely ? 'celý disk ' + x.jmeno + ' (' + (x.popis ? x.popis + ', ' : '') + vel(x.bajty) + ')' : 'oddíl ' + o.dev)));
    var r1 = el('div', 'rad'), fs = null, st = null, pot = null;
    if (co === 'format') {
      fs = el('select'); [['ext4', 'ext4 – doporučeno pro přijímač (nahrávky, picony, pluginy)'], ['vfat', 'FAT32 – čte každý počítač, soubor max. 4 GB'], ['exfat', 'exFAT – pro počítač i velké soubory']].forEach(function (v) { var op = el('option', '', v[1]); op.value = v[0]; fs.appendChild(op) });
      r1.appendChild(el('label', '', 'Souborový systém')); r1.appendChild(fs);
      st = el('input'); st.type = 'text'; st.placeholder = 'např. HDD'; st.maxLength = 16; st.style.width = '140px'; st.value = x.usb ? 'USB' : 'HDD';
      r1.appendChild(el('label', '', 'Štítek')); r1.appendChild(st); f.appendChild(r1)
    }
    var r2 = el('div', 'rad'), kam = el('select'), vl = el('input');
    if (co === 'format') { var n = el('option', '', 'nepřipojovat'); n.value = ''; kam.appendChild(n) }
    var obs = {}; (DK.disky || []).forEach(function (d) { d.oddily.forEach(function (y) { y.pripojen.forEach(function (m) { if (y.dev !== (o && o.dev)) obs[m] = y.dev }) }) });
    var kamy = KAMY.slice(); if (o) o.pripojen.concat(o.fstab && o.fstab !== 'none' ? [o.fstab] : []).forEach(function (m) { if (/^\/media\//.test(m) && kamy.indexOf(m) < 0) kamy.unshift(m) });
    kamy.forEach(function (m) { var op = el('option', '', m + (obs[m] ? ' (obsazeno: ' + obs[m] + ')' : m === '/media/hdd' ? ' – sem Enigma nahrává' : '')); op.value = m; op.disabled = !!obs[m]; kam.appendChild(op) });
    var vo = el('option', '', 'vlastní…'); vo.value = '*'; kam.appendChild(vo);
    var vych = co === 'format' ? (x.usb ? '/media/usb' : '/media/hdd') : ((o.fstab !== 'none' && o.fstab) || o.pripojen[0] || (x.usb ? '/media/usb' : '/media/hdd'));
    if (obs[vych]) vych = co === 'format' ? '' : (kamy.filter(function (m) { return !obs[m] })[0] || '*');
    kam.value = vych;
    vl.type = 'text'; vl.placeholder = '/media/jmeno'; vl.hidden = true; vl.style.width = '160px';
    kam.onchange = function () { vl.hidden = kam.value !== '*' }; kam.onchange();
    var nt = el('input'); nt.type = 'checkbox'; nt.checked = true; nt.id = 'dknt';
    var nl = el('label', '', ' připojit i po startu přijímače'); nl.prepend(nt);
    r2.appendChild(el('label', '', 'Připojit na')); r2.appendChild(kam); r2.appendChild(vl); r2.appendChild(nl); f.appendChild(r2);
    if (co === 'format') {
      f.appendChild(el('div', 'var', 'Všechna data na ' + (cely ? 'celém disku ' + x.jmeno + ' (všechny oddíly)' : o.dev) + ' se nevratně smažou!'));
      var r3 = el('div', 'rad'); pot = el('input'); pot.type = 'text'; pot.style.width = '120px'; pot.placeholder = x.jmeno;
      r3.appendChild(el('label', '', 'Pro potvrzení napiš ' + x.jmeno + ':')); r3.appendChild(pot); f.appendChild(r3)
    }
    var r4 = el('div', 'rad'), ok = el('button', co === 'format' ? 'mx' : '', co === 'format' ? 'Naformátovat' : 'Připojit'); ok.type = 'button';
    if (co === 'format') { ok.style.background = '#b42318'; ok.style.color = '#fff' }
    var zr = el('button', 'd', 'Zrušit'); zr.type = 'button'; zr.onclick = function () { f.hidden = true };
    r4.appendChild(ok); r4.appendChild(zr); f.appendChild(r4);
    ok.onclick = function () {
      var k = kam.value === '*' ? vl.value.trim() : kam.value;
      if (kam.value === '*' && !/^\/media\/[A-Za-z0-9_-]{1,32}$/.test(k)) return hlaska($('dkz'), { chyba: 'Vlastní místo musí být /media/jmeno (písmena bez diakritiky, číslice, _ a -).' });
      if (co === 'pripojit') { f.hidden = true; return dkAkce({ Co: 'pripojit', Dev: o.dev, Kam: k, Natrvalo: nt.checked }) }
      if (pot.value.trim() !== x.jmeno) return hlaska($('dkz'), { chyba: 'Pro potvrzení napiš přesně ' + x.jmeno + '.' });
      f.hidden = true; dkAkce({ Co: 'formatovat', Dev: cil, FS: fs.value, Stitek: st.value.trim(), Kam: k, Natrvalo: nt.checked && !!k })
    };
    f.scrollIntoView({ block: 'nearest' })
  }
  function dkAkce(q, otazka) {
    if (otazka && !confirm(otazka)) return;
    var z = $('dkz'); z.className = 's'; z.textContent = 'Pracuji…';
    post('/disky/akce', q, function (d) {
      if (d && d.nahrava) { z.textContent = ''; if (confirm('Přijímač právě nahrává – nahrávání se přeruší. Přesto pokračovat?')) { q.Presto = true; dkAkce(q) } return }
      if (d && d.pouziva && !q.SGUI) { z.textContent = ''; if (confirm(d.chyba + '\n\nOdpojit ho se zastaveným GUI? Enigma se na chvíli vypne a pak zase naběhne.')) { q.SGUI = true; q.Presto = true; dkAkce(q) } else hlaska(z, d); return }
      if (!d || d.chyba) { hlaska(z, d); dkNacti(); return }
      if (d.uloha) { q.SGUI = q.SGUI || false; dkSleduj(q); return }
      hlaska(z, d); dkNacti()
    })
  }
  function dkSleduj(q) {
    clearTimeout(dkTm);
    get('/disky/uloha', {}, function (d) {
      var z = $('dkz'); if (!d) return;
      $('dkpr').hidden = !d.bezi;
      if (d.bezi) { $('dkk').textContent = d.krok || 'Pracuji…'; $('dkp').style.width = (d.pct || 0) + '%'; z.textContent = ''; dkTm = setTimeout(function () { dkSleduj(q) }, 1000); return }
      if (d.pouziva && q && !q.SGUI) { if (confirm(d.chyba + '\n\nPokračovat se zastaveným GUI? Enigma se na chvíli vypne a pak zase naběhne.')) { q.SGUI = true; q.Presto = true; dkAkce(q); return } }
      z.className = d.chyba ? 'err' : 'ok'; z.textContent = d.chyba ? 'Nepovedlo se: ' + d.chyba : (d.log || []).join(' ') || 'Hotovo.';
      dkNacti()
    })
  }
  function dkSmart(x) {
    var z = $('dkz'); z.className = 's'; z.textContent = 'Zjišťuji stav disku ' + x.jmeno + '…';
    post('/disky/akce', { Co: 'smart', Dev: x.jmeno }, function (d) {
      if (!d || d.chyba) return hlaska(z, d);
      var s = d.smart, t = x.jmeno + ': ' + (s.zdravi === 'PASSED' || s.zdravi === 'OK' ? 'disk je v pořádku' : 'zdraví ' + s.zdravi);
      if (s.teplota) t += ', teplota ' + s.teplota; if (s.hodiny) t += ', v provozu ' + Number(s.hodiny).toLocaleString('cs-CZ') + ' h';
      if (s.realokovane) t += ', přemapované sektory ' + s.realokovane; if (s.cekajici) t += ', vadné čekající ' + s.cekajici;
      var spatne = (s.zdravi && s.zdravi !== 'PASSED' && s.zdravi !== 'OK' && s.zdravi.indexOf('neznámé') < 0) || +s.realokovane > 0 || +s.cekajici > 0;
      z.className = spatne ? 'err' : 'ok'; z.textContent = t + (spatne ? ' – disk může brzy selhat, zálohuj data.' : '.')
    })
  }
  $('dkn').onclick = function () { $('dkz').textContent = ''; dkNacti() };
  window.otevri_disky = function () { $('dkf').hidden = true; dkNacti(); get('/disky/uloha', {}, function (d) { if (d && d.bezi) dkSleduj(null) }) };
  window.spravaReset = function () { $('bsf').hidden = true; feedOveren = false; fsHotovo = false; EMU = []; eCile([]); $('eedw').hidden = true; $('elogt').hidden = true };
})();
