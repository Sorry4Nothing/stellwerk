"""Fügt die Bewerbung zu einer PDF zusammen: zuerst Anschreiben und Lebenslauf, dann die Beilagen.

Aufruf: python -I zusammen.py --ziel bewerbung.pdf gesamt.pdf [beilage.pdf foto.jpg zeugnis.png ...]

Bilder kommen je auf eine A4-Seite. Bei einem Fehler steht «Fehler: ...» auf stderr und der Exit-Code ist 1.
"""
import argparse
import io
import logging
import sys
from pathlib import Path

from PIL import Image, ImageOps
from pypdf import PdfReader, PdfWriter

logging.getLogger("pypdf").setLevel(logging.CRITICAL)  # Warnungen enthalten Dateiinhalt und Pfade

DPI = 200
A4 = (1654, 2339)  # Pixel bei 200 dpi
RAND = 80
MAX_SEITEN = 60


class Fehler(Exception):
    """Ein Fehler, den der Nutzer lesen soll."""


def bild_als_pdf(pfad):
    with Image.open(pfad, formats=("JPEG", "PNG")) as roh:
        bild = ImageOps.exif_transpose(roh).convert("RGBA")
    seite = A4 if bild.height >= bild.width else A4[::-1]
    bild.thumbnail((seite[0] - 2 * RAND, seite[1] - 2 * RAND))
    blatt = Image.new("RGB", seite, "white")
    blatt.paste(bild, ((seite[0] - bild.width) // 2, (seite[1] - bild.height) // 2), bild)
    puffer = io.BytesIO()
    blatt.save(puffer, "PDF", resolution=DPI)
    puffer.seek(0)
    return puffer


def seiten_anhaengen(schreiber, pfad):
    name = Path(pfad).name
    try:
        ist_bild = Path(pfad).suffix.lower() in (".jpg", ".jpeg", ".png")
        leser = PdfReader(bild_als_pdf(pfad) if ist_bild else str(pfad))
        if leser.is_encrypted:
            raise Fehler(f"«{name}» ist mit einem Passwort geschützt")
        if len(schreiber.pages) + len(leser.pages) > MAX_SEITEN:
            raise Fehler(f"Die Bewerbung hat mehr als {MAX_SEITEN} Seiten")
        for seite in leser.pages:
            schreiber.add_page(seite)  # nur die Seiten: keine Skripte, Anhänge oder Formulare aus der Beilage
    except Fehler:
        raise
    except Exception:  # noqa: BLE001 - jede kaputte Datei ist «nicht lesbar»
        raise Fehler(f"«{name}» ist nicht lesbar")


def main(argv=None):
    ap = argparse.ArgumentParser(description="Bewerbung zu einer PDF zusammenfügen")
    ap.add_argument("--ziel", required=True)
    ap.add_argument("teile", nargs="+")
    a = ap.parse_args(argv)
    try:
        w = PdfWriter()
        for t in a.teile:
            seiten_anhaengen(w, t)
        with open(a.ziel, "wb") as f:
            w.write(f)
    except Fehler as e:
        print(f"Fehler: {e}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
