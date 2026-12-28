"""Feste Regeln: welche Angabe in welches Feld gehört und was ein Knopf tut. Ohne Browser prüfbar."""
import re

# Beschriftung ohne Sternchen, Zusätze und Anrede -> Schlüssel der Angabe. Nur ganze Beschriftungen:
# «E-Mail der Referenzperson» darf nie als eigene E-Mail gelten.
_WOERTER = {
    "vorname": "vorname|vornamen|rufname|first name|firstname|given name|givenname|prénom|prenom",
    "nachname": "nachname|familienname|zuname|last name|lastname|surname|family name|familyname|nom de famille",
    "name": "name|vor- und nachname|vorname und nachname|vorname nachname|vorname, nachname|vorname / nachname|"
            "name, vorname|name und vorname|vollständiger name|full name|fullname|your name|nom et prénom",
    "email": "e-mail|email|mail|e-mail-adresse|e-mailadresse|e-mail adresse|email-adresse|emailadresse|"
             "email adresse|mailadresse|email address|e-mail address|emailaddress|adresse e-mail|courriel|"
             "e-mail wiederholen|e-mail bestätigen|e-mail-adresse wiederholen|e-mail-adresse bestätigen|confirm email",
    "telefon": "telefon|telefonnummer|telefon-nr.|tel.|tel|mobile|mobil|mobiltelefon|mobilnummer|handy|handynummer|"
               "natel|telefon mobil|telefon mobile|telefon privat|phone|phone number|phonenumber|mobile phone|"
               "mobile number|téléphone|telephone",
    "strasse": "strasse|straße|strasse und nummer|strasse und nr.|strasse / nr.|strasse, nr.|strasse nr.|"
               "strasse und hausnummer|strasse, hausnummer|strasse/nr.|street|street address|streetaddress|rue|rue et numéro",
    "plz": "plz|postleitzahl|zip|zip code|zipcode|postal code|postalcode|postcode|npa|code postal",
    "ort": "ort|wohnort|stadt|city|town|localité|ville",
    "plz_ort": "plz/ort|plz / ort|plz ort|plz, ort|plz und ort|plz & ort|plz und wohnort|npa/localité|npa / localité",
    "land": "land|country|wohnsitzland|pays",
    "anrede": "anrede|salutation|civilité",
    "geburtsdatum": "geburtsdatum|date of birth|birth date|birthdate|birthday|date de naissance",
    "nationalitaet": "nationalität|staatsangehörigkeit|nationality|nationalité",
}
_SCHLUESSEL = {w: k for k, woerter in _WOERTER.items() for w in woerter.split("|")}

_AUTOCOMPLETE = {
    "given-name": "vorname", "family-name": "nachname", "name": "name", "email": "email", "tel": "telefon",
    "tel-national": "telefon", "street-address": "strasse", "address-line1": "strasse", "postal-code": "plz",
    "address-level2": "ort", "country": "land", "country-name": "land", "bday": "geburtsdatum",
    "honorific-prefix": "anrede",
}

# Angaben über andere Personen oder Firmen: da rät keine Regel.
_FREMDE_PERSON = re.compile(
    r"referen|vorgesetz|arbeitgeber|firma|unternehmen|kontaktperson|notfall|empfehl|empfohl|freund|eltern|partner"
    r"|company|employer|manager|supervisor|emergency|recommend|referral|entreprise|employeur", re.I)

_EINWILLIGUNG = re.compile(
    r"datenschutz|privacy|\bagb\b|bedingungen|einwillig|einverstanden|zustimm|stimme .*\bzu\b|akzeptier|erlaube|"
    r"consent|\bagree|\baccept|\bterms|gdpr|dsgvo|\bdsg\b|rgpd|j'accepte|protection des données|"
    r"newsletter|talent ?pool", re.I)
_FREIWILLIG = re.compile(r"newsletter|talent|\bpool\b|werbung|marketing|optional|freiwillig|informier|facultatif", re.I)

_NACHWEIS = (r"zeugnis|dipl[oô]m|zertifi[kz]|abschl(?:u|ü|ue)ss|nachweis|certificat|attest|transcript|testimonial"
             r"|r[eé]f[eé]ren[zc]|empfehlung|bescheinigung|arbeitsbestätigung|recomm[ae]nd|raccomand")
DATEI_ARTEN = ("gesamt", "anschreiben", "lebenslauf", "beilage")
_DATEI = {
    "lebenslauf": re.compile(r"lebenslauf|\bcv\b|curriculum|resume|résumé", re.I),
    "anschreiben": re.compile(r"anschreiben|motivation|begleitschreiben|begleitbrief|bewerbungsbrief|bewerbungsschreiben|cover ?letter", re.I),
    "beilage": re.compile(_NACHWEIS + r"|beilage|weitere|anhang|anhänge|attachment|other documents", re.I),
    "gesamt": re.compile(r"bewerbungsdossier|dossier|bewerbungsunterlagen|unterlagen|komplett|gesamt|vollständige bewerbung", re.I),
}

# Zusätze, die einen Nachweis nur erwähnen. Eng gefasst: was hier nicht genau passt, wird gefragt.
_NACHWEISE = rf"[\w-]*(?:{_NACHWEIS})[\w-]*(?:\s*(?:/|&|\bund\b|\boder\b|\band\b|\bor\b|\bet\b)\s*[\w-]*(?:{_NACHWEIS})[\w-]*)*"
_ENDE = r"(?=\s*(?:[,;)\]*]|\((?:pdf|max|pflicht)|:?\s*$))"
_ZUSATZ = r"(?:(?<=[(\[,;])|(?<=\s[–-]))"
_NICHT_VERLANGT = re.compile(
    rf"(?:{_ZUSATZ}|(?<=lebenslauf)|(?<=\bcv)|(?<=dossier)|(?<=unterlagen))\s*\b(?:ohne|without|sans|senza)\s+{_NACHWEISE}{_ENDE}"
    rf"|(?<=lebenslauf)[\s,(]+(?:inkl\.?|inklusive)\s+(?:ausbildungs|berufs|lehr|schul|studien)abschluss{_ENDE}", re.I)
_OPTIONAL = re.compile(rf"{_ZUSATZ}\s*{_NACHWEISE}\s*\(?\b(?:optional|freiwillig|facultatif|facultatifs)\b\)?{_ENDE}", re.I)

_FREMDDIENST = re.compile(r"linkedin|xing|indeed|google|facebook|apple|dropbox|onedrive|whatsapp", re.I)
_WEITER = re.compile(
    r"(weiter|nächste|nächster schritt|nächste seite|zum nächsten schritt|weiter zu(m|r)? (nächsten )?(schritt|seite)( \d+)?"
    r"|next|next step|continue|fortfahren|suivant|continuer|étape suivante)", re.I)
_ABSENDEN = re.compile(
    r"absenden|abschicken|einreichen|übermitteln|\bsenden\b|\bsend\b|\bsubmit\b|\bapply\b|\bbewerben\b|bewerbung abschliessen"
    r"|envoyer|soumettre|postuler", re.I)

_BESTAETIGT = re.compile(
    r"(ihre|deine|die|eure) (online-?)?(bewerbung|unterlagen|bewerbungsunterlagen)[^.!?]{0,80}"
    r"(eingegangen|übermittelt|gesendet|versendet|verschickt|abgeschickt|eingereicht|erhalten)"
    r"|bewerbung (wurde |ist )?(erfolgreich )?(eingegangen|übermittelt|gesendet|versendet|abgeschickt|eingereicht|erhalten)"
    r"|(vielen |herzlichen |besten )?dank für (ihre|deine|die|eure) (online-?|spontan-?)?bewerbung"
    r"|danke für (ihre|deine|die|eure) (online-?|spontan-?)?bewerbung"
    r"|thank(s| you) for (your application|applying)"
    r"|application (has been |was )?(successfully )?(submitted|received|sent)"
    r"|merci (pour|de) votre candidature|candidature a (bien )?été (envoyée|reçue|transmise)", re.I)
_GESCHEITERT = re.compile(
    r"nicht (erfolgreich |vollständig )?(eingegangen|übermittelt|gesendet|versendet|verschickt|abgeschickt|eingereicht|erhalten|möglich)"
    r"|konnte[n]? nicht|fehlgeschlagen|fehler|ungültig|bitte (füllen|prüfen|korrigieren|bestätigen)"
    r"|noch nicht|\berrors?\b|\bfailed\b|\binvalid\b|could not|not (been )?(submitted|received|sent)|erreur|échoué", re.I)


def normal(text):
    return re.sub(r"\s+", " ", str(text or "")).strip().casefold()


def _rein(beschriftung):
    """«Deine E-Mail-Adresse (Pflichtfeld) *:» -> «e-mail-adresse»."""
    t = normal(beschriftung)
    t = re.sub(r"\((pflichtfeld|pflicht|erforderlich|required|optional|obligatoire)\)|\*", "", t)
    t = t.strip(" :")
    return re.sub(r"^(ihre?|deine?|your|votre) ", "", t)


def _technischer_name(name):
    """«bewerbung[first_name]» -> «firstname»."""
    teile = [t for t in re.split(r"[\[\].]+", str(name or "")) if t]
    return re.sub(r"[\s_-]", "", teile[-1]).casefold() if teile else ""


_TECHNISCH = {re.sub(r"[\s_-]", "", w): k for w, k in _SCHLUESSEL.items()}


def schluessel_fuer(feld, felder, angaben):
    """Schlüssel der Angabe für ein Feld nach festen Regeln, "" wenn keiner sicher passt."""
    text = feld["beschriftung"]
    if _FREMDE_PERSON.search(text) or _FREMDE_PERSON.search(feld["name"]):
        return ""
    rein = _rein(text)
    label = _SCHLUESSEL.get(rein, "")
    if not label:
        eigener = re.sub(r"[\s-]", "_", rein)
        label = eigener if eigener in angaben else ""
    auto = next((_AUTOCOMPLETE[t] for t in feld["autocomplete"].split() if t in _AUTOCOMPLETE), "")
    if label and auto and label != auto and label != "name":
        return ""   # Widerspruch: lieber fragen
    if auto:
        return auto
    if label == "name" and any(_SCHLUESSEL.get(_rein(f["beschriftung"])) == "vorname" for f in felder if f is not feld):
        return "nachname"
    if label:
        return label
    technisch = _TECHNISCH.get(_technischer_name(feld["name"] or feld["kennung"]), "")
    # Ein technischer Name «name» sagt zu wenig, wenn die Beschriftung etwas anderes meint.
    if technisch and technisch != "name":
        return technisch
    for typ, schluessel in (("email", "email"), ("tel", "telefon")):
        if feld["typ"] == typ and sum(f["typ"] == typ for f in felder) == 1:
            return schluessel
    return ""


def merkschluessel(feld, felder):
    """Unter diesem Schlüssel findet `schluessel_fuer` eine gemerkte Antwort wieder, "" wenn das nicht geht."""
    if feld["art"] in ("haken", "datei") or ist_einwilligung(feld["beschriftung"]):
        return ""
    eigener = re.sub(r"[\s-]", "_", _rein(feld["beschriftung"]))
    return schluessel_fuer(feld, felder, {eigener: ""} if eigener else {})


def angabe(schluessel, angaben):
    """Wert zu einem Schlüssel, zusammengesetzt nur aus vorhandenen Angaben."""
    teile = {"name": ("vorname", "nachname"), "plz_ort": ("plz", "ort")}.get(schluessel)
    if teile and not angaben.get(schluessel):
        werte = [angaben.get(t, "").strip() for t in teile]
        return " ".join(werte) if all(werte) else ""
    return angaben.get(schluessel, "").strip()


def ist_einwilligung(text):
    return bool(_EINWILLIGUNG.search(text))


def ist_freiwillig(text):
    return bool(_FREIWILLIG.search(text))


def option_fuer(wert, optionen):
    """Stelle der Option mit genau diesem Text, None wenn keine oder mehrere passen."""
    treffer = [o["stelle"] for o in optionen if not o["leer"] and normal(o["text"]) == normal(wert)]
    return treffer[0] if len(treffer) == 1 else None


def _datei_text(feld):
    """(Text, passende Arten) eines Datei-Felds: die Beschriftung, und nur wenn sie nichts sagt, der technische Name."""
    for text in (_NICHT_VERLANGT.sub(" ", feld["beschriftung"]), re.sub(r"[_\[\]-]", " ", feld["name"])):
        arten = [a for a, muster in _DATEI.items() if muster.search(text)]
        if arten:
            break
    return text, arten


def datei_art(feld, anzahl_dateifelder):
    """Art der Datei für ein Datei-Feld, "" wenn unklar."""
    _, arten = _datei_text(feld)
    if "gesamt" in arten or len(arten) > 1:
        return "gesamt"
    if arten:
        return arten[0]
    return "gesamt" if anzahl_dateifelder == 1 else ""


def verlangt_nachweis(feld):
    """Pflichtfeld, das Zeugnisse oder Diplome nennt, allein oder mit anderen Unterlagen zusammen."""
    return feld["pflicht"] and bool(re.search(_NACHWEIS, _OPTIONAL.sub(" ", _datei_text(feld)[0]), re.I))


def datei_passt(datei, annahme):
    """Prüft das Attribut accept."""
    if not annahme:
        return True
    name, typ = datei["name"].casefold(), datei["typ"]
    for a in (t.strip() for t in annahme.split(",")):
        if a and (name.endswith(a) if a.startswith(".") else a in ("*/*", typ, typ.split("/")[0] + "/*")):
            return True
    return False


def datum_iso(wert):
    """Wert für ein Datumsfeld: JJJJ-MM-TT, "" wenn kein Datum."""
    if re.fullmatch(r"\d{4}-\d{2}-\d{2}", wert):
        return wert
    m = re.fullmatch(r"(\d{1,2})\.\s?(\d{1,2})\.\s?(\d{4})", wert)
    return f"{m[3]}-{int(m[2]):02}-{int(m[1]):02}" if m else ""


def knopf_art(text):
    """weiter, absenden oder "" (tut etwas anderes oder unklar)."""
    t = re.sub(r"[^\w\s,.&/-]", " ", normal(text))
    t = re.sub(r"\s+", " ", t).strip(" .-/")
    if _FREMDDIENST.search(t):
        return ""
    if _ABSENDEN.search(t):
        return "absenden"
    return "weiter" if _WEITER.fullmatch(t) else ""


def bestaetigt(vorher, nachher):
    """Klare Bestätigung: ein neuer Satz bestätigt, und kein neuer Satz meldet einen Fehler."""
    alt = {normal(z) for z in vorher.splitlines()}
    neu = " \n ".join(z for z in nachher.splitlines() if normal(z) and normal(z) not in alt)
    neu = re.sub(r"[ \t]+", " ", neu)
    return bool(_BESTAETIGT.search(neu)) and not _GESCHEITERT.search(neu)
