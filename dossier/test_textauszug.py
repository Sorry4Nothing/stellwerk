import subprocess
import sys
from pathlib import Path

SKRIPT = Path(__file__).with_name("textauszug.py")


def mini_pdf(text):
    """Kleinstes gültiges PDF mit einer Zeile Text (erfundener Inhalt, nur für den Test)."""
    inhalt = f"BT /F1 12 Tf 72 720 Td ({text}) Tj ET".encode("latin-1")
    objekte = [
        b"<< /Type /Catalog /Pages 2 0 R >>",
        b"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
        b"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R "
        b"/Resources << /Font << /F1 5 0 R >> >> >>",
        b"<< /Length %d >>\nstream\n" % len(inhalt) + inhalt + b"\nendstream",
        b"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
    ]
    pdf = b"%PDF-1.4\n"
    stellen = []
    for i, o in enumerate(objekte, 1):
        stellen.append(len(pdf))
        pdf += b"%d 0 obj\n" % i + o + b"\nendobj\n"
    xref = len(pdf)
    pdf += b"xref\n0 %d\n0000000000 65535 f \n" % (len(objekte) + 1)
    for s in stellen:
        pdf += b"%010d 00000 n \n" % s
    pdf += b"trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n" % (len(objekte) + 1, xref)
    return pdf


def lauf(pfad):
    return subprocess.run([sys.executable, "-I", str(SKRIPT), str(pfad)], capture_output=True, text=True, timeout=30)


def test_liest_text(tmp_path):
    datei = tmp_path / "a.pdf"
    datei.write_bytes(mini_pdf("Max Muster Kenntnisse Go"))
    r = lauf(datei)
    assert r.returncode == 0
    assert "Max Muster Kenntnisse Go" in r.stdout


def test_kaputte_datei_gibt_meldung_ohne_pfad(tmp_path):
    datei = tmp_path / "b.pdf"
    datei.write_bytes(b"%PDF-1.4 kaputt")
    r = lauf(datei)
    assert r.returncode == 1
    assert r.stderr.strip() == "Fehler: PDF nicht lesbar"
    assert str(tmp_path) not in r.stderr
