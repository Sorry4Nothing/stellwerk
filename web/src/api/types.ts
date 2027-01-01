// Typen passend zu openapi.yaml (von Hand gepflegt, bei Vertragsänderung nachziehen).

export type Status =
  | 'gefunden'
  | 'dossier_bereit'
  | 'beworben'
  | 'antwort'
  | 'gespraech'
  | 'zusage'
  | 'absage'
  | 'passt_nicht';

/** Quelle einer Stelle, wie sie die Liste und die Karte liefern. */
export interface Herkunft {
  name: string;
  art: 'portal' | 'firma' | 'mail' | 'adzuna';
}

export interface Fundort {
  id: number;
  job_id: number;
  quelle_id: number;
  url: string;
  erstmals_gesehen: string;
  zuletzt_gesehen: string;
}

export interface Job {
  id: number;
  titel: string;
  firma: string;
  ist_vermittler: boolean;
  ort: string;
  /** Prozent, 0 = unbekannt */
  pensum_min: number;
  pensum_max: number;
  /** Inserat-Text: fremder Inhalt, nur als Text anzeigen, nie als HTML. */
  text: string;
  /** Herkunft des Textes: 3 Firmenseite, 2 Portal oder Mail, 1 Zusammenfassung oder von aussen. */
  text_rang?: 1 | 2 | 3;
  /** Nur ohne Text: ob Stellwerk ihn noch sucht. */
  text_suche?: '' | 'laeuft' | 'nicht_gefunden';
  kontakt: string;
  bewerbungsweg: string;
  erstmals_gesehen: string;
  zuletzt_gesehen: string;
  abgelaufen: boolean;
  vorfilter: '' | 'ok' | 'vorbehalt' | 'aus';
  vorfilter_grund: string;
  /** null = noch nicht bewertet. Nie eine Zahl erfinden. */
  match: number | null;
  passt: string;
  fehlt: string;
  /** Modell, das den Match gesetzt hat; «extern» = über die API; leer = unbekannt. */
  bewertet_von?: string;
  bewertet_am?: string | null;
  status: Status;
  notizen: string;
  beworben_am: string | null;
  antwort_am: string | null;
  gespraech_am: string | null;
  gespraech_ort: string;
  fundorte?: Fundort[];
  /** Nur in der Liste. */
  quellen?: Herkunft[];
}

export interface Verlauf {
  id: number;
  job_id: number;
  von: string;
  nach: string;
  zeit: string;
  notiz: string;
}

export interface Dossier {
  id: number;
  job_id: number;
  version: number;
  json: string;
  erstellt: string;
  /** false: aus der eigenen Vorlage, es gibt nur PDF. Fehlt bei älteren Antworten. */
  word?: boolean;
}

export interface JobDetail extends Job {
  verlauf: Verlauf[];
  dossiers: Dossier[];
}

export interface Bewerbung extends Job {
  /** 10 Tage nach «beworben» ohne Antwort */
  nachfassen: boolean;
  tage_seit_bewerbung: number;
  /** Es gibt oder gab ein Gespräch, auch wenn die Stelle inzwischen auf «absage» steht */
  gespraech_gehabt: boolean;
  /** null = für diese Bewerbung gibt es noch nichts zu verschicken */
  versand?: VersandKurz | null;
}

// --- Versand per Mail ---

export type VersandStand =
  | 'entwurf'
  | 'frage_offen'
  | 'bereit'
  | 'geplant'
  | 'laeuft'
  | 'verschickt'
  | 'von_hand'
  | 'fehlgeschlagen'
  | 'unklar'
  | 'verpasst';

/** test: Mails gehen nur an die eigene Adresse. */
export type VersandModus = 'aus' | 'test' | 'ein';

export interface VersandKurz {
  stand: VersandStand;
  /** Fertiger Satz, leer = keiner */
  grund: string;
  /** Geplante Zeit (UTC) */
  zeitpunkt: string | null;
  verschickt_am: string | null;
  /** Letzter Testversand an die eigene Adresse */
  test_am: string | null;
  /** Leer, solange nicht geprüft (im Detail steht dann der Vorschlag) */
  empfaenger: string;
  /** Steht für genau den geprüften Stand; leer, solange nicht geprüft */
  pruefsumme: string;
}

export interface Bewerbungsweg {
  art: '' | 'mail' | 'formular' | 'keiner';
  adresse: string;
  /** https-Adresse oder «Inserat». Fremder Inhalt: nur http(s) verlinken. */
  fundstelle: string;
  aus_inserat: boolean;
}

export interface VersandDetail extends VersandKurz {
  /** Nur gesetzt, wenn die Firma ein Online-Formular hat (weg.art 'formular'). */
  formular: Formular | null;
  modus: VersandModus;
  /** Zugangsdaten für den Mail-Server sind da */
  eingerichtet: boolean;
  weg: Bewerbungsweg;
  weg_bestaetigt: boolean;
  /** Vorschlag, nach dem Prüfen das Gespeicherte (auch der Empfänger) */
  betreff: string;
  text: string;
  /** 0 = noch keine PDF erzeugt */
  dossier_version: number;
  /** Die eingefrorene PDF, erst nach dem Prüfen */
  datei: { name: string; groesse: number; gross: boolean; beilagen: string[] } | null;
  /** Inserat. Fremder Inhalt: nur http(s) verlinken. */
  link: string;
}

/** Stand des Online-Formulars; '' = noch nie geprüft. */
export type FormularZustand = '' | 'laeuft' | 'fragen' | 'bereit' | 'von_hand' | 'fehler';

/** Ein Feld aus dem Formular der Firma. `beschriftung`, `optionen` und `link` sind fremder Inhalt: nur als Text zeigen. */
export interface FormularFeld {
  id: string;
  schritt: number;
  beschriftung: string;
  art: string;
  pflicht: boolean;
  /** Auswahl und Radio: Texte zur Wahl. Datei: vorhandene Arten (gesamt, anschreiben, lebenslauf, beilage). */
  optionen: string[];
  /** Häkchen: 'ja' oder 'nein'. */
  wert: string;
  /** offen = nicht ausgefüllt oder nur von der Seite vorbelegt; zuordnung = das lokale Modell hat eine Angabe zugeordnet. */
  quelle: 'antwort' | 'regel' | 'zuordnung' | 'datei' | 'offen';
  einwilligung: boolean;
  link: string;
  /** Die Antwort lässt sich für spätere Formulare merken. */
  merkbar: boolean;
  /** Die Antwort ist für spätere Formulare gemerkt. */
  gemerkt: boolean;
}

export interface Formular {
  /** Der Browser-Dienst ist eingerichtet und der Versand nicht ausgeschaltet. */
  pruefbar: boolean;
  zustand: FormularZustand;
  grund: string;
  geprueft_am: string | null;
  felder: FormularFeld[];
  /** Namen der Bilder: das ausgefüllte Formular, eines je Schritt. */
  bilder: string[];
  /** Namen der Bilder nach dem Absenden (Bestätigungsseite). */
  belege: string[];
  /** Für formularGeprueft: genau dieses Ergebnis hat der Nutzer gesehen. */
  pruefsumme: string;
}

export interface FormularEingabe {
  /** Nur was der Nutzer selbst angegeben oder geändert hat, nach Feld-id. Früheres bleibt auf dem Server erhalten. */
  antworten: Record<string, string>;
  einwilligungen: Record<string, boolean>;
  /** Feld-ids, deren Antwort für spätere Formulare gemerkt bleibt. Eine Antwort ohne Merken löscht die gemerkte. */
  merken: string[];
  /** Pflicht, wenn die Adresse nicht aus dem Inserat stammt und noch nicht bestätigt ist. */
  adresse_bestaetigt: boolean;
}

export type VersandInhalt = Pick<VersandDetail, 'empfaenger' | 'betreff' | 'text'>;

/** Schweizer Zeit; beide null = sofort */
export interface VersandZeit {
  /** JJJJ-MM-TT */
  datum: string | null;
  /** HH:MM */
  zeit: string | null;
}

export interface FreigabeErgebnis {
  job_id: number;
  ok: boolean;
  fehler: string;
}

/** GET /versand */
export interface VersandUebersicht {
  modus: VersandModus;
  eingerichtet: boolean;
  /** JJJJ-MM */
  monat: string;
  verschickt: number;
  /** 0 = keines gesetzt */
  ziel: number;
  /** Nachweis der Arbeitsbemühungen, null = ausgeschaltet */
  nachweis: NachweisStand | null;
  /** Nur bis zur Frist und solange dort etwas offen ist */
  vormonat: NachweisStand | null;
}

export interface NachweisStand {
  /** JJJJ-MM */
  monat: string;
  verschickt: number;
  uebertragen: number;
  /** JJJJ-MM-TT, der 5. des Folgemonats */
  frist: string;
}

export type NachweisZustand = 'offen' | 'uebertragen' | 'fehlgeschlagen';
export type Bewerbungsform = 'elektronisch' | 'brieflich' | 'persoenlich' | 'telefonisch';

/** Eine wirklich verschickte Bewerbung mit den Feldern des Job-Rooms. */
export interface NachweisEintrag {
  job_id: number;
  /** JJJJ-MM-TT */
  datum: string;
  von_hand: boolean;
  form: Bewerbungsform;
  firma: string;
  strasse: string;
  plz_ort: string;
  kontaktperson: string;
  email: string;
  link: string;
  telefon: string;
  titel: string;
  /** null = noch nicht gesagt */
  zuweisung_rav: boolean | null;
  pensum: '' | 'vollzeit' | 'teilzeit';
  ergebnis: 'offen' | 'gespraech' | 'anstellung' | 'absage';
  absagegrund: string;
  /** Namen der Felder, die nur der Nutzer kennt */
  fehlt: string[];
  zustand: NachweisZustand;
  grund: string;
  uebertragen_am: string | null;
}

/** GET /nachweis */
export interface NachweisMonat extends NachweisStand {
  aktiv: boolean;
  ziel: number;
  eintraege: NachweisEintrag[];
  /** Auf «beworben», aber ohne belegtes Datum und ohne Weg: zählt nicht. */
  ungezaehlte: { job_id: number; titel: string; firma: string; datum: string }[];
}

/** Nur was sich ändert: null oder weggelassen = unverändert, leerer Text = bewusst leer. */
export interface NachweisAngaben {
  strasse?: string | null;
  plz_ort?: string | null;
  kontaktperson?: string | null;
  email?: string | null;
  link?: string | null;
  telefon?: string | null;
  zuweisung_rav?: boolean | null;
  pensum?: 'vollzeit' | 'teilzeit' | null;
  absagegrund?: string | null;
}

export type QuellenArt = 'portal' | 'firma' | 'mail' | 'adzuna';

/** GET /bewertung: Stand der Bewertung mit dem lokalen Modell (ohne Adresse des Servers). */
export interface BewertungStand {
  eingerichtet: boolean;
  laeuft: boolean;
  offen: number;
  ohne_text: number;
  /** Stellen mit Match, die neu bewertet werden, weil sich Profil, Fähigkeiten, Prompt, Text oder das Ergebnis der Pensum-Prüfung geändert haben */
  neu_bewerten: number;
  letzter_lauf: {
    start: string;
    ende: string | null;
    modell: string;
    geprueft: number;
    bewertet: number;
    fehler: string;
  } | null;
}

/** GET /jobs/vorfilter: Stellen im Status «gefunden» nach dem Urteil des Vorfilters. */
export type VorfilterArt = 'abgelaufen' | 'titel' | 'pensum' | 'ort' | 'stichwort' | 'titel_profil' | 'keine_stelle' | 'andere';

export type VorfilterVorbehaltArt = 'it_ohne_stichwort' | 'pensum';

export interface VorfilterStand {
  ok: number;
  /** Stellen mit Vorbehalt: bleiben in der Liste, der Grund steht dabei. */
  vorbehalt: number;
  aus: number;
  /** Vorbehalte nach Art des Grundes, häufigste zuerst */
  vorbehalt_gruende: { art: VorfilterVorbehaltArt; anzahl: number }[];
  /** Aussortierte nach Art des Grundes, häufigste zuerst */
  gruende: { art: VorfilterArt; anzahl: number }[];
}

/** Wie weit die Suche bei den Firmen im Umkreis ist, und der Stand der Quellen mit Schlüssel. */
export interface FirmenFortschritt {
  firmen: {
    gesamt: number;
    geprueft: number;
    offen: number;
    mit_stellen: number;
    keine: number;
    nicht_gelesen: number;
    stellen: number;
    passend: number;
  };
  quellen: {
    art: 'adzuna';
    name: string;
    eingerichtet: boolean;
    letzter_lauf: string | null;
    letzte_anzahl: number;
  }[];
}

export interface Quelle {
  id: number;
  name: string;
  art: QuellenArt;
  adresse: string;
  aktiv: boolean;
  zustand: 'ok' | 'angehalten' | 'fehler';
  zustand_grund: string;
  letzter_lauf: string | null;
  letzte_anzahl: number;
  /** Nur in der Liste: «woechentlich» bei Firmen ohne passende Stellen, sonst «normal». */
  takt?: 'normal' | 'woechentlich';
  /** Bei «woechentlich»: ab wann die Quelle wieder gelesen wird. */
  naechster_lauf?: string;
}

export interface Lauf {
  id: number;
  quelle_id: number;
  start: string;
  ende: string | null;
  gefunden: number;
  neu: number;
  fehler: string;
}

/** Filter, die für die Liste und für die Zahlen gelten. */
export interface JobsGrundfilter {
  /** Kommagetrennte Status, leer = alle */
  status?: string;
  suche?: string;
  /** genauer Name */
  firma?: string;
  vermittler?: 'ja' | 'nein';
  /** Mindestwert in Prozent */
  pensum?: number;
  vorbehalt?: 'nur' | 'ohne';
  /** ohne Aussortierte */
  ohne_aus?: '1';
  /** ohne Abgelaufene */
  offen?: '1';
}

export interface JobsFilter extends JobsGrundfilter {
  min_match?: number;
  bewertet?: 'ja' | 'nein';
  sortierung?: 'neu' | 'match' | 'titel';
  /** höchstens 500 */
  limit?: number;
  offset?: number;
}

export interface JobsZahlenFilter extends JobsGrundfilter {
  /** `stand` einer früheren Antwort: `neu` zählt, was seither dazugekommen ist. */
  seit?: string;
  /** Gelten nur für `neu`. */
  bewertet?: 'ja' | 'nein';
  min_match?: number;
}

/** GET /jobs/zahlen */
export interface JobsZahlen {
  /** Im Filter: mit Match, wartet auf Bewertung, ohne Inserat-Text (und darum ohne Match). */
  bewertet: number;
  wartet: number;
  ohne_text: number;
  /** Alle Stellen, ohne Filter */
  gespeichert: number;
  initiativ: number;
  /** Alle Firmen aller Stellen, sortiert */
  firmen: string[];
  stand: string;
  /** 0 ohne `seit` */
  neu: number;
}

/** GET /initiativ: IT-Firma, deren Karriereseite zu Initiativbewerbungen einlädt. */
export interface Initiativ {
  id: number;
  firma: string;
  ort: string;
  /** Fremder Inhalt: nur http(s) verlinken. */
  url: string;
  kontakt: string;
  zuletzt_gesehen: string;
}

export interface StelleEingabe {
  titel: string;
  firma?: string;
  ist_vermittler?: boolean;
  ort?: string;
  pensum_min?: number;
  pensum_max?: number;
  text?: string;
  kontakt?: string;
  bewerbungsweg?: string;
  url?: string;
}

export interface JobPatch {
  status?: Status;
  /** Kommt in den Verlauf */
  status_notiz?: string;
  notizen?: string;
  kontakt?: string;
  bewerbungsweg?: string;
  /** ISO-Zeit, nicht in der Zukunft */
  beworben_am?: string;
  antwort_am?: string;
  gespraech_am?: string;
  gespraech_ort?: string;
  abgelaufen?: boolean;
}

export interface MatchEingabe {
  match: number;
  passt?: string;
  fehlt?: string;
}

export interface QuelleEingabe {
  name: string;
  art: QuellenArt;
  adresse?: string;
}

export interface Textdatei {
  text: string;
}

/** monat: seit dem Ersten des laufenden Monats. */
export type StatistikZeitraum = 'monat' | '30' | '90' | 'alle';

/** Anteil: anzahl von von. prozent ist null, solange von 0 ist. */
export interface Quote {
  anzahl: number;
  von: number;
  prozent: number | null;
}

export interface StatistikGruppe extends Quote {
  name: string;
}

export interface StatistikZaehler {
  /** Montag der Woche oder Monatserster, `2027-03-22` */
  start: string;
  anzahl: number;
}

export interface StatistikStand {
  schluessel: 'wartet' | 'antwort' | 'gespraech' | 'zusage' | 'absage' | 'beendet';
  name: string;
  anzahl: number;
}

export interface Statistik {
  zeitraum: StatistikZeitraum;
  gefunden: number;
  dossiers: number;
  beworben: number;
  /** Darunter sagen die Quoten noch wenig. */
  min_bewerbungen: number;
  wenig_daten: boolean;
  antwort: Quote;
  gespraech: Quote;
  zusage: Quote;
  stand: StatistikStand[];
  antwortdauer: { anzahl: number; median_tage: number | null; min_tage: number | null; max_tage: number | null };
  nach_match: StatistikGruppe[];
  nach_quelle: StatistikGruppe[];
  pro_woche: StatistikZaehler[];
  pro_monat: StatistikZaehler[];
  /** Laufender Monat gegen das feste Ziel */
  monat: { monat: string; anzahl: number; ziel: number };
  gespraeche: { job_id: number; firma: string; datum: string | null }[];
}

// --- Profil ---

export type Stufe = 'alltag' | 'gut' | 'grundlagen';

export interface Kenntnis {
  name: string;
  stufe: Stufe;
}

export interface Station {
  zeitraum: string;
  aufgabe: string;
  /** Betrieb, Ort, kurze Beschreibung */
  betrieb: string;
}

export interface Angaben {
  email: string;
  telefon: string;
  wohnort: string;
  sprachen: string;
  ausweis: string;
  verfuegbar_ab: string;
  pensum: string;
}

export interface Profil {
  name: string;
  /** Berufsbezeichnung */
  titel: string;
  kenntnisse: Kenntnis[];
  erfahrung: Station[];
  angaben: Angaben;
}

/** Eine mögliche Übernahme aus einem neuen Lebenslauf (nur Hinzufügen und Ändern). */
export interface Unterschied {
  id: string;
  art: 'kenntnis' | 'stufe' | 'erfahrung' | 'angabe';
  text: string;
}

export interface Lebenslauf {
  typ: 'pdf' | 'docx' | 'md' | 'txt';
  /** Bytes */
  groesse: number;
  hochgeladen: string;
}

export interface ProfilStand {
  profil: Profil;
  /** 0 = noch nichts gespeichert */
  version: number;
  aktualisiert: string | null;
  lebenslauf: Lebenslauf | null;
  /** 0 = keine offene Entscheidung */
  upload_id: number;
  unterschiede: Unterschied[];
}

export interface Punkt {
  lat: number;
  lon: number;
  name: string;
}

export interface Einstellungen {
  /** Heimadresse. Persönlich: nur anzeigen, nie loggen oder weitergeben. */
  adresse: string;
  zuhause: Punkt | null;
  umkreis_km: number;
  /** «React» sucht, «-Senior» schliesst aus. */
  stichwoerter: string[];
  /** 0 (egal), 60, 80 oder 100 */
  pensum_min: number;
  /** JJJJ-MM-TT oder leer */
  start_datum: string;
  suche: { aktiv: boolean; zeiten: string[] };
  /** Beilagen für IT-Stellen, solange bei der Bewerbung nichts gewählt ist. */
  beilagen_standard: string[];
  /** Bewerbungen pro Monat, 0 = kein Ziel */
  monatsziel: number;
  /** Dossiers selbst erzeugen ab diesem Match (1 bis 100). 0 = aus. */
  dossiers_ab_match: number;
  /** Wendungen und Wörter, die im Anschreiben nicht vorkommen dürfen. */
  floskeln: string[];
  sperrwoerter: string[];
  /** Nachweis der Arbeitsbemühungen, Vorgabe aus */
  nachweis: boolean;
  claude: { port_aktiv: boolean; zuletzt: string | null };
}

export interface EinstellungenPatch {
  adresse?: string;
  umkreis_km?: number;
  stichwoerter?: string[];
  pensum_min?: number;
  start_datum?: string;
  suche?: { aktiv?: boolean; zeiten?: string[] };
  beilagen_standard?: string[];
  /** 0 bis 100 */
  monatsziel?: number;
  dossiers_ab_match?: number;
  floskeln?: string[];
  sperrwoerter?: string[];
  nachweis?: boolean;
}

export interface Beilage {
  name: string;
  typ: 'pdf' | 'jpg' | 'png';
  /** Bytes */
  groesse: number;
}

/** Eingebundener Ordner für Kopien und Beilagen (STELLWERK_ABLAGE). */
export interface Ablage {
  eingerichtet: boolean;
  erreichbar: boolean;
  /** Letzter Abgleich, null = noch keiner */
  geprueft: string | null;
  /** Dossiers, deren Kopie noch aussteht */
  offen: number;
  /** Kurzer Satz, leer = alles gut */
  fehler: string;
  beilagen: Beilage[];
}

export interface BeilagenWahl {
  namen: string[];
  herkunft: 'eigene' | 'standard' | 'keine';
}

export interface BewerbungPdf {
  version: number;
  groesse: number;
  /** Ab 10 MB */
  gross: boolean;
  sha256: string;
  beilagen: string[];
}

export interface KarteTreffer {
  id: number;
  titel: string;
  firma: string;
  ort: string;
  /** null = noch nicht bewertet */
  match: number | null;
  passt: string;
  fehlt: string;
  status: Status;
  erstmals_gesehen: string;
  /** null = Ort unbekannt oder noch nicht gefunden */
  lat: number | null;
  lon: number | null;
  distanz_km: number | null;
  /** false: nur wegen der Stichwörter ausgeblendet */
  stichwort: boolean;
  /** Urteil des Vorfilters; fehlt, solange der Server es nicht mitschickt. */
  vorfilter?: '' | 'ok' | 'vorbehalt' | 'aus';
  vorfilter_grund?: string;
  ist_vermittler?: boolean;
  /** Leer: der Inserat-Text ist da. */
  text_suche?: '' | 'laeuft' | 'nicht_gefunden';
  quellen?: Herkunft[];
}

export interface Karte {
  zuhause: Punkt | null;
  umkreis_km: number;
  /** Orte, die der Server noch nachschlägt: nach ein paar Sekunden nochmals laden. */
  ortungen_offen: number;
  treffer: KarteTreffer[];
}

// --- Meine Angaben (nur Dashboard) ---

export interface AngabenEintrag {
  zeit: string;
  firma: string;
  titel: string;
  text: string;
  technik: string;
}
/** Abschnitt am Rand des Lebenslaufs. Jede Zeile: Bezeichnung und Text. */
export interface AngabenGruppe {
  titel: string;
  zeilen: [string, string][];
}
/** Inhalt von lebenslauf.json */
export interface AngabenLebenslauf {
  person: {
    name: string;
    beruf: string;
    schwerpunkt: string;
    strasse: string;
    ort: string;
    telefon: string;
    mail: string;
    web: string;
    geboren: string;
  };
  lebenslauf: {
    rand_1: AngabenGruppe[];
    projekte: AngabenEintrag[];
    beruf: AngabenEintrag[];
    abschluss: string;
    ausbildung: AngabenEintrag[];
    rand_2: AngabenGruppe[];
    homelab_text: string;
    homelab: AngabenEintrag[];
    weitere_projekte: AngabenEintrag[];
    freizeit: AngabenEintrag[];
  };
}
export interface BriefAuftrag {
  von: string;
  auftrag: string;
  muster: string[];
}
export interface BriefBeispiel {
  id: string;
  wann: string;
  text: string;
}
/** Inhalt von brief.json: das feste Gerüst des Anschreibens */
export interface AngabenBrief {
  regeln: { woerter_max: number; einstieg_woerter_max: number; firmensatz_woerter_max: number };
  aufbau: string[];
  einstieg: BriefAuftrag;
  beispiele: BriefBeispiel[];
  /** text enthält die Lücken {technik} und {firmensatz} */
  werdegang: { text: string; technik_erlaubt: string[]; firmensatz: BriefAuftrag };
  schluss: { du: string; sie: string };
  gruss: string;
}
export interface AngabenStand {
  /** 0 = noch nichts hochgeladen */
  version: number;
  aktualisiert: string | null;
  lebenslauf: AngabenLebenslauf | null;
  brief: AngabenBrief | null;
  foto: boolean;
  /** Alle drei Dateien da: Stellwerk nimmt die eigene Vorlage statt Word. */
  vollstaendig: boolean;
  /** Nur nach dem Speichern oder Hochladen gesetzt, sonst null. */
  seiten: SeitenPruefung | null;
}
export interface SeitenPruefung {
  /** false: nicht geprüft, der Grund steht in `grund` (z. B. Browser-Dienst nicht erreichbar) */
  geprueft: boolean;
  grund: string;
  /** Fertige Sätze, z. B. «Lebenslauf, Seite 1: Der Hauptteil ist zu lang». Leer = alles passt. */
  zu_lang: string[];
}

// --- Anschreiben ---

export type AnschreibenZustand = 'laeuft' | 'entwurf' | 'fehler' | 'freigegeben' | 'verworfen';
export type Anredeform = 'du' | 'sie';
export interface BriefTeil {
  text: string;
  /** Wörtliche Textstelle aus dem Inserat. Fremder Text. */
  beleg: string;
  /** '' = der Teil fehlt */
  von: '' | 'modell' | 'mcp' | 'hand';
  /** Warum der Teil fehlt */
  hinweis: string;
}
export interface AnschreibenKurz {
  job_id: number;
  firma: string;
  titel: string;
  ort: string;
  match: number | null;
  /** '' = für diese Stelle gibt es noch kein Anschreiben */
  zustand: '' | AnschreibenZustand;
  grund: string;
  /** Kurze Sätze, die eine Freigabe verhindern, z. B. «Einstieg fehlt», «Startdatum ist vorbei». */
  sperren: string[];
  veraltet: boolean;
  automatisch: boolean;
  /** 0 = noch kein PDF */
  dossier_version: number;
  geaendert: string | null;
}
export interface AnschreibenUebersicht {
  /** Angaben vollständig und Browser-Dienst eingerichtet */
  bereit: boolean;
  /** Was fehlt, als Satz. Leer, wenn bereit. */
  fehlt: string;
  /** Lokales Modell eingerichtet. Ohne schreibt nur der Nutzer selbst (oder der MCP-Weg). */
  modell: boolean;
  heute: number;
  hoechstens: number;
  stellen: AnschreibenKurz[];
}
export interface AnschreibenDetail extends AnschreibenKurz {
  bereit: boolean;
  fehlt: string;
  modell: boolean;
  /** Originaltext vorhanden. false: «Inserat-Text fehlt», Feld zum Einfügen zeigen. */
  inserat_ok: boolean;
  inserat: string;
  form: Anredeform;
  empfaenger: string[];
  betreff: string;
  anrede: string;
  beispiel: string;
  beispiele: BriefBeispiel[];
  technik: string;
  technik_erlaubt: string[];
  einstieg: BriefTeil;
  firmensatz: BriefTeil;
  regeln: { woerter_max: number; einstieg_woerter_max: number; firmensatz_woerter_max: number };
  /** Der fertige Text, Absatz für Absatz (Vorlesen, Kopieren). */
  absaetze: string[];
  /** Zur Freigabe zurückschicken. Leer, solange es nichts freizugeben gibt. */
  pruefsumme: string;
  /** Was das Inserat an Beilagen verlangt. Nur ein Vorschlag: gewählt wird mit PUT /jobs/{id}/beilagen. */
  beilagen: {
    verlangt: boolean;
    /** Wörtliche Textstelle aus dem Inserat. Fremder Text. Leer = nichts verlangt. */
    stelle: string;
    /** Passende Dateien aus der Ablage, die noch nicht gewählt sind. */
    vorschlag: string[];
  };
  freigegeben_am: string | null;
}
/** Nur geänderte Felder mitschicken. */
export interface AnschreibenAenderung {
  form?: Anredeform;
  empfaenger?: string[];
  betreff?: string;
  anrede?: string;
  beispiel?: string;
  technik?: string;
  einstieg?: string;
  firmensatz?: string;
}
