"""Ein Auftrag: Formular öffnen, auslesen, ausfüllen und, nur mit passendem Fingerabdruck, absenden.

Der Absende-Klick passiert an genau einer Stelle (_absenden). `geklickt` wird davor gesetzt:
was danach auch schiefgeht, das Ergebnis ist «verschickt» oder «unklar».
"""
import asyncio
import base64
import hashlib
import hmac
import json
import logging
import time
from dataclasses import dataclass, field
from pathlib import Path
from urllib.parse import urlsplit

from playwright.async_api import Error as BrowserFehler
from playwright.async_api import async_playwright

import regeln
from netzfilter import Netzfilter, host_von, ist_portal

log = logging.getLogger("browser")

# Wie internal/crawler/client.go: sagt ehrlich, wer anklopft.
KENNUNG = "Stellwerk/1.0 (+https://github.com/Sorry4Nothing/stellwerk)"

MAX_SCHRITTE = 8
MAX_FELDER = 300
MAX_OPTIONEN = 1000
MAX_BILD_HOEHE = 8000
WARTEN_AUF_BESTAETIGUNG = 20

_FELDER_JS = Path(__file__).with_name("felder.js").read_text(encoding="utf-8")
_LESEND = ("GET", "HEAD", "OPTIONS")
_CAPTCHA_ADRESSEN = ("google.com/recaptcha", "gstatic.com/recaptcha", "recaptcha.net", "hcaptcha.com",
                     "challenges.cloudflare.com", "arkoselabs.com", "funcaptcha.com", "geetest.com",
                     "friendlycaptcha", "captcha-delivery.com", "/captcha")
_CAPTCHA_TITEL = ("captcha", "just a moment", "attention required", "access denied", "are you a human", "robot check")
_CAPTCHA_FELD = ("captcha", "sicherheitscode", "zeichen im bild", "spamschutz", "spam-schutz", "ich bin kein roboter",
                 "security code", "not a robot")
_ARTEN = {"textarea": "mehrzeilig", "select": "auswahl", "radio": "radio", "checkbox": "haken", "file": "datei",
          "date": "datum", "number": "zahl", "range": "zahl"}

CHROMIUM_ARGS = [
    # Alles läuft durch den Netzfilter: keine eigene Namensauflösung, kein UDP, kein HTTP/3.
    "--host-resolver-rules=MAP * ~NOTFOUND , EXCLUDE 127.0.0.1",
    "--force-webrtc-ip-handling-policy=disable_non_proxied_udp",
    "--disable-quic",
    # Mit HTTP/1.1 trägt eine Verbindung nur eine Anfrage zugleich, darauf baut Netzfilter.scharf().
    "--disable-http2",
]
# WebRTC braucht kein Bewerbungsformular, und es geht als Einziges am Netzfilter vorbei.
_OHNE_WEBRTC = "for (const n of ['RTCPeerConnection', 'webkitRTCPeerConnection', 'WebTransport']) delete globalThis[n];"


@dataclass(frozen=True)
class Auftrag:
    url: str
    hosts: frozenset
    angaben: dict
    dateien: list           # {art, name, typ, inhalt: bytes}
    zuordnung: dict = field(default_factory=dict)
    antworten: dict = field(default_factory=dict)
    einwilligungen: dict = field(default_factory=dict)


class Halt(Exception):
    """Geordnetes Anhalten mit einem Satz für den Nutzer."""

    def __init__(self, zustand, grund):
        super().__init__(grund)
        self.zustand = zustand
        self.grund = grund


@dataclass
class _Rahmen:
    schluessel: str
    griff: object
    lage: dict


@dataclass
class _Gruppe:
    """Felder und Knöpfe, die zusammen ein Formular bilden."""
    rahmen: _Rahmen
    form: int
    felder: list            # (Stelle, Rohdaten)
    knoepfe: list           # (Stelle, Rohdaten, Art)

    @property
    def merkmal(self):
        return (self.rahmen.schluessel, tuple(sorted({r["name"] or r["kennung"] or r["beschriftung"] for _, r in self.felder})),
                tuple(sorted(r["text"] for _, r, _ in self.knoepfe)))

    @property
    def gewicht(self):
        return sum({"file": 10, "textarea": 3}.get(r["typ"], 1) for _, r in self.felder)

    def hat(self, *typen):
        return any(r["typ"] in typen for _, r in self.felder)


def fingerabdruck(auftrag, felder, ziel_host):
    """sha256 über alles, was der Nutzer freigibt. Die Quelle eines Werts zählt nicht dazu."""
    inhalt = {
        "url": auftrag.url,
        "ziel": ziel_host,
        "felder": [{k: v for k, v in f.items() if k not in ("quelle", "schluessel")} for f in felder],
        "dateien": [[d["art"], d["name"], d["typ"], hashlib.sha256(d["inhalt"]).hexdigest()] for d in auftrag.dateien],
    }
    return hashlib.sha256(json.dumps(inhalt, sort_keys=True, ensure_ascii=False).encode("utf-8", "replace")).hexdigest()


class Lauf:
    def __init__(self, auftrag, netz, zeitlimit, sandbox):
        self.auftrag = auftrag
        self.netz = netz
        self.zeitlimit = zeitlimit
        self.sandbox = sandbox
        self.noch_da = lambda: True     # wartet der Aufrufer noch auf die Antwort?
        self.geklickt = False
        self.sauber = True          # False: der Browser liess sich nicht beenden
        self.felder = []
        self.bilder = []
        self.ziel_host = ""
        self.pw = self.browser = self.page = self.filter = None
        self.phase = "laden"        # laden, fuellen, weiter, absenden
        self.datei_dran = False
        self.gesperrt = []          # (Phase, Art) angehaltener Anfragen
        self.fremdes_ziel = False
        self.captcha = False
        self.status = 0             # HTTP-Status der Hauptseite
        self.rahmen_status = 0      # 401, 403 oder 429 in einem erlaubten Rahmen
        self.angekommen = False     # nach dem Klick: Anfrage an die Firma mit Erfolg beantwortet
        self.umgeleitet = False     # nach dem Klick: Daten gingen per Umleitung an einen fremden Host
        self.unterwegs = set()
        self.ignoriert = set()
        self.erledigt = {}
        self.meldungen = []

    # --- Eingang ---

    async def pruefen(self):
        zustand, grund = await self._geschuetzt(self._ausfuellen())
        return {"zustand": zustand, "grund": grund, "felder": self.felder,
                "fingerabdruck": fingerabdruck(self.auftrag, self.felder, self.ziel_host),
                "screenshots": self.bilder, "url": self.adresse}

    async def absenden(self, freigabe):
        zustand, grund = await self._geschuetzt(self._absenden(freigabe))
        if self.geklickt:
            if zustand != "verschickt":
                zustand = "unklar"
        elif zustand != "von_hand":
            zustand = "abgebrochen"
        return {"zustand": zustand, "grund": grund, "abgesendet": self.geklickt,
                "screenshots": self.bilder, "url": self.adresse}

    async def _geschuetzt(self, ablauf):
        """Führt den Ablauf mit Zeitlimit aus und räumt immer auf. Liefert (zustand, grund)."""
        self.ende = time.monotonic() + self.zeitlimit
        self.adresse = self.auftrag.url
        try:
            async with asyncio.timeout(self.zeitlimit):
                self._vorpruefen()
                await self._starten()
                return await ablauf
        except Halt as h:
            ergebnis = h.zustand, h.grund
        except TimeoutError:
            ergebnis = "fehler", "Die Zeit ist abgelaufen."
        except Exception as e:
            # Nur die Art: Meldungen des Browsers enthalten Adressen und Feldwerte.
            log.error("Auftrag gescheitert: %s", type(e).__name__)
            ergebnis = "fehler", "Der Browser ist beim Formular gescheitert."
        finally:
            ablauf.close()
            if self.page:
                self.adresse = self.page.url
                if self.geklickt and not self.bestaetigungsbild:
                    await self._bild()
            await self._aufraeumen()
        return ergebnis

    bestaetigungsbild = False

    def _vorpruefen(self):
        host = host_von(self.auftrag.url)
        if ist_portal(host):
            raise Halt("von_hand", "Dieses Portal erlaubt keine Automatik.")
        if not host or host not in self.auftrag.hosts:
            raise Halt("von_hand", "Die Adresse des Formulars ist nicht erlaubt.")

    # --- Browser ---

    async def _starten(self):
        self.filter = Netzfilter(self.netz, self.auftrag.hosts)
        port = await self.filter.start()
        self.pw = await async_playwright().start()
        self.browser = await browser_starten(self.pw, self.sandbox, port)
        leer = await self.browser.new_page()
        eigene = await leer.evaluate("navigator.userAgent")
        await leer.context.close()
        kontext = await self.browser.new_context(
            user_agent=f"{eigene} {KENNUNG}", accept_downloads=False, service_workers="block",
            ignore_https_errors=not self.netz.zertifikate_pruefen,
            locale="de-CH", timezone_id="Europe/Zurich", viewport={"width": 1280, "height": 900})
        kontext.set_default_timeout(5000)
        await kontext.add_init_script(_OHNE_WEBRTC)
        await kontext.route("**/*", self._anfrage)
        # Ein offener Kanal könnte Eingaben schon beim Tippen übertragen.
        await kontext.route_web_socket("**/*", lambda ws: ws.close())
        self.page = await kontext.new_page()
        kontext.on("page", lambda p: asyncio.ensure_future(_still(p.close())))
        kontext.on("dialog", lambda d: asyncio.ensure_future(
            _still(d.accept() if d.type == "beforeunload" else d.dismiss())))
        kontext.on("request", self._bei_anfrage)
        kontext.on("requestfinished", self.unterwegs.discard)
        kontext.on("requestfailed", self.unterwegs.discard)
        kontext.on("response", self._bei_antwort)

    async def _aufraeumen(self):
        self.sauber = await aufraeumen(
            self.browser and self.browser.close, self.pw and self.pw.stop, self.filter and self.filter.stop)

    def _bei_anfrage(self, anfrage):
        if anfrage.resource_type not in ("eventsource", "websocket", "ping", "media"):    # enden nie oder zählen nicht
            self.unterwegs.add(anfrage)
        if any(c in anfrage.url.lower() for c in _CAPTCHA_ADRESSEN):
            self.captcha = True

    def _bei_antwort(self, antwort):
        anfrage = antwort.request
        eigen = host_von(antwort.url) in self.auftrag.hosts
        if anfrage.is_navigation_request():
            if self._ist_hauptseite(anfrage):
                self.status = antwort.status
            elif eigen and antwort.status in (401, 403, 429):
                self.rahmen_status = antwort.status
        if self.phase == "absenden" and not eigen and anfrage.redirected_from and anfrage.method not in _LESEND:
            self.umgeleitet = True
        if (self.phase == "absenden" and eigen and antwort.status < 400
                and (anfrage.method not in _LESEND or anfrage.is_navigation_request())):
            self.angekommen = True

    def _ist_hauptseite(self, anfrage):
        try:
            return anfrage.frame == self.page.main_frame
        except BrowserFehler:
            return False    # Rahmen noch nicht angelegt, also ein neues Fenster. Es wird geschlossen.

    async def _anfrage(self, route):
        try:
            if self._erlaubt(route.request):
                await route.continue_()
            else:
                await route.abort("blockedbyclient")
        except BrowserFehler:
            pass    # Seite inzwischen weg

    def _erlaubt(self, anfrage):
        host = host_von(anfrage.url)
        art = anfrage.resource_type
        eigen = host in self.auftrag.hosts
        lesend = anfrage.method in _LESEND
        # Der Klick selbst dauert bis 5 s, und manche Seite sendet erst danach. Ohne Aufrufer geht nichts mehr hinaus.
        if not host or not self.noch_da():
            return False
        if anfrage.is_navigation_request() and not eigen and self._ist_hauptseite(anfrage):
            self.fremdes_ziel = True
            return False
        if self.phase == "laden":
            return True
        if not eigen:
            if lesend and art in ("script", "stylesheet", "image", "font", "media"):
                return True
            self.gesperrt.append((self.phase, art))
            # Vor dem Klick ist das meist eine Statistik, danach das Ziel der Bewerbung.
            if self.phase == "absenden" and not lesend and art in ("document", "fetch", "xhr"):
                self.fremdes_ziel = True
            return False
        # Vor der Freigabe geht nichts Ausgefülltes hinaus, ausser Zwischenschritte ohne Dateien.
        if lesend or self.phase == "absenden" or (self.phase == "weiter" and not self.datei_dran):
            return True
        self.gesperrt.append((self.phase, art))
        return False

    async def _ruhe(self, hoechstens=5.0):
        """Wartet, bis 0.4 s lang keine Anfrage läuft."""
        ende = time.monotonic() + hoechstens
        still_seit = time.monotonic()
        while time.monotonic() < ende:
            await asyncio.sleep(0.1)
            if self.unterwegs:
                still_seit = time.monotonic()
            elif time.monotonic() - still_seit > 0.4:
                return

    async def _bild(self):
        """Bild der ganzen Seite. Es fehlt lieber, als dass der Auftrag daran scheitert."""
        try:
            async with asyncio.timeout(10):
                hoehe = await self.page.evaluate("Math.max(document.documentElement.scrollHeight, innerHeight)")
                roh = await self.page.screenshot(
                    full_page=True, animations="disabled",
                    clip={"x": 0, "y": 0, "width": 1280, "height": min(int(hoehe), MAX_BILD_HOEHE)})
            self.bilder.append(base64.b64encode(roh).decode("ascii"))
        except (BrowserFehler, TimeoutError) as e:
            log.warning("Kein Bild: %s", type(e).__name__)

    # --- Lesen ---

    async def _oeffnen(self):
        try:
            await self.page.goto(self.auftrag.url, wait_until="domcontentloaded", timeout=30000)
        except BrowserFehler:
            if self.filter.abgewiesen:
                raise Halt("von_hand", "Die Seite führt zu einer gesperrten oder internen Adresse.") from None
            if not self.status:
                raise Halt("fehler", "Die Seite ist nicht erreichbar.") from None
        await self._ruhe()
        self._sperren_pruefen()

    def _sperren_pruefen(self):
        status = self.status if self.status >= 400 else self.rahmen_status
        if status in (401, 403, 407, 429):
            raise Halt("von_hand", f"Die Seite lässt keinen Zugriff zu (HTTP {status}).")
        if status >= 400:
            raise Halt("fehler", f"Die Seite antwortet mit einem Fehler (HTTP {status}).")
        if self.captcha:
            raise Halt("von_hand", "Die Seite verlangt ein Captcha.")
        if self.fremdes_ziel or host_von(self.page.url) not in self.auftrag.hosts:
            raise Halt("von_hand", "Das Formular führt zu einer fremden Adresse.")

    async def _lesen(self):
        """Liest alle Rahmen neu ein."""
        rahmen = []
        for f in self.page.frames:
            try:
                griff = await f.evaluate_handle(_FELDER_JS)
                lage = await griff.evaluate("r => r.lage")
            except BrowserFehler:
                continue    # Rahmen lädt gerade neu oder ist weg
            host = host_von(lage["herkunft"])
            if (lage["captcha"] or any(t in lage["titel"].lower() for t in _CAPTCHA_TITEL)
                    or any(c in r["beschriftung"].lower() for r in lage["felder"] for c in _CAPTCHA_FELD)):
                self.captcha = True
            if lage["felder"] and host not in self.auftrag.hosts:
                self._sperren_pruefen()     # ein Captcha ist der genauere Grund
                raise Halt("von_hand", "Das Formular liegt in einem Rahmen einer fremden Adresse.")
            rahmen.append(_Rahmen("" if f == self.page.main_frame else host, griff, lage))
        self._sperren_pruefen()
        return rahmen

    @staticmethod
    def _gruppen(rahmen):
        gruppen = []
        for r in rahmen:
            for form in range(-1, len(r.lage["formulare"])):
                felder = [(i, f) for i, f in enumerate(r.lage["felder"]) if f["form"] == form]
                knoepfe = [(i, k, art) for i, k in enumerate(r.lage["knoepfe"])
                           if k["form"] == form and (art := regeln.knopf_art(k["text"]))]
                if felder or knoepfe:
                    gruppen.append(_Gruppe(r, form, felder, knoepfe))
        return gruppen

    async def _waehlen(self, schritt, warten=True):
        """Bestimmt das Bewerbungsformular. Wartet kurz auf Seiten, die es erst aufbauen."""
        ende = time.monotonic() + (8 if warten else 0)
        while True:
            gruppen = [g for g in self._gruppen(await self._lesen()) if g.merkmal not in self.ignoriert]
            if schritt == 1:
                passend = [g for g in gruppen if self._ist_bewerbung(g)]
            else:
                passend = gruppen
            if passend or time.monotonic() >= ende:
                break
            await asyncio.sleep(0.4)
        if not passend:
            raise Halt("von_hand", "Auf der Seite ist kein Bewerbungsformular zu erkennen.")
        passend.sort(key=lambda g: g.gewicht, reverse=True)
        if len(passend) > 1 and passend[0].gewicht == passend[1].gewicht:
            raise Halt("von_hand", "Auf der Seite stehen mehrere Formulare. Es ist nicht klar, welches das richtige ist.")
        gewaehlt = passend[0]
        if schritt == 1:
            self.ignoriert = {g.merkmal for g in gruppen if g is not gewaehlt}
        if gewaehlt.hat("password"):
            raise Halt("von_hand", "Die Seite verlangt ein Login oder ein Konto.")
        if gewaehlt.form in gewaehlt.rahmen.lage["nichtBedienbar"]:
            raise Halt("von_hand", "Das Formular hat ein Feld, das nicht automatisch bedient werden kann.")
        if len(gewaehlt.felder) > MAX_FELDER or any(len(f["optionen"]) > MAX_OPTIONEN for _, f in gewaehlt.felder):
            raise Halt("von_hand", "Das Formular ist zu gross.")
        return gewaehlt

    def _ist_bewerbung(self, g):
        """Newsletter und Suche sind auch Formulare. Eine Bewerbung fragt nach mehr."""
        if g.hat("file", "textarea", "password"):
            return True
        namen = {regeln.schluessel_fuer(f, [x for _, x in g.felder], self.auftrag.angaben) for _, f in g.felder}
        return bool(namen & {"vorname", "nachname", "name"}) or ("email" in namen and any(a == "weiter" for *_, a in g.knoepfe))

    def _benannt(self, g, schritt):
        """Felder mit über Läufe stabiler ID: [(feld_id, Stelle, Rohdaten)]."""
        gezaehlt = {}
        liste = []
        for i, f in g.felder:
            art = _ARTEN.get(f["typ"], "text")
            teile = [g.rahmen.schluessel, schritt, f["name"] or f["kennung"] or f["beschriftung"], art]
            if art == "haken":
                teile.append(f["wahlwert"])
            grund = hashlib.sha256(json.dumps(teile).encode()).hexdigest()[:16]
            nr = gezaehlt[grund] = gezaehlt.get(grund, 0) + 1
            f["art"] = art
            f["einwilligung"] = art == "haken" and (f["pflicht"] or regeln.ist_einwilligung(f["beschriftung"]))
            liste.append((grund if nr == 1 else f"{grund}-{nr}", i, f))
        return liste

    # --- Ausfüllen ---

    async def _ausfuellen(self):
        """Füllt alle Schritte aus und hält vor dem Absenden an. Setzt self.knopf, wenn alles bereit ist."""
        await self._oeffnen()
        for schritt in range(1, MAX_SCHRITTE + 1):
            g, offen = await self._schritt(schritt)
            await self._bild()
            if self.meldungen:
                return "fragen", " ".join(self.meldungen)
            if offen:
                return "fragen", f"Offene Angaben: {offen}."
            arten = sorted(art for *_, art in g.knoepfe)
            if arten not in (["absenden"], ["weiter"]):
                raise Halt("von_hand", "Es ist nicht sicher, welcher Knopf die Bewerbung absendet.")
            stelle, roh, art = g.knoepfe[0]
            self._ziel_pruefen(g, roh, art)
            knopf = await self._element(g, "knoepfe", stelle)
            if art == "absenden":
                self.knopf = knopf
                return "bereit", ""
            await self._weiter(g, knopf)
        raise Halt("von_hand", "Das Formular hat zu viele Schritte.")

    def _ziel_pruefen(self, g, knopf, art):
        form = g.rahmen.lage["formulare"][g.form] if g.form >= 0 else None
        ziel = knopf["ziel"] or (form["ziel"] if form else self.page.url)
        # Ein Rahmen aus srcdoc hat die Adresse about:srcdoc und sendet per Skript, das prüft _erlaubt.
        self.ziel_host = host_von(ziel) or ("" if ziel != "about:srcdoc" else host_von(self.page.url))
        if self.ziel_host not in self.auftrag.hosts:
            raise Halt("von_hand", "Das Formular sendet an eine fremde Adresse.")
        if (knopf["fenster"] or (form["fenster"] if form else "")).lower() not in ("", "_self", "_top", "_parent"):
            raise Halt("von_hand", "Das Formular öffnet beim Senden ein neues Fenster.")
        if art == "absenden" and form and not form["ohnePruefung"] and g.form in g.rahmen.lage["verborgenPflicht"]:
            raise Halt("von_hand", "Das Formular hat ein verstecktes Pflichtfeld.")

    async def _schritt(self, schritt):
        """Füllt einen Schritt, auch Felder, die erst durch eine Antwort erscheinen."""
        g = await self._waehlen(schritt)
        self.phase = "fuellen"
        self.filter.abdichten()
        versucht = set()
        for _ in range(6):
            neu = [x for x in self._benannt(g, schritt) if x[0] not in versucht]
            if not neu:
                break
            for fid, stelle, roh in neu:
                versucht.add(fid)
                await self._feld(g, fid, stelle, roh)
            await self._ruhe(3)
            g = await self._waehlen(schritt, warten=False)

        offen = []
        for fid, _, roh in self._benannt(g, schritt):
            quelle = self.erledigt.get(fid, "offen")
            if quelle != "offen" and not roh["gueltig"]:
                if not roh["einwilligung"]:
                    self.meldungen.append(f"Der Wert für «{roh['beschriftung'][:80]}» passt nicht zum Feld.")
                quelle = "offen"
            if roh["art"] == "datei" and quelle != "offen" and not roh["wert"]:
                raise Halt("von_hand", "Das Formular übernimmt die Dateien nicht.")
            noetig = roh["pflicht"] or (roh["einwilligung"] and not regeln.ist_freiwillig(roh["beschriftung"]))
            wert = roh["wert"] or ("nein" if roh["art"] == "haken" else "")
            if quelle != "offen" and not wert and noetig:
                quelle = "offen"
            if noetig and quelle == "offen" and not roh["nurLesen"]:
                offen.append("«" + roh["beschriftung"][:80] + "»")
            self.felder.append({
                "id": fid, "schritt": schritt, "beschriftung": roh["beschriftung"], "art": roh["art"],
                "pflicht": noetig and not roh["nurLesen"], "optionen": self._optionen(roh), "wert": wert,
                "quelle": quelle, "einwilligung": roh["einwilligung"], "link": roh["link"],
                "schluessel": regeln.merkschluessel(roh, [f for _, f in g.felder])})
        return g, ", ".join(offen)

    def _optionen(self, roh):
        if roh["art"] == "datei":
            return [a for a in regeln.DATEI_ARTEN if any(d["art"] == a for d in self.auftrag.dateien)]
        return [o["text"] for o in roh["optionen"] if not o["leer"]]

    def _entscheiden(self, fid, roh, alle):
        """(quelle, was) für ein Feld oder None. `was`: Text, Stelle der Option, Häkchen oder Dateien."""
        a = self.auftrag
        antwort = a.antworten.get(fid)
        if roh["nurLesen"]:
            return None
        if roh["einwilligung"]:
            ja = a.einwilligungen.get(fid)
            if ja is None:
                # Von der Seite angekreuzt ist nicht zugestimmt: wegnehmen, bis der Nutzer es bestätigt.
                return ("offen", False) if roh["wert"] == "ja" else None
            return "antwort", ja
        if roh["art"] == "haken":
            ja = {"ja": True, "true": True, "nein": False, "false": False, "": False}.get(regeln.normal(antwort))
            return None if antwort is None or ja is None else ("antwort", ja)
        if roh["art"] == "datei":
            art = regeln.datei_art(roh, sum(f["typ"] == "file" for f in alle)) if antwort is None else antwort.strip()
            if antwort is None and regeln.verlangt_nachweis(roh) and not any(d["art"] == "beilage" for d in a.dateien):
                return None     # ohne gewählte Beilage fehlt etwas Verlangtes: der Nutzer entscheidet
            dateien = [d for d in a.dateien if d["art"] == art and regeln.datei_passt(d, roh["annahme"])]
            if not dateien or (len(dateien) > 1 and not roh["mehrere"]):
                return None
            return ("datei" if antwort is None else "antwort"), dateien

        if antwort is not None:
            werte = [("antwort", antwort)]
        elif regeln.ist_einwilligung(roh["beschriftung"]):
            return None     # auch als Auswahl oder Ja/Nein: nur der Nutzer
        else:
            werte = [("regel", regeln.angabe(regeln.schluessel_fuer(roh, alle, a.angaben), a.angaben)),
                     ("zuordnung", regeln.angabe(a.zuordnung.get(fid, ""), a.angaben))]
        for quelle, wert in werte:
            if roh["art"] in ("auswahl", "radio"):
                wert = regeln.option_fuer(wert, roh["optionen"]) if wert else None
                if wert is not None:
                    return quelle, wert
                continue
            if roh["art"] == "datum" and wert:
                wert = regeln.datum_iso(wert)
            if roh["maxLaenge"] and len(wert) > roh["maxLaenge"]:
                if quelle == "antwort":
                    self.meldungen.append(
                        f"Die Antwort für «{roh['beschriftung'][:80]}» ist zu lang (höchstens {roh['maxLaenge']} Zeichen).")
                continue
            if wert or quelle == "antwort":
                return quelle, wert
        return None

    async def _element(self, g, liste, stelle, option=None):
        griff = await g.rahmen.griff.evaluate_handle(
            "(r, [l, i, o]) => o === null ? r[l][i] : r[l][i][o]", [liste, stelle, option])
        return griff.as_element()

    async def _feld(self, g, fid, stelle, roh):
        entscheid = self._entscheiden(fid, roh, [f for _, f in g.felder])
        if not entscheid:
            return
        quelle, was = entscheid
        try:
            el = await self._element(g, "elemente", stelle, was if roh["art"] == "radio" else None)
            if roh["art"] == "radio":
                await el.evaluate("e => { if (!e.checked) e.click() }")
            elif roh["art"] == "haken":
                await el.evaluate("(e, ja) => { if (e.checked !== ja) e.click() }", was)
            elif roh["art"] == "auswahl":
                await el.select_option(index=was)
            elif roh["art"] == "datei":
                await self._dateien_anhaengen(el, was)
            else:
                await el.fill(was)
                await el.evaluate("e => e.blur()")
        except BrowserFehler:
            return      # Feld nimmt den Wert nicht an: bleibt offen
        self.erledigt[fid] = quelle

    async def _dateien_anhaengen(self, el, dateien):
        vorher = len(self.gesperrt)
        self.datei_dran = True
        # Aus dem Speicher, es liegt nie eine Datei auf der Platte.
        await el.set_input_files([{"name": d["name"], "mimeType": d["typ"], "buffer": d["inhalt"]} for d in dateien])
        await self._ruhe(2)
        if any(art in ("fetch", "xhr", "document") for _, art in self.gesperrt[vorher:]):
            raise Halt("von_hand", "Das Formular lädt Dateien schon beim Auswählen hoch, also vor der Freigabe.")

    async def _weiter(self, g, knopf):
        merkmal, text = g.merkmal, g.rahmen.lage["text"]
        vorher = len(self.gesperrt)
        self.phase = "weiter"
        await self._klick(knopf)
        ende = time.monotonic() + 10
        while time.monotonic() < ende:
            await self._ruhe(5)
            if any(art in ("fetch", "xhr", "document") for _, art in self.gesperrt[vorher:]) and self.datei_dran:
                raise Halt("von_hand", "Das Formular überträgt Dateien schon vor dem letzten Schritt.")
            rahmen = await self._lesen()
            jetzt = "\n".join(r.lage["text"] for r in rahmen)
            if regeln.bestaetigt(text, jetzt):
                # «Weiter» hat gegen jede Erwartung abgesendet. Das darf nie als «nicht gesendet» gelten.
                self.geklickt = True
                raise Halt("von_hand", "Nach «Weiter» kam schon eine Bestätigung. Prüfe, ob die Bewerbung angekommen ist.")
            merkmale = [x.merkmal for x in self._gruppen(rahmen)]
            if merkmal not in merkmale and any(m not in self.ignoriert for m in merkmale):
                self.phase = "fuellen"
                return
            await asyncio.sleep(0.3)
        raise Halt("von_hand", "Das Formular geht nach «Weiter» nicht zum nächsten Schritt.")

    async def _klick(self, knopf):
        try:
            await knopf.click(trial=True)
        except BrowserFehler:
            raise Halt("von_hand", "Der Knopf ist verdeckt oder gesperrt.") from None
        # Hat er aufgelegt, gilt die Bewerbung bei ihm als «unklar», und der Nutzer gibt sie vielleicht neu frei.
        if not self.noch_da():
            raise Halt("abgebrochen", "Der Aufrufer wartet nicht mehr.")
        if self.phase == "absenden":
            self.filter.scharf()
            self.geklickt = True
        await knopf.click(no_wait_after=True)

    # --- Absenden ---

    async def _absenden(self, freigabe):
        zustand, grund = await self._ausfuellen()
        if zustand != "bereit":
            return "abgebrochen", "Das Formular ist nicht mehr vollständig ausgefüllt. " + grund
        jetzt = fingerabdruck(self.auftrag, self.felder, self.ziel_host)
        if not hmac.compare_digest(jetzt, freigabe):
            return "abgebrochen", "Das Formular oder die Angaben haben sich seit der Freigabe geändert."
        if self.ende - time.monotonic() < min(WARTEN_AUF_BESTAETIGUNG, self.zeitlimit / 4):
            return "abgebrochen", "Die Zeit reicht nicht mehr zum Absenden."
        vorher = await self._texte()
        self.fremdes_ziel = False
        self.phase = "absenden"
        await self._klick(self.knopf)
        return await self._ergebnis(vorher)

    async def _texte(self):
        # shortcut: Text in Shadow DOM fehlt, dann heisst es «unklar». Erweitern, wenn eine Firma das braucht.
        texte = []
        for f in self.page.frames:
            try:
                if host_von(await f.evaluate("self.origin")) in self.auftrag.hosts:
                    texte.append(await f.evaluate("document.body ? document.body.innerText : ''"))
            except BrowserFehler:
                continue
        return "\n".join(texte)

    async def _ergebnis(self, vorher):
        ende = min(time.monotonic() + WARTEN_AUF_BESTAETIGUNG, self.ende - 2)
        klar = False
        while not klar and time.monotonic() < ende:
            await self._ruhe(2)
            klar = (self.angekommen and not self.umgeleitet and self.status < 400 and not self.unterwegs
                    and regeln.bestaetigt(vorher, await self._texte()))
        await self._bild()
        self.bestaetigungsbild = True
        if klar:
            return "verschickt", ""
        if self.umgeleitet:
            return "unklar", "Die Firma hat die Bewerbung an eine fremde Adresse umgeleitet."
        if self.fremdes_ziel or host_von(self.page.url) not in self.auftrag.hosts:
            return "unklar", "Nach dem Absenden wollte das Formular zu einer fremden Adresse. Das wurde gesperrt."
        if self.captcha:
            return "unklar", "Nach dem Absenden kam ein Captcha."
        return "unklar", "Es kam keine klare Bestätigung."


async def _still(aufgabe):
    try:
        await aufgabe
    except BrowserFehler:
        pass


async def aufraeumen(*schritte, limit=30):
    """Führt alle Schritte aus. False, wenn sich einer nicht beenden liess.

    Auf einem voll ausgelasteten Rechner braucht das Schliessen über 20 s. Ein Neustart wäre dann falsch."""
    sauber = True
    for schritt in schritte:
        if not schritt:
            continue
        try:
            await asyncio.wait_for(schritt(), limit)
        except Exception as e:
            log.error("Aufräumen gescheitert: %s", type(e).__name__)
            # Ein Browser, der schon weg ist, meldet beim Schliessen einen Fehler: das ist sauber.
            sauber = sauber and not isinstance(e, TimeoutError)
    return sauber


async def browser_starten(pw, sandbox, port):
    return await pw.chromium.launch(
        chromium_sandbox=sandbox, args=CHROMIUM_ARGS,
        # <-loopback>: auch Anfragen an 127.0.0.1 gehen durch den Filter.
        proxy={"server": f"http://127.0.0.1:{port}", "bypass": "<-loopback>"})


async def selbsttest(sandbox):
    """Startet den Browser einmal. Scheitert, wenn die Sandbox auf diesem Rechner nicht geht."""
    async with async_playwright() as pw:
        browser = await browser_starten(pw, sandbox, 9)
        await browser.close()
