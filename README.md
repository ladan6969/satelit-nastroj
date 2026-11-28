# E2 Studio

Program pro Windows na správu satelitního přijímače s Enigma2 (OpenATV, OpenPLi…) z jednoho místa. Je to jedno `.exe`
bez instalace. Po spuštění se otevře okno v prohlížeči a program se k přijímači připojí přes SSH jako root.

Dnes umí:

- **Fast Scan**: instalace pluginu, volby jako v menu přijímače, spuštění skenu přes pohotovost (12 poskytovatelů na
  19,2°E, 23,5°E a 0,8°W), oprava názvů přehledů Skylink → CANAL+
- **Picony**: aktuální vydání [picons/picons](https://github.com/picons/picons), styly a velikosti, bílé pozadí, jen
  naladěné kanály, vestavěná loga chybějících kanálů, picony s názvem kanálu, záloha a vrácení
- **OSCam / NCam**: jména kanálů do `oscam.srvid` / `srvid2`, záloha a vrácení
- **Editor kanálů**: přehledy TV/rádio, pořadí, přejmenování, přidání z lamedb, oddělovače
- **Soubory**: dvoupanelový správce jako v DCC – počítač ↔ přijímač (SFTP), kopírování složek s průběhem,
  mazání, přejmenování, úprava textových souborů
- **Pluginy a softcamy**: hledání ve feedu, instalace a odinstalace, softcam feed, přepnutí a restart softcamu,
  nahrání emulátoru nebo .ipk z počítače (s kontrolou procesoru) a jeho smazání
- **Archiv CZSK**: instalace podle oficiálního návodu (poslední verze z github.com/archivczsk) a doporučené součásti
  ServiceApp + exteplayer3, SubsSupport, vylepšený exteplayer3 (skyjet18, podle procesoru), curl; restart GUI
- **Emulátory**: úprava konfigurace OSCamu/NCamu se zálohou původního souboru, log
- **Image z internetu**: jako Flash Online v přijímači – openATV, OpenPLi, OpenViX, OpenBH, OpenHDF, OpenSPA, TeamBlue
  podle modelu (seznamy images.mynonpublic.com a OpenATV/FlashImage), výběr slotu, kontrola místa (výzva k vložení
  USB flashky); přehled multiboot slotů s obsahem hned po připojení, spuštění jiného slotu
- **Záloha image**: jako Software → Záloha image (kernel dd, rootfs tar + bzip2/pbzip2, ZIP se složkou modelu podle
  /usr/lib/enigma.info), běžící systém i jiný slot, na disk přijímače; stažení do počítače a mazání ZIPů
- **Záloha nastavení a pluginů**: jako Software → Zálohovat nastavení (enigma2settingsbackup.tar.gz v
  /media/…/backup_<distro>_<model>, seznam doinstalovaných pluginů), obnova do běžícího systému, stažení/nahrání,
  po nahrání image automatická obnova v novém image (FastRestore)
- **Image**: nahrání zálohy image ze ZIPu (z počítače nebo už uloženého v přijímači) přes ofgwrite – kontrola
  modelu a místa, výběr slotu u multibootu a restart do něj, zkouška nanečisto (`ofgwrite -n`)
- **Čerstvý image**: když root nemá heslo a jde jen telnet, program heslo nastaví přes telnet a připojí se
- **Terminál**: SSH s xterm.js přímo v okně programu
- **Samoaktualizace**: podle `version.json`, ověření SHA256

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
| `picony/` | picony, vestavěná loga (`loga/`, `zdroje/`), písmo pro picony s názvem (`pismo/`) |
| `softcam/` | oscam.srvid |
| `editor/` | editor kanálů |
| `terminal/` | terminál |
| `soubory/` | správce souborů (počítač ↔ přijímač) |
| `balicky/` | pluginy, softcamy, softcam feed, nahrání emulátorů, konfigurace emulátorů |
| `image/` | nahrání image ze ZIPu (ofgwrite, multiboot) |
| `aktualizace/` | samoaktualizace programu |
| `web/` | okno programu (HTML, JS, xterm.js) |

## Proměnné pro zkoušky

- `SAT_ETC=/tmp/e2test`: místo `/etc/enigma2` pracuje se zkušební kopií (nesahá na cron ani softcam)
- `SAT_KLIC=~/.ssh/id_ed25519`: přihlášení klíčem
- `SAT_BEZ_OKNA=1`: neotvírat prohlížeč
- `SAT_AKTUALIZACE=`: prázdná hodnota vypne samoaktualizaci, jiná adresa určí jiný `version.json`
- `SAT_TEST_IP=…`: `go test ./box` vyzkouší SSH, SFTP a OpenWebif na skutečném přijímači

## Licence

Picony pocházejí z projektu picons/picons (GPL-3.0). Terminál používá xterm.js (MIT, `web/xterm-LICENSE.txt`), písmo
DejaVu má licenci v `picony/pismo/`. Loga kanálů jsou ochranné známky svých vlastníků. Vestavěná loga slouží jen jako
dočasná náhrada, dokud je projekt picons/picons nemá.
