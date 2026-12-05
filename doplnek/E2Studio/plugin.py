# -*- coding: utf-8 -*-
# E2 Studio v přijímači (PRIJIMAC_V1, 4. 12. 2026): služba /usr/bin/e2studio (/etc/init.d/e2studio) běží na
# http://<IP přijímače>:47613 a otevírá se v prohlížeči na telefonu, tabletu nebo počítači ve stejné síti.
# Tato obrazovka ukazuje adresu, QR kód a jednorázový kód pro přihlášení a umí službu zapnout / vypnout.
# Python 2 i 3.
from __future__ import print_function
import os
import json
from Screens.Screen import Screen
from Components.ActionMap import ActionMap
from Components.Label import Label
from Components.Pixmap import Pixmap
from Plugins.Plugin import PluginDescriptor
from enigma import eTimer, getDesktop, loadPNG

try:
	from urllib.request import urlopen
except ImportError:
	from urllib2 import urlopen

INIT = "/etc/init.d/e2studio"
VYPNUTO = "/etc/e2studio.vypnuto"
QR = "/tmp/e2studio-qr.png"


def _port():
	return "47613"


def _dotaz(cesta):
	return urlopen("http://127.0.0.1:%s%s" % (_port(), cesta), timeout=3).read()


def _stav():
	"""(běží, údaje z /tv/kod nebo None)"""
	try:
		d = json.loads(_dotaz("/tv/kod").decode("utf-8"))
		return True, d
	except Exception:
		return False, None


class E2StudioScreen(Screen):
	def __init__(self, session):
		w = getDesktop(0).size().width()
		f = w / 1920.0
		s = lambda x: int(x * f)
		self.qrpx = s(440)
		self.skin = """<screen name="E2StudioScreen" position="center,center" size="%d,%d" title="E2 Studio">
			<widget name="qr" position="%d,%d" size="%d,%d" alphatest="off" />
			<widget name="text" position="%d,%d" size="%d,%d" font="Regular;%d" valign="top" />
			<widget name="kod" position="%d,%d" size="%d,%d" font="Regular;%d" foregroundColor="#ffd54f" />
			<widget name="stav" position="%d,%d" size="%d,%d" font="Regular;%d" foregroundColor="#9aa7b8" />
			<ePixmap pixmap="skin_default/buttons/red.png" position="%d,%d" size="140,40" alphatest="on" />
			<widget name="cervene" position="%d,%d" size="%d,%d" font="Regular;%d" valign="center" />
		</screen>""" % (
			s(1500), s(700),
			s(40), s(40), self.qrpx, self.qrpx,
			s(520), s(40), s(940), s(330), s(32),
			s(520), s(380), s(940), s(80), s(56),
			s(520), s(470), s(940), s(110), s(26),
			s(40), s(620),
			s(200), s(620), s(600), s(40), s(28))
		Screen.__init__(self, session)
		self.setTitle("E2 Studio")
		self["qr"] = Pixmap()
		self["text"] = Label("")
		self["kod"] = Label("")
		self["stav"] = Label("")
		self["cervene"] = Label("")
		self["actions"] = ActionMap(["OkCancelActions", "ColorActions"], {
			"cancel": self.close,
			"ok": self.close,
			"red": self.prepni,
		}, -1)
		self.posledniKod = None
		self.timer = eTimer()
		try:
			self.timer_conn = self.timer.timeout.connect(self.obnov)
		except AttributeError:
			self.timer.callback.append(self.obnov)
		self.onLayoutFinish.append(self.obnov)
		self.onClose.append(self.timer.stop)

	def obnov(self):
		self.timer.stop()
		bezi, d = _stav()
		if not bezi:
			self["qr"].hide()
			self.posledniKod = None
			self["kod"].setText("")
			if os.path.exists(VYPNUTO):
				self["text"].setText("E2 Studio je vypnuté.\n\nPo zapnutí poběží v přijímači a otevřeš ho v prohlížeči na telefonu, tabletu nebo počítači ve stejné síti (iPhone, iPad, Android, Mac, Windows).")
				self["cervene"].setText("Zapnout")
			else:
				self["text"].setText("E2 Studio se spouští…\n\nKdyž se nespustí ani za chvíli, zkus ho vypnout a znovu zapnout. Záznam je v /tmp/e2studio.log.")
				self["cervene"].setText("Vypnout")
			self["stav"].setText("")
			self.timer.start(3000, True)
			return
		adresy = d.get("adresy") or []
		adr = ["http://%s:%s" % (a, d.get("port", _port())) for a in adresy]
		if adr:
			t = "Na telefonu nebo počítači ve stejné síti naskenuj QR kód – přihlásí tě rovnou.\n\nNebo otevři v prohlížeči:\n" + "\n".join(adr[:2]) + "\na zadej kód:"
		else:
			t = "Přijímač nemá adresu v domácí síti – zkontroluj připojení k síti."
		self["text"].setText(t)
		k = d.get("kod", "")
		self["kod"].setText(k[:3] + " " + k[3:] if len(k) == 6 else k)
		zb = int(d.get("zbyva", 0))
		self["stav"].setText("Kód platí %d min a jen jednou, pak se ukáže nový. Po přihlášení si tě prohlížeč pamatuje 90 dní.\nE2 Studio %s · služba běží i po zavření této obrazovky." % (max(1, (zb + 59) // 60), d.get("verze", "")))
		self["cervene"].setText("Vypnout")
		if k != self.posledniKod and adr:
			try:
				open(QR, "wb").write(_dotaz("/tv/qr.png?px=%d" % self.qrpx))
				self["qr"].instance.setPixmap(loadPNG(QR))
				self["qr"].show()
				self.posledniKod = k
			except Exception as e:
				print("[E2Studio] QR:", e)
				self["qr"].hide()
		self.timer.start(3000, True)

	def prepni(self):
		bezi, _ = _stav()
		if bezi or not os.path.exists(VYPNUTO):
			open(VYPNUTO, "w").close()
			os.system(INIT + " stop")
		else:
			try:
				os.remove(VYPNUTO)
			except OSError:
				pass
			os.system(INIT + " start")
		self.obnov()


def main(session, **kwargs):
	session.open(E2StudioScreen)


def Plugins(**kwargs):
	popis = "Správa přijímače z telefonu, tabletu i počítače"
	return [
		PluginDescriptor(name="E2 Studio", description=popis, where=PluginDescriptor.WHERE_PLUGINMENU, icon="plugin.png", fnc=main),
		PluginDescriptor(name="E2 Studio", description=popis, where=PluginDescriptor.WHERE_EXTENSIONSMENU, fnc=main),
	]
