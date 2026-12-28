"""Netzfilter: die einzige Verbindung des Browsers nach aussen.

Chromium verbindet sich nur über diesen Filter (HTTP CONNECT auf 127.0.0.1). Der Filter löst
den Namen selbst auf, prüft die Adresse und verbindet genau zu der geprüften Adresse. Damit
gilt die Sperre interner Netze auch für Umleitungen, Unterressourcen, WebSockets und bei
DNS-Rebinding (SR-26). Er ändert und verbirgt nichts: die Verbindung kommt vom selben Rechner.
"""
import asyncio
import ipaddress
import re
import socket
from dataclasses import dataclass
from typing import Callable
from urllib.parse import urlsplit

# docs/entscheide/004: diese Portale verbieten Automatik.
PORTALE = ("jobs.ch", "jobscout24.ch", "swissdevjobs.ch", "linkedin.com")

_IPV6_OEFFENTLICH = ipaddress.ip_network("2000::/3")
# 6to4, Teredo, Dokumentation: hier kann eine interne IPv4-Adresse drinstecken.
_IPV6_GESPERRT = tuple(ipaddress.ip_network(n) for n in ("2002::/16", "2001::/23", "2001:db8::/32"))


@dataclass(frozen=True)
class Netz:
    """Vorgaben für den Betrieb. Tests übergeben eigene Werte, eine Umgebungsvariable gibt es nicht."""
    aufloesen: Callable | None = None          # async (host, port) -> [ip]
    ausnahmen: frozenset = frozenset()         # {(ip, port)}, die trotz interner Adresse gehen
    zertifikate_pruefen: bool = True


def host_normal(host):
    """Vergleichbare Form eines Hostnamens, "" wenn er ungültig ist."""
    host = str(host or "").strip().rstrip(".").lower()
    try:
        return host.encode("idna").decode("ascii") if not host.isascii() else host
    except UnicodeError:
        return ""


def host_von(adresse):
    """Host einer https-Adresse, sonst "". Mehrdeutige Schreibweisen gelten als ungültig."""
    if not isinstance(adresse, str) or re.search(r"[\s\\\x00-\x1f\x7f]", adresse):
        return ""
    try:
        teile = urlsplit(adresse)
        teile.port
    except ValueError:
        return ""
    if teile.scheme != "https" or "@" in teile.netloc:
        return ""
    return host_normal(teile.hostname)


def ist_portal(host):
    host = host_normal(host)
    return any(host == p or host.endswith("." + p) for p in PORTALE)


def ist_oeffentlich(adresse):
    try:
        ip = ipaddress.ip_address(adresse)
    except ValueError:
        return False
    if ip.version == 6 and (ip not in _IPV6_OEFFENTLICH or any(ip in n for n in _IPV6_GESPERRT)):
        return False
    return ip.is_global and not ip.is_multicast


async def _dns(host, port):
    treffer = await asyncio.get_running_loop().getaddrinfo(host, port, type=socket.SOCK_STREAM)
    return list(dict.fromkeys(t[4][0] for t in treffer))


class Netzfilter:
    # So gross ist jede echte HTTP-Anfrage und -Antwort mindestens. Eine TLS-Meldung allein
    # (zum Beispiel «ich schliesse jetzt») ist kürzer und zählt nicht.
    _HTTP_MINDESTENS = 100

    def __init__(self, netz, erlaubte_hosts):
        self.netz = netz
        self.erlaubt = erlaubte_hosts
        self.abgewiesen = set()     # Hosts, die wegen Adresse oder Portal gesperrt wurden
        self._bekannt = set()
        self._dicht = False
        self._scharf = False
        self._zu = False
        self._aufgaben = set()
        self._server = None

    async def start(self):
        self._server = await asyncio.start_server(self._annehmen, "127.0.0.1", 0, limit=16384)
        return self._server.sockets[0].getsockname()[1]

    async def stop(self):
        self._server.close()
        for a in list(self._aufgaben):
            a.cancel()
        await asyncio.gather(*self._aufgaben, return_exceptions=True)

    def abdichten(self):
        """Ab dem ersten ausgefüllten Feld: keine neuen fremden Hosts mehr, auch nicht über Umleitungen."""
        self._dicht = True

    def scharf(self):
        """Direkt vor dem Absenden. Chromium wiederholt eine Anfrage still, wenn eine offene
        Verbindung ohne Antwort abbricht. Das wäre eine zweite Bewerbung. Ab jetzt schliesst
        der Filter nach so einem Abbruch alles."""
        self._scharf = True

    async def _annehmen(self, leser, schreiber):
        aufgabe = asyncio.current_task()
        self._aufgaben.add(aufgabe)
        try:
            await self._verbindung(leser, schreiber)
        except (OSError, asyncio.IncompleteReadError, asyncio.LimitOverrunError, TimeoutError):
            pass
        except asyncio.CancelledError:
            pass    # nur stop() bricht ab
        finally:
            self._aufgaben.discard(aufgabe)
            schreiber.close()

    async def _verbindung(self, leser, schreiber):
        kopf = await asyncio.wait_for(leser.readuntil(b"\r\n\r\n"), 15)
        # Nur CONNECT: unverschlüsseltes http gibt es nicht.
        m = re.match(rb"CONNECT (\[[0-9a-fA-F:.]+\]|[^\s:]+):(\d{1,5}) HTTP/1\.[01]\r\n", kopf)
        ziel = await self._verbinden(m[1].decode("latin-1").strip("[]"), int(m[2])) if m else None
        if ziel is None:
            schreiber.write(b"HTTP/1.1 403 Forbidden\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
            await schreiber.drain()
            return
        aussen_leser, aussen_schreiber = ziel
        try:
            schreiber.write(b"HTTP/1.1 200 OK\r\n\r\n")
            await self._durchreichen(leser, schreiber, aussen_leser, aussen_schreiber)
        finally:
            aussen_schreiber.close()

    async def _verbinden(self, host, port):
        host = host_normal(host)
        if self._zu or not host:
            return None
        if self._dicht and host not in self.erlaubt and host not in self._bekannt:
            return None
        if ist_portal(host):
            self.abgewiesen.add(host)
            return None
        try:
            adressen = await asyncio.wait_for((self.netz.aufloesen or _dns)(host, port), 10)
        except (OSError, UnicodeError, TimeoutError):
            return None
        # Zeigt nur eine der Adressen nach innen, ist der ganze Name verdächtig.
        if not adressen or not all(self._darf(a, port) for a in adressen):
            self.abgewiesen.add(host)
            return None
        for adresse in adressen[:3]:
            try:
                ziel = await asyncio.wait_for(asyncio.open_connection(adresse, port), 10)
            except (OSError, TimeoutError):
                continue
            self._bekannt.add(host)
            return ziel
        return None

    def _darf(self, adresse, port):
        return (adresse, port) in self.netz.ausnahmen or (port == 443 and ist_oeffentlich(adresse))

    async def _durchreichen(self, leser, schreiber, aussen_leser, aussen_schreiber):
        offen = False       # nach scharf() eine Anfrage gesendet
        empfangen = 0       # seit der letzten Anfrage

        def server_ist_weg():
            # Muss vor dem Schliessen zum Browser laufen, sonst ist er mit der Wiederholung schneller.
            # Beendet der Browser selbst die Verbindung, gilt das nicht: dann wiederholt er nichts.
            if offen and empfangen < self._HTTP_MINDESTENS:
                self._zu = True

        async def hin():
            nonlocal offen, empfangen
            while daten := await leser.read(65536):
                if self._zu:
                    return
                if self._scharf and len(daten) >= self._HTTP_MINDESTENS:
                    offen, empfangen = True, 0
                try:
                    aussen_schreiber.write(daten)
                    await aussen_schreiber.drain()
                except OSError:
                    return server_ist_weg()

        async def her():
            nonlocal empfangen
            try:
                while daten := await aussen_leser.read(65536):
                    empfangen += len(daten)
                    schreiber.write(daten)
                    await schreiber.drain()
            except OSError:
                pass
            server_ist_weg()

        teile = [asyncio.create_task(hin()), asyncio.create_task(her())]
        try:
            await asyncio.wait(teile, return_when=asyncio.FIRST_COMPLETED)
        finally:
            for t in teile:
                t.cancel()
            await asyncio.gather(*teile, return_exceptions=True)
