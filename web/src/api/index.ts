// Eine Funktion je operationId aus openapi.yaml.
import { anfrage, anfrageDatei, liste } from './client';
import type {
  Bewerbung,
  BewertungStand,
  VorfilterStand,
  Dossier,
  Einstellungen,
  EinstellungenPatch,
  Job,
  JobDetail,
  JobPatch,
  JobsFilter,
  Karte,
  Lauf,
  MatchEingabe,
  Profil,
  ProfilStand,
  FirmenFortschritt,
  Quelle,
  QuelleEingabe,
  StelleEingabe,
  Textdatei,
} from './types';
import type { Statistik, StatistikZeitraum } from './types';

export * from './types';
export { ApiFehler, KEINE_ANTWORT, serverStatus } from './client';
export { useApi } from './useApi';
export { useNeueStellen } from './useNeueStellen';

type Signal = { signal?: AbortSignal };

export const jobsListe = async (f: JobsFilter = {}, o: Signal = {}) =>
  liste(await anfrage<Job[] | null>('/jobs', { query: f, ...o }));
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
export const bewerbungen = async (o: Signal = {}) =>
  liste(await anfrage<Bewerbung[] | null>('/applications', o));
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
