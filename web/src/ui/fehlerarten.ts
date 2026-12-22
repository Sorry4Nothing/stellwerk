import { ApiFehler } from '../api/client';

/** Die Systemzustände aus dem Design (Tafel «System»), ausser 404, die jede Seite selbst kennt. */
export type FehlerArt = 'start' | 'keinNetz' | '403' | '500' | '503' | '504' | '507';

export type Gleis =
  | 'ende'
  | 'ring'
  | 'pfeil'
  | 'bruch'
  | 'voll'
  | 'gesperrt'
  | 'aktualisierung'
  | 'antwortetNicht'
  | 'keinNetz'
  | 'start';

interface Beschreibung {
  code?: string;
  gleis: Gleis;
  titel: string;
  /** Was los ist und was hilft, ohne Interna (keine Pfade, IPs, Stacktraces). */
  text: string;
  /** Kurzform für Meldungen und Karten. */
  kurz: string;
  /** Beschriftung des Knopfs. */
  knopf: 'Neu laden' | 'Nochmals versuchen';
  /** Zustände, die von selbst weitergehen, melden sich als «status», Fehler als «alert». */
  rolle: 'alert' | 'status';
}

export const FEHLERARTEN: Record<FehlerArt, Beschreibung> = {
  '403': {
    code: '403',
    gleis: 'gesperrt',
    titel: 'Nur zuhause erreichbar',
    text: 'Verbinde dich mit deinem WLAN oder mit Tailscale. Danach lädst du neu.',
    kurz: 'Kein Zugriff. Verbinde dich mit deinem WLAN oder mit Tailscale.',
    knopf: 'Neu laden',
    rolle: 'alert',
  },
  '500': {
    code: '500',
    gleis: 'bruch',
    titel: 'Da ist etwas kaputtgegangen',
    text: 'Deine Daten sind gespeichert. Lade die Seite neu und versuche es nochmals.',
    kurz: 'Da ist etwas kaputtgegangen. Deine Daten sind gespeichert.',
    knopf: 'Neu laden',
    rolle: 'alert',
  },
  '503': {
    code: '503',
    gleis: 'aktualisierung',
    titel: 'Stellwerk wird aktualisiert',
    text: 'Das dauert etwa eine Minute. Die Seite lädt danach von selbst.',
    kurz: 'Stellwerk wird gerade aktualisiert. Warte kurz und versuche es nochmals.',
    knopf: 'Nochmals versuchen',
    rolle: 'status',
  },
  '504': {
    code: '504',
    gleis: 'antwortetNicht',
    titel: 'Der Server antwortet nicht',
    text: 'Prüf, ob das Homelab läuft und Tailscale verbunden ist.',
    kurz: 'Der Server antwortet nicht. Prüf, ob das Homelab läuft und Tailscale verbunden ist.',
    knopf: 'Nochmals versuchen',
    rolle: 'alert',
  },
  '507': {
    code: '507',
    gleis: 'voll',
    titel: 'Der Speicher ist voll',
    text: 'Neue Stellen werden nicht mehr gespeichert. Schaff auf dem Server Platz und lade dann neu.',
    kurz: 'Der Speicher ist voll. Schaff auf dem Server Platz und versuche es dann nochmals.',
    knopf: 'Neu laden',
    rolle: 'alert',
  },
  keinNetz: {
    gleis: 'keinNetz',
    titel: 'Dein Computer hat kein Netz',
    text: 'Sobald die Verbindung wieder da ist, geht es hier weiter.',
    kurz: 'Dein Computer hat kein Netz. Es ist nichts verloren.',
    knopf: 'Nochmals versuchen',
    rolle: 'status',
  },
  start: {
    gleis: 'start',
    titel: 'Stellwerk startet',
    text: 'Stellen und Bewerbungen werden geladen. Das dauert einen Moment, die Seite geht danach von selbst weiter.',
    kurz: 'Stellwerk startet noch. Versuche es in einem Moment nochmals.',
    knopf: 'Nochmals versuchen',
    rolle: 'status',
  },
};

/**
 * Ordnet einen HTTP-Status einer Fehlerseite zu. 404 und andere 4xx kennen die Seiten selbst
 * (undefined). `start` gibt es nur beim Start der App, nie aus einem Status.
 */
export function artAusStatus(status: number): FehlerArt | undefined {
  if (status === 403) return '403';
  if (status === 503) return '503';
  if (status === 502 || status === 504) return '504';
  if (status === 507) return '507';
  if (status >= 500) return '500';
  return undefined;
}

/**
 * Welche Fehlerseite zu einem Fehler aus `useApi` oder einem Aufruf passt.
 * Keine Antwort des Netzes (status 0): ohne Netz «keinNetz», sonst undefined, weil dann
 * unklar bleibt, ob der Server oder die Leitung fehlt (die Seite zeigt ihren Standardtext).
 */
export function fehlerArt(fehler: unknown, online: boolean = navigator.onLine): FehlerArt | undefined {
  if (!(fehler instanceof ApiFehler)) return undefined;
  if (fehler.keineAntwort) return online ? undefined : 'keinNetz';
  return artAusStatus(fehler.status);
}

export const FEHLER_STANDARDTEXT = 'Der Server hat nicht geantwortet. Es ist nichts verloren.';

/** Ein Satz für Meldungen (Toast, Formular) nach einem fehlgeschlagenen Aufruf. */
export function fehlerMeldung(fehler: unknown, standard: string = FEHLER_STANDARDTEXT): string {
  const art = fehlerArt(fehler);
  // Alles andere (422, 500 ...) behält den Text der API, er nennt oft den Grund («Titel fehlt»).
  if (art && art !== '500') return FEHLERARTEN[art].kurz;
  return fehler instanceof ApiFehler && !fehler.keineAntwort ? fehler.message : standard;
}
