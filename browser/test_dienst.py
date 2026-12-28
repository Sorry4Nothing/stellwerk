"""Tests des Browser-Diensts mit echtem Chromium gegen den lokalen Testserver. Alle Angaben sind erfunden."""
import base64
import http.client
import json
import logging
import os
import socket
import struct
import tempfile
import threading
import time

import pytest
import trustme

import dienst as dienst_modul
import formular
from dienst import Dienst
from netzfilter import Netz
from testserver import FREMD, HOST, INTERN, Testserver, seite

TOKEN = "test" * 5
PDF = b"%PDF-1.4 erfunden"
ANGABEN = {"vorname": "Erika", "nachname": "Muster", "email": "erika@muster.example", "telefon": "000 000 00 00",
           "strasse": "Beispielweg 1", "plz": "0000", "ort": "Musterdorf"}


@pytest.fixture(scope="session")
def ca():
    return trustme.CA()


@pytest.fixture
def server(ca):
    s = Testserver(ca)
    yield s
    s.shutdown()
    s.server_close()


@pytest.fixture
def intern(ca):
    """Steht für einen Dienst im Heimnetz: jede Verbindung zählt."""
    s = Testserver(ca)
    yield s
    s.shutdown()
    s.server_close()


class Aufrufer:
    def __init__(self, server, zeitlimit=60):
        async def aufloesen(host, port):
            return {HOST: ["127.0.0.1"], FREMD: ["127.0.0.1"], INTERN: ["127.0.0.1"]}.get(host, [host])

        netz = Netz(aufloesen=aufloesen, ausnahmen=frozenset({("127.0.0.1", server.port)}), zertifikate_pruefen=False)
        self.dienst = Dienst(("127.0.0.1", 0), TOKEN, netz=netz, zeitlimit=zeitlimit)
        self.server = server
        threading.Thread(target=self.dienst.serve_forever, daemon=True).start()

    def roh(self, methode, pfad, daten=None, token=TOKEN):
        v = http.client.HTTPConnection("127.0.0.1", self.dienst.server_address[1], timeout=120)
        kopf = {"Authorization": f"Bearer {token}"} if token else {}
        v.request(methode, pfad, None if daten is None else json.dumps(daten), kopf)
        a = v.getresponse()
        return a.status, json.loads(a.read())

    def eingabe(self, pfad, **mehr):
        return {"url": self.server.adresse(pfad), "erlaubte_hosts": [HOST], "angaben": ANGABEN,
                "dateien": [{"art": "gesamt", "name": "Bewerbung.pdf", "typ": "application/pdf",
                             "inhalt": base64.b64encode(PDF).decode()}], **mehr}

    def pruefen(self, pfad, **mehr):
        status, a = self.roh("POST", "/pruefen", self.eingabe(pfad, **mehr))
        assert status == 200, a
        assert self.server.gesendet == [], "/pruefen darf nie absenden"
        return a

    def absenden(self, pfad, fingerabdruck, **mehr):
        status, a = self.roh("POST", "/absenden", self.eingabe(pfad, fingerabdruck=fingerabdruck, **mehr))
        assert status == 200, a
        assert len(self.server.gesendet) <= 1, "nie mehr als einmal absenden"
        return a


@pytest.fixture
def d(server):
    a = Aufrufer(server)
    yield a
    a.dienst.shutdown()
    a.dienst.server_close()


def feld(antwort, beschriftung):
    treffer = [f for f in antwort["felder"] if beschriftung in f["beschriftung"]]
    assert len(treffer) == 1, [f["beschriftung"] for f in antwort["felder"]]
    return treffer[0]


def klein(server, pfad="/klein", **ersetzen):
    server.seiten[pfad] = seite("klein", **ersetzen)
    return pfad


# --- HTTP-Teil ---

def test_health_ohne_token(d):
    assert d.roh("GET", "/health", token=None) == (200, {"status": "ok"})


@pytest.mark.parametrize("token", [None, "", "falsch" * 4, TOKEN + "x"])
def test_falsches_token(d, server, token):
    for pfad in ("/pruefen", "/absenden"):
        # Auch mit grossem Inhalt muss die Antwort ankommen.
        assert d.roh("POST", pfad, d.eingabe("/klein", rest="x" * 5_000_000), token=token)[0] == 401
    assert server.anfragen == []


def test_kurzes_token_startet_nicht():
    with pytest.raises(ValueError):
        Dienst(("127.0.0.1", 0), "zu-kurz")


@pytest.mark.parametrize("aenderung", [
    {"url": ""}, {"url": 5}, {"erlaubte_hosts": []}, {"angaben": {"vorname": 1}}, {"einwilligungen": {"x": "ja"}},
    {"dateien": [{"art": "gesamt", "name": "../x.pdf", "typ": "application/pdf", "inhalt": "QQ=="}]},
    {"dateien": [{"art": "gesamt", "name": "x.pdf", "typ": "text/html", "inhalt": "QQ=="}]},
    {"dateien": [{"art": "gesamt", "name": "x.pdf", "typ": "application/pdf", "inhalt": "kein base64"}]},
])
def test_ungueltige_eingabe(d, aenderung):
    assert d.roh("POST", "/pruefen", d.eingabe("/klein") | aenderung)[0] == 400


def test_absenden_braucht_fingerabdruck(d):
    assert d.roh("POST", "/absenden", d.eingabe("/klein"))[0] == 400


def test_zweiter_auftrag_wartet(d, server):
    klein(server)
    freigabe = d.pruefen("/klein")["fingerabdruck"]
    with d.dienst.belegt:
        d.dienst.warten = 0.1
        for pfad in ("/pruefen", "/absenden"):
            assert d.roh("POST", pfad, d.eingabe("/klein", fingerabdruck=freigabe))[0] == 409
        assert d.roh("GET", "/health", token=None)[0] == 200
        d.dienst.warten = 60
        ergebnis = []
        t = threading.Thread(target=lambda: ergebnis.append(d.absenden("/klein", freigabe)))
        t.start()
        time.sleep(1)
        assert ergebnis == [] and server.gesendet == []
    t.join()
    assert ergebnis[0]["zustand"] == "verschickt" and len(server.gesendet) == 1


@pytest.mark.parametrize("abgebrochen", [False, True], ids=["geschlossen", "zurückgesetzt"])
def test_aufgegebener_auftrag_startet_nie(d, server, monkeypatch, abgebrochen):
    """Wer beim Warten auflegt, bekommt weder eine Bewerbung noch ein PDF, und niemand steht mehr in der Schlange."""
    klein(server)
    freigabe = d.pruefen("/klein")["fingerabdruck"]
    vorher = list(server.anfragen)
    gestartet, wartend = [], []
    echt = dienst_modul.Anfrage.belegen

    def belegen(self, warten):
        wartend.append(self.path)
        gestartet.append(echt(self, warten))
        return gestartet[-1]

    monkeypatch.setattr(dienst_modul.Anfrage, "belegen", belegen)
    with d.dienst.belegt:
        for pfad, daten in [("/absenden", d.eingabe("/klein", fingerabdruck=freigabe)), ("/pdf", {"html": "x"}), ("/pdf", {"html": "x"})]:
            v = http.client.HTTPConnection("127.0.0.1", d.dienst.server_address[1])
            v.request("POST", pfad, json.dumps(daten), {"Authorization": f"Bearer {TOKEN}"})
            while not wartend:
                time.sleep(0.01)
            wartend.clear()
            if abgebrochen:
                v.sock.setsockopt(socket.SOL_SOCKET, socket.SO_LINGER, struct.pack("hh" if os.name == "nt" else "ii", 1, 0))
            v.close()
        ende = time.monotonic() + 10
        while len(gestartet) < 3 and time.monotonic() < ende:
            time.sleep(0.05)
        assert gestartet == [False] * 3, "gehen schon aus der Schlange, solange der Browser belegt ist"
    assert server.anfragen == vorher and server.gesendet == []


def test_auflegen_kurz_vor_dem_start(d, server, monkeypatch):
    """Das Schloss wird frei, während der Aufrufer auflegt: geprüft wird nach dem Warten nochmals."""
    klein(server)
    antworten = [True, False]
    monkeypatch.setattr(dienst_modul.Anfrage, "verbunden", lambda self: antworten.pop(0))
    with pytest.raises(http.client.RemoteDisconnected):
        d.roh("POST", "/absenden", d.eingabe("/klein", fingerabdruck="0" * 64))
    assert antworten == [] and server.anfragen == [] and not d.dienst.belegt.locked()


def test_neustart_trifft_keinen_wartenden(d, server, monkeypatch):
    """Lässt sich der Browser nicht beenden, beginnt nichts Neues, und wer wartet, bekommt 409 statt «unklar»."""
    klein(server)
    im_lauf, weiter, beendet = threading.Event(), threading.Event(), []

    async def haengt(self):
        im_lauf.set()
        weiter.wait(30)
        self.sauber = False
        return {"zustand": "bereit"}

    monkeypatch.setattr(formular.Lauf, "pruefen", haengt)
    monkeypatch.setattr(dienst_modul.os, "_exit", beendet.append)
    ergebnis = []
    erster = threading.Thread(target=lambda: ergebnis.append(d.roh("POST", "/pruefen", d.eingabe("/klein"))[0]))
    erster.start()
    im_lauf.wait(30)
    zweiter = threading.Thread(target=lambda: ergebnis.append(
        d.roh("POST", "/absenden", d.eingabe("/klein", fingerabdruck="0" * 64))[0]))
    zweiter.start()
    time.sleep(0.3)
    weiter.set()
    erster.join()
    zweiter.join()
    assert sorted(ergebnis) == [200, 409] and server.anfragen == []
    ende = time.monotonic() + 10
    while not beendet and time.monotonic() < ende:
        time.sleep(0.05)
    assert beendet == [1]


def test_umgebung_bleibt_wie_sie_war(d, server, monkeypatch):
    """Sonst zeigt TMP nach dem Auftrag auf einen gelöschten Ordner, und jedes spätere Programm scheitert daran."""
    monkeypatch.delenv("TMPDIR", raising=False)
    vorher = dict(os.environ)
    d.pruefen(klein(server))
    assert dict(os.environ) == vorher


# --- Ausfüllen und Absenden ---

def antworten_einseitig(a):
    return {"antworten": {feld(a, "Lohnvorstellung")["id"]: "nach Absprache", feld(a, "Anrede")["id"]: "Keine Angabe",
                          feld(a, "Verfügbarkeit")["id"]: "1.3.2030"},
            "einwilligungen": {feld(a, "Datenschutz")["id"]: True, feld(a, "Newsletter")["id"]: False}}


def test_einseitig_fragen_dann_absenden(d, server, caplog):
    caplog.set_level(logging.DEBUG)
    server.seiten["/stelle"] = seite("einseitig")
    a = d.pruefen("/stelle")
    assert a["zustand"] == "fragen"
    assert feld(a, "Vorname") | {"id": ""} == {
        "id": "", "schritt": 1, "beschriftung": "Vorname *", "art": "text", "pflicht": True, "optionen": [],
        "wert": "Erika", "quelle": "regel", "einwilligung": False, "link": "", "schluessel": "vorname"}
    assert feld(a, "Ihre E-Mail")["wert"] == "erika@muster.example"
    assert feld(a, "Referenzperson")["quelle"] == "offen" and feld(a, "Referenzperson")["wert"] == ""
    assert feld(a, "erfahren")["optionen"] == ["Inserat", "Empfehlung"]
    assert feld(a, "Anrede")["optionen"] == ["Frau", "Herr", "Keine Angabe"]
    assert (feld(a, "dossier")["wert"], feld(a, "dossier")["quelle"]) == ("Bewerbung.pdf", "datei")
    ds = feld(a, "Datenschutz")
    assert ds["einwilligung"] and ds["wert"] == "nein" and ds["link"] == server.adresse("/datenschutz")
    assert feld(a, "Newsletter")["wert"] == "nein" and feld(a, "Newsletter")["quelle"] == "offen"
    assert not any("Webseite" in f["beschriftung"] for f in a["felder"]), "versteckte Falle"
    for name in ("Lohnvorstellung", "Anrede", "Datenschutz"):
        assert name in a["grund"]
    assert base64.b64decode(a["screenshots"][0]).startswith(b"\x89PNG")

    mehr = antworten_einseitig(a)
    b = d.pruefen("/stelle", **mehr)
    assert b["zustand"] == "bereit", b["grund"]
    assert [f["id"] for f in b["felder"]] == [f["id"] for f in a["felder"]]
    assert b["fingerabdruck"] != a["fingerabdruck"]
    assert d.pruefen("/stelle", **mehr)["fingerabdruck"] == b["fingerabdruck"]

    c = d.absenden("/stelle", b["fingerabdruck"], **mehr)
    assert (c["zustand"], c["abgesendet"]) == ("verschickt", True), c["grund"]
    assert len(c["screenshots"]) == 2
    assert server.gesendet == [{
        "vorname": "Erika", "nachname": "Muster", "mail": "erika@muster.example", "email": "", "lohn": "nach Absprache",
        "kanal": "", "anrede": "3", "start": "2030-03-01", "dossier": ("Bewerbung.pdf", PDF), "datenschutz": "1", "falle": ""}]
    assert all("Stellwerk/1.0" in k and "Chrome" in k for k in server.kennungen)
    for geheim in ("Erika", "muster.example", "Bewerbung.pdf", "Absprache", TOKEN, HOST):
        assert geheim not in caplog.text


def test_einwilligung_nie_ueber_zuordnung_oder_antwort(d, server):
    server.seiten["/stelle"] = seite("einseitig")
    a = d.pruefen("/stelle")
    mehr = antworten_einseitig(a)
    fid = feld(a, "Datenschutz")["id"]
    del mehr["einwilligungen"][fid]
    mehr["antworten"][fid] = "ja"
    b = d.pruefen("/stelle", angaben=ANGABEN | {"x": "ja"}, zuordnung={fid: "x"}, **mehr)
    assert b["zustand"] == "fragen" and feld(b, "Datenschutz")["wert"] == "nein"


def test_zuordnung_nur_fuer_uebrige_felder(d, server):
    pfad = klein(server, MEHR='<label>Kürzel <input name="k1"></label><label>Heimat <input name="h1"></label>')
    a = d.pruefen(pfad)
    b = d.pruefen(pfad, zuordnung={feld(a, "Heimat")["id"]: "ort", feld(a, "Vorname")["id"]: "plz",
                                   feld(a, "Kürzel")["id"]: "gibt es nicht"})
    assert (feld(b, "Heimat")["wert"], feld(b, "Heimat")["quelle"]) == ("Musterdorf", "zuordnung")
    assert (feld(b, "Vorname")["wert"], feld(b, "Vorname")["quelle"]) == ("Erika", "regel")
    assert feld(b, "Kürzel")["quelle"] == "offen"


def test_feld_erscheint_nach_antwort(d, server):
    pfad = klein(server, MEHR="""<label>Anstellung <select name=a onchange="document.getElementById('z').hidden = this.value !== 'b'">
      <option value="">-</option><option value=a>fest</option><option value=b>befristet</option></select></label>
      <label id=z hidden>Bis wann? <input name=bis maxlength=10></label>""")
    a = d.pruefen(pfad)
    assert len(a["felder"]) == 4
    antworten = {feld(a, "Anstellung")["id"]: "befristet"}
    b = d.pruefen(pfad, antworten=antworten)
    antworten[feld(b, "Bis wann")["id"]] = "viel zu lange Antwort"
    c = d.pruefen(pfad, antworten=antworten)
    assert c["zustand"] == "fragen" and "zu lang" in c["grund"]


def test_nicht_bedienbares_feld(d, server):
    a = d.pruefen(klein(server, MEHR="<div role=combobox tabindex=0>Bitte wählen</div>"))
    assert a["zustand"] == "von_hand" and "bedient" in a["grund"]


def _datei(art, name):
    return {"art": art, "name": name, "typ": "application/pdf", "inhalt": base64.b64encode(PDF).decode()}


@pytest.mark.parametrize("beschriftung,mit_beilage", [
    ("Zeugnisse", "Zeugnis.pdf"), ("Diplome", "Zeugnis.pdf"), ("Abschlüsse", "Zeugnis.pdf"),
    ("Unterlagen (Zeugnisse, Diplome)", "Bewerbung.pdf"), ("Lebenslauf und Zeugnisse", "Bewerbung.pdf"),
    ("Certificats de travail et diplômes", "Zeugnis.pdf"), ("Referenzen", "Zeugnis.pdf"),
])
@pytest.mark.parametrize("einziges", [True, False])
def test_pflichtfeld_fuer_beilagen_fragt(d, server, beschriftung, mit_beilage, einziges):
    """Ohne gewählte Beilage bleibt das Feld offen, nie steht dort still der Lebenslauf oder die Bewerbung."""
    feld_html = f'<label>{beschriftung} * <input name="datei2" type="file" required></label>'
    if einziges:
        klein(server, **{'<label>Dossier * <input name="dossier" type="file" required></label>': feld_html})
    else:
        klein(server, MEHR=feld_html)
    dateien = [_datei("gesamt", "Bewerbung.pdf"), _datei("lebenslauf", "Lebenslauf.pdf"), _datei("anschreiben", "Anschreiben.pdf")]
    a = d.pruefen("/klein", dateien=dateien)
    f = feld(a, beschriftung)
    assert a["zustand"] == "fragen" and beschriftung in a["grund"]
    assert (f["quelle"], f["wert"], f["pflicht"], f["art"]) == ("offen", "", True, "datei")
    b = d.absenden("/klein", a["fingerabdruck"], dateien=dateien)
    assert b["zustand"] == "abgebrochen" and not b["abgesendet"] and server.gesendet == []

    dateien.append(_datei("beilage", "Zeugnis.pdf"))
    a = d.pruefen("/klein", dateien=dateien)
    assert a["zustand"] == "bereit", a["grund"]
    assert (feld(a, beschriftung)["quelle"], feld(a, beschriftung)["wert"]) == ("datei", mit_beilage)


def test_nutzer_waehlt_datei_statt_beilage(d, server):
    klein(server, MEHR='<label>Zeugnisse * <input name="z" type="file" required></label>')
    fid = feld(d.pruefen("/klein"), "Zeugnisse")["id"]
    a = d.pruefen("/klein", antworten={fid: "gesamt"})
    assert a["zustand"] == "bereit" and feld(a, "Zeugnisse")["quelle"] == "antwort"


def test_mehrstufig(d, server):
    server.seiten["/stelle"] = seite("mehrstufig")
    mehr = {"dateien": [{"art": "lebenslauf", "name": "CV.pdf", "typ": "application/pdf", "inhalt": base64.b64encode(PDF).decode()}]}
    a = d.pruefen("/stelle", **mehr)
    assert a["zustand"] == "bereit", a["grund"]
    assert [(f["schritt"], f["wert"]) for f in a["felder"]] == [
        (1, "Erika"), (1, "Muster"), (2, "erika@muster.example"), (2, "CV.pdf")]
    assert len(a["screenshots"]) == 3
    b = d.absenden("/stelle", a["fingerabdruck"], **mehr)
    assert b["zustand"] == "verschickt", b["grund"]
    assert server.gesendet[0]["cv"] == ("CV.pdf", PDF)


def test_mehrstufig_mit_seitenwechsel(d, server):
    """Der erste Schritt geht per POST an den Server, noch ohne Dateien. Das ist erlaubt."""
    server.seiten["/stelle"] = ('<!doctype html><meta charset=utf-8><form method=post action=/schritt2>'
                                '<label>Vorname <input name=vorname></label><label>Nachname <input name=nachname></label>'
                                '<button>Weiter</button></form>')
    server.seiten["/schritt2"] = seite("klein").replace("Vorname", "Telefon").replace('"vorname"', '"tel"')
    a = d.pruefen("/stelle")
    assert a["zustand"] == "bereit", a["grund"]
    assert [f["schritt"] for f in a["felder"]] == [1, 1, 2, 2, 2]
    assert d.absenden("/stelle", a["fingerabdruck"])["zustand"] == "verschickt"


def test_weiter_mit_datei_haelt_an(d, server):
    server.seiten["/stelle"] = seite("klein").replace("<button>Absenden", "<button>Weiter")
    a = d.pruefen("/stelle")
    assert a["zustand"] == "von_hand" and server.zahl("POST", "/senden") == 0


def test_datei_sofort_hochladen_haelt_an(d, server):
    pfad = klein(server, FUSS="""<script>document.querySelector('[type=file]').onchange = (e) =>
        fetch('/upload', {method: 'POST', body: e.target.files[0]})</script>""")
    a = d.pruefen(pfad)
    assert a["zustand"] == "von_hand" and "vor der Freigabe" in a["grund"]
    assert server.zahl("POST", "/upload") == 0


@pytest.mark.parametrize("knopf", ["OK", "Weiter</button><button>Absenden", "Speichern"])
def test_unklarer_knopf(d, server, knopf):
    server.seiten["/stelle"] = seite("klein").replace("<button>Absenden", "<button>" + knopf)
    a = d.pruefen("/stelle")
    assert a["zustand"] == "von_hand" and "Knopf" in a["grund"]


def test_iframe_erlaubter_host(d, server):
    server.seiten["/stelle"] = seite("rahmen", RAHMEN="/klein")
    klein(server)
    a = d.pruefen("/stelle")
    assert a["zustand"] == "bereit", a["grund"]
    assert d.absenden("/stelle", a["fingerabdruck"])["zustand"] == "verschickt"


def test_iframe_fremder_host(d, server):
    server.seiten["/stelle"] = seite("rahmen", RAHMEN=server.adresse("/klein", FREMD))
    klein(server)
    a = d.pruefen("/stelle")
    assert a["zustand"] == "von_hand" and "Rahmen" in a["grund"]
    # Mit Erlaubnis geht derselbe Rahmen.
    assert d.pruefen("/stelle", erlaubte_hosts=[HOST, FREMD])["zustand"] == "bereit"


# --- Sperren ---

@pytest.mark.parametrize("kopf", [
    '<div class="g-recaptcha" data-sitekey="x"></div>',
    '<iframe src="https://challenges.cloudflare.com/turnstile/x"></iframe>',
    '<script src="https://js.hcaptcha.com/1/api.js"></script>',
    '<img src="/captcha.png" alt="Captcha" width=100 height=40>',
])
def test_captcha(d, server, kopf):
    a = d.pruefen(klein(server, KOPF=kopf))
    assert a["zustand"] == "von_hand" and "Captcha" in a["grund"]


def test_eigenes_captcha_als_frage(d, server):
    a = d.pruefen(klein(server, MEHR="<label>Sicherheitscode * <input name=code required></label>"))
    assert a["zustand"] == "von_hand" and "Captcha" in a["grund"]


def test_login(d, server):
    server.seiten["/stelle"] = seite("login")
    a = d.pruefen("/stelle")
    assert a["zustand"] == "von_hand" and "Login" in a["grund"]


@pytest.mark.parametrize("status,zustand", [(401, "von_hand"), (403, "von_hand"), (429, "von_hand"), (404, "fehler"), (500, "fehler")])
def test_http_status(d, server, status, zustand):
    server.seiten["/stelle"] = (status, {}, seite("klein"))
    assert d.pruefen("/stelle")["zustand"] == zustand
    assert server.zahl("GET", "/stelle") == 1, "keine Wiederholung"


def test_nur_newsletter_ist_keine_bewerbung(d, server):
    server.seiten["/stelle"] = "<form method=post action=/senden><label>E-Mail <input type=email name=e></label><button>Absenden</button></form>"
    assert d.pruefen("/stelle")["zustand"] == "von_hand"


# --- Netz ---

@pytest.mark.parametrize("url", [
    "https://jobs.ch/x", "https://www.jobs.ch/x", "https://www.linkedin.com./x", "https://de.swissdevjobs.ch/x", "https://jobscout24.ch"])
def test_portale_immer_gesperrt(d, url):
    host = url.split("/")[2]
    a = d.pruefen("/", url=url, erlaubte_hosts=[host])
    assert a["zustand"] == "von_hand" and "Portal" in a["grund"]


def test_fremde_hosts_abgelehnt(d, server):
    for url in (server.adresse("/klein", FREMD), f"https://{HOST}.boese.example/", f"http://{HOST}/",
                f"https://{HOST}@fremd.example/", f"https://fremd.example\\@{HOST}/", "file:///etc/passwd"):
        assert d.pruefen("/", url=url)["zustand"] == "von_hand"
    assert server.anfragen == []


def test_umleitung_auf_fremden_host(d, server):
    server.seiten["/stelle"] = (302, {"Location": server.adresse("/klein", FREMD)}, "")
    klein(server)
    a = d.pruefen("/stelle")
    assert a["zustand"] == "von_hand" and "fremden" in a["grund"]


def test_umleitung_auf_interne_adresse(d, server, intern):
    for ziel in (intern.adresse("/geheim", INTERN), f"https://127.0.0.1:{intern.port}/geheim", f"https://localhost:{intern.port}/geheim"):
        server.seiten["/stelle"] = (302, {"Location": ziel}, "")
        a = d.pruefen("/stelle")
        assert a["zustand"] == "von_hand" and "internen" in a["grund"]
    assert intern.anfragen == []


def test_unterressourcen_websocket_und_webrtc_erreichen_nichts_internes(d, server):
    udp = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
    udp.bind(("127.0.0.1", 0))
    tcp = socket.create_server(("127.0.0.1", 0))
    tcp.settimeout(0.5)
    udp.settimeout(0.5)
    t, u = tcp.getsockname()[1], udp.getsockname()[1]
    klein(server, KOPF=f"""<img src="https://127.0.0.1:{t}/a"><img src="http://127.0.0.1:{t}/b"><img src="https://intern.example:{t}/c">
      <link rel="preconnect" href="https://127.0.0.1:{t}">
      <script>
        const stumm = (f) => {{ try {{ f() }} catch {{}} }};
        stumm(() => fetch('https://127.0.0.1:{t}/d', {{mode: 'no-cors'}}).catch(() => 0));
        stumm(() => new WebSocket('wss://127.0.0.1:{t}/e'));
        stumm(() => new WebSocket('ws://127.0.0.1:{t}/f'));
        stumm(() => new Worker(URL.createObjectURL(new Blob(["new WebSocket('ws://127.0.0.1:{t}/g')"]))));
        const rahmen = document.documentElement.appendChild(document.createElement('iframe'));
        for (const w of [window, rahmen.contentWindow]) stumm(() => {{
          const p = new w.RTCPeerConnection({{iceServers: [{{urls: 'stun:127.0.0.1:{u}'}}, {{urls: 'turn:127.0.0.1:{t}?transport=tcp', username: 'a', credential: 'b'}}]}});
          p.createDataChannel('x'); p.createOffer().then((o) => p.setLocalDescription(o)); }});
      </script>""")
    assert d.pruefen("/klein")["zustand"] == "bereit"
    with pytest.raises(TimeoutError):
        tcp.accept()
    with pytest.raises(TimeoutError):
        udp.recv(100)
    tcp.close()
    udp.close()


def test_absendeziel_fremd(d, server):
    server.seiten["/stelle"] = seite("klein").replace('action="/senden"', f'action="{server.adresse("/senden", FREMD)}"')
    a = d.pruefen("/stelle")
    assert a["zustand"] == "von_hand" and "fremde Adresse" in a["grund"]


SENDEN_PER_SKRIPT = """<script>document.querySelector('form').onsubmit = async (e) => {{
  e.preventDefault();
  await fetch('{ziel}', {{method: 'POST', body: new FormData(e.target)}});
  document.body.innerHTML = '<h1>Deine Bewerbung ist eingegangen</h1>'; }}</script>"""


def test_absenden_per_skript(d, server):
    pfad = klein(server, FUSS=SENDEN_PER_SKRIPT.format(ziel="/senden"))
    a = d.pruefen(pfad)
    assert d.absenden(pfad, a["fingerabdruck"])["zustand"] == "verschickt"


def test_mehrere_anfragen_nach_dem_klick(d, server):
    """Hochladen, dann absenden: der Schutz vor Wiederholung darf nicht stören."""
    skript = SENDEN_PER_SKRIPT.format(ziel="/senden").replace("  await fetch(", """
      await fetch('/upload', {method: 'POST', body: 'x'}); await fetch('/upload', {method: 'POST', body: 'y'});
      await fetch(""", 1)
    pfad = klein(server, FUSS=skript)
    a = d.pruefen(pfad)
    b = d.absenden(pfad, a["fingerabdruck"])
    assert b["zustand"] == "verschickt", b["grund"]
    assert (server.zahl("POST", "/upload"), len(server.gesendet)) == (2, 1)


def test_skript_sendet_an_fremden_host(d, server, monkeypatch):
    monkeypatch.setattr(formular, "WARTEN_AUF_BESTAETIGUNG", 4)
    pfad = klein(server, FUSS=SENDEN_PER_SKRIPT.format(ziel=server.adresse("/senden", FREMD)))
    a = d.pruefen(pfad)
    b = d.absenden(pfad, a["fingerabdruck"])
    assert (b["zustand"], b["abgesendet"]) == ("unklar", True) and "fremden" in b["grund"]
    assert server.gesendet == []


def test_umleitung_der_bewerbung_auf_fremden_host(d, server, monkeypatch):
    """307 schickt alle Daten noch einmal. Der fremde Host darf sie nie bekommen."""
    monkeypatch.setattr(formular, "WARTEN_AUF_BESTAETIGUNG", 4)
    server.antwort = (307, {"Location": server.adresse("/dieb", FREMD)}, "")
    a = d.pruefen(klein(server))
    b = d.absenden("/klein", a["fingerabdruck"])
    assert b["zustand"] == "unklar"
    assert not any(h == FREMD for _, h, _ in server.anfragen)


def test_umleitung_auf_schon_bekannten_fremden_host_ist_nie_verschickt(d, server, monkeypatch):
    monkeypatch.setattr(formular, "WARTEN_AUF_BESTAETIGUNG", 4)
    server.antwort = (307, {"Location": server.adresse("/annahme", FREMD)}, "")
    server.seiten["/annahme"] = (200, {"Access-Control-Allow-Origin": "*"}, "ok")
    pfad = klein(server, KOPF=f'<img src="{server.adresse("/logo.png", FREMD)}">', FUSS=SENDEN_PER_SKRIPT.format(ziel="/senden"))
    a = d.pruefen(pfad)
    b = d.absenden(pfad, a["fingerabdruck"])
    assert b["zustand"] == "unklar" and "umgeleitet" in b["grund"]


# --- Höchstens einmal ---

def test_anderer_fingerabdruck(d, server):
    a = d.pruefen(klein(server))
    b = d.absenden("/klein", "0" * 64)
    assert (b["zustand"], b["abgesendet"]) == ("abgebrochen", False)
    # Andere Datei bei gleichem Namen
    andere = [{"art": "gesamt", "name": "Bewerbung.pdf", "typ": "application/pdf", "inhalt": base64.b64encode(PDF + b"!").decode()}]
    assert d.absenden("/klein", a["fingerabdruck"], dateien=andere)["zustand"] == "abgebrochen"
    assert server.gesendet == []


@pytest.mark.parametrize("mehr", [
    '<label>Eintritt * <input name="neu" required></label>',
    '<label>Bemerkung <input name="neu"></label>',
    '<label><input type="checkbox" name="agb"> Ich akzeptiere die AGB</label>',
])
def test_geaenderte_felder(d, server, mehr):
    a = d.pruefen(klein(server))
    klein(server, MEHR=mehr)
    b = d.absenden("/klein", a["fingerabdruck"])
    assert (b["zustand"], b["abgesendet"]) == ("abgebrochen", False)
    assert server.gesendet == []


@pytest.mark.parametrize("antwort", [
    "<h1>Willkommen</h1>",
    "<h1>Deine Bewerbung konnte nicht übermittelt werden</h1>",
    (500, {}, "<h1>Vielen Dank für deine Bewerbung</h1>"),
    (403, {}, "gesperrt"),
])
def test_ohne_klare_bestaetigung_unklar(d, server, antwort, monkeypatch):
    monkeypatch.setattr(formular, "WARTEN_AUF_BESTAETIGUNG", 3)
    a = d.pruefen(klein(server))
    server.antwort = antwort
    b = d.absenden("/klein", a["fingerabdruck"])
    assert (b["zustand"], b["abgesendet"]) == ("unklar", True)
    assert len(server.gesendet) == 1


def test_abbruch_der_verbindung_sendet_nicht_doppelt(d, server, monkeypatch):
    """Der Server bekommt die Bewerbung und stirbt ohne Antwort. Chromium würde auf einer
    benutzten Verbindung von selbst noch einmal senden."""
    monkeypatch.setattr(formular, "WARTEN_AUF_BESTAETIGUNG", 4)
    a = d.pruefen(klein(server))
    server.antwort = "abbruch"
    b = d.absenden("/klein", a["fingerabdruck"])
    assert (b["zustand"], b["abgesendet"]) == ("unklar", True)
    assert len(server.gesendet) == 1


def test_absturz_nach_dem_klick(d, server, monkeypatch, tmp_path):
    monkeypatch.setattr(tempfile, "tempdir", str(tmp_path))
    a = d.pruefen(klein(server))

    async def absturz(self, vorher):
        await self.browser.close()
        await self.page.title()

    monkeypatch.setattr(formular.Lauf, "_ergebnis", absturz)
    b = d.absenden("/klein", a["fingerabdruck"])
    assert (b["zustand"], b["abgesendet"]) == ("unklar", True)
    assert list(tmp_path.iterdir()) == [], "nichts bleibt liegen"


def test_absturz_vor_dem_klick(d, server, monkeypatch):
    a = d.pruefen(klein(server))

    async def absturz(self):
        await self.browser.close()
        await self.page.title()

    monkeypatch.setattr(formular.Lauf, "_texte", absturz)
    b = d.absenden("/klein", a["fingerabdruck"])
    assert (b["zustand"], b["abgesendet"]) == ("abgebrochen", False)
    assert server.gesendet == []


@pytest.mark.parametrize("geklickt", [False, True], ids=["beim Ausfüllen", "nach dem Klick"])
def test_auflegen_dann_neuer_auftrag_sendet_einmal(d, server, monkeypatch, geklickt):
    """Stellwerk startet beim Absenden neu, und der Nutzer gibt die Bewerbung nochmals frei. Der alte Auftrag darf nicht mehr senden."""
    klein(server, FUSS=SENDEN_PER_SKRIPT.format(ziel="/senden").replace("  await fetch(", "  await new Promise((r) => setTimeout(r, 3000)); await fetch("))
    eingabe = d.eingabe("/klein", fingerabdruck=d.pruefen("/klein")["fingerabdruck"])
    monkeypatch.setattr(formular, "WARTEN_AUF_BESTAETIGUNG", 8)
    erreicht, aufgelegt, ergebnisse = threading.Event(), threading.Event(), []
    stelle = "_ergebnis" if geklickt else "_texte"    # gleich nach und gleich vor dem Klick
    echt, absenden = getattr(formular.Lauf, stelle), formular.Lauf.absenden

    async def anhalten(self, *args):
        if not erreicht.is_set():
            erreicht.set()
            aufgelegt.wait(30)
        return await echt(self, *args)

    async def merken(self, freigabe):
        ergebnisse.append(await absenden(self, freigabe))
        return ergebnisse[-1]

    monkeypatch.setattr(formular.Lauf, stelle, anhalten)
    monkeypatch.setattr(formular.Lauf, "absenden", merken)
    alt = http.client.HTTPConnection("127.0.0.1", d.dienst.server_address[1])
    alt.request("POST", "/absenden", json.dumps(eingabe), {"Authorization": f"Bearer {TOKEN}"})
    assert erreicht.wait(60)
    alt.close()
    neu = []
    t = threading.Thread(target=lambda: neu.append(d.roh("POST", "/absenden", eingabe)))
    t.start()
    aufgelegt.set()
    t.join()
    assert neu[0][0] == 200 and neu[0][1]["zustand"] == "verschickt", neu
    assert (ergebnisse[0]["zustand"], ergebnisse[0]["abgesendet"]) == (("unklar", True) if geklickt else ("abgebrochen", False))
    assert len(server.gesendet) == 1


def test_auflegen_haelt_auch_weiter_an(d, server, monkeypatch):
    """Auch «Weiter» schickt Angaben an die Firma, und manche Seite sendet damit schon ab."""
    server.seiten["/stelle"] = ('<!doctype html><meta charset=utf-8><form method=post action=/schritt2>'
                                '<label>Vorname <input name=vorname></label><label>Nachname <input name=nachname></label>'
                                '<button>Weiter</button></form>')
    klicks, echt = [], formular.Lauf._klick

    async def klick(self, knopf):
        self.noch_da = lambda: False
        klicks.append(self.phase)
        await echt(self, knopf)

    monkeypatch.setattr(formular.Lauf, "_klick", klick)
    assert d.pruefen("/stelle")["zustand"] == "abgebrochen"
    assert klicks == ["weiter"] and server.zahl("POST", "/schritt2") == 0


def test_zeitueberschreitung_nach_dem_klick(server):
    d = Aufrufer(server, zeitlimit=9)
    a = d.pruefen(klein(server))
    server.warten = 12
    b = d.absenden("/klein", a["fingerabdruck"])
    assert (b["zustand"], b["abgesendet"]) == ("unklar", True)


def test_zeitueberschreitung_vor_dem_klick(server):
    """Die Seite hängt in einer Endlosschleife."""
    d = Aufrufer(server, zeitlimit=9)
    klein(server, "/haengt", FUSS="<script>setTimeout(() => { while (true); }, 300)</script>")
    beginn = time.monotonic()
    assert d.pruefen("/haengt")["zustand"] == "fehler"
    c = d.absenden("/haengt", "0" * 64)
    assert (c["zustand"], c["abgesendet"]) == ("abgebrochen", False)
    assert time.monotonic() - beginn < 80
    klein(server)
    # Der nächste Auftrag geht wieder.
    assert d.pruefen("/klein")["zustand"] == "bereit"


def test_popup_dialog_und_download(d, server):
    klein(server, KOPF="""<script>alert('Hallo'); window.open('/popup');
      const a = document.createElement('a'); a.href = 'data:text/plain,x'; a.download = 'x.txt'; a.click();</script>""")
    a = d.pruefen("/klein")
    assert a["zustand"] == "bereit", a["grund"]


def test_sendet_ohne_freigabe_nie_per_skript(d, server):
    """Ein Formular, das beim Ausfüllen selbst absendet, kommt vor der Freigabe nicht durch."""
    klein(server, FUSS="<script>document.querySelector('[type=file]').onchange = (e) => e.target.form.submit()</script>")
    assert d.pruefen("/klein")["zustand"] in ("von_hand", "fehler")
    assert server.zahl("POST", "/senden") == 0
