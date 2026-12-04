# E2 Studio

Autor: Ladislav Rybníček (GitHub: [ladan6969](https://github.com/ladan6969)) · licence [MIT](LICENSE)

Program pro Windows na správu satelitního přijímače s Enigma2 (OpenATV, OpenPLi…) z jednoho místa. Je to jedno `.exe`
bez instalace. Po spuštění se otevře okno v prohlížeči a program se k přijímači připojí přes SSH jako root.

Dnes umí:

- **Připojení**: hledání přijímačů ve všech místních sítích (s názvem a modelem z OpenWebif nebo z dřívějšího
  připojení), průběh po krocích (SSH · telnet · FTP · web), přihlášení heslem i vlastním SSH klíčem (uložení do
  přijímače, odebrání), při špatném hesle návod, kde ho nastavit podle image; model, image a IP vlevo dole;
  Odpojit, Restart GUI a Restart přijímače v levém panelu
- **Image**: openATV, OpenPLi, OpenViX a další z rodiny OE-Alliance – program pozná, co běží, a přizpůsobí nabídku
- **Jazyk**: čeština a slovenština, přepnutí i za běhu (bez ztráty rozdělané práce)
- **Pomocník v přijímači**: malý plugin, přes který program ovládá Enigmu přímo (Fast Scan bez uspání, okamžité
  načtení přehledů, automatický DiSEqC, hledání, CI sloty); nic neposlouchá na síti
- **Fast Scan**: instalace pluginu, volby jako v menu přijímače, spuštění skenu přes pohotovost (12 poskytovatelů na
  19,2°E, 23,5°E a 0,8°W), oprava názvů přehledů Skylink → CANAL+
- **Picony**: aktuální vydání [picons/picons](https://github.com/picons/picons), styly a velikosti, bílé pozadí, jen
  naladěné kanály, vestavěná loga chybějících kanálů, picony s názvem kanálu, záloha a vrácení; po připojení upozornění na novější vydání
  (počet kanálů jen s piconem s názvem) a aktualizace jedním klikem se stejnými volbami
- **OSCam / NCam**: jména kanálů do `oscam.srvid` / `srvid2`, záloha a vrácení
- **Editor kanálů**: přehledy TV/rádio, pořadí, přejmenování, přidání z lamedb, oddělovače; záloha celého seznamu do
  počítače (ZIP: lamedb, přehledy, satellites.xml) a obnova z něj i z balíčků seznamů (Vhannibal…), s vrácením;
  podle e2 SAT Editoru: kontrola všech přehledů (chybějící kanály, duplicity) s odebráním, řazení (název, poskytovatel,
  družice – mezi oddělovači), výběr více kanálů (Ctrl/Shift) a kopírování do jiného přehledu, vlastní picon kanálu
  (PNG/JPG zmenšený na velikost piconů, aktualizace piconů ho nepřepíše, odebrání vrátí původní); přidání kanálů
  i z jiného přehledu (s jeho názvem), jednotlivě nebo všechny zobrazené, bez duplicit
- **Tunery a družice** (Přijímač): jednoduchý režim jako v přijímači – nepoužito, jedna družice, toneburst, DiSEqC A/B a
  A/B/C/D s družicemi ze satellites.xml, **automatický DiSEqC** (přijímač sám zjistí družice na vstupech), kombinované
  tunery DVB-S2/C/T2 (kabel, pozemní – oblast, napájení antény 5 V); pokročilé režimy a propojené tunery FBC jen ke čtení;
  zápis při zastaveném GUI
- **Hledání kanálů** (Ladění): automatické hledání všech tunerů jako v přijímači, výchozí bez mazání stávajících
  kanálů, záloha seznamu předem
- **Stav softcamu** (Emulátory): co běží a jak dlouho, verze, čtečky a klienti z webif OSCamu/NCamu i CCcamu, CI sloty; restart s ověřením
  nového procesu; obnova nastavení softcamu do zvolené složky (záloha z jiného přijímače)
- **Picony**: nabídka i nových složek (vnitřní paměť, disky), rozměr piconů přes hexdump
- **Heslo root** (Přijímač): změna – staré heslo se ověří přihlášením, nové 2× (chpasswd/passwd), ověří se a program ho
  hned používá
- **Rodičovský zámek a PIN** (Přijímač): zámek kanálů a zámek menu po částech (třeba jen Nastavení), stejný
  mechanismus v openATV, OpenPLi i OpenViX
- **Disky** (Přijímač): přehled disků a oddílů, připojení (i natrvalo přes fstab podle UUID), odpojení, formátování
  (ext4, FAT32, exFAT), záloha fstab
- **Vyprázdnit slot** (neběžící): naformátuje oddíl / smaže podsložku, vynuluje začátek kernelu; přehled slotů se obnovuje
  i v sekci Přijímač
- **Image do neběžícího slotu bez flashky**: u multibootu (eMMC) se image nahraje přímo z počítače – slot se naformátuje
  (nebo se smaže jeho podsložka linuxrootfsN), rootfs teče přes SSH do `bzip2 -dc | tar x`, kernel `dd` + kontrola md5
- **Záloha nastavení** i do počítače (okno se zeptá kam) a obnova ze souboru v počítači bez disku
- **opkg**: výpadek jednoho feedu ani chybějící balík nezastaví celou instalaci – přeskočí se a vypíše
- **Uvolnit vnitřní paměť** (Přijímač): pluginy z Extensions a picony na disk/USB s odkazem na původním místě, po
  jednom nebo vše najednou, s vrácením; jen to, bez čeho Enigma2 vždy naběhne (ne systém, skiny, OpenWebif ani pluginy,
  na které odkazuje systém nebo skin); na FAT/exFAT jen picony
- **Soubory**: dvoupanelový správce jako v DCC – počítač ↔ přijímač (SFTP), kopírování složek s průběhem,
  mazání, přejmenování, úprava textových souborů
- **Pluginy a softcamy**: hledání ve feedu po kategoriích (Rozšíření, Systémové, Skiny, Softcamy…), instalace a odinstalace, softcam feed, přepnutí a restart softcamu,
  nahrání emulátoru nebo .ipk z počítače (s kontrolou procesoru) a jeho smazání
- **Archiv CZSK**: instalace podle oficiálního návodu (poslední verze z github.com/archivczsk) a doporučené součásti
  ServiceApp + exteplayer3, SubsSupport, vylepšený exteplayer3 (skyjet18, podle procesoru), curl; restart GUI
- **Emulátory**: úprava konfigurace OSCamu/NCamu se zálohou původního souboru, log; jména kanálů pro OSCam (oscam.srvid/srvid2) s vrácením; uložení celého nastavení
  softcamu do počítače (ZIP s plnou cestou) a obnova z něj, i do čerstvého image; smazání souboru konfigurace
- **Převod mezi emulátory**: CCcam ↔ newcamd ↔ OSCam ↔ NCam (C:/N:/F: ↔ oscam.server/.user), OSCam → CCcam
  najednou ze .server i .user, kontrola portu pro kamarády (oscam.conf × CCcam, kdo port drží)
- **Obnova emulátorů ze starých záloh**: ZIP, RAR, TAR, TAR.GZ, TAR.BZ2 i celá záloha image (vnořený rootfs se čte
  proudem) – emulátory a jejich nastavení po skupinách; balíček z jiného image (chybí libcrypto/libc) program vysvětlí
- **Image z internetu**: jako Flash Online v přijímači – openATV, OpenPLi, OpenViX, OpenBH, OpenHDF, OpenSPA, TeamBlue
  podle modelu (seznamy images.mynonpublic.com a OpenATV/FlashImage), výběr slotu, kontrola místa (výzva k vložení
  USB flashky, kontrola i hned po načtení ZIPu z počítače či přijímače; bez disku se image rozbalí do RAM, když
  se vejde – ofgwrite ho z /tmp zapsat umí); přehled multiboot slotů s obsahem hned po připojení, spuštění jiného slotu;
  sloty na USB; u starých image obnova z USB (recovery – do přijímače jen ZIP)
- **Záloha image**: jako Software → Záloha image (kernel dd, rootfs tar + bzip2/pbzip2, ZIP se složkou modelu podle
  /usr/lib/enigma.info), běžící systém i jiný slot – rovnou do počítače (přijímač jen posílá tar | bzip2 přes SSH,
  okno se zeptá, kam uložit, bez disku/flashky) nebo na disk přijímače; průběh pod tlačítkem; mazání záloh jedním kliknutím i všech najednou
- **Záloha nastavení a pluginů**: jako Software → Zálohovat nastavení (enigma2settingsbackup.tar.gz v
  /media/…/backup_<distro>_<model>, seznam doinstalovaných pluginů), obnova do běžícího systému, stažení/nahrání,
  po nahrání image automatická obnova v novém image (FastRestore)
- **Image**: nahrání zálohy image ze ZIPu (z počítače nebo už uloženého v přijímači) přes ofgwrite – kontrola
  modelu a místa, výběr slotu u multibootu a restart do něj, zkouška nanečisto (`ofgwrite -n`)
- **Čerstvý image**: když root nemá heslo a jde jen telnet, program heslo nastaví přes telnet a připojí se
- **Terminál**: SSH s xterm.js přímo v okně programu
- **Samoaktualizace**: podle `version.json` z GitHub Releases i ze záložního ladan.cz (souběžně, vyhrává novější),
  ověření SHA256; verze pro Windows 7/8 podle `version_win7.json`

Navazuje na program *CANAL+ a picony* (`canalplus-picony.exe`, verze do 0.3.3).

## Sestavení

Potřebuje Go 1.22 nebo novější.

```sh
./sestavit.sh      # dist/e2studio.exe + dist/e2studio-win7.exe
go test ./...
```

### Windows 7 a 8

Go od verze 1.21 Windows 7/8 nepodporuje, proto `sestavit.sh` staví ještě `dist/e2studio-win7.exe` pomocí Go 1.20
(dočasný `go_win7.mod` s `go 1.20`). Ta se aktualizuje z `version_win7.json`. Kód proto nesmí používat novinky
z Go 1.21+ (`min`, `max`, `slices`, `maps`, smyčky `for i := range 10`…).

## Struktura

| Složka | Obsah |
|---|---|
| `main.go`, `info.go` | start, lokální HTTP server (jen 127.0.0.1 s tokenem), informace o přijímači, pořadí úprav |
| `box/` | spojení s přijímačem: SSH, SFTP, OpenWebif API, hledání v síti |
| `prubeh/` | průběh a log běžící úpravy |
| `kanaly/` | čtení lamedb a přehledů |
| `fastscan/` | Fast Scan a názvy CANAL+ |
| `picony/` | picony (velikosti z ladan.cz jen podepsaným odkazem, klíč při sestavení – viz podpis.go), vestavěná loga (`loga/`, `zdroje/`), písmo pro picony s názvem (`pismo/`) |
| `softcam/` | oscam.srvid |
| `editor/` | editor kanálů |
| `terminal/` | terminál |
| `soubory/` | správce souborů (počítač ↔ přijímač) |
| `balicky/` | pluginy, softcamy, softcam feed, nahrání emulátorů, konfigurace emulátorů |
| `image/` | nahrání image ze ZIPu (ofgwrite, multiboot), image z internetu, recovery |
| `tunery/` | tunery a družice, automatické hledání |
| `disky/` | disky a oddíly (připojení, fstab, formátování) |
| `presun/` | uvolnění vnitřní paměti přesunem na disk/USB s odkazem |
| `prevod/` | převod nastavení mezi emulátory |
| `jazyky/` | slovenský překlad okna (sloučí se do `web/sk.json`) |
| `aktualizace/` | samoaktualizace programu |
| `web/` | okno programu (HTML, JS, xterm.js) |

## Proměnné pro zkoušky

- `SAT_ETC=/tmp/e2test`: místo `/etc/enigma2` pracuje se zkušební kopií (nesahá na cron ani softcam)
- `SAT_KLIC=~/.ssh/id_ed25519`: přihlášení klíčem
- `SAT_BEZ_OKNA=1`: neotvírat prohlížeč
- `SAT_AKTUALIZACE=`: prázdná hodnota vypne samoaktualizaci, jiná adresa určí jiný `version.json`
- `SAT_SSH_CIL=127.0.0.1:2241`: SSH jinam než na port 22 zadané adresy (přijímač za tunelem)
- `SAT_TEST_IP=…`: `go test ./box` vyzkouší SSH, SFTP a OpenWebif na skutečném přijímači

## Licence

E2 Studio je open source pod licencí MIT (soubor `LICENSE`), Copyright (c) 2026 Ladislav Rybníček.

Picony pocházejí z projektu picons/picons (GPL-3.0). Terminál používá xterm.js (MIT, `web/xterm-LICENSE.txt`), náhled kanálů mpegts.js
(Apache-2.0, `web/mpegts-LICENSE.txt`), písmo
DejaVu má licenci v `picony/pismo/`. Loga kanálů jsou ochranné známky svých vlastníků. Vestavěná loga slouží jen jako
dočasná náhrada, dokud je projekt picons/picons nemá.

## Ikona

`ikona/kresli.py` nakreslí ikonu (stejná jako logo v okně) ve všech velikostech do `ikona/png/`, `ikona/syso.py png
rsrc_windows_amd64.syso` z nich udělá prostředek, který Go při sestavení pro Windows samo přibalí do exe. Ikona karty
v prohlížeči je v `web/index.html` (data URI, 64 px).
