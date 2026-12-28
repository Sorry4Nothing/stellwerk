// Dünner fetch-Client für /api/v1. Same-Origin, ohne Anmeldung: der Dashboard-Port
// ist nur im Heimnetz oder Tailscale erreichbar (siehe README). Kein Token im Browser.

const BASIS = '/api/v1';

/** Fehler der API ({"fehler": "..."}) oder des Netzes (status 0). */
export class ApiFehler extends Error {
  readonly status: number;
  constructor(status: number, text: string) {
    super(text);
    this.name = 'ApiFehler';
    this.status = status;
  }
  get keineAntwort() {
    return this.status === 0;
  }
}

export const KEINE_ANTWORT = 'Der Server hat nicht geantwortet.';

interface Optionen {
  methode?: 'GET' | 'POST' | 'PUT' | 'PATCH';
  body?: unknown;
  /** Datei-Upload (multipart): der Browser setzt den Content-Type samt Grenze selbst. */
  form?: FormData;
  query?: object;
  signal?: AbortSignal;
}

function queryString(q: object | undefined): string {
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(q ?? {})) {
    if (v !== undefined && v !== '') p.set(k, String(v));
  }
  const s = p.toString();
  return s ? `?${s}` : '';
}

async function senden(pfad: string, o: Optionen): Promise<Response> {
  const headers: Record<string, string> = { Accept: 'application/json' };
  if (o.body !== undefined) headers['Content-Type'] = 'application/json';

  let res: Response;
  try {
    res = await fetch(BASIS + pfad + queryString(o.query), {
      method: o.methode ?? 'GET',
      headers,
      body: o.form ?? (o.body === undefined ? undefined : JSON.stringify(o.body)),
      signal: o.signal,
      cache: 'no-store',
      referrerPolicy: 'no-referrer',
    });
  } catch (e) {
    if (e instanceof DOMException && e.name === 'AbortError') throw e;
    throw new ApiFehler(0, KEINE_ANTWORT);
  }

  if (!res.ok) {
    let text = `Fehler ${res.status}`;
    try {
      const j: unknown = await res.json();
      if (j && typeof j === 'object' && 'fehler' in j && typeof j.fehler === 'string') text = j.fehler;
    } catch {
      // Antwort ohne JSON (z. B. Proxy-Fehlerseite): beim Standardtext bleiben.
    }
    throw new ApiFehler(res.status, text);
  }
  return res;
}

/** Fragt /health ab (liegt ausserhalb von /api/v1). Ob der Server bereit ist, mit Datenbank. */
export async function serverStatus(signal?: AbortSignal): Promise<number> {
  try {
    const res = await fetch('/health', { cache: 'no-store', referrerPolicy: 'no-referrer', signal });
    return res.status;
  } catch {
    return 0;
  }
}

export async function anfrage<T>(pfad: string, o: Optionen = {}): Promise<T> {
  const res = await senden(pfad, o);
  return (await res.json()) as T;
}

/** Eine Seite einer Liste samt Zahl aller Treffer aus dem Header `X-Gesamt`. */
export async function anfrageSeite<T>(pfad: string, o: Optionen = {}): Promise<{ daten: T; gesamt: number | null }> {
  const res = await senden(pfad, o);
  const kopf = res.headers.get('X-Gesamt') ?? '';
  return { daten: (await res.json()) as T, gesamt: /^\d+$/.test(kopf) ? Number(kopf) : null };
}

export async function anfrageDatei(pfad: string, signal?: AbortSignal): Promise<Blob> {
  const res = await senden(pfad, { signal });
  return res.blob();
}

/** Go liefert für leere Listen manchmal null. */
export const liste = <T>(l: T[] | null | undefined): T[] => l ?? [];
