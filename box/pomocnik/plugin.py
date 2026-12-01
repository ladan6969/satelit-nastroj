# -*- coding: utf-8 -*-
# Pomocník E2 Studia (28. 11. 2026): program v počítači sem píše pokyny do /tmp/e2studio.cmd („<id> <příkaz>“),
# pomocník je jednou za sekundu vyzvedne, provede přímo v Enigmě a odpověď zapíše do /tmp/e2studio.out
# („<id> ok|chyba <text>“). Jen místní soubory – nic neposlouchá na síti. Python 2 i 3.
from __future__ import print_function
import os
from Plugins.Plugin import PluginDescriptor
from enigma import eTimer

VERZE = "7"
CMD = "/tmp/e2studio.cmd"
OUT = "/tmp/e2studio.out"
_session = None
_timer = None


def _odpoved(idp, text):
	try:
		f = open(OUT + ".tmp", "w")
		f.write("%s %s\n" % (idp, text))
		f.close()
		os.rename(OUT + ".tmp", OUT)
	except Exception as e:
		print("[E2Studio] odpověď nejde zapsat:", e)


def _argumenty(f):
	try:
		f = getattr(f, "__func__", getattr(f, "im_func", f))
		return f.__code__.co_argcount
	except Exception:
		return -1


def _fastscan():
	# jako z dálkového ovladače: tuner musí být volný (sledovaný kanál se zastaví a po skenu vrátí)
	try:
		from Plugins.SystemPlugins.FastScan import plugin as fs
	except Exception as e:
		return "chyba Fast Scan není nainstalovaný (%s)" % e
	from Components.config import config
	stav = getattr(fs, "FastScanStatus", None)
	# nový plugin (openATV 8): FastScanStatus(session, provider, tuner) – obrazovka skenu, sama zastaví a vrátí kanál
	if stav is not None and _argumenty(stav.__init__) == 4 and hasattr(config.plugins, "FastScan"):
		# tuner bývá v nastavení uložený jako text („0“) – eFastScan.start chce číslo
		ref = _session.nav.getCurrentlyPlayingServiceOrGroup()
		scr = _session.open(stav, int(config.plugins.FastScan.provider.value), int(config.plugins.FastScan.tuner.value))
		_zavrit_po_skenu(scr, ref)
		return "ok novy"
	# starý plugin (openATV 7): FastScanAutoScreen(session, lastConfiguration) – sken bez obrazovky, kanál zastavit sami
	auto = getattr(fs, "FastScanAutoScreen", None)
	if auto is not None:
		lc = eval(config.misc.fastscan.last_configuration.value)
		if not lc:
			return "chyba Fast Scan není nastavený"
		ref = _session.nav.getCurrentlyPlayingServiceOrGroup()
		_session.nav.stopService()

		def hotovo(*a):
			if ref:
				_session.nav.playService(ref)
		_session.openWithCallback(hotovo, auto, lc)
		return "ok stary"
	return "chyba tato verze Fast Scanu spuštění zvenku nepodporuje"


_hlidac = None


def _zavrit_po_skenu(scr, ref):
	# obrazovka skenu po dokončení čeká na OK – zavřít ji za uživatele (vrátí sledovaný kanál)
	global _hlidac
	_hlidac = eTimer()
	n = [0]

	def kontrola():
		n[0] += 1
		if getattr(scr, "isDone", False) or n[0] > 600:
			_hlidac.stop()
			try:  # jako tlačítko OK – plugin při tom vrátí sledovaný kanál
				if hasattr(scr, "keyOk"):
					scr.keyOk()
				else:
					scr.close()
			except Exception:
				try:
					scr.close()
				except Exception:
					pass
			try:  # pojistka: když po skenu nic nehraje, pustit původní kanál
				if ref and not _session.nav.getCurrentlyPlayingServiceReference():
					_session.nav.playService(ref)
			except Exception:
				pass
	try:
		_hlidac.callback.append(kontrola)
	except AttributeError:
		globals()["_hlidac_conn"] = _hlidac.timeout.connect(kontrola)
	_hlidac.start(1000, False)


def _reload():
	from enigma import eDVBDB
	db = eDVBDB.getInstance()
	db.reloadServicelist()
	db.reloadBouquets()
	try:
		from Screens.InfoBar import InfoBar
		if InfoBar.instance and hasattr(InfoBar.instance, "servicelist"):
			InfoBar.instance.servicelist.setMode()
	except Exception:
		pass
	return "ok"


def _standby(zapnout):
	import Screens.Standby
	if zapnout:
		if not Screens.Standby.inStandby:
			_session.open(Screens.Standby.Standby)
	elif Screens.Standby.inStandby:
		Screens.Standby.inStandby.Power()
	return "ok"


def _ci():
	# CI_V1 (30. 11. 2026): sloty CI – stav modulu, jméno aplikace, CAID modulu, nastavení slotu; jeden řádek JSON
	import json
	from enigma import eDVBCI_UI, eDVBCIInterfaces
	ci = eDVBCIInterfaces.getInstance()
	ui = eDVBCI_UI.getInstance()
	sloty = []
	for s in range(ci.getNumOfSlots()):
		d = {"slot": s, "stav": -1, "modul": "", "caid": []}
		try:
			d["stav"] = int(ui.getState(s))
		except Exception:
			pass
		try:
			d["modul"] = ui.getAppName(s) or ""
		except Exception:
			pass
		try:
			d["caid"] = ["%04X" % c for c in (ci.readCICaIds(s) or [])]
		except Exception:
			pass
		try:
			from Components.config import config
			c = config.ci[s]
			d["vice"] = str(c.canDescrambleMultipleServices.value)
			if hasattr(c, "use_static_pin") and hasattr(c, "static_pin"):
				# jen zda je pevný PIN zapnutý A vyplněný (přepínač bývá zapnutý i bez PINu); PIN samotný se neposílá
				d["pin"] = bool(c.use_static_pin.value) and bool(c.static_pin.value)
		except Exception:
			pass
		sloty.append(d)
	return "ok " + json.dumps(sloty, separators=(",", ":"))


# AUTODISEQC_V1 (30. 11. 2026, uživatel: „automatický detect u diseqc není“): stejná obrazovka jako Tunery → vstup
# „automaticky“ v přijímači (Screens.AutoDiseqc) – ladí známé transpondéry na každém vstupu, nalezené družice sama uloží.
_ad = {"stav": "", "slot": -1}


def _nim_cfg(slot):
	from Components.config import config
	n = config.Nims[slot]
	return getattr(n, "dvbs", n)


def _autodiseqc(arg):
	try:
		slot, porty = [int(x) for x in arg.split()]
	except Exception:
		return "chyba špatné zadání"
	if porty not in (1, 2, 4):
		return "chyba počet vstupů musí být 1, 2 nebo 4"
	if _ad["stav"] == "bezi":
		return "chyba zjišťování už běží"
	try:
		if _session.nav.RecordTimer.isRecording():
			return "chyba přijímač nahrává"
	except Exception:
		pass
	from Screens.AutoDiseqc import AutoDiseqc
	n = _nim_cfg(slot)
	# jako Satconfig: položky nastavení (ConfigElement), ne hodnoty – AutoDiseqc je přiřazuje zpět do config.Nims
	tone = n.simpleDiSEqCSetVoltageTone
	zmena = n.simpleDiSEqCOnlyOnSatChange
	_ad.update({"stav": "bezi", "slot": slot})

	def hotovo(*a):
		_ad["stav"] = "hotovo"
	scr = _session.openWithCallback(hotovo, AutoDiseqc, slot, porty, tone, zmena)
	_ad["scr"] = scr
	return "ok"


def _autodiseqc_stav():
	import json
	if _ad["stav"] != "hotovo":
		return "ok " + (_ad["stav"] or "nic")
	n = _nim_cfg(_ad["slot"])
	v = {"rezim": n.configMode.value, "diseqc": n.diseqcMode.value}
	for x in "ABCD":
		try:
			v[x] = int(getattr(n, "diseqc" + x).orbital_position)
		except Exception:
			v[x] = 3601
	return "ok hotovo " + json.dumps(v, separators=(",", ":"))


# HLEDANI_V1 (30. 11. 2026, uživatel: „možnosti proladění tuneru – všech – i dvbs – jako v přijímači“): Automatické hledání
# z menu přijímače (Screens.ScanSetup.ScanSimple) – stejné tunery/sítě a volby, spuštění runAsync jako průvodce prvním startem.
_hl = {"stav": "", "nalezeno": 0, "pct": 0, "text": "", "chyba": ""}
_hl_timer = None


def _hl_polozky(scr):
	r = []
	for c in getattr(scr, "nim_enable", []):
		n = getattr(c, "network", "")
		r.append({"slot": getattr(c, "nim_index", -1), "sit": str(n), "nazev": str(n[1]) if isinstance(n, tuple) and len(n) > 1 else str(n), "typ": str(getattr(c, "nim_type", ""))})
	return r


def _scaninfo():
	import json
	from Screens.ScanSetup import ScanSimple
	scr = _session.instantiateDialog(ScanSimple)
	try:
		d = {"polozky": _hl_polozky(scr), "smazat": scr.scan_clearallservices.value, "sitove": bool(scr.scan_networkScan.value)}
	finally:
		_session.deleteDialog(scr)
	return "ok " + json.dumps(d, separators=(",", ":"))


def _hl_dialog():
	for d in [_session.current_dialog] + [x[0] for x in getattr(_session, "dialog_stack", [])]:
		if d is not None and d.__class__.__name__ == "ServiceScan":
			return d
	return None


def _hl_hlidej():
	sc = _hl_dialog()
	if sc is None:
		return
	try:
		_hl["nalezeno"] = len(sc.foundServices) if hasattr(sc.foundServices, "__len__") else int(sc.foundServices)
	except Exception:
		pass
	try:
		_hl["pct"] = int(sc.scan.getProgress())
	except Exception:
		pass
	try:
		_hl["text"] = sc["scan_state"].getText()
	except Exception:
		pass
	stav = getattr(sc, "state", None)
	if stav in (getattr(sc, "DONE", "x"), getattr(sc, "ERROR", "y")):
		if stav == getattr(sc, "ERROR", "y"):
			_hl["chyba"] = _hl["text"] or "chyba hledání"
		_hl_timer.stop()
		try:
			sc.keyCancel()  # jako Exit po dokončení – kanály už jsou uložené
		except Exception:
			sc.close()


def _scan(arg):
	import json
	global _hl_timer
	if _hl["stav"] == "bezi":
		return "chyba hledání už běží"
	try:
		if _session.nav.RecordTimer.isRecording():
			return "chyba přijímač nahrává"
	except Exception:
		pass
	q = json.loads(arg)
	from Screens.ScanSetup import ScanSimple
	scr = _session.open(ScanSimple)
	chci = set(tuple(x) for x in q.get("polozky", []))
	nic = True
	for c in getattr(scr, "nim_enable", []):
		c.value = (getattr(c, "nim_index", -1), str(getattr(c, "network", ""))) in chci
		nic = nic and not c.value
	if nic:
		scr.close()
		return "chyba nic nevybráno"
	scr.scan_clearallservices.value = q.get("smazat", "no")
	scr.scan_networkScan.value = bool(q.get("sitove", True))
	_hl.update({"stav": "bezi", "nalezeno": 0, "pct": 0, "text": "", "chyba": ""})

	def hotovo(*a):
		_hl["stav"] = "hotovo"
		try:
			scr.keyCancel()  # zavře Automatické hledání a vrátí sledovaný kanál
		except Exception:
			pass
	_hl_timer = eTimer()
	try:
		_hl_timer.callback.append(_hl_hlidej)
	except AttributeError:
		globals()["_hl_conn"] = _hl_timer.timeout.connect(_hl_hlidej)
	_hl_timer.start(1000, False)
	scr.runAsync(hotovo)
	return "ok"


def _scanstav():
	import json
	return "ok " + json.dumps(_hl, separators=(",", ":"))


def _provest(prikaz):
	if prikaz == "scaninfo":
		return _scaninfo()
	if prikaz.startswith("scan "):
		return _scan(prikaz[5:])
	if prikaz == "scanstav":
		return _scanstav()
	if prikaz.startswith("autodiseqc "):
		return _autodiseqc(prikaz[11:])
	if prikaz == "autodiseqcstav":
		return _autodiseqc_stav()
	if prikaz == "ping":
		return "ok " + VERZE
	if prikaz == "fastscan":
		return _fastscan()
	if prikaz == "reload":
		return _reload()
	if prikaz == "standby":
		return _standby(True)
	if prikaz == "wakeup":
		return _standby(False)
	if prikaz == "ci":
		return _ci()
	if prikaz == "nahrava":
		return "ok %d" % bool(_session.nav.RecordTimer.isRecording())
	if prikaz == "instandby":
		import Screens.Standby
		return "ok %d" % (Screens.Standby.inStandby is not None)
	return "chyba neznámý příkaz"


def _kontrola():
	try:
		if not os.path.exists(CMD):
			return
		f = open(CMD)
		radek = f.read().strip()
		f.close()
		os.remove(CMD)
		idp, _, prikaz = radek.partition(" ")
		try:
			vysledek = _provest(prikaz.strip())
		except Exception as e:
			vysledek = "chyba %s" % e
		_odpoved(idp, vysledek)
	except Exception as e:
		print("[E2Studio] chyba:", e)


def sessionstart(reason, session=None, **kwargs):
	global _session, _timer
	if reason == 0 and session is not None:
		_session = session
		_timer = eTimer()
		try:
			_timer.callback.append(_kontrola)
		except AttributeError:
			_timer_conn = _timer.timeout.connect(_kontrola)  # DreamOS
			globals()["_timer_conn"] = _timer_conn
		_timer.start(1000, False)


def Plugins(**kwargs):
	return [PluginDescriptor(where=PluginDescriptor.WHERE_SESSIONSTART, fnc=sessionstart)]
