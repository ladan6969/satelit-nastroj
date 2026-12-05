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
      $('ipi').textContent = 'Přijímač ' + (IP.model || '?') + (IP.multi ? ', multiboot se ' + IP.sloty.length + ' sloty' : ', bez multibootu') + '. ' + (IP.disky.length ? 'Volné místo na disku/USB (pro image a zálohy): ' + IP.disky.map(function (x) { return x.cesta + ' ' + (x.volnoMB >= 1024 ? Math.round(x.volnoMB / 1024) + ' GB' : x.volnoMB + ' MB') }).join(', ') + '.' : 'Není připojený žádný disk ani USB flashka. Image se rozbalí do RAM přijímače (volno ' + velD(IP.ramMB) + '), když se tam vejde; vnitřní paměť (flash, volno ' + velD(IP.flashMB) + ') na to použít nejde, protože se při nahrání image celá přepisuje. Na zálohy a obnovu nastavení vlož USB flashku.');
      var s = $('izs'); s.innerHTML = '';
      IP.zipy.forEach(function (z) { var o = el('option', '', z.jmeno + ' (' + mb(z.vel) + ')'); o.value = z.jmeno; s.appendChild(o) });
      if (!IP.zipy.length) { var o = el('option', '', 'V přijímači žádný ZIP není (hledám v /media/*/images)'); o.value = ''; s.appendChild(o) }
      if (d.uloha && d.uloha.bezi) { $('iro').hidden = false; $('ipr').hidden = false; stav() }
      sloty(); onSloty(); onDistribuce(); zaloha(); nast(); kresliNep();
      // přehled v sekci Přijímač: sloty po nahrání/vyprázdnění (uživatel 28. 11.: „nahrál jsem img do slotu 2, ale v záložce Přijímač ho nevidím“)
      if (!$('pp').hidden && IP.multi) vykresliSloty($('pps'), $('ppz'), IP.sloty)
    }
  }
  // zasunuté, ale nepřipojené flashky (NTFS/exFAT bez ovladače): tlačítko Připojit – data zůstanou
  function kresliNep() {
    [].forEach.call(document.querySelectorAll('.nepd'), function (c) {
      c.innerHTML = ''; (IP && IP.nepripojene || []).forEach(function (n) {
        var r = el('div', 'var'); r.appendChild(document.createTextNode('Flashka ' + n.dev + ' (' + (n.typ || 'neznámý formát') + ', ' + velD(n.mb) + ') je zasunutá, ale přijímač ji nepřipojil. '));
        var b = el('button', '', 'Připojit flashku'); b.type = 'button'; b.style.marginLeft = '6px';
        var z = el('span', ''); z.style.marginLeft = '8px';
        b.onclick = function () { b.disabled = true; z.className = 's'; z.textContent = 'Připojuji' + (n.typ === 'ntfs' ? ' (případně doinstaluji ovladač NTFS)' : '') + '…';
          post('/img/disk', { Dev: n.dev }, function (d) { b.disabled = false; if (!d || d.chyba) { z.className = 'err'; z.textContent = (d && d.chyba) || 'Program neodpovídá.'; if (d && /poškozený/.test(d.chyba || '')) o.hidden = false; return } z.className = 'ok'; z.textContent = d.zprava; setTimeout(function () { info() }, 1500) }) };
        // poškozený NTFS: oprava přímo v přijímači (ntfsfix – soubory nemaže)
        var o = el('button', 'd', 'Opravit flashku'); o.type = 'button'; o.style.marginLeft = '6px'; o.hidden = true;
        o.onclick = function () {
          if (!confirm('Opravit NTFS na flashce ' + n.dev + ' nástrojem ntfsfix? Opraví záložní tabulku souborů a žurnál, soubory nemaže.')) return;
          o.disabled = true; z.className = 's'; z.textContent = 'Opravuji (případně doinstaluji ntfsfix)…';
          post('/img/disk', { Co: 'opravit', Dev: n.dev }, function (d) { o.disabled = false; if (!d || d.chyba) { z.className = 'err'; z.textContent = (d && d.chyba) || 'Program neodpovídá.'; return } z.className = 'ok'; z.textContent = d.zprava; setTimeout(function () { info() }, 1500) })
        };
        r.appendChild(b); r.appendChild(o); r.appendChild(z); c.appendChild(r)
      })
    })
  }
  function velD(mb) { mb = mb || 0; return mb >= 1024 ? (mb / 1024).toFixed(1).replace('.', ',') + ' GB' : mb + ' MB' }
  function ukaz(r) {
    RO = r; $('iro').hidden = false; $('ipr').hidden = true; $('ipv').textContent = '';
    var t = $('irt'); t.innerHTML = '';
    t.appendChild(el('div', '', r.nazev)); t.appendChild(el('div', 's', 'Složka ' + r.slozka + ': ' + r.kernel + ' + ' + r.rootfs + ' (' + mb(r.velikost) + ')' + (r.verze ? ' · ' + r.verze : '')));
    if (r.slozky && r.slozky.length > 1) t.appendChild(el('div', 'err', 'ZIP obsahuje image pro víc modelů (' + r.slozky.join(', ') + '), použije se ' + r.slozka + '.'));
    var m = $('irm'); m.className = r.modelSedi ? 'ok' : 'err'; m.textContent = r.modelText;
    $('irpl').hidden = r.modelSedi; $('irp').checked = false; misto(r);
    var sl = $('iss'); sl.innerHTML = ''; $('isl').hidden = !(IP && IP.multi);
    if (IP && IP.multi) {
      IP.sloty.forEach(function (x) { var o = el('option', '', 'Slot ' + x.cislo + ' – ' + (x.aktualni ? 'běžící: ' : '') + popisSlotu(x) + (x.usb && !x.aktualni && !x.usbok ? ' – na USB flashce, flashka není připojená' : (x.usb && !x.aktualni ? ' (na USB flashce)' : '') + (x.image && !x.aktualni ? ' (přepíše se)' : ''))); if (x.usb && !x.aktualni && !x.usbok) o.disabled = true; o.value = x.cislo; sl.appendChild(o) });
      // předvolit volný slot, jinak první neběžící
      var jiny = IP.sloty.filter(function (x) { return !x.aktualni && !x.image && !x.usb })[0] || IP.sloty.filter(function (x) { return !x.aktualni && !x.usb })[0] || IP.sloty.filter(function (x) { return !x.aktualni && x.usbok })[0]; if (jiny) sl.value = jiny.cislo; slot()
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
      if (x.usb) { var tu = el('span', 'tag usb', x.usbok || x.aktualni ? 'USB' : 'USB – flashka není připojená'); tu.title = 'Slot je na USB flashce (kernel i systém na jejích oddílech).'; r.appendChild(tu) }
      if (!x.aktualni && (!x.usb || x.usbok)) { var n = el('button', x.image ? 'm' : 'm', 'Nahrát image…'); n.type = 'button'; n.onclick = function () { doSlotu(x.cislo) }; r.appendChild(n) }
      if (!x.aktualni && x.image) {
        var b = el('button', 'd', 'Spustit tento slot'); b.type = 'button';
        b.onclick = function () {
          if (!confirm('Restartovat přijímač do slotu ' + x.cislo + ' (' + popisSlotu(x) + ')? Spojení se přeruší.')) return;
          post('/img/slot', { Slot: x.cislo }, function (d) { zpr.className = (!d || d.chyba) ? 'err' : 'ok'; zpr.textContent = !d ? 'Program neodpovídá.' : (d.chyba || d.zprava) })
        };
        r.appendChild(b);
        if (x.usb && !x.usbok) { u.appendChild(r); return }
        var v = el('button', 'm mx', 'Vyprázdnit'); v.type = 'button';
        v.onclick = function () {
          if (!confirm('Smazat image ' + popisSlotu(x) + ' ze slotu ' + x.cislo + '? Slot zůstane prázdný, nastavení a pluginy v něm se ztratí.')) return;
          zpr.className = 's'; zpr.textContent = 'Vyprazdňuji slot ' + x.cislo + '…';
          post('/img/slot/vyprazdnit', { Slot: x.cislo }, function (d) {
            if (!d || d.chyba) { zpr.className = 'err'; zpr.textContent = (d && d.chyba) || 'Program neodpovídá.'; return }
            var cekej = function () { jq('/img/uloha', null, function (u) { if (u && u.bezi) return setTimeout(cekej, 1000); zpr.className = u && u.chyba ? 'err' : 'ok'; zpr.textContent = u && u.chyba ? 'Nepovedlo se: ' + u.chyba : 'Slot ' + x.cislo + ' je prázdný.'; info() }) };
            cekej()
          })
        };
        r.appendChild(v)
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
    radek('Model', (d.nazev ? d.nazev + (d.model ? ' (' + d.model + ')' : '') : (d.model || '?')) + ' · ' + ip);
    radek('Image', d.image || '?');
    var dr = radek('Disky', 'Načítám…'), mb = radek('Multiboot', 'Zjišťuji, co je ve slotech…');
    jq('/img/info', null, function (x) {
      if (!x || x.chyba) { mb.lastChild.textContent = (x && x.chyba) || 'Nepodařilo se zjistit.'; dr.lastChild.textContent = ''; return }
      IP = x.prijimac; kresliNep();
      dr.lastChild.textContent = (IP.disky.length ? IP.disky.map(function (k) { return k.cesta + ' – volno ' + velD(k.volnoMB) }).join(', ') : 'žádný disk ani USB') + ' · vnitřní paměť (flash) volno ' + velD(IP.flashMB) + ' · RAM volno ' + velD(IP.ramMB);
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
  function misto(r) { var m = $('irmi'); m.className = r.mistoOK ? 'ok' : 'err'; m.textContent = r.mistoText || ''; $('ifl').disabled = !r.mistoOK }
  $('irmz').onclick = function () {
    var m = $('irmi'); m.className = 's'; m.textContent = 'Kontroluji místo v přijímači…';
    fetch('/img/misto?t=' + T).then(function (r) { return r.json() }).catch(function () { return null }).then(function (d) {
      if (!d || d.chyba) { m.className = 'err'; m.textContent = (d && d.chyba) || 'Program neodpovídá.'; return }
      RO = d; misto(d)
    })
  };
  $('ifl').onclick = function () {
    if (!RO) return;
    var nn = $('inn').checked, v = { Slot: IP && IP.multi ? +$('iss').value : 0, Restart: $('irs').checked && !$('irs').disabled, Nanecisto: nn, CiziModel: $('irp').checked, Obnovit: $('izob').checked, ObnovitPluginy: $('izobp').checked };
    if (!RO.modelSedi && !v.CiziModel) return chyba($('ipv'), 'Image se nepodařilo ověřit pro tento přijímač. Zaškrtni potvrzení, jen když víš, že je správný.');
    var kam = IP && IP.multi ? 'slotu ' + v.Slot : 'přijímače (přepíše běžící systém)';
    if (!nn && !confirm('Opravdu nahrát ' + RO.nazev + ' do ' + kam + '? Všechno v něm se přepíše.')) return;
    ukazPrubeh($('ifl').parentNode);
    post('/img/flash', v, function (d) { if (!d || d.chyba) return chyba($('ipv'), (d && d.chyba) || 'Program neodpovídá.'); stav() })
  };
  // průběh hned pod tlačítkem, kterým se akce spustila (uživatel 28. 11.: průběh zálohy skočil až pod Image z internetu)
  function ukazPrubeh(za) {
    var r = $('ipr'); if (za && za.parentNode) { za.parentNode.insertBefore(r, za.nextSibling); r.style.cssText = 'margin-top:12px;box-shadow:none;border:1px solid #d9e0ea' }
    r.hidden = false; $('ipv').textContent = ''; setTimeout(function () { r.scrollIntoView({ behavior: 'smooth', block: 'nearest' }) }, 50)
  }
  function stav() {
    clearTimeout(tm);
    jq('/img/uloha', null, function (d) {
      if (!d) return;
      $('ipk').textContent = d.krok || ''; $('ipc').style.width = (d.pct || 0) + '%';
      var u = $('ipl'); u.innerHTML = ''; (d.log || []).forEach(function (t) { u.appendChild(el('li', '', t)) }); u.scrollTop = u.scrollHeight;
      if (d.bezi) { tm = setTimeout(stav, 1000); return }
      var v = $('ipv'); if (d.chyba) { chyba(v, d.chyba); PCZ = null } else if (d.hotovo) { v.className = 'ok'; v.textContent = 'Hotovo.'; if (PCZ) ulozPC() }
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
    IP.sloty.forEach(function (x) { var o = el('option', '', 'Slot ' + x.cislo + ' – ' + (x.aktualni ? 'běžící: ' : '') + popisSlotu(x) + (x.usb && !x.aktualni && !x.usbok ? ' – na USB flashce, flashka není připojená' : (x.usb && !x.aktualni ? ' (na USB flashce)' : '') + (x.image && !x.aktualni ? ' (přepíše se)' : ''))); if (x.usb && !x.aktualni && !x.usbok) o.disabled = true; o.value = x.cislo; s.appendChild(o) });
    var v = IP.sloty.filter(function (x) { return !x.aktualni && !x.image && !x.usb })[0] || IP.sloty.filter(function (x) { return !x.aktualni && !x.usb })[0] || IP.sloty.filter(function (x) { return !x.aktualni && x.usbok })[0]; if (v) s.value = v.cislo; onSlot()
  }
  function onSlot() { var x = IP && IP.sloty.filter(function (s) { return s.cislo === +$('ios').value })[0]; $('iors').disabled = !x || x.aktualni; $('iorsl').hidden = !IP || !IP.multi }
  $('ios').onchange = function () { onSlot(); onMisto() };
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
    x.soubory.forEach(function (s, i) { var o = el('option', '', s.nazev + (s.datum ? ' · ' + datumOn(s.datum) : '') + (s.vel ? ' · ' + velMB(s.vel) : '') + (i === 0 ? ' · nejnovější' : '')); o.value = i; f.appendChild(o) }); onMisto(); rcNacti()
  }
  function vybrany() { var x = ON && ON[+$('iov').value]; return x && x.soubory[+$('iof').value] }
  function onMisto() {
    var s = vybrany(), m = $('iom'); if (!s) return; m.className = 's'; m.textContent = 'Kontroluji místo v přijímači…';
    fetch('/img/online/misto?t=' + T + '&vel=' + (s.vel || 0) + '&slot=' + (IP && IP.multi ? $('ios').value : 0)).then(function (r) { return r.json() }).catch(function () { return null }).then(function (d) {
      if (!d || d.chyba) { m.className = 'err'; m.textContent = (d && d.chyba) || 'Program neodpovídá.'; return }
      if (d.primo) { m.className = 'ok'; m.textContent = 'Disk ani flashka nejsou potřeba: slot neběží, image se nahraje přímo z počítače do slotu (počítač ho stáhne, přijímač ho rozbalí rovnou do slotu). Obnova nastavení bez flashky nejde.'; $('ionb').disabled = false; return }
      if (d.pamet) { m.className = 'ok'; m.textContent = 'Disk ani USB flashka není, ale image se vejde do paměti přijímače: rozbalí se do RAM (' + d.disk + ', potřeba asi ' + d.potrebaMB + ' MB, volno ' + d.ramMB + ' MB). Obnova nastavení po nahrání bez flashky nejde.'; $('ionb').disabled = false }
      else if (d.disk) { m.className = 'ok'; m.textContent = 'Místo je: image se rozbalí na ' + d.disk + ' (potřeba asi ' + d.potrebaMB + ' MB).'; $('ionb').disabled = false }
      else { m.className = 'err'; m.textContent = 'V přijímači není místo (potřeba asi ' + d.potrebaMB + ' MB' + (d.disky.length ? ', volno jen ' + d.disky.map(function (k) { return k.cesta + ' ' + k.volnoMB + ' MB' }).join(', ') : ', žádný disk ani USB') + ', v paměti volno ' + d.ramMB + ' MB; vnitřní paměť použít nejde, image ji celou přepisuje). ' + (IP && IP.nepripojene && IP.nepripojene.length ? 'Flashka je zasunutá, ale nepřipojená – připoj ji tlačítkem Připojit flashku v sekci Nahrát image ze ZIPu. Nebo vlož' : 'Vlož') + ' do přijímače USB flashku s aspoň ' + d.potrebaMB + ' MB volného místa a klikni na Zkontrolovat místo znovu.'; $('ionb').disabled = true }
    })
  }
  // RECOVERY_V1: u starého image (ofgwrite běžící systém nezapíše) nabídnout obnovu z USB přes bootloader
  var RC = null;
  function rcNacti() {
    var s = vybrany(), b = $('irc'); b.hidden = true; RC = null; if (!s) return;
    fetch('/img/online/recovery?t=' + T + '&odkaz=' + encodeURIComponent(s.odkaz)).then(function (r) { return r.json() }).catch(function () { return null }).then(function (d) {
      if (!d || d.chyba || !d.dostupne || !d.staryOfgwrite || s !== vybrany()) return;
      RC = d; b.hidden = false;
      $('irct').textContent = 'Tento přijímač má starý image a ofgwrite ' + (d.ofgwrite || '?') + ' – zápis do běžícího systému by skončil chybou „Error switching runmode“. K vybranému image je obnova z USB (' + d.nazev + ', ' + d.velMB + ' MB): program ji nahraje do kořene FAT32 flashky v přijímači. Nahrání pak spustí člověk u přijímače: vypnout, podržet tlačítko standby na přijímači a zapnout (na displeji „Updt“), na televizi vybrat Recovery From USB. Přepíše se celá vnitřní paměť – systém, nastavení, kanály i multiboot.';
      var sel = $('ircd'); sel.innerHTML = '';
      (d.disky || []).forEach(function (k) { var o = el('option', '', k.cesta + ' (FAT32, volno ' + k.volnoMB + ' MB)'); o.value = k.cesta; sel.appendChild(o) });
      if (!(d.disky || []).length) { var o = el('option', '', 'V přijímači není připojená FAT32 flashka'); o.value = ''; sel.appendChild(o) }
      $('ircb').disabled = !(d.disky || []).length
    })
  }
  $('ircb').onclick = function () {
    var s = vybrany(), z = $('ircz'), disk = $('ircd').value; if (!s || !RC || !disk) return;
    if (!confirm('Stáhnout ' + RC.nazev + ' (' + RC.velMB + ' MB) a nahrát obnovu do kořene flashky ' + disk + '? Na přijímači se zatím nic nepřepíše – to až u přijímače přes Recovery From USB.')) return;
    z.textContent = ''; ukazPrubeh(z);
    post('/img/online/recovery/priprav', { Odkaz: s.odkaz, Disk: disk }, function (d) { if (!d || d.chyba) { $('ipr').hidden = true; return chyba(z, (d && d.chyba) || 'Program neodpovídá.') } stav() })
  };
  $('iod').onchange = onSeznam; $('iov').onchange = onVerze; $('iof').onchange = function () { onMisto(); rcNacti() }; $('iomz').onclick = onMisto;
  $('ionb').onclick = function () {
    var s = vybrany(), z = $('ionz'); if (!s) return chyba(z, 'Vyber image.');
    var nn = $('ionn').checked, multi = IP && IP.multi, slot = multi ? +$('ios').value : 0;
    var x = multi && IP.sloty.filter(function (q) { return q.cislo === slot })[0];
    var kam = multi ? 'slotu ' + slot + (x && x.image ? ' (teď ' + popisSlotu(x) + ' – přepíše se)' : '') + (x && x.aktualni ? ' – BĚŽÍCÍ SYSTÉM' : '') : 'přijímače (přepíše běžící systém)';
    if (!nn && !confirm('Stáhnout ' + s.nazev + ' a nahrát ho do ' + kam + '?')) return;
    z.textContent = ''; ukazPrubeh($('ionz'));
    post('/img/online/flash', { Odkaz: s.odkaz, Slot: slot, Restart: $('iors').checked && !$('iors').disabled, Nanecisto: nn, Obnovit: $('ioob').checked, ObnovitPluginy: $('ioobp').checked }, function (d) { if (!d || d.chyba) { $('ipr').hidden = true; return chyba(z, (d && d.chyba) || 'Program neodpovídá.') } stav() })
  };
  function doSlotu(n) {
    ukazView('image');
    setTimeout(function () { if (IP && IP.multi) { $('ios').value = n; onSlot() } $('ion').scrollIntoView({ behavior: 'smooth' }) }, 50)
  }
  // ── záloha image ──
  function zaloha() {
    var s = $('izsl'); s.innerHTML = '';
    $('izss').hidden = !(IP && IP.multi);
    var dk = IP && IP.disky && IP.disky.length; $('izkbl').hidden = !dk; if (!dk) document.querySelector('input[name=izk][value=pc]').checked = true;
    if (dk) $('izkb').textContent = 'Na disk přijímače (' + IP.disky.map(function (x) { return x.cesta }).join(', ') + ')';
    if (IP && IP.multi) IP.sloty.filter(function (x) { return x.image }).forEach(function (x) { var o = el('option', '', 'Slot ' + x.cislo + ' – ' + popisSlotu(x) + (x.aktualni ? ' (běží)' : '') + (x.usb ? ' – na USB flashce, zálohu zatím neumíme' : '')); o.value = x.cislo; if (x.usb) o.disabled = true; if (x.aktualni) o.selected = true; s.appendChild(o) });
    var l = $('izl'); l.innerHTML = ''; l.className = '';
    var zal = (IP && IP.zipy || []).filter(function (z) { return jeZaloha(z.jmeno) }); $('izsvl').hidden = !zal.length;
    if (zal.length) $('izsv').textContent = 'Smazat všechny zálohy image v přijímači (' + zal.length + ', ' + Math.round(zal.reduce(function (a, z) { return a + z.vel }, 0) / 1048576) + ' MB)';
    if (!IP || !IP.zipy.length) { l.className = 's'; l.textContent = 'Na disku přijímače (/media/*/images) žádný ZIP není.'; return }
    IP.zipy.slice().sort(function (a, b) { return a.jmeno < b.jmeno ? 1 : -1 }).forEach(function (z) {
      var r = el('div', 'slr'); var jm = z.jmeno.split('/').pop();
      r.appendChild(el('span', 'si', jm)); r.appendChild(el('span', 's', Math.round(z.vel / 1048576) + ' MB'));
      var a = el('a', 'm', 'Stáhnout'); a.href = '/img/zip/stahnout?t=' + T + '&cesta=' + encodeURIComponent(z.jmeno); a.setAttribute('download', jm);
      a.style.cssText = 'text-decoration:none;border:1px solid #c3cfde;border-radius:6px;padding:4px 10px;font-size:.85rem;color:#1d3554;background:#fff'; r.appendChild(a);
      var d = el('button', 'm mx', 'Smazat'); d.type = 'button';
      d.onclick = function () { if (!jeZaloha(z.jmeno) && !confirm('Smazat ' + jm + ' z přijímače? Není to záloha, ale stažený image.')) return; post('/img/zip/smazat', { Cesta: z.jmeno }, function (x) { if (!x || x.chyba) return chyba($('izz'), (x && x.chyba) || 'Program neodpovídá.'); $('izz').className = 'ok'; $('izz').textContent = 'Smazáno.'; info() }) };
      r.appendChild(d); l.appendChild(r)
    })
  }
  // zálohy image (z programu i z menu přijímače) mají v názvu „backup“ – mažou se jedním kliknutím (uživatel 28. 11.)
  function jeZaloha(c) { return /backup/i.test(c.split('/').pop()) }
  $('izsv').onclick = function () {
    var zal = (IP && IP.zipy || []).filter(function (z) { return jeZaloha(z.jmeno) }), n = 0, chyb = 0, b = this; if (!zal.length) return;
    b.disabled = true; $('izz').className = 's'; $('izz').textContent = 'Mažu zálohy…';
    zal.forEach(function (z) { post('/img/zip/smazat', { Cesta: z.jmeno }, function (x) { n++; if (!x || x.chyba) chyb++; if (n === zal.length) { b.disabled = false; $('izz').className = chyb ? 'err' : 'ok'; $('izz').textContent = chyb ? 'Některé zálohy nejde smazat (' + chyb + ').' : 'Smazáno: ' + (zal.length === 1 ? '1 záloha' : zal.length < 5 ? zal.length + ' zálohy' : zal.length + ' záloh') + '.'; info() } }) })
  };
  // záloha do počítače: kam uložit se ptá hned po kliknutí (okno Uložit jako – Chrome/Edge), hotový ZIP se tam zapíše sám;
  // prohlížeč bez tohoto okna (Firefox) dostane po dokončení tlačítko ke stažení
  var PCZ = null;
  function navrhJmena(slot) {
    var x = IP && IP.multi && IP.sloty.filter(function (q) { return q.cislo === slot })[0], d = new Date(), p = function (n) { return ('0' + n).slice(-2) };
    var im = x && x.image ? x.image.replace(/\s+/g, '-') : 'image';
    return (im + '-' + (IP && IP.model || 'prijimac') + '-backup-' + d.getFullYear() + p(d.getMonth() + 1) + p(d.getDate()) + '_' + p(d.getHours()) + p(d.getMinutes()) + '_usb.zip').replace(/[^A-Za-z0-9._-]/g, '')
  }
  function spustZalohu(slot, naPC, handle) {
    $('izz').textContent = ''; PCZ = naPC ? { handle: handle } : null; ukazPrubeh($('izb').parentNode);
    if (naPC) $('ipv').textContent = handle ? 'Uloží se do: ' + handle.name : '';
    post('/img/zaloha', { Slot: slot, NaPC: naPC }, function (d) { if (!d || d.chyba) { $('ipr').hidden = true; PCZ = null; return chyba($('izz'), (d && d.chyba) || 'Program neodpovídá.') } stav() })
  }
  function nabidniStazeni(text) {
    var v = $('ipv'); v.className = 'ok'; v.textContent = text + ' ';
    var a = el('a', '', 'Uložit zálohu do počítače'); a.href = '/img/pczaloha?t=' + T; a.setAttribute('download', '');
    a.style.cssText = 'display:inline-block;margin-left:6px;text-decoration:none;border:1px solid #1763b8;border-radius:6px;padding:5px 12px;background:#1763b8;color:#fff'; v.appendChild(a)
  }
  function ulozPC() {
    var h = PCZ && PCZ.handle, v = $('ipv'); PCZ = null;
    if (!h) { nabidniStazeni('Záloha je hotová.'); return }
    v.className = 's'; v.textContent = 'Ukládám zálohu do ' + h.name + '…';
    h.createWritable().then(function (w) {
      return fetch('/img/pczaloha?t=' + T).then(function (r) { if (!r.ok) throw new Error('záloha už v programu není'); return r.body.pipeTo(w) })
    }).then(function () { post('/img/pczaloha', {}, function () { }); v.className = 'ok'; v.textContent = 'Záloha je uložená: ' + h.name + '.' })
      .catch(function (e) { nabidniStazeni('Do zvoleného místa to nešlo uložit (' + (e && e.message || e) + ').') })
  }
  $('izb').onclick = function () {
    var slot = IP && IP.multi ? +$('izsl').value : 0, naPC = document.querySelector('input[name=izk]:checked').value === 'pc';
    if (!naPC) { spustZalohu(slot, false, null); return }
    if (!window.showSaveFilePicker) { spustZalohu(slot, true, null); $('ipv').textContent = 'Po dokončení se ukáže tlačítko pro uložení zálohy.'; return }
    window.showSaveFilePicker({ suggestedName: navrhJmena(slot), types: [{ description: 'ZIP s image', accept: { 'application/zip': ['.zip'] } }] })
      .then(function (h) { spustZalohu(slot, true, h) }, function (e) { if (e && e.name === 'AbortError') return; spustZalohu(slot, true, null) })
  };
  // ── záloha nastavení a pluginů ──
  function nast() {
    var dk = IP && IP.disky && IP.disky.length; $('inkbl').hidden = !dk; $('infn').hidden = !dk; if (!dk) document.querySelector('input[name=ink][value=pc]').checked = true;
    jq('/img/nast/seznam', null, function (d) {
      var l = $('inl'); l.innerHTML = ''; l.className = '';
      if (!d || d.chyba) { l.className = 'err'; l.textContent = (d && d.chyba) || 'Program neodpovídá.'; return }
      var ma = d.zalohy.some(function (z) { return z.hlavni });
      ['io', 'iz'].forEach(function (p) { $(p + 'ob').disabled = !ma; if (!ma) $(p + 'ob').checked = false; $(p + 'ob').parentNode.title = ma ? '' : 'Nejdřív vytvoř zálohu nastavení' });
      if (!d.zalohy.length) { l.className = 's'; l.textContent = 'V přijímači zatím žádná záloha nastavení není.'; return }
      d.zalohy.forEach(function (z) {
        var r = el('div', 'slr'), cs = z.cesta.split('/'), jm = cs[2] + ' · ' + cs[4];
        // VZHLED_V2: hlavní údaj datum a velikost, název souboru drobně pod ním (celá cesta po najetí myší)
        var t = el('span', 'si'); t.title = z.cesta; r.appendChild(t);
        t.appendChild(el('b', '', datumOn(z.cas) + ' · ' + (z.vel >= 1048576 ? Math.round(z.vel / 1048576) + ' MB' : Math.max(1, Math.round(z.vel / 1024)) + ' kB')));
        var dv = el('div', 's', jm); dv.style.cssText = 'font-size:.8rem;overflow:hidden;text-overflow:ellipsis;white-space:nowrap'; t.style.minWidth = '0'; t.appendChild(dv);
        if (z.hlavni) r.appendChild(el('span', 'tag', 'aktuální'));
        var a = el('a', 'm', 'Stáhnout'); a.href = '/img/zip/stahnout?t=' + T + '&cesta=' + encodeURIComponent(z.cesta); a.setAttribute('download', z.cesta.split('/').pop());
        a.style.cssText = 'text-decoration:none;border:1px solid #c3cfde;border-radius:6px;padding:4px 10px;font-size:.85rem;color:#1d3554;background:#fff'; r.appendChild(a);
        var o = el('button', 'm', 'Obnovit'); o.type = 'button';
        o.onclick = function () {
          var pl = $('inpl').checked;
          if (!confirm('Obnovit nastavení' + (pl ? ' a pluginy' : '') + ' ze zálohy ' + jm + '? GUI se zastaví, nastavení se přepíše a přijímač se restartuje.')) return;
          ukazPrubeh($('inb').parentNode);
          post('/img/nast/obnovit', { Cesta: z.cesta, Pluginy: pl }, function (x) { if (!x || x.chyba) { $('ipr').hidden = true; return chyba($('inz'), (x && x.chyba) || 'Program neodpovídá.') } stav() })
        };
        r.appendChild(o);
        var m = el('button', 'm mx', 'Smazat'); m.type = 'button';
        m.onclick = function () { if (!confirm('Smazat zálohu ' + jm + '?')) return; post('/img/nast/smazat', { Cesta: z.cesta }, function (x) { if (!x || x.chyba) return chyba($('inz'), (x && x.chyba) || 'Program neodpovídá.'); $('inz').className = 'ok'; $('inz').textContent = 'Smazáno.'; nast() }) };
        r.appendChild(m); l.appendChild(r)
      })
    })
  }
  // záloha nastavení: do počítače (zeptá se kam, jako záloha image) nebo na disk přijímače
  function spustNast(naPC, handle) {
    $('inz').textContent = ''; PCZ = naPC ? { handle: handle } : null; ukazPrubeh($('inb').parentNode);
    if (naPC && handle) $('ipv').textContent = 'Uloží se do: ' + handle.name;
    post('/img/nast/zaloha', { NaPC: naPC }, function (d) { if (!d || d.chyba) { $('ipr').hidden = true; PCZ = null; return chyba($('inz'), (d && d.chyba) || 'Program neodpovídá.') } stav() })
  }
  $('inb').onclick = function () {
    var naPC = document.querySelector('input[name=ink]:checked').value === 'pc';
    if (!naPC) { spustNast(false, null); return }
    if (!window.showSaveFilePicker) { spustNast(true, null); return }
    var d = new Date(), p = function (n) { return ('0' + n).slice(-2) };
    window.showSaveFilePicker({ suggestedName: 'enigma2settingsbackup-' + ((IP && IP.model) || 'prijimac') + '-' + d.getFullYear() + p(d.getMonth() + 1) + p(d.getDate()) + '_' + p(d.getHours()) + p(d.getMinutes()) + '.tar.gz', types: [{ description: 'Záloha nastavení', accept: { 'application/gzip': ['.gz'] } }] })
      .then(function (h) { spustNast(true, h) }, function (e) { if (e && e.name === 'AbortError') return; spustNast(true, null) })
  };
  $('inob2').onclick = function () {
    var f = $('inof').files[0], z = $('inz'); if (!f) return chyba(z, 'Vyber soubor se zálohou nastavení (.tar.gz).');
    var pl = $('inpl').checked;
    if (!confirm('Obnovit nastavení' + (pl ? ' a pluginy' : '') + ' ze souboru ' + f.name + '? GUI se zastaví, nastavení se přepíše a přijímač se restartuje.')) return;
    var fd = new FormData(); fd.append('soubor', f); fd.append('pluginy', pl ? '1' : '0'); z.className = 's'; z.textContent = 'Nahrávám ' + f.name + '…';
    fetch('/img/nast/obnovitpc?t=' + T, { method: 'POST', body: fd }).then(function (r) { return r.json() }).then(function (d) { if (!d || d.chyba) return chyba(z, (d && d.chyba) || 'Program neodpovídá.'); z.textContent = ''; ukazPrubeh($('inb').parentNode); stav() }).catch(function () { chyba(z, 'Program neodpovídá.') })
  };
  $('infn').onclick = function () {
    var f = $('inf').files[0], z = $('inz'); if (!f) return chyba(z, 'Vyber soubor enigma2settingsbackup.tar.gz.');
    var fd = new FormData(); fd.append('soubor', f); z.className = 's'; z.textContent = 'Nahrávám ' + f.name + '…';
    fetch('/img/nast/nahrat?t=' + T, { method: 'POST', body: fd }).then(function (r) { return r.json() }).then(function (d) { if (!d || d.chyba) return chyba(z, (d && d.chyba) || 'Program neodpovídá.'); z.className = 'ok'; z.textContent = d.zprava; nast() }).catch(function () { chyba(z, 'Program neodpovídá.') })
  };
  ['io', 'iz'].forEach(function (p) { $(p + 'ob').onchange = function () { $(p + 'obpl').hidden = !$(p + 'ob').checked }; $(p + 'obpl').hidden = true });
  var hotovo = false;
  window.otevri_prijimac = function () { if (IP) info() };
  window.otevri_image = function () { if (!hotovo) { hotovo = true; info() } };
  var puv = window.spravaReset;
  window.spravaReset = function () { if (puv) puv(); hotovo = false; RO = null; $('iro').hidden = true; onDist = false; ON = null };
})();
