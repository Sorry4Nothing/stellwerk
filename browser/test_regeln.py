"""Tests für Regeln und Netzfilter ohne Browser."""
import asyncio

import pytest

import regeln
from netzfilter import Netz, Netzfilter, host_von, ist_oeffentlich, ist_portal

ANGABEN = {"vorname": "Erika", "nachname": "Muster", "plz": "0000", "ort": "Musterdorf", "lohnvorstellung": "offen"}


def feld(beschriftung, name="", typ="text", autocomplete=""):
    return {"beschriftung": beschriftung, "name": name, "kennung": "", "typ": typ, "autocomplete": autocomplete}


@pytest.mark.parametrize("f,erwartet", [
    (feld("Vorname *"), "vorname"),
    (feld("Deine E-Mail-Adresse (Pflichtfeld):"), "email"),
    (feld("PLZ / Ort"), "plz_ort"),
    (feld("Name", autocomplete="family-name"), "nachname"),
    (feld("Vorname", autocomplete="family-name"), ""),
    (feld("Lohnvorstellung"), "lohnvorstellung"),
    (feld("", name="bewerbung[first_name]"), "vorname"),
    (feld("Kontakt", typ="email"), "email"),
    (feld("E-Mail der Referenzperson", name="email", typ="email"), ""),
    (feld("Name der Firma", name="name"), ""),
    (feld("Warum wir?", name="name"), ""),
])
def test_schluessel(f, erwartet):
    assert regeln.schluessel_fuer(f, [f], ANGABEN) == erwartet


def test_name_neben_vorname_ist_nachname():
    v, n = feld("Vorname"), feld("Name")
    assert regeln.schluessel_fuer(n, [v, n], ANGABEN) == "nachname"
    assert regeln.schluessel_fuer(n, [n], ANGABEN) == "name"


def test_angabe_erfindet_nichts():
    assert regeln.angabe("name", ANGABEN) == "Erika Muster"
    assert regeln.angabe("name", {"vorname": "Erika"}) == ""
    assert regeln.angabe("plz_ort", ANGABEN) == "0000 Musterdorf"
    assert regeln.angabe("telefon", ANGABEN) == ""


@pytest.mark.parametrize("text,art", [
    ("Weiter", "weiter"), ("Weiter »", "weiter"), ("Next step", "weiter"), ("Weiter zu Schritt 2", "weiter"),
    ("Bewerbung absenden", "absenden"), ("Jetzt bewerben", "absenden"), ("Weiter und absenden", "absenden"), ("Submit", "absenden"),
    ("Zurück", ""), ("OK", ""), ("Weitere Datei", ""), ("Mit LinkedIn bewerben", ""), ("Weiter mit Google", ""), ("Speichern", ""),
])
def test_knopf(text, art):
    assert regeln.knopf_art(text) == art


@pytest.mark.parametrize("text,klar", [
    ("Vielen Dank für Ihre Bewerbung!", True), ("Ihre Bewerbung wurde erfolgreich übermittelt.", True),
    ("Your application has been submitted", True), ("Merci pour votre candidature", True),
    ("Vielen Dank", False), ("Ihre Bewerbung wurde nicht übermittelt", False),
    ("Vielen Dank für Ihre Bewerbung. Es ist ein Fehler aufgetreten.", False), ("Bitte prüfen Sie Ihre Bewerbung", False),
])
def test_bestaetigung(text, klar):
    assert regeln.bestaetigt("Formular", text) is klar
    assert not regeln.bestaetigt(text, text), "stand schon vorher da"


@pytest.mark.parametrize("text,einzig,art", [
    ("Lebenslauf (PDF)", 3, "lebenslauf"), ("Motivationsschreiben", 3, "anschreiben"), ("Zeugnisse und Diplome", 3, "beilage"),
    ("Lebenslauf und Zeugnisse", 1, "gesamt"), ("Datei", 1, "gesamt"), ("Datei", 2, ""),
    ("Lebenslauf (ohne Zeugnisse)", 1, "lebenslauf"), ("Lebenslauf inkl. Ausbildungsabschluss", 2, "lebenslauf"),
    ("Lebenslauf, Zeugnisse optional", 1, "gesamt"), ("Diplômes", 1, "beilage"), ("Reference letters", 1, "beilage"),
    ("Abschlüsse", 1, "beilage"), ("Diplome *", 1, "beilage"), ("Unterlagen (Zeugnisse, Diplome)", 1, "gesamt"),
])
def test_datei_art(text, einzig, art):
    assert regeln.datei_art(feld(text), einzig) == art


@pytest.mark.parametrize("text,name,verlangt", [
    ("Certificats de travail et diplômes", "", True), ("Diplômes *", "", True), ("DIPLÔMES", "", True), ("Reference letters", "", True),
    ("Attestati di lavoro", "", True), ("Referenzen", "", True), ("Références", "", True), ("Referenze", "", True),
    ("Arbeitsbestätigungen", "", True), ("Lettre de recommandation", "", True), ("Zertifizierungen", "", True),
    ("Datei hochladen", "bewerbung[arbeits_zeugnisse]", True), ("", "abschluesse", True), ("Datei", "upload", False),
    ("Lebenslauf", "zeugnisse", False),     # die Beschriftung geht vor, wie bei datei_art
    ("Lebenslauf (ohne Zeugnisse)", "", False), ("Lebenslauf ohne Zeugnisse und Diplome *", "", False),
    ("Lebenslauf - ohne Arbeitszeugnisse (PDF)", "", False), ("Dossier (ohne Zeugnisse)", "", False),
    ("Lebenslauf, Zeugnisse optional", "", False), ("Lebenslauf (Zeugnisse optional) *", "", False),
    ("Lebenslauf, Zeugnisse und Diplome (optional)", "", False),
    ("Lebenslauf inkl. Ausbildungsabschluss", "", False), ("Lebenslauf (inkl. Ausbildungsabschluss)", "", False),
    # Im Zweifel fragen
    ("Lebenslauf inkl. Zeugnisse", "", True), ("Lebenslauf inkl. Ausbildungsabschluss und Zeugnisse", "", True),
    ("Lebenslauf inkl. Ausbildungsabschluss (Kopie)", "", True), ("Lebenslauf und Ausbildungsabschluss", "", True),
    ("Ausbildungsabschluss", "", True), ("Lebenslauf inkl. Abschlusszeugnis", "", True),
    ("Lebenslauf (nicht ohne Zeugnisse)", "", True), ("Lebenslauf (keine Bewerbung ohne Zeugnisse)", "", True),
    ("Unterlagen (ohne Zeugnisse keine Bearbeitung)", "", True), ("Unterlagen, ohne Zeugnisse: keine Bearbeitung", "", True),
    ("Lebenslauf (ohne Foto), Zeugnisse", "", True), ("Lebenslauf (ohne Foto und Zeugnisse)", "", True),
    ("Zeugnisse (ohne Diplome)", "", True), ("Lebenslauf (ohne Zeugnisse), Diplome", "", True),
    ("Lebenslauf, Zeugnisse nicht optional", "", True), ("Lebenslauf, Zeugnisse, Diplome optional", "", True),
    ("Lebenslauf und Zeugnisse optional", "", True), ("Zeugnisse, Lebenslauf optional", "", True),
])
def test_verlangt_nachweis(text, name, verlangt):
    f = feld(text, name, "file")
    assert regeln.verlangt_nachweis(f | {"pflicht": True}) is verlangt
    assert not regeln.verlangt_nachweis(f | {"pflicht": False})


@pytest.mark.parametrize("ip", [
    "127.0.0.1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.169.254", "100.64.0.1", "0.0.0.0", "224.0.0.1", "255.255.255.255",
    "::1", "::", "fe80::1", "fd00::1", "fd00:ec2::254", "::ffff:10.0.0.1", "::ffff:8.8.8.8", "64:ff9b::a00:1", "2002:a00:1::", "ff02::1", "x"])
def test_interne_adressen(ip):
    assert not ist_oeffentlich(ip)


def test_oeffentliche_adressen():
    assert ist_oeffentlich("8.8.8.8") and ist_oeffentlich("2606:4700:4700::1111")


def test_host():
    assert host_von("https://Karriere.Beispiel.example./x?a=b") == "karriere.beispiel.example"
    for schlecht in ("http://a.example", "https://a.example@b.example", "https://a.example\\@b.example", "https://a.example/ x",
                     "javascript:alert(1)", "", None, "https://a.example:99999"):
        assert host_von(schlecht) == ""
    assert ist_portal("www.jobs.ch") and not ist_portal("meinejobs.ch") and not ist_portal("jobs.ch.example")


def verbinden(filter_, ziel):
    async def lauf():
        port = await filter_.start()
        r, w = await asyncio.open_connection("127.0.0.1", port)
        w.write(ziel)
        antwort = await asyncio.wait_for(r.readline(), 5)
        w.close()
        await filter_.stop()
        return antwort
    return asyncio.run(lauf())


def test_filter_verbindet_nur_zur_geprueften_adresse():
    """DNS-Rebinding: es zählt die Adresse, zu der verbunden wird, und jede Antwort der Auflösung."""
    aufrufe = []

    async def wechselnd(host, port):
        aufrufe.append(host)
        return ["8.8.8.8", "127.0.0.1"]

    f = Netzfilter(Netz(aufloesen=wechselnd), frozenset({"a.example"}))
    assert b" 403 " in verbinden(f, b"CONNECT a.example:443 HTTP/1.1\r\n\r\n")
    assert aufrufe == ["a.example"] and f.abgewiesen == {"a.example"}


@pytest.mark.parametrize("anfrage", [
    b"CONNECT 127.0.0.1:443 HTTP/1.1\r\n\r\n", b"CONNECT [::1]:443 HTTP/1.1\r\n\r\n", b"CONNECT 2130706433:443 HTTP/1.1\r\n\r\n",
    b"CONNECT localhost:443 HTTP/1.1\r\n\r\n", b"CONNECT 8.8.8.8:22 HTTP/1.1\r\n\r\n", b"CONNECT www.linkedin.com:443 HTTP/1.1\r\n\r\n",
    b"GET http://8.8.8.8/ HTTP/1.1\r\n\r\n"])
def test_filter_sperrt(anfrage):
    assert b" 403 " in verbinden(Netzfilter(Netz(), frozenset()), anfrage)


def test_merkschluessel_findet_die_antwort_wieder():
    def feld(beschriftung, art="text", **mehr):
        return {"beschriftung": beschriftung, "art": art, "name": "", "kennung": "", "autocomplete": "", "typ": "text", **mehr}

    for beschriftung in ("Lohnvorstellung (CHF) *", "Verfügbar ab", "Strasse und Nummer", "Anrede"):
        f = feld(beschriftung)
        schluessel = regeln.merkschluessel(f, [f])
        assert schluessel
        assert regeln.angabe(regeln.schluessel_fuer(f, [f], {schluessel: "x"}), {schluessel: "x"}) == "x"
    for f in (feld("Name der Referenz"), feld("Newsletter"), feld("Umzug möglich", "haken"), feld("Lebenslauf", "datei"), feld("")):
        assert regeln.merkschluessel(f, [f]) == ""
