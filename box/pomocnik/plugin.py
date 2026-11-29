# -*- coding: utf-8 -*-
# Pomocník E2 Studia (28. 11. 2026): program v počítači sem píše pokyny do /tmp/e2studio.cmd („<id> <příkaz>“),
# pomocník je jednou za sekundu vyzvedne, provede přímo v Enigmě a odpověď zapíše do /tmp/e2studio.out
# („<id> ok|chyba <text>“). Jen místní soubory – nic neposlouchá na síti. Python 2 i 3.
from __future__ import print_function
import os
from Plugins.Plugin import PluginDescriptor
from enigma import eTimer

VERZE = "4"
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


def _provest(prikaz):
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
