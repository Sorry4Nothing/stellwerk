"""Tests für dossier.py. Vorlage und Inhalt sind erfunden und entstehen zur Laufzeit."""
import copy
import json
import shutil
import subprocess
import sys
from pathlib import Path

import docx
import pytest
from docx.shared import Cm

import dossier

SKRIPT = Path(dossier.__file__)


@pytest.fixture
def vorlage(tmp_path):
    """Kleine Vorlage mit den Absatzarten, die dossier.py braucht."""
    d = docx.Document()
    d.add_paragraph("Erika Muster", style="Title")
    d.add_paragraph("Platzhalter Untertitel")
    d.add_paragraph("Telefon: 000 000 00 00")
    d.add_paragraph("Beispielstrasse 1, 0000 Musterdorf")

    d.add_paragraph("Platzhalter Überschrift", style="Heading 1")
    eintrag = d.add_paragraph()
    eintrag.paragraph_format.tab_stops.add_tab_stop(Cm(4))
    eintrag.add_run("\tPlatzhalter Zeit")
    eintrag.add_run("\tPlatzhalter Titel").bold = True
    eintrag.add_run(", Platzhalter Firma")
    d.add_paragraph("Platzhalter Beschreibung")

    d.add_paragraph("Platzhalter Kenntnisse", style="Heading 1")
    kenntnis = d.add_paragraph()
    kenntnis.add_run("\tPlatzhalter Stichwort").bold = True
    kenntnis.add_run("\tPlatzhalter Text")

    d.sections[0].footer.paragraphs[0].text = "Erika Muster, Lebenslauf"
    pfad = tmp_path / "vorlage.docx"
    d.save(str(pfad))
    return pfad


@pytest.fixture
def stelle():
    return {
        "person": {"name": "Erika Muster"},
        "dateien": {"anschreiben": "01_Anschreiben_Muster", "lebenslauf": "02_Lebenslauf_Muster"},
        "untertitel": "Bewerbung als Beispielfachfrau",
        "brief": {
            "empfaenger": ["Beispiel AG", "Frau Anna Beispiel", "Hauptstrasse 1", "0000 Beispielstadt"],
            "ort_datum": "Musterdorf, 1. Januar 2030",
            "betreff": "Bewerbung als Beispielfachfrau",
            "anrede": "Guten Tag Frau Beispiel",
            "absaetze": ["Erster Absatz.", "Zweiter Absatz.", "Dritter Absatz."],
            "gruss": "Freundliche Grüsse",
        },
        "cv": [
            {"titel": "Berufserfahrung", "eintraege": [
                ["01/2020 – heute", "Beispielfachfrau", "Muster GmbH, Musterdorf", "Aufgaben im Beispielbereich"],
                ["2018 – 2019", "Praktikantin", ""],
            ]},
            {"titel": "Kenntnisse", "zeilen": [["Sprachen", "Deutsch, Englisch"]]},
        ],
    }


def schreibe(tmp_path, stelle):
    pfad = tmp_path / "stelle.json"
    pfad.write_text(json.dumps(stelle, ensure_ascii=False), encoding="utf-8")
    return pfad


def alle_texte(pfad):
    d = docx.Document(str(pfad))
    return [p.text for p in d.paragraphs]


def test_docx_aus_vorlage(tmp_path, vorlage, stelle):
    ziel = tmp_path / "aus"
    ergebnis = dossier.erzeuge(schreibe(tmp_path, stelle), vorlage, ziel)

    assert ergebnis == {"anschreiben_docx": "01_Anschreiben_Muster.docx",
                        "lebenslauf_docx": "02_Lebenslauf_Muster.docx"}
    brief = alle_texte(ziel / ergebnis["anschreiben_docx"])
    assert brief[1] == "Bewerbung als Beispielfachfrau"  # Untertitel
    assert "Guten Tag Frau Beispiel" in brief
    assert "Zweiter Absatz." in brief
    assert brief[-1] == "Erika Muster"  # Unterschrift aus person.name
    assert not any("Platzhalter" in t for t in brief[2:])

    cv = alle_texte(ziel / ergebnis["lebenslauf_docx"])
    assert "\t01/2020 – heute\tBeispielfachfrau, Muster GmbH, Musterdorf" in cv
    assert "Aufgaben im Beispielbereich" in cv
    assert "\tSprachen\tDeutsch, Englisch" in cv
    assert not any("Platzhalter" in t for t in cv[2:])


def test_fusszeile_im_anschreiben(tmp_path, vorlage, stelle):
    ziel = tmp_path / "aus"
    dossier.erzeuge(schreibe(tmp_path, stelle), vorlage, ziel)
    fuss = lambda n: docx.Document(str(ziel / n)).sections[0].footer.paragraphs[0].text
    assert fuss("01_Anschreiben_Muster.docx") == "Erika Muster, Anschreiben"
    assert fuss("02_Lebenslauf_Muster.docx") == "Erika Muster, Lebenslauf"


def test_dateinamen_standard(tmp_path, vorlage, stelle):
    del stelle["dateien"]
    ergebnis = dossier.erzeuge(schreibe(tmp_path, stelle), vorlage, tmp_path / "aus")
    assert ergebnis["anschreiben_docx"] == "Anschreiben.docx"
    assert ergebnis["lebenslauf_docx"] == "Lebenslauf.docx"


def test_farbe_ersetzen(tmp_path, vorlage, stelle):
    d = docx.Document(str(vorlage))
    d.styles.element.xpath("//w:style[@w:styleId='Heading1']//w:color")[0].set(
        "{http://schemas.openxmlformats.org/wordprocessingml/2006/main}val", "AA0000")
    d.save(str(vorlage))
    stelle["farbe_ersetzen"] = {"AA0000": "112233"}
    ziel = tmp_path / "aus"
    dossier.erzeuge(schreibe(tmp_path, stelle), vorlage, ziel)
    xml = docx.Document(str(ziel / "02_Lebenslauf_Muster.docx")).styles.element.xml
    assert "112233" in xml and "AA0000" not in xml


@pytest.mark.parametrize("name", ["../draussen", "a/b", "a\\b", ".versteckt", "", "x" * 101, "a..b"])
def test_ungueltiger_dateiname(tmp_path, vorlage, stelle, name):
    stelle["dateien"]["anschreiben"] = name
    if name == "":  # leer heisst «Standard», kein Fehler
        dossier.erzeuge(schreibe(tmp_path, stelle), vorlage, tmp_path / "aus")
        return
    with pytest.raises(dossier.Fehler, match="Dateiname"):
        dossier.erzeuge(schreibe(tmp_path, stelle), vorlage, tmp_path / "aus")


@pytest.mark.parametrize("pfad", [
    ("person",), ("person", "name"), ("untertitel",), ("brief",), ("brief", "absaetze"), ("cv",),
])
def test_pflichtfeld_fehlt(tmp_path, vorlage, stelle, pfad):
    ziel = stelle
    for schluessel in pfad[:-1]:
        ziel = ziel[schluessel]
    del ziel[pfad[-1]]
    with pytest.raises(dossier.Fehler):
        dossier.erzeuge(schreibe(tmp_path, stelle), vorlage, tmp_path / "aus")


def test_vorlage_ohne_muster(tmp_path, stelle):
    d = docx.Document()
    d.add_paragraph("Nur Text")
    leer = tmp_path / "leer.docx"
    d.save(str(leer))
    with pytest.raises(dossier.Fehler, match="Vorlage"):
        dossier.erzeuge(schreibe(tmp_path, stelle), leer, tmp_path / "aus")


def test_cli_fehler_gibt_exit_code(tmp_path, vorlage):
    kaputt = tmp_path / "kaputt.json"
    kaputt.write_text("{", encoding="utf-8")
    lauf = subprocess.run([sys.executable, str(SKRIPT), "--daten", str(kaputt), "--vorlage", str(vorlage),
                           "--ziel", str(tmp_path / "aus")], capture_output=True, text=True)
    assert lauf.returncode == 1
    assert "Fehler:" in lauf.stderr


def test_cli_ohne_pdf(tmp_path, vorlage, stelle):
    ziel = tmp_path / "aus"
    lauf = subprocess.run([sys.executable, str(SKRIPT), "--daten", str(schreibe(tmp_path, stelle)),
                           "--vorlage", str(vorlage), "--ziel", str(ziel)], capture_output=True, text=True)
    assert lauf.returncode == 0, lauf.stderr
    assert json.loads((ziel / "ergebnis.json").read_text())["anschreiben_docx"] == "01_Anschreiben_Muster.docx"


# --- PDF: braucht LibreOffice (in der CI vorhanden) ------------------------------

braucht_soffice = pytest.mark.skipif(
    not (shutil.which("soffice") or shutil.which("libreoffice")), reason="LibreOffice nicht installiert")


@braucht_soffice
def test_pdf_je_eine_seite(tmp_path, vorlage, stelle):
    ziel = tmp_path / "aus"
    ergebnis = dossier.erzeuge(schreibe(tmp_path, stelle), vorlage, ziel, pdf=True)
    assert dossier.seitenzahl(ziel / ergebnis["anschreiben_pdf"]) == 1
    assert dossier.seitenzahl(ziel / ergebnis["lebenslauf_pdf"]) == 1
    assert dossier.seitenzahl(ziel / ergebnis["gesamt_pdf"]) == 2


@braucht_soffice
def test_zu_langes_anschreiben_scheitert(tmp_path, vorlage, stelle):
    stelle = copy.deepcopy(stelle)
    stelle["brief"]["absaetze"] = ["Ein langer Absatz zum Füllen der Seite. " * 20] * 12
    lauf = subprocess.run([sys.executable, str(SKRIPT), "--daten", str(schreibe(tmp_path, stelle)),
                           "--vorlage", str(vorlage), "--ziel", str(tmp_path / "aus"), "--pdf"],
                          capture_output=True, text=True)
    assert lauf.returncode == 1
    assert "Seiten" in lauf.stderr
