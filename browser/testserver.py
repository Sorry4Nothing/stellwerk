"""Lokaler HTTPS-Testserver mit den Formularen aus testformulare/. Nur für die Tests."""
import ssl
import threading
import time
from email.parser import BytesParser
from email.policy import HTTP
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

import trustme

ORDNER = Path(__file__).with_name("testformulare")
HOST = "karriere.beispiel.example"
FREMD = "fremd.example"
INTERN = "intern.example"
DANKE = "<!doctype html><meta charset=utf-8><title>Danke</title><h1>Vielen Dank für deine Bewerbung</h1>"


class Testserver(ThreadingHTTPServer):
    __test__ = False    # kein Testfall für pytest
    daemon_threads = True

    def __init__(self, ca):
        super().__init__(("127.0.0.1", 0), _Anfrage)
        kontext = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        ca.issue_cert(HOST, FREMD, INTERN).configure_cert(kontext)
        # Handschlag erst im Arbeits-Thread, sonst blockiert eine halboffene Verbindung alle anderen.
        self.socket = kontext.wrap_socket(self.socket, server_side=True, do_handshake_on_connect=False)
        self.port = self.server_address[1]
        self.seiten = {}            # Pfad -> HTML oder (Status, Kopfzeilen, Text)
        self.antwort = DANKE        # auf POST /senden: HTML, (Status, Kopfzeilen, Text) oder "abbruch"
        self.warten = 0
        self.anfragen = []          # (Methode, Host, Pfad)
        self.gesendet = []          # Felder je POST /senden
        self.kennungen = set()
        threading.Thread(target=self.serve_forever, daemon=True).start()

    def handle_error(self, request, client_address):
        pass

    def adresse(self, pfad, host=HOST):
        return f"https://{host}:{self.port}{pfad}"

    def zahl(self, methode, pfad):
        return sum(1 for m, _, p in self.anfragen if (m, p) == (methode, pfad))


def seite(name, **ersetzen):
    text = (ORDNER / f"{name}.html").read_text(encoding="utf-8")
    for alt, neu in ersetzen.items():
        assert alt in text
        text = text.replace(f"<!--{alt}-->", neu) if f"<!--{alt}-->" in text else text.replace(alt, neu)
    return text


def felder_lesen(typ, roh):
    if not typ.startswith("multipart/form-data"):
        return {"roh": roh.decode("utf-8", "replace")}
    teile = BytesParser(policy=HTTP).parsebytes(b"Content-Type: " + typ.encode() + b"\r\n\r\n" + roh)
    ergebnis = {}
    for t in teile.iter_parts():
        inhalt = t.get_payload(decode=True)
        name = t.get_param("name", header="content-disposition")
        ergebnis[name] = (t.get_filename(), inhalt) if t.get_filename() else inhalt.decode()
    return ergebnis


class _Anfrage(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    timeout = 30

    def log_message(self, *args):
        pass

    def _merken(self):
        self.pfad = self.path.split("?")[0]
        self.server.anfragen.append((self.command, self.headers["Host"].split(":")[0], self.pfad))
        self.server.kennungen.add(self.headers.get("User-Agent"))

    def _schreiben(self, antwort):
        status, kopf, text = antwort if isinstance(antwort, tuple) else (200, {}, antwort)
        roh = text.encode()
        self.send_response(status)
        for k, v in {"Content-Type": "text/html; charset=utf-8", **kopf}.items():
            self.send_header(k, v)
        self.send_header("Content-Length", str(len(roh)))
        self.end_headers()
        self.wfile.write(roh)

    def do_GET(self):
        self._merken()
        if self.pfad in self.server.seiten:
            return self._schreiben(self.server.seiten[self.pfad])
        self._schreiben((404, {}, "nichts"))

    def do_POST(self):
        self._merken()
        roh = self.rfile.read(int(self.headers.get("Content-Length", 0)))
        if self.pfad == "/senden":
            self.server.gesendet.append(felder_lesen(self.headers.get("Content-Type", ""), roh))
            time.sleep(self.server.warten)
            if self.server.antwort == "abbruch":
                self.connection.close()
                self.close_connection = True
                return
            return self._schreiben(self.server.antwort)
        self._schreiben(self.server.seiten.get(self.pfad, (200, {"Content-Type": "application/json"}, "{}")))
