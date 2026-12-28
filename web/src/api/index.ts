// Eine Funktion je operationId aus openapi.yaml.
import { anfrage, anfrageDatei, anfrageSeite, liste } from './client';
import type {
  Ablage,
  AngabenBrief,
  AngabenLebenslauf,
  AngabenStand,
  AnschreibenAenderung,
  AnschreibenDetail,
  AnschreibenUebersicht,
  BeilagenWahl,
  Bewerbung,
  BewerbungPdf,
  BewertungStand,
  VorfilterStand,
  Dossier,
  Einstellungen,
  EinstellungenPatch,
  Initiativ,
  Job,
  JobDetail,
  JobPatch,
  JobsFilter,
  JobsZahlen,
  JobsZahlenFilter,
  Karte,
  Lauf,
  MatchEingabe,
  Profil,
  ProfilStand,
  FirmenFortschritt,
  FreigabeErgebnis,
  Quelle,
  QuelleEingabe,
  StelleEingabe,
  Textdatei,
  FormularEingabe,
  VersandDetail,
  VersandInhalt,
  VersandUebersicht,
  VersandZeit,
  Bewerbungsform,
  NachweisAngaben,
  NachweisMonat,
  NachweisZustand,
} from './types';
import type { Statistik, StatistikZeitraum } from './types';

export * from './types';
export { ApiFehler, KEINE_ANTWORT, serverStatus } from './client';
export { useApi } from './useApi';
export { useTakt } from './useTakt';
export { useNeueStellen } from './useNeueStellen';

type Signal = { signal?: AbortSignal };

/** Eine Seite der Stellen; `gesamt` zählt alle Treffer des Filters, nicht nur diese Seite. */
export const jobsListe = async (f: JobsFilter = {}, o: Signal = {}) => {
  const { daten, gesamt } = await anfrageSeite<Job[] | null>('/jobs', { query: f, ...o });
  const jobs = liste(daten);
  return { jobs, gesamt: gesamt ?? (f.offset ?? 0) + jobs.length };
};
export const jobsZahlen = async (f: JobsZahlenFilter = {}, o: Signal = {}) => {
  const z = await anfrage<JobsZahlen>('/jobs/zahlen', { query: f, ...o });
  return { ...z, firmen: liste(z.firmen) };
};
export const initiativListe = async (o: Signal = {}) => liste(await anfrage<Initiativ[] | null>('/initiativ', o));
export const jobAnlegen = (body: StelleEingabe) => anfrage<Job>('/jobs', { methode: 'POST', body });
export const jobLesen = (id: number, o: Signal = {}) => anfrage<JobDetail>(`/jobs/${id}`, o);
export const jobAendern = (id: number, body: JobPatch) =>
  anfrage<JobDetail>(`/jobs/${id}`, { methode: 'PATCH', body });
export const matchSetzen = (id: number, body: MatchEingabe) =>
  anfrage<JobDetail>(`/jobs/${id}/match`, { methode: 'PUT', body });
export const dossierText = (id: number, json: string) =>
  anfrage<Dossier>(`/jobs/${id}/dossier-text`, { methode: 'PUT', body: { json } });
export const dossierErzeugen = (id: number, version?: number) =>
  anfrage<Dossier>(`/jobs/${id}/dossier`, { methode: 'POST', body: version ? { version } : {} });
export const dossierDatei = (id: number, version: number, format: 'docx' | 'pdf', o: Signal = {}) =>
  anfrageDatei(`/jobs/${id}/dossier/${version}/${format}`, o.signal);
export const ablageLesen = async (o: Signal = {}) => {
  const a = await anfrage<Ablage>('/ablage', o);
  return { ...a, beilagen: liste(a.beilagen) };
};
export const beilagenLesen = (id: number, o: Signal = {}) => anfrage<BeilagenWahl>(`/jobs/${id}/beilagen`, o);
/** `null` = zurück zum Standard aus den Einstellungen. */
export const beilagenSetzen = (id: number, namen: string[] | null) =>
  anfrage<BeilagenWahl>(`/jobs/${id}/beilagen`, { methode: 'PUT', body: { namen } });
export const bewerbungBauen = (id: number, version: number) =>
  anfrage<BewerbungPdf>(`/jobs/${id}/bewerbung`, { methode: 'POST', body: { version } });
/** Link zum Herunterladen der zusammengefügten Bewerbung (GET, gleiche Herkunft). */
export const bewerbungUrl = (id: number, version: number) => `/api/v1/jobs/${id}/dossier/${version}/bewerbung-pdf`;
export const bewerbungen = async (o: Signal = {}) =>
  liste(await anfrage<Bewerbung[] | null>('/applications', o));
export const versandUebersicht = (o: Signal = {}) => anfrage<VersandUebersicht>('/versand', o);
/** Ohne Monat der laufende. */
export const nachweisLesen = (monat?: string, o: Signal = {}) => anfrage<NachweisMonat>('/nachweis', { query: { monat }, ...o });
/** Leeres Datum und leere Form nehmen die Angabe zurück. */
export const nachweisVonHand = (id: number, datum: string, form: Bewerbungsform | '') =>
  anfrage<{ ok: boolean }>(`/jobs/${id}/nachweis/von-hand`, { methode: 'PUT', body: { datum, form } });
export const nachweisErgaenzen = (id: number, body: NachweisAngaben) => anfrage<{ ok: boolean }>(`/jobs/${id}/nachweis/angaben`, { methode: 'PUT', body });
export const nachweisZustand = (id: number, zustand: NachweisZustand, grund = '') =>
  anfrage<{ ok: boolean }>(`/jobs/${id}/nachweis/zustand`, { methode: 'PUT', body: { zustand, grund } });
export const versandLesen = (id: number, o: Signal = {}) => anfrage<VersandDetail>(`/jobs/${id}/versand`, o);
/** «Geprüft»: bestätigt den Empfänger und friert die PDF ein. Kann ein paar Sekunden dauern. */
export const versandPruefen = (id: number, body: VersandInhalt) =>
  anfrage<VersandDetail>(`/jobs/${id}/versand`, { methode: 'PUT', body });
/** Link zur eingefrorenen PDF, die genau so verschickt wird. */
export const versandDateiUrl = (id: number) => `/api/v1/jobs/${id}/versand/datei`;
export const versandFreigeben = async (eintraege: { job_id: number; pruefsumme: string }[], zeit: VersandZeit) =>
  liste((await anfrage<{ ergebnisse: FreigabeErgebnis[] | null }>('/versand/freigabe', { methode: 'POST', body: { eintraege, ...zeit } })).ergebnisse);
export const versandAbbrechen = (id: number) =>
  anfrage<VersandDetail>(`/jobs/${id}/versand/abbrechen`, { methode: 'POST', body: {} });
export const versandKlaeren = (id: number, verschickt: boolean) =>
  anfrage<VersandDetail>(`/jobs/${id}/versand/klaeren`, { methode: 'POST', body: { verschickt } });

/** Startet das Ausfüllen im Hintergrund. Der Stand kommt danach über versandLesen (formular.zustand). */
export const formularPruefen = (id: number, body: FormularEingabe) => anfrage<VersandDetail>(`/jobs/${id}/formular/pruefen`, { methode: 'POST', body });
/** Bestätigt genau das gezeigte Ergebnis. Danach steht der Versand auf «bereit». */
export const formularGeprueft = (id: number, pruefsumme: string) =>
  anfrage<VersandDetail>(`/jobs/${id}/formular/geprueft`, { methode: 'POST', body: { pruefsumme } });
export const formularBildUrl = (id: number, name: string) => `/api/v1/jobs/${id}/formular/bilder/${encodeURIComponent(name)}`;
export const quellenListe = async (o: Signal = {}) => liste(await anfrage<Quelle[] | null>('/sources', o));
export const quelleAnlegen = (body: QuelleEingabe) => anfrage<Quelle>('/sources', { methode: 'POST', body });
export const quelleAendern = (id: number, aktiv: boolean) =>
  anfrage<Quelle>(`/sources/${id}`, { methode: 'PATCH', body: { aktiv } });
export const quelleFortsetzen = (id: number) => anfrage<Quelle>(`/sources/${id}/resume`, { methode: 'POST' });
export const quelleLaeufe = async (id: number, limit?: number, o: Signal = {}) =>
  liste(await anfrage<Lauf[] | null>(`/sources/${id}/runs`, { query: { limit }, ...o }));
export const firmenFortschritt = (o: Signal = {}) => anfrage<FirmenFortschritt>('/firmen/fortschritt', o);
export const bewertungStand = (o: Signal = {}) => anfrage<BewertungStand>('/bewertung', o);
export const vorfilterStand = (o: Signal = {}) => anfrage<VorfilterStand>('/jobs/vorfilter', o);
export const laufStarten = (quelleId?: number) =>
  anfrage<{ status: string }>('/runs', { methode: 'POST', body: quelleId ? { quelle_id: quelleId } : {} });
/** Läuft gerade eine Suche? */
export const laufStatus = (o: Signal = {}) => anfrage<{ laeuft: boolean }>('/runs', o);
export const profil = (o: Signal = {}) => anfrage<Textdatei>('/profile', o);
export const stammdaten = (o: Signal = {}) => anfrage<Textdatei>('/stammdaten', o);
export const statistik = (zeitraum: StatistikZeitraum, o: Signal = {}) =>
  anfrage<Statistik>('/stats', { query: { zeitraum }, ...o });
export const profilStand = (o: Signal = {}) => anfrage<ProfilStand>('/profile/structured', o);
export const profilSpeichern = (body: Profil, o: Signal = {}) =>
  anfrage<ProfilStand>('/profile/structured', { methode: 'PUT', body, ...o });
export const lebenslaufHochladen = (datei: File, o: Signal = {}) => {
  const form = new FormData();
  form.append('datei', datei);
  return anfrage<ProfilStand>('/profile/upload', { methode: 'POST', form, ...o });
};
export const lebenslaufUebernehmen = (uploadId: number, ids: string[]) =>
  anfrage<ProfilStand>('/profile/apply', { methode: 'POST', body: { upload_id: uploadId, ids } });
/** Link zum Herunterladen des neuesten Lebenslaufs (GET, gleiche Herkunft). */
export const LEBENSLAUF_URL = '/api/v1/profile/cv';
export const einstellungenLesen = (o: Signal = {}) => anfrage<Einstellungen>('/settings', o);
export const einstellungenAendern = (body: EinstellungenPatch) =>
  anfrage<Einstellungen>('/settings', { methode: 'PATCH', body });
export const karteLesen = async (o: Signal = {}) => {
  const k = await anfrage<Karte>('/map', o);
  return { ...k, treffer: liste(k.treffer) };
};

// Meine Angaben und Anschreiben (#136)
export const angabenLesen = (o: Signal = {}) => anfrage<AngabenStand>('/angaben', o);
/** Einzelne Dateien oder ein ZIP. Erlaubt sind nur lebenslauf.json, brief.json und foto.png. */
export const angabenHochladen = (dateien: File[]) => {
  const form = new FormData();
  for (const d of dateien) form.append('datei', d);
  return anfrage<AngabenStand>('/angaben/hochladen', { methode: 'POST', form });
};
/** `version` ist der Stand, auf dem die Änderung beruht. 409, wenn er nicht mehr der neueste ist. */
export const angabenLebenslaufSpeichern = (version: number, lebenslauf: AngabenLebenslauf) =>
  anfrage<AngabenStand>('/angaben/lebenslauf', { methode: 'PUT', body: { version, lebenslauf } });
export const angabenBriefSpeichern = (version: number, brief: AngabenBrief) =>
  anfrage<AngabenStand>('/angaben/brief', { methode: 'PUT', body: { version, brief } });
export const angabenFotoUrl = (version: number) => `/api/v1/angaben/foto?v=${version}`;

export const anschreibenListe = async (o: Signal = {}) => {
  const u = await anfrage<AnschreibenUebersicht>('/anschreiben', o);
  return { ...u, stellen: liste(u.stellen) };
};
export const anschreibenLesen = (id: number, o: Signal = {}) => anfrage<AnschreibenDetail>(`/jobs/${id}/anschreiben`, o);
/** Startet das Schreiben im Hintergrund (Minuten). `teil` leer = alles ausser Texten von Hand, sonst nur dieser Teil neu. */
export const anschreibenSchreiben = (id: number, teil: '' | 'einstieg' | 'firmensatz' = '') =>
  anfrage<AnschreibenDetail>(`/jobs/${id}/anschreiben/schreiben`, { methode: 'POST', body: { teil } });
/** Speichert Änderungen und baut das PDF neu (Sekunden). 422 mit Grund, wenn ein Text die Prüfung nicht besteht. */
export const anschreibenAendern = (id: number, body: AnschreibenAenderung) =>
  anfrage<AnschreibenDetail>(`/jobs/${id}/anschreiben`, { methode: 'PUT', body });
export const anschreibenFreigeben = (id: number, pruefsumme: string) =>
  anfrage<AnschreibenDetail>(`/jobs/${id}/anschreiben/freigeben`, { methode: 'POST', body: { pruefsumme } });
export const anschreibenVerwerfen = (id: number) =>
  anfrage<AnschreibenDetail>(`/jobs/${id}/anschreiben/verwerfen`, { methode: 'POST', body: {} });
/** Originaltext des Inserats, vom Nutzer eingefügt. */
export const inseratTextSetzen = (id: number, text: string) =>
  anfrage<AnschreibenDetail>(`/jobs/${id}/inserat-text`, { methode: 'PUT', body: { text } });
/** PDF zum Anzeigen im Rahmen (inline). */
export const dossierAnsichtUrl = (id: number, version: number) => `/api/v1/jobs/${id}/dossier/${version}/pdf?ansicht=1`;
