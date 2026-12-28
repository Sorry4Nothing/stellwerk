import { act, renderHook, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiFehler, bewerbungen, jobAendern, jobsListe, laufStarten, useApi } from './index';

const antwort = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

let fetchMock: ReturnType<typeof vi.fn>;
beforeEach(() => {
  fetchMock = vi.fn();
  vi.stubGlobal('fetch', fetchMock);
});
afterEach(() => vi.unstubAllGlobals());

describe('Client', () => {
  it('schickt Filter als Query und keinen Authorization-Header', async () => {
    fetchMock.mockResolvedValue(antwort(200, []));
    await jobsListe({ status: 'gefunden,beworben', min_match: 70, suche: '' });
    const [url, init] = fetchMock.mock.calls[0]!;
    expect(url).toBe('/api/v1/jobs?status=gefunden%2Cbeworben&min_match=70');
    expect(init.headers).not.toHaveProperty('Authorization');
  });

  it('liest die Trefferzahl aus X-Gesamt, ohne Header zählt die Seite', async () => {
    fetchMock.mockResolvedValueOnce(new Response('[{"id":1}]', { status: 200, headers: { 'X-Gesamt': '2109' } }));
    expect(await jobsListe({ limit: 1 })).toEqual({ jobs: [{ id: 1 }], gesamt: 2109 });
    fetchMock.mockResolvedValueOnce(antwort(200, null));
    expect(await jobsListe({ offset: 50 })).toEqual({ jobs: [], gesamt: 50 });
  });

  it('macht aus null eine leere Liste', async () => {
    fetchMock.mockResolvedValue(antwort(200, null));
    expect(await bewerbungen()).toEqual([]);
  });

  it('sendet PATCH mit JSON-Body', async () => {
    fetchMock.mockResolvedValue(antwort(200, { id: 3 }));
    await jobAendern(3, { status: 'passt_nicht' });
    const [url, init] = fetchMock.mock.calls[0]!;
    expect(url).toBe('/api/v1/jobs/3');
    expect(init.method).toBe('PATCH');
    expect(init.body).toBe('{"status":"passt_nicht"}');
  });

  it('laufStarten ohne Quelle schickt ein leeres Objekt', async () => {
    fetchMock.mockResolvedValue(antwort(202, { status: 'gestartet' }));
    await laufStarten();
    expect(fetchMock.mock.calls[0]![1].body).toBe('{}');
  });

  it('macht aus {"fehler": ...} einen ApiFehler', async () => {
    fetchMock.mockResolvedValue(antwort(422, { fehler: 'Titel fehlt' }));
    const e = await jobsListe().catch((x: unknown) => x);
    expect(e).toBeInstanceOf(ApiFehler);
    expect(e).toMatchObject({ status: 422, message: 'Titel fehlt' });
  });

  it('401 ist ein gewöhnlicher Fehler: kein Token, keine Umleitung', async () => {
    fetchMock.mockResolvedValue(antwort(401, { fehler: 'Nicht angemeldet' }));
    await expect(jobsListe()).rejects.toMatchObject({ status: 401 });
    expect(sessionStorage.length).toBe(0);
    expect(localStorage.length).toBe(0);
  });

  it('Netzfehler ist ein ApiFehler mit Status 0', async () => {
    fetchMock.mockRejectedValue(new TypeError('Failed to fetch'));
    await expect(jobsListe()).rejects.toMatchObject({ status: 0, message: 'Der Server hat nicht geantwortet.' });
  });
});

describe('useApi', () => {
  it('geht von laden zu fertig', async () => {
    const { result } = renderHook(() => useApi(async () => 42));
    expect(result.current.zustand).toBe('laden');
    await waitFor(() => expect(result.current.zustand).toBe('fertig'));
    expect(result.current.daten).toBe(42);
  });

  it('zeigt den Fehler und lädt mit neuLaden() erneut', async () => {
    const lader = vi.fn().mockRejectedValueOnce(new ApiFehler(0, 'weg')).mockResolvedValue('da');
    const { result } = renderHook(() => useApi(lader));
    await waitFor(() => expect(result.current.zustand).toBe('fehler'));
    act(() => result.current.neuLaden());
    expect(result.current.zustand).toBe('laden');
    await waitFor(() => expect(result.current.daten).toBe('da'));
    expect(lader).toHaveBeenCalledTimes(2);
  });

  it('lädt neu, wenn sich der Schlüssel ändert', async () => {
    const lader = vi.fn(async () => 'x');
    const { result, rerender } = renderHook(({ id }) => useApi(lader, [id]), { initialProps: { id: 1 } });
    await waitFor(() => expect(result.current.zustand).toBe('fertig'));
    rerender({ id: 2 });
    expect(result.current.zustand).toBe('laden');
    await waitFor(() => expect(result.current.zustand).toBe('fertig'));
    expect(lader).toHaveBeenCalledTimes(2);
  });
});
