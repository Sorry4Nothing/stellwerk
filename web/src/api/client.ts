// Dünner fetch-Client für /api/v1. Das Token kommt nie ins Bundle: der Nutzer
// gibt es bei der Anmeldung ein, es liegt nur in sessionStorage (SR-33).

const BASIS = '/api/v1';
const TOKEN_SCHLUESSEL = 'stellwerk.token';

/** Wird ausgelöst, wenn die API 401 meldet. Die Anmeldung hört darauf. */
export const ABGEMELDET = 'stellwerk:abgemeldet';

export const tokenSpeicher = {
  lesen: () => sessionStorage.getItem(TOKEN_SCHLUESSEL),
  setzen: (t: string) => sessionStorage.setItem(TOKEN_SCHLUESSEL, t),
  loeschen: () => sessionStorage.removeItem(TOKEN_SCHLUESSEL),
};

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
  const token = tokenSpeicher.lesen();
  if (token) headers.Authorization = `Bearer ${token}`;
  if (o.body !== undefined) headers['Content-Type'] = 'application/json';

  let res: Response;
  try {
    res = await fetch(BASIS + pfad + queryString(o.query), {
      method: o.methode ?? 'GET',
      headers,
      body: o.body === undefined ? undefined : JSON.stringify(o.body),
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
    if (res.status === 401) {
      tokenSpeicher.loeschen();
      window.dispatchEvent(new Event(ABGEMELDET));
    }
    throw new ApiFehler(res.status, text);
  }
  return res;
}

export async function anfrage<T>(pfad: string, o: Optionen = {}): Promise<T> {
  const res = await senden(pfad, o);
  return (await res.json()) as T;
}

export async function anfrageDatei(pfad: string, signal?: AbortSignal): Promise<Blob> {
  const res = await senden(pfad, { signal });
  return res.blob();
}

/** Go liefert für leere Listen manchmal null. */
export const liste = <T>(l: T[] | null | undefined): T[] => l ?? [];
