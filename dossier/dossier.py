"""Erzeugt Anschreiben und Lebenslauf als Word (und PDF) aus einer JSON-Datei.

Aufruf:
    python dossier.py --daten stelle.json --vorlage vorlage.docx --ziel ordner [--pdf]

Das JSON-Schema und die Anforderungen an die Vorlage stehen in README.md.
Bei einem Fehler steht eine Meldung auf stderr und der Exit-Code ist 1.
"""
import argparse
import copy
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

import docx
from docx.oxml.ns import qn
from docx.shared import Twips
from docx.text.paragraph import Paragraph
from docx.text.run import Run

# Dateinamen kommen aus dem JSON, also aus fremdem Text: nur harmlose Zeichen,
# nie ein Pfad (SR-24). Die Endung setzt das Skript selbst.
DATEINAME = re.compile(r"^[\w][\w .\-]{0,99}$")
SOFFICE_LIMIT = 60  # Sekunden je Umwandlung


class Fehler(Exception):
    """Ein Fehler, den der Nutzer lesen soll (kein Programmfehler)."""


# --- JSON prüfen -------------------------------------------------------------

def lade_daten(pfad):
    # Die Meldungen von Fehler gehen bis zum Nutzer: keine Pfade darin.
    try:
        daten = json.loads(Path(pfad).read_text(encoding="utf-8"))
    except OSError:
        raise Fehler("JSON-Datei nicht lesbar")
    except ValueError as e:
        raise Fehler(f"JSON ungültig: {e}")
    pruefe_daten(daten)
    return daten


def text_feld(wert, name):
    if not isinstance(wert, str) or not wert.strip():
        raise Fehler(f"Feld «{name}» fehlt oder ist leer")
    return wert


def liste_feld(wert, name):
    if not isinstance(wert, list) or not wert:
        raise Fehler(f"Feld «{name}» muss eine nicht leere Liste sein")
    return wert


def pruefe_daten(daten):
    if not isinstance(daten, dict):
        raise Fehler("Das JSON muss ein Objekt sein")
    person = daten.get("person")
    if not isinstance(person, dict):
        raise Fehler("Feld «person» fehlt")
    text_feld(person.get("name"), "person.name")
    text_feld(daten.get("untertitel"), "untertitel")

    brief = daten.get("brief")
    if not isinstance(brief, dict):
        raise Fehler("Feld «brief» fehlt")
    for name in ("ort_datum", "betreff", "anrede", "gruss"):
        text_feld(brief.get(name), f"brief.{name}")
    for name in ("empfaenger", "absaetze"):
        for zeile in liste_feld(brief.get(name), f"brief.{name}"):
            text_feld(zeile, f"brief.{name}[]")

    for abschnitt in liste_feld(daten.get("cv"), "cv"):
        text_feld(abschnitt.get("titel") if isinstance(abschnitt, dict) else None, "cv[].titel")
        for e in abschnitt.get("eintraege", []):
            if not isinstance(e, list) or len(e) < 3 or not all(isinstance(x, str) for x in e):
                raise Fehler("cv[].eintraege[] braucht [Zeit, Titel, Firma] und optional eine Beschreibung")
        for z in abschnitt.get("zeilen", []):
            if not isinstance(z, list) or len(z) != 2 or not all(isinstance(x, str) for x in z):
                raise Fehler("cv[].zeilen[] braucht [Stichwort, Text]")

    for name, wert in dateinamen(daten).items():
        if not DATEINAME.match(wert) or ".." in wert:
            raise Fehler(f"Dateiname «{name}» ist ungültig: {wert!r}")


def dateinamen(daten):
    """Dateinamen ohne Endung; was im JSON fehlt, bekommt einen allgemeinen Namen."""
    d = daten.get("dateien") or {}
    return {
        "anschreiben": d.get("anschreiben") or "Anschreiben",
        "lebenslauf": d.get("lebenslauf") or "Lebenslauf",
        "gesamt": d.get("gesamt") or "Bewerbung",
    }


# --- Vorlage ------------------------------------------------------------------

def lade_vorlage(pfad, farben):
    """Öffnet die Vorlage. farben: {"9E1B1E": "1D4E5F"} tauscht Farbwerte (Hex) aus."""
    try:
        d = docx.Document(str(pfad))
    except Exception:  # python-docx wirft je nach Schaden verschiedene Fehler
        raise Fehler("Vorlage nicht lesbar")
    for teil in (d.element, d.styles.element):
        for c in teil.iter(qn("w:color")):
            neu = farben.get(c.get(qn("w:val")))
            if neu:
                c.set(qn("w:val"), neu)
    return d


def ist_ueberschrift(p):
    return p.style is not None and p.style.name == "Heading 1"


def anzahl_laeufe(p):
    return len(p._p.findall(qn("w:r")))


class Muster:
    """Die vier Absatzarten, die aus der Vorlage kopiert werden (siehe README)."""

    def __init__(self, d):
        ps = d.paragraphs
        ueber = [i for i, p in enumerate(ps) if ist_ueberschrift(p)]
        if not ueber:
            raise Fehler("Vorlage: keine Überschrift im Stil «Heading 1» gefunden")
        self.start = ps[ueber[0]]._p  # ab hier wird der Inhalt ersetzt
        self.ueberschrift = copy.deepcopy(self.start)

        eintrag = self.suche(ps[ueber[0] + 1:], mindestens_laeufe=3)
        self.eintrag = copy.deepcopy(eintrag._p)
        text = eintrag._p.getnext()  # die Zeile unter dem Eintrag
        if text is None or text.tag != qn("w:p"):
            raise Fehler("Vorlage: unter der Eintragszeile fehlt der Beschreibungsabsatz")
        self.text = copy.deepcopy(text)

        kenntnis = self.suche(ps[ueber[-1] + 1:], mindestens_laeufe=2)
        self.kenntnis = copy.deepcopy(kenntnis._p)

    @staticmethod
    def suche(absaetze, mindestens_laeufe):
        """Erster Absatz, der mit einem Tabulator beginnt und genug Textteile hat."""
        for p in absaetze:
            if p.text.startswith("\t") and anzahl_laeufe(p) >= mindestens_laeufe:
                return p
        raise Fehler("Vorlage: Muster-Zeile mit Tabulatoren fehlt (siehe README)")


def kopf_untertitel(d):
    """Der Absatz direkt nach dem Titel (Stil «Title»)."""
    ps = d.paragraphs
    for i, p in enumerate(ps[:-1]):
        if p.style is not None and p.style.name == "Title":
            return ps[i + 1]._p
    raise Fehler("Vorlage: kein Absatz im Stil «Title» gefunden")


def setze_text(p, texte):
    """Schreibt die Texte in die Textteile (Runs) des Absatzes, damit die Formatierung bleibt."""
    runs = p.findall(qn("w:r"))
    for r, t in zip(runs, texte):
        Run(r, None).text = t
    for r in runs[len(texte):]:
        p.remove(r)
    return p


class Dokument:
    """Eine geöffnete Vorlage, aus der der Inhalt geleert und neu gefüllt wird."""

    def __init__(self, vorlage, daten):
        self.d = lade_vorlage(vorlage, daten.get("farbe_ersetzen") or {})
        self.muster = Muster(self.d)
        self.body = self.d.element.body
        self.ende = self.body.find(qn("w:sectPr"))
        setze_text(kopf_untertitel(self.d), [daten["untertitel"]])
        # alles ab der ersten Überschrift entfernen, der Kopf mit Foto und Kontakt bleibt
        entfernen = []
        weg = False
        for e in self.body:
            weg = weg or e is self.muster.start
            if weg and e is not self.ende:
                entfernen.append(e)
        for e in entfernen:
            self.body.remove(e)

    def anfuegen(self, element):
        self.ende.addprevious(element)

    def speichern(self, ziel, titel):
        self.d.core_properties.title = titel
        self.d.save(str(ziel))


def baue_lebenslauf(vorlage, daten, ziel):
    dok = Dokument(vorlage, daten)
    m = dok.muster
    for abschnitt in daten["cv"]:
        dok.anfuegen(setze_text(copy.deepcopy(m.ueberschrift), [abschnitt["titel"]]))
        for e in abschnitt.get("eintraege", []):
            zeit, titel, firma = e[0], e[1], e[2]
            dok.anfuegen(setze_text(copy.deepcopy(m.eintrag),
                                    ["\t" + zeit, "\t" + titel, ", " + firma if firma else ""]))
            if len(e) > 3 and e[3]:
                dok.anfuegen(setze_text(copy.deepcopy(m.text), [e[3]]))
        for stichwort, wert in abschnitt.get("zeilen", []):
            dok.anfuegen(setze_text(copy.deepcopy(m.kenntnis), ["\t" + stichwort, "\t" + wert]))
    dok.speichern(ziel, "Lebenslauf " + daten["person"]["name"])


def baue_anschreiben(vorlage, daten, ziel):
    dok = Dokument(vorlage, daten)
    brief = daten["brief"]

    def absatz(text, vor=0, nach=160, fett=False):
        e = setze_text(copy.deepcopy(dok.muster.text), [text])
        p = Paragraph(e, None)
        ppr = e.get_or_add_pPr()
        for kind in list(ppr):
            ppr.remove(kind)
        p.paragraph_format.space_before = Twips(vor)
        p.paragraph_format.space_after = Twips(nach)
        p.paragraph_format.line_spacing = 1.1
        if fett:
            Run(e.findall(qn("w:r"))[0], None).bold = True
        dok.anfuegen(e)

    for zeile in brief["empfaenger"]:
        absatz(zeile, nach=0)
    absatz(brief["ort_datum"], vor=240, nach=240)
    absatz(brief["betreff"], nach=200, fett=True)
    absatz(brief["anrede"])
    for text in brief["absaetze"]:
        absatz(text)
    absatz(brief["gruss"], vor=80, nach=480)
    absatz(daten["person"]["name"], nach=0)

    # Die Fusszeile der Vorlage heisst «… Lebenslauf»: hier «Anschreiben».
    for t in dok.d.sections[0].footer._element.iter(qn("w:t")):
        if t.text and "Lebenslauf" in t.text:
            t.text = t.text.replace("Lebenslauf", "Anschreiben")
    dok.speichern(ziel, "Anschreiben " + daten["person"]["name"])


# --- PDF ----------------------------------------------------------------------

def soffice_finden():
    """Pfad zu LibreOffice: Umgebungsvariable SOFFICE, sonst soffice oder libreoffice im PATH."""
    pfad = os.environ.get("SOFFICE") or shutil.which("soffice") or shutil.which("libreoffice")
    if not pfad:
        raise Fehler("LibreOffice (soffice) nicht gefunden; für PDF installieren oder SOFFICE setzen")
    return pfad


def nach_pdf(docx_pfad, ordner):
    """Wandelt eine Word-Datei mit LibreOffice in PDF um und liefert den PDF-Pfad."""
    soffice = soffice_finden()
    # eigenes Profil je Aufruf: parallele Läufe sperren sich sonst gegenseitig
    with tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as profil:
        befehl = [soffice, "--headless", "-env:UserInstallation=" + Path(profil).as_uri(),
                  "--convert-to", "pdf", "--outdir", str(ordner), str(docx_pfad)]
        try:
            lauf = subprocess.run(befehl, capture_output=True, text=True, timeout=SOFFICE_LIMIT)
        except subprocess.TimeoutExpired:
            raise Fehler(f"PDF-Umwandlung dauert länger als {SOFFICE_LIMIT} s")
    pdf = Path(ordner) / (Path(docx_pfad).stem + ".pdf")
    if lauf.returncode != 0 or not pdf.exists():
        raise Fehler("PDF-Umwandlung gescheitert")
    return pdf


def seitenzahl(pdf):
    from pypdf import PdfReader
    return len(PdfReader(str(pdf)).pages)


def pdf_zusammen(teile, ziel):
    from pypdf import PdfWriter
    w = PdfWriter()
    for t in teile:
        w.append(str(t))
    with open(ziel, "wb") as f:
        w.write(f)


# --- Ablauf -------------------------------------------------------------------

def erzeuge(daten_pfad, vorlage, ziel, pdf=False):
    """Erzeugt die Dateien in ziel und schreibt ergebnis.json mit den Dateinamen."""
    daten = lade_daten(daten_pfad)
    if not Path(vorlage).is_file():
        raise Fehler("Vorlage nicht gefunden")
    ziel = Path(ziel)
    ziel.mkdir(parents=True, exist_ok=True)
    namen = dateinamen(daten)

    brief = ziel / (namen["anschreiben"] + ".docx")
    cv = ziel / (namen["lebenslauf"] + ".docx")
    baue_anschreiben(vorlage, daten, brief)
    baue_lebenslauf(vorlage, daten, cv)
    ergebnis = {"anschreiben_docx": brief.name, "lebenslauf_docx": cv.name}

    if pdf:
        teile = []
        for titel, datei in (("Anschreiben", brief), ("Lebenslauf", cv)):
            seiten_pdf = nach_pdf(datei, ziel)
            n = seitenzahl(seiten_pdf)
            if n != 1:
                raise Fehler(f"{titel} hat {n} Seiten, erlaubt ist 1: Text kürzen")
            teile.append(seiten_pdf)
        gesamt = ziel / (namen["gesamt"] + ".pdf")
        pdf_zusammen(teile, gesamt)
        ergebnis.update(anschreiben_pdf=teile[0].name, lebenslauf_pdf=teile[1].name, gesamt_pdf=gesamt.name)

    (ziel / "ergebnis.json").write_text(json.dumps(ergebnis, indent=2), encoding="utf-8")
    return ergebnis


def main(argv=None):
    ap = argparse.ArgumentParser(description="Anschreiben und Lebenslauf aus JSON erzeugen")
    ap.add_argument("--daten", required=True, help="JSON-Datei mit dem Inhalt")
    ap.add_argument("--vorlage", required=True, help="Word-Vorlage (.docx)")
    ap.add_argument("--ziel", required=True, help="Ausgabeordner")
    ap.add_argument("--pdf", action="store_true", help="zusätzlich PDF erzeugen (braucht LibreOffice)")
    a = ap.parse_args(argv)
    try:
        erzeuge(a.daten, a.vorlage, a.ziel, a.pdf)
    except Fehler as e:
        print(f"Fehler: {e}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
