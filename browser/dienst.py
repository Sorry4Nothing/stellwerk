"""HTTP-Teil des Browser-Diensts. Vertrag und Betrieb: README.md."""
import asyncio
import base64
import binascii
import hmac
import json
import logging
import os
import re
import select
import sys
import tempfile
import threading
import time
from contextlib import contextmanager
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from druck import Druck
from formular import Auftrag, Lauf, selbsttest
from netzfilter import Netz, host_normal
from regeln import DATEI_ARTEN

log = logging.getLogger("browser")

PORT = 8090
ZEITLIMIT = 90
ZEITLIMIT_PDF = 30
WARTEN = 120         # ein ganzer Auftrag davor. browserLimit in internal/versand/browser.go rechnet damit.
WARTEN_PDF = 120
TAKT = 0.5
MAX_ANFRAGE = 40 << 20
MAX_ANFRAGE_PDF = 8 << 20
MAX_DATEI = 15 << 20
MAX_DATEIEN = 12
MAX_WERT = 20000
MAX_EINTRAEGE = 300
TYPEN = ("application/pdf", "image/png", "image/jpeg", "application/msword",
         "application/vnd.openxmlformats-officedocument.wordprocessingml.document")


class Ungueltig(Exception):
    """Eingabe passt nicht zum Vertrag. Der Text nennt nur das Feld, nie den Wert."""


def _texte(daten, name, typ=str):
    wert = daten.get(name)
    if wert is None:    # Go schreibt eine leere Map als null
        return {}
    if not isinstance(wert, dict) or len(wert) > MAX_EINTRAEGE or not all(
            isinstance(v, typ) and (typ is bool or len(v) <= MAX_WERT) for v in wert.values()):
        raise Ungueltig(f"«{name}» ist ungültig")
    return wert


def _dateien(daten):
    liste = daten.get("dateien")
    if liste is None:
        return []
    if not isinstance(liste, list) or len(liste) > MAX_DATEIEN:
        raise Ungueltig("«dateien» ist ungültig")
    ergebnis = []
    for d in liste:
        if not isinstance(d, dict) or not all(isinstance(d.get(k), str) for k in ("art", "name", "typ", "inhalt")):
            raise Ungueltig("«dateien» ist ungültig")
        if d["art"] not in DATEI_ARTEN:
            raise Ungueltig("«dateien.art» ist ungültig")
        if not re.fullmatch(r"[^\x00-\x1f\x7f/\\:*?\"<>|]{1,200}", d["name"]) or d["name"].startswith("."):
            raise Ungueltig("«dateien.name» ist ungültig")
        if d["typ"] not in TYPEN:
            raise Ungueltig("«dateien.typ» ist nicht erlaubt")
        try:
            inhalt = base64.b64decode(d["inhalt"], validate=True)
        except (binascii.Error, ValueError):
            raise Ungueltig("«dateien.inhalt» ist kein Base64") from None
        if not 0 < len(inhalt) <= MAX_DATEI:
            raise Ungueltig("«dateien.inhalt» ist leer oder zu gross")
        ergebnis.append({"art": d["art"], "name": d["name"], "typ": d["typ"], "inhalt": inhalt})
    return ergebnis


def auftrag_lesen(roh):
    try:
        daten = json.loads(roh)
    except (ValueError, RecursionError):
        raise Ungueltig("Kein gültiges JSON") from None
    if not isinstance(daten, dict):
        raise Ungueltig("Kein gültiges JSON")
    url, hosts = daten.get("url"), daten.get("erlaubte_hosts")
    if not isinstance(url, str) or not 0 < len(url) <= 4000:
        raise Ungueltig("«url» fehlt oder ist ungültig")
    if not isinstance(hosts, list) or not 0 < len(hosts) <= 10 or not all(isinstance(h, str) and host_normal(h) for h in hosts):
        raise Ungueltig("«erlaubte_hosts» fehlt oder ist ungültig")
    return daten, Auftrag(
        url=url, hosts=frozenset(host_normal(h) for h in hosts), angaben=_texte(daten, "angaben"),
        dateien=_dateien(daten), zuordnung=_texte(daten, "zuordnung"), antworten=_texte(daten, "antworten"),
        einwilligungen=_texte(daten, "einwilligungen", bool))


def html_lesen(roh):
    try:
        daten = json.loads(roh)
    except (ValueError, RecursionError):
        raise Ungueltig("Kein gültiges JSON") from None
    html = daten.get("html") if isinstance(daten, dict) else None
    if not isinstance(html, str) or not html.strip():
        raise Ungueltig("«html» fehlt oder ist ungültig")
    return html


@contextmanager
def temp_ordner():
    """Der Browser nimmt seinen Temp-Ordner nur aus der Umgebung. Danach gilt wieder die alte, sonst zeigt sie auf
    einen gelöschten Ordner. Nur mit dem Schloss `belegt` aufrufen: die Umgebung gilt für den ganzen Prozess."""
    vorher = {name: os.environ.get(name) for name in ("TMPDIR", "TEMP", "TMP")}
    with tempfile.TemporaryDirectory(prefix="auftrag-", ignore_cleanup_errors=True) as ordner:
        os.environ.update(dict.fromkeys(vorher, ordner))
        try:
            yield
        finally:
            for name, wert in vorher.items():
                if wert is None:
                    del os.environ[name]
                else:
                    os.environ[name] = wert


class Dienst(ThreadingHTTPServer):
    daemon_threads = True

    def __init__(self, adresse, token, netz=Netz(), zeitlimit=ZEITLIMIT, sandbox=True):
        if len(token) < 16:
            raise ValueError("BROWSER_TOKEN fehlt oder ist kürzer als 16 Zeichen")
        self.token = token.encode()
        self.netz = netz
        self.zeitlimit = zeitlimit
        self.zeitlimit_pdf = ZEITLIMIT_PDF
        self.warten = WARTEN
        self.warten_pdf = WARTEN_PDF
        self.sandbox = sandbox
        self.belegt = threading.Lock()
        self.endet = False          # gleich startet der Dienst neu
        super().__init__(adresse, Anfrage)

    def handle_error(self, request, client_address):
        # Ohne Traceback: er könnte Inhalte zeigen.
        log.error("Anfrage gescheitert: %s", type(sys.exception()).__name__)


class Anfrage(BaseHTTPRequestHandler):
    timeout = 30
    server_version = "Stellwerk-Browser"
    sys_version = ""

    def log_message(self, format, *args):
        pass    # eigene Zeilen ohne Inhalte, siehe do_POST

    def antworten(self, status, daten):
        roh = json.dumps(daten, ensure_ascii=False).encode("utf-8", "replace")
        self.send_response(status)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(roh)))
        self.send_header("Cache-Control", "no-store")
        self.end_headers()
        self.wfile.write(roh)

    def fehler(self, status, text):
        self.antworten(status, {"fehler": text})

    def angemeldet(self, laenge=0):
        kopf = self.headers.get("Authorization", "").encode("latin-1", "replace")
        if hmac.compare_digest(kopf, b"Bearer " + self.server.token):
            return True
        self.verwerfen(laenge)
        self.fehler(401, "Token fehlt oder ist falsch")
        return False

    def do_GET(self):
        if self.path == "/health":
            self.antworten(200, {"status": "ok"})
        elif self.angemeldet():
            self.fehler(404, "Nicht gefunden")

    def verwerfen(self, laenge):
        """Liest den Rest der Anfrage weg. Sonst bricht die Verbindung ab, bevor die Antwort ankommt,
        und der Aufrufer weiss nicht, dass nichts abgesendet wurde."""
        while laenge > 0 and (stueck := self.rfile.read(min(laenge, 65536))):
            laenge -= len(stueck)

    def do_POST(self):
        kopf = self.headers.get("Content-Length", "")
        if not re.fullmatch(r"\d{1,12}", kopf):
            return self.fehler(411, "Content-Length fehlt")
        laenge = int(kopf)
        if laenge > MAX_ANFRAGE:
            return self.fehler(413, "Anfrage zu gross")
        if not self.angemeldet(laenge):
            return
        if self.path not in ("/pruefen", "/absenden", "/pdf"):
            self.verwerfen(laenge)
            return self.fehler(404, "Nicht gefunden")
        if self.path == "/pdf" and laenge > MAX_ANFRAGE_PDF:
            self.verwerfen(laenge)
            return self.fehler(413, "Anfrage zu gross")
        roh = self.rfile.read(laenge)
        if len(roh) != laenge:
            return self.fehler(400, "Anfrage unvollständig")
        if self.path == "/pdf":
            return self.pdf(roh)
        try:
            daten, auftrag = auftrag_lesen(roh)
            freigabe = daten.get("fingerabdruck")
            if self.path == "/absenden" and not (isinstance(freigabe, str) and re.fullmatch(r"[0-9a-f]{64}", freigabe)):
                raise Ungueltig("«fingerabdruck» fehlt oder ist ungültig")
        except Ungueltig as e:
            return self.fehler(400, str(e))
        lauf = Lauf(auftrag, self.server.netz, self.server.zeitlimit, self.server.sandbox)
        lauf.noch_da = self.verbunden

        async def formular():
            ergebnis = await (lauf.pruefen() if self.path == "/pruefen" else lauf.absenden(freigabe))
            log.info("%s: %s, %d Felder", self.path[1:], ergebnis["zustand"], len(lauf.felder))
            return 200, ergebnis

        self.im_browser(lauf, self.server.warten, formular)

    def pdf(self, roh):
        try:
            html = html_lesen(roh)
        except Ungueltig as e:
            return self.fehler(400, str(e))
        druck = Druck(html, self.server.zeitlimit_pdf, self.server.sandbox)
        self.im_browser(druck, self.server.warten_pdf, druck.drucken)

    def verbunden(self):
        """Nach der Anfrage schickt der Aufrufer nichts mehr: ist doch etwas zu lesen, hat er aufgelegt."""
        return not select.select([self.connection], [], [], 0)[0]

    def belegen(self, warten):
        """Wartet, bis der Browser frei ist. False: es gibt nichts zu tun, der Aufrufer ist weg oder hat 409 bekommen."""
        ende = time.monotonic() + warten
        while self.verbunden():
            rest = ende - time.monotonic()
            if rest <= 0 or self.server.endet:
                self.fehler(409, "Es läuft schon ein Auftrag")
                return False
            # In kurzen Stücken, damit aufgegebene Aufträge gleich aus der Schlange gehen.
            if self.server.belegt.acquire(timeout=min(rest, TAKT)):
                if self.verbunden():
                    return True
                self.server.belegt.release()
                return False
        return False

    def im_browser(self, arbeit, warten, ablauf):
        """Führt einen Auftrag allein im Browser aus und antwortet. `ablauf` liefert (HTTP-Status, Antwort)."""
        if not self.belegen(warten):
            return
        beginn = time.monotonic()
        try:
            try:
                # Eigener Ordner für Profil und Zwischendateien des Browsers: ist danach weg, auch nach einem Absturz.
                with temp_ordner():
                    status, antwort = asyncio.run(ablauf())
            finally:
                # Sonst bleibt das Schloss zu: der Neustart unten darf keine Bewerbung treffen, die eben beginnt.
                if arbeit.sauber:
                    self.server.belegt.release()
                else:
                    self.server.endet = True
            log.info("%s: Status %d, %.1f s", self.path[1:], status, time.monotonic() - beginn)
            self.antworten(status, antwort)
        finally:
            if not arbeit.sauber:
                log.error("Browser lässt sich nicht beenden, Dienst startet neu")
                time.sleep(2 * TAKT)    # wer wartet, bekommt noch 409 statt eines Abbruchs, der als «unklar» gilt
                os._exit(1)


def main():
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(message)s")
    # asyncio schreibt sonst ganze Fehlermeldungen des Browsers samt Adressen und Werten.
    logging.getLogger("asyncio").disabled = True
    # Aus der Umgebung nehmen, damit der Browser das Token nicht erbt.
    token = os.environ.pop("BROWSER_TOKEN", "")
    sandbox = os.environ.get("BROWSER_SANDBOX", "an") != "aus"
    try:
        dienst = Dienst(("", PORT), token, sandbox=sandbox)
    except ValueError as e:
        sys.exit(f"Fehler: {e}")
    if not sandbox:
        log.warning("Chromium läuft ohne eigene Sandbox (BROWSER_SANDBOX=aus)")
    try:
        asyncio.run(selbsttest(sandbox))
    except Exception as e:
        sys.exit(f"Fehler: Chromium startet nicht ({type(e).__name__}). Sandbox und seccomp-Profil prüfen, siehe README.")
    log.info("Browser-Dienst bereit auf Port %d", PORT)
    dienst.serve_forever()


if __name__ == "__main__":
    main()
