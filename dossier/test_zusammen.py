"""Tests für zusammen.py. Alle Dateien entstehen zur Laufzeit."""
import pytest
from PIL import Image
from pypdf import PdfReader, PdfWriter

import zusammen


def pdf(pfad, seiten=1, passwort=None):
    w = PdfWriter()
    for _ in range(seiten):
        w.add_blank_page(595, 842)
    w.add_js("app.alert('x')")
    if passwort:
        w.encrypt(passwort)
    w.write(str(pfad))
    return str(pfad)


def test_reihenfolge_und_bilder_auf_a4(tmp_path):
    gesamt = pdf(tmp_path / "gesamt.pdf", 2)
    hoch, quer = tmp_path / "Zeugnis.png", tmp_path / "Diplom.JPG"
    Image.new("RGBA", (300, 900), (10, 20, 30, 128)).save(hoch)
    Image.new("RGB", (4000, 1000), "red").save(quer, "JPEG")
    ziel = tmp_path / "b.pdf"
    assert zusammen.main(["--ziel", str(ziel), gesamt, str(hoch), str(quer), pdf(tmp_path / "z.pdf", 3)]) == 0
    r = PdfReader(str(ziel))
    assert len(r.pages) == 2 + 1 + 1 + 3
    masse = [(round(float(p.mediabox.width)), round(float(p.mediabox.height))) for p in r.pages]
    assert masse[2] == (595, 842) and masse[3] == (842, 595)
    assert "/Names" not in r.trailer["/Root"]  # Skripte aus den Teilen kommen nicht mit


@pytest.mark.parametrize("name,inhalt", [("kaputt.pdf", b"%PDF-1.4 nichts"), ("kaputt.png", b"\x89PNG\r\n\x1a\nxx")])
def test_kaputte_beilage_nennt_den_namen(tmp_path, capsys, name, inhalt):
    (tmp_path / name).write_bytes(inhalt)
    ziel = tmp_path / "b.pdf"
    assert zusammen.main(["--ziel", str(ziel), pdf(tmp_path / "g.pdf"), str(tmp_path / name)]) == 1
    fehler = capsys.readouterr().err
    assert f"Fehler: «{name}» ist nicht lesbar" in fehler and str(tmp_path) not in fehler
    assert not ziel.exists()


def test_passwort(tmp_path, capsys):
    assert zusammen.main(["--ziel", str(tmp_path / "b.pdf"), pdf(tmp_path / "geheim.pdf", passwort="x")]) == 1
    assert "mit einem Passwort geschützt" in capsys.readouterr().err
