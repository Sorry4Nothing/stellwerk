"""PDF-Route und Bildvergleich: die Go-Vorlage muss gleich aussehen wie referenz/erzeugen.py. Alle Angaben sind erfunden."""
import base64
import copy
import http.client
import importlib.util
import json
import logging
import os
import shutil
import subprocess
import threading
import time
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path

import pypdfium2
import pytest

from dienst import MAX_ANFRAGE_PDF, Dienst

TOKEN = "test" * 5
REPO = Path(__file__).resolve().parent.parent
VORLAGE = REPO / "internal" / "vorlage"
BEISPIEL = VORLAGE / "referenz" / "beispiel"
LEBENSLAUF = json.loads((BEISPIEL / "lebenslauf.json").read_text("utf-8"))
BRIEF = json.loads((BEISPIEL / "brief_fertig.json").read_text("utf-8"))
SCHRIFT = base64.b64encode((VORLAGE / "schriften" / "barlow-latin-400-normal.woff2").read_bytes()).decode()

_spec = importlib.util.spec_from_file_location("erzeugen", VORLAGE / "referenz" / "erzeugen.py")
erzeugen = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(erzeugen)


@pytest.fixture(scope="module")
def dienst():
    d = Dienst(("127.0.0.1", 0), TOKEN)
    threading.Thread(target=d.serve_forever, daemon=True).start()
    yield d
    d.shutdown()
    d.server_close()


def anfrage(dienst, roh, token=TOKEN):
    v = http.client.HTTPConnection("127.0.0.1", dienst.server_address[1], timeout=220)
    v.request("POST", "/pdf", roh, {"Authorization": f"Bearer {token}"})
    a = v.getresponse()
    return a.status, json.loads(a.read())


def drucken(dienst, html):
    return anfrage(dienst, json.dumps({"html": html}))


def dokument(inhalt, schrift=SCHRIFT, kopf=""):
    return (f"<!doctype html><html><head>{kopf}<style>@font-face{{font-family:B;src:url(data:font/woff2;base64,{schrift})}}"
            f"body{{font-family:B}}</style></head><body><p>Erfunden</p>{inhalt}</body></html>")


def text(pdf):
    return "\n".join(s.get_textpage().get_text_range() for s in pypdfium2.PdfDocument(pdf))


# --- Bildvergleich ---

def _alles(wert, neu):
    """Ersetzt jeden Text."""
    if isinstance(wert, str):
        return neu
    if isinstance(wert, list):
        return [_alles(v, neu) for v in wert]
    return {k: _alles(v, neu) for k, v in wert.items()}


def _leere_listen(l):
    return {"person": l["person"], "lebenslauf": {k: [] if isinstance(v, list) else v for k, v in l["lebenslauf"].items()}}


def _mehr(l, **listen):
    """Verlängert Listen um so viele Einträge."""
    l = copy.deepcopy(l)
    for name, n in listen.items():
        l["lebenslauf"][name] += [copy.deepcopy(l["lebenslauf"][name][0]) for _ in range(n)]
    return l


LANGE_MAIL = "maximilian.mustermann@example.com"
LANGES_WORT = "Donaudampfschifffahrtsgesellschaft"


def _lange_woerter(l):
    """Mailadresse breiter als die Randspalte, Titel breiter als die linke Spalte von .zeile."""
    l = copy.deepcopy(l)
    l["person"]["mail"] = LANGE_MAIL
    l["lebenslauf"]["projekte"][0]["titel"] = LANGES_WORT
    return l


ZEICHEN = "A & B < C > D \" E ' F"
GLEICH = {
    "beispiel": (LEBENSLAUF, BRIEF),
    "ohne_brief": (LEBENSLAUF, None),
    "laenger": (_mehr(LEBENSLAUF, projekte=2, beruf=1, homelab=3, weitere_projekte=2, freizeit=2),
                BRIEF | {"absaetze": BRIEF["absaetze"] * 2}),
    "lange_woerter": (_lange_woerter(LEBENSLAUF), BRIEF),
    "leere_felder": (_alles(LEBENSLAUF, ""), _alles(BRIEF, "")),
    "leere_listen": (_leere_listen(LEBENSLAUF), BRIEF | {"empfaenger": [], "absaetze": []}),
    "zeichen": (_alles(LEBENSLAUF, ZEICHEN), _alles(BRIEF, ZEICHEN)),
}
ZU_LANG = {
    "lang_brief": (LEBENSLAUF, BRIEF | {"absaetze": BRIEF["absaetze"] * 6}, {"seite": 1, "teil": "brief"}),
    "lang_haupt_1": (_mehr(LEBENSLAUF, projekte=20), BRIEF, {"seite": 2, "teil": "haupt"}),
    "lang_rand_1": (_mehr(LEBENSLAUF, rand_1=6), BRIEF, {"seite": 2, "teil": "rand"}),
    "lang_haupt_2": (_mehr(LEBENSLAUF, homelab=20), BRIEF, {"seite": 3, "teil": "haupt"}),
    "lang_rand_2": (_mehr(LEBENSLAUF, rand_2=8), BRIEF, {"seite": 3, "teil": "rand"}),
}


@pytest.fixture(scope="module")
def faelle(tmp_path_factory):
    """Schreibt alle Fälle und lässt die Go-Vorlage daraus das HTML bauen."""
    wurzel = tmp_path_factory.mktemp("faelle")
    for name, (lebenslauf, brief, *_) in (GLEICH | ZU_LANG).items():
        o = wurzel / name
        o.mkdir()
        (o / "lebenslauf.json").write_text(json.dumps(lebenslauf), "utf-8")
        if brief:
            (o / "brief_fertig.json").write_text(json.dumps(brief), "utf-8")
        shutil.copy(BEISPIEL / "foto.png", o)
    lauf = subprocess.run(["go", "test", "-count=1", "-run", "^TestHTMLAusgeben$", "./internal/vorlage"],
                          cwd=REPO, env=os.environ | {"VORLAGE_FAELLE": str(wurzel)}, capture_output=True, text=True)
    assert lauf.returncode == 0, lauf.stdout + lauf.stderr
    return wurzel


def referenz(ordner):
    brief = ordner / "brief_fertig.json"
    erzeugen.main(ordner / "lebenslauf.json", brief if brief.exists() else "-", ordner / "foto.png", ordner / "referenz")


def bilder(pdf):
    """Jede Seite als (Breite, Höhe, Bildpunkte)."""
    seiten = [s.render(scale=2) for s in pypdfium2.PdfDocument(pdf)]
    return [(b.width, b.height, bytes(b.buffer)) for b in seiten]


@pytest.mark.parametrize("name", GLEICH)
def test_gleich_wie_referenz(dienst, faelle, name):
    ordner = faelle / name
    referenz(ordner)
    namen = {"Lebenslauf": 2, "Lebenslauf_einspaltig": None}
    if GLEICH[name][1]:
        namen |= {"Anschreiben": 1, "Bewerbung": 3}
    # Ohne Brief schreibt die Referenz eine «Bewerbung», die dem Lebenslauf gleicht. Die Go-Vorlage lässt sie weg.
    assert {p.stem for p in ordner.glob("*.html")} == set(namen)
    for dokument_name, seiten in namen.items():
        status, a = drucken(dienst, (ordner / f"{dokument_name}.html").read_text("utf-8"))
        assert status == 200 and "pdf" in a, (dokument_name, a)
        neu, alt = base64.b64decode(a["pdf"]), (ordner / "referenz" / f"{dokument_name}.pdf").read_bytes()
        assert text(neu) == text(alt), dokument_name
        b_neu, b_alt = bilder(neu), bilder(alt)
        assert len(b_neu) == len(b_alt) and seiten in (None, len(b_neu)), dokument_name
        for i, (n, r) in enumerate(zip(b_neu, b_alt), 1):
            assert n == r, f"{dokument_name}, Seite {i} sieht anders aus"


def test_langes_wort_bleibt_in_der_spalte(dienst, faelle):
    """Zeichen für Zeichen: die Mail endet vor der Randspalte (65 mm), der Titel vor dem Text daneben (105.5 mm)."""
    pdf = drucken(dienst, (faelle / "lange_woerter" / "Lebenslauf.html").read_text("utf-8"))[1]["pdf"]
    seite = pypdfium2.PdfDocument(base64.b64decode(pdf))[0].get_textpage()
    zeichen = [(seite.get_text_range(i, 1), seite.get_charbox(i)[2] * 25.4 / 72) for i in range(seite.count_chars())]
    zeichen = [z for z in zeichen if z[0].isprintable() and z[0].strip()]
    alles = "".join(z for z, _ in zeichen)
    for wort, grenze in ((LANGE_MAIL, 65 - 6), (LANGES_WORT, 65 + 11 + 29.5)):
        i = alles.index(wort)
        assert max(rechts for _, rechts in zeichen[i:i + len(wort)]) <= grenze + 0.2, wort


def test_vergleich_erkennt_unterschied(dienst, faelle):
    """Gegenprobe: eine kleine Abweichung im CSS fällt auf."""
    html = (faelle / "beispiel" / "Lebenslauf.html").read_text("utf-8")
    anders = html.replace("margin-bottom:2.7mm", "margin-bottom:2.8mm")
    assert anders != html
    a, b = (bilder(base64.b64decode(drucken(dienst, h)[1]["pdf"])) for h in (html, anders))
    assert a[0] != b[0] and a[1] == b[1]


@pytest.mark.parametrize("name", ZU_LANG)
def test_zu_lang(dienst, faelle, name):
    soll = ZU_LANG[name][2]
    assert drucken(dienst, (faelle / name / "Bewerbung.html").read_text("utf-8")) == (200, {"zu_lang": [soll]})
    with pytest.raises(SystemExit, match=f"Fehler: Seite {soll['seite']}: [^;]* zu lang$"):
        referenz(faelle / name)


# --- Route ---

@pytest.mark.parametrize("roh", ["", "kein json", "[]", "{}", '{"html": 5}', '{"html": " "}', '{"html": null}'])
def test_kaputte_anfrage(dienst, roh):
    assert anfrage(dienst, roh)[0] == 400


def test_token_und_groesse(dienst):
    assert anfrage(dienst, json.dumps({"html": "x"}), token="falsch" * 4)[0] == 401
    assert anfrage(dienst, "x" * (MAX_ANFRAGE_PDF + 1))[0] == 413


@pytest.mark.parametrize("html", [dokument("", schrift="AAAA"), "<!doctype html><p>ohne Schrift</p>"])
def test_ohne_schrift_kein_pdf(dienst, html):
    status, a = drucken(dienst, html)
    assert status == 422 and "pdf" not in a


def test_inhalt_loest_nichts_aus(dienst, tmp_path, caplog):
    """Skripte laufen nicht, und keine Anfrage verlässt den Browser."""
    treffer = []

    class Horcher(BaseHTTPRequestHandler):
        def do_GET(self):
            treffer.append(self.path)
            self.send_response(204)
            self.end_headers()

        do_POST = do_GET

        def log_message(self, *a):
            pass

    horcher = HTTPServer(("127.0.0.1", 0), Horcher)
    threading.Thread(target=horcher.serve_forever, daemon=True).start()
    u = f"http://127.0.0.1:{horcher.server_address[1]}"
    lokal = tmp_path / "geheim.html"
    lokal.write_text("GEHEIM", "utf-8")
    skript = f"document.body.append('GELAUFEN');fetch('{u}/fetch');new WebSocket('{u.replace('http', 'ws')}/ws')"
    try:
        caplog.set_level(logging.DEBUG)
        status, a = drucken(dienst, dokument(
            f"""<script>{skript}</script><script src="{u}/js"></script><script type="module">{skript}</script>
            <img src="data:image/png;base64,AAAA" onerror="{skript}"><svg onload="{skript}"></svg>
            <details open ontoggle="{skript}">d</details><style onload="{skript}">@import url({u}/css);p{{background:url({u}/bg)}}</style>
            <img src="{u}/bild"><iframe src="{u}/rahmen"></iframe><iframe src="{lokal.as_uri()}"></iframe>
            <iframe srcdoc="<script>parent.document.body.append('GELAUFEN')</script><img src='{u}/innen'>"></iframe>
            <object data="{u}/objekt"></object><embed src="{u}/embed"><video src="{u}/video" autoplay></video>
            <a href="{u}/link" ping="{u}/ping">Link</a><a href="javascript:{skript}">Skript</a>
            <form action="{u}/formular" method="post"><input autofocus onfocus="{skript}"><button>Los</button></form>""",
            kopf=f'<meta http-equiv="refresh" content="0;url={u}/weiter"><link rel="stylesheet" href="{u}/link-css">'
                 f'<link rel="preconnect" href="{u}"><link rel="prefetch" href="{u}/vorab"><base href="{u}/">'))
        assert status == 200, a
        inhalt = text(base64.b64decode(a["pdf"]))
        assert "Erfunden" in inhalt and "GELAUFEN" not in inhalt and "GEHEIM" not in inhalt
        time.sleep(0.5)
        assert treffer == []
        assert "Erfunden" not in caplog.text and u not in caplog.text
        # Gegenprobe: der Horcher hört.
        http.client.HTTPConnection("127.0.0.1", horcher.server_address[1]).request("GET", "/probe")
        time.sleep(0.2)
        assert treffer == ["/probe"]
    finally:
        horcher.shutdown()
        horcher.server_close()


def test_wartet_auf_laufenden_auftrag(dienst, monkeypatch):
    with dienst.belegt:
        monkeypatch.setattr(dienst, "warten_pdf", 0.1)
        assert drucken(dienst, dokument(""))[0] == 409
        monkeypatch.setattr(dienst, "warten_pdf", 60)
        ergebnis = []
        t = threading.Thread(target=lambda: ergebnis.append(drucken(dienst, dokument(""))))
        t.start()
        time.sleep(1)
        assert ergebnis == []
    t.join()
    assert ergebnis[0][0] == 200 and "pdf" in ergebnis[0][1]


def test_zeitlimit(dienst, monkeypatch):
    monkeypatch.setattr(dienst, "zeitlimit_pdf", 0.01)
    assert drucken(dienst, dokument(""))[0] == 504
    monkeypatch.undo()
    assert drucken(dienst, dokument(""))[0] == 200, "das Schloss ist wieder frei"
