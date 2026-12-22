"""Gibt den Text einer PDF-Datei auf der Standardausgabe aus (für den Lebenslauf-Upload).

Aufruf: python -I textauszug.py datei.pdf
Der Go-Server ruft das mit Zeitlimit und ohne Shell auf. Bei einem Fehler steht eine
Meldung auf stderr und der Exit-Code ist 1. Der Dateiinhalt wird nie ausgeführt.
"""
import logging
import sys

from pypdf import PdfReader

logging.getLogger("pypdf").setLevel(logging.CRITICAL)  # Warnungen enthalten Dateiinhalt und Pfade

MAX_SEITEN = 30


def main():
    if len(sys.argv) != 2:
        print("Fehler: Aufruf mit genau einer Datei", file=sys.stderr)
        return 1
    try:
        leser = PdfReader(sys.argv[1])
        if leser.is_encrypted:
            print("Fehler: PDF ist verschlüsselt", file=sys.stderr)
            return 1
        seiten = leser.pages[:MAX_SEITEN]
        print("\n".join((s.extract_text() or "") for s in seiten))
    except Exception:  # noqa: BLE001 - jede kaputte Datei ist «nicht lesbar», Details gibt es nicht
        print("Fehler: PDF nicht lesbar", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
