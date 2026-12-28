import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { JobDetail } from '../../api';
import { waehle } from '../../test/auswahl';
import { animateSpion, reduziert } from '../../test/bewegung';
import { versand } from '../versand/testdaten';
import StelleDetail from './Detail';
import { apiErsatz, detail, dossier, json, zeige, type Aufruf } from './testdaten';

afterEach(() => vi.unstubAllGlobals());

const routen = {
  '/stellen/:id': <StelleDetail />,
  '/stellen': <p>Listenseite</p>,
  '/bewerbungen': <p>Bewerbungsseite</p>,
};

const QUELLEN = [{ id: 7, name: 'jobs.ch', art: 'portal', adresse: '', aktiv: true, zustand: 'ok', zustand_grund: '', letzter_lauf: null, letzte_anzahl: 0 }];

/** Server-Ersatz mit einer veränderlichen Stelle; PATCH übernimmt die Felder wie die API. */
function server(start: JobDetail, extra?: (a: Aufruf, stand: { job: JobDetail }) => Response | undefined) {
  const stand = { job: start };
  const aufrufe = apiErsatz((a) => {
    const e = extra?.(a, stand);
    if (e) return e;
    if (a.pfad === '/sources') return json(200, QUELLEN);
    if (a.pfad === '/ablage') return json(200, KEINE_ABLAGE);
    if (a.pfad.endsWith('/beilagen')) return json(501, { fehler: 'Ablage ist nicht eingerichtet' });
    if (a.pfad === `/jobs/${stand.job.id}` && a.methode === 'GET') return json(200, stand.job);
    if (a.pfad === `/jobs/${stand.job.id}` && a.methode === 'PATCH') {
      const { status_notiz, ...rest } = a.body as Record<string, unknown>;
      stand.job = { ...stand.job, ...rest } as JobDetail;
      if (typeof rest.status === 'string') {
        stand.job.verlauf = [
          ...stand.job.verlauf,
          { id: 99, job_id: stand.job.id, von: 'gefunden', nach: rest.status, zeit: '2026-12-22T10:00:00Z', notiz: String(status_notiz ?? '') },
        ];
      }
      return json(200, stand.job);
    }
    return undefined;
  });
  return { aufrufe, stand };
}

const KEINE_ABLAGE = { eingerichtet: false, erreichbar: false, geprueft: null, offen: 0, fehler: '', beilagen: [] };

const patches = (a: Aufruf[]) => a.filter((x) => x.methode === 'PATCH');

describe('Stelle: Detail', () => {
  it('zeigt Kopf, Match, passt/fehlt, Inserat, Fundorte und Verlauf', async () => {
    server(detail({ fehlt: 'Nichts Wichtiges', kontakt: 'Frau Muster', bewerbungsweg: 'Über das Portal der Firma' }));
    zeige(routen, '/stellen/1');
    expect(await screen.findByRole('heading', { level: 1, name: 'Junior Softwareentwickler/-in' })).toBeInTheDocument();
    expect(screen.getByText('Tannrain Software GmbH, Beispielhausen, 80–100 %')).toBeInTheDocument();
    expect(screen.getByLabelText('Match 91 Prozent')).toBeInTheDocument();
    expect(screen.getByText('EFZ, React, TypeScript')).toBeInTheDocument();
    expect(screen.getByText('Nichts Wichtiges')).toBeInTheDocument();
    expect(screen.getByText('Du betreust unsere internen Anwendungen.')).toBeInTheDocument();
    expect(screen.getByText(/Frau Muster/)).toHaveTextContent('Über das Portal der Firma');
    const fundorte = screen.getByRole('region', { name: 'Fundorte' });
    await within(fundorte).findByText('jobs.ch');
    expect(within(fundorte).getByText('beispiel.example')).toBeInTheDocument();
    expect(within(screen.getByRole('region', { name: 'Verlauf' })).getByText('Gefunden')).toBeInTheDocument();
    expect(document.title).toBe('Junior Softwareentwickler/-in · Stellwerk');
  });

  it('zeigt eine Neubewertung im Verlauf, ohne Statuswechsel', async () => {
    const d = detail({});
    d.verlauf = [
      ...d.verlauf,
      { id: 5, job_id: 1, von: 'gefunden', nach: 'gefunden', zeit: '2026-12-21T08:00:00Z', notiz: 'Match 65 → 78, Profil geändert' },
    ];
    server(d);
    zeige(routen, '/stellen/1');
    const verlauf = within(await screen.findByRole('region', { name: 'Verlauf' }));
    expect(verlauf.getByText('Neu bewertet')).toBeInTheDocument();
    expect(verlauf.getByText('Match 65 → 78, Profil geändert')).toBeInTheDocument();
    expect(verlauf.queryByText(/Gefunden → Gefunden/)).not.toBeInTheDocument();
  });

  it('zeigt ohne Match «noch nicht bewertet» statt einer Zahl', async () => {
    server(detail({ match: null, passt: '', fehlt: '' }));
    zeige(routen, '/stellen/1');
    await screen.findByRole('heading', { level: 1 });
    expect(screen.getAllByText('noch nicht bewertet')).toHaveLength(1);
    expect(screen.getAllByText('Noch nicht bewertet')).toHaveLength(2);
    expect(screen.queryByLabelText(/^Match \d+ Prozent$/)).not.toBeInTheDocument();
  });

  it('zeigt den Inserat-Text als reinen Text, nie als HTML', async () => {
    const boese = '<img src=x onerror="alert(1)"><script>alert(2)</script>\nZweite Zeile';
    server(detail({ text: boese }));
    const { container } = zeige(routen, '/stellen/1');
    const absatz = await screen.findByText(/Zweite Zeile/);
    expect(absatz.textContent).toBe(boese);
    expect(container.querySelector('img, script')).toBeNull();
  });

  it('kürzt lange Inserate und zeigt sie auf Wunsch ganz', async () => {
    server(detail({ text: 'Wort '.repeat(500) }));
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen/1');
    const knopf = await screen.findByRole('button', { name: 'Ganzen Text zeigen' });
    expect(knopf).toHaveAttribute('aria-expanded', 'false');
    await nutzer.click(knopf);
    expect(screen.getByRole('button', { name: 'Weniger zeigen' })).toHaveAttribute('aria-expanded', 'true');
  });

  it('öffnet Links nach aussen mit noopener noreferrer und macht nur http(s) zu Links', async () => {
    server(
      detail({
        fundorte: [
          { id: 1, job_id: 1, quelle_id: 7, url: 'https://beispiel.example/job/1', erstmals_gesehen: '2026-12-20T08:00:00Z', zuletzt_gesehen: '2026-12-21T08:00:00Z' },
          { id: 2, job_id: 1, quelle_id: 7, url: 'javascript:alert(1)', erstmals_gesehen: '2026-12-20T08:00:00Z', zuletzt_gesehen: '2026-12-21T08:00:00Z' },
        ],
      }),
    );
    zeige(routen, '/stellen/1');
    const link = await screen.findByRole('link', { name: /beispiel\.example/ });
    expect(link).toHaveAttribute('rel', 'noopener noreferrer');
    expect(link).toHaveAttribute('target', '_blank');
    const bewerbungsseite = screen.getByRole('link', { name: /Bewerbungsseite öffnen/ });
    expect(bewerbungsseite).toHaveAttribute('href', 'https://beispiel.example/job/1');
    expect(bewerbungsseite).toHaveAttribute('rel', 'noopener noreferrer');
    expect(screen.getByText('javascript:alert(1)').closest('a')).toBeNull();
  });

  it('weist bei abgelaufenem Inserat, Vermittler und Vorfilter darauf hin', async () => {
    server(detail({ abgelaufen: true, ist_vermittler: true, vorfilter: 'aus', vorfilter_grund: 'Titel enthält «Senior»', zuletzt_gesehen: '2026-12-21T08:00:00Z' }));
    zeige(routen, '/stellen/1');
    expect(await screen.findByText('Das Inserat ist seit dem 21.12.2026 nicht mehr online. Der Text bleibt hier gespeichert.')).toBeInTheDocument();
    expect(screen.getByText('Personalvermittler')).toBeInTheDocument();
    expect(screen.getByText('Das Inserat kommt von einem Vermittler, nicht direkt von der Firma.')).toBeInTheDocument();
    expect(screen.getByText(/Der Vorfilter hat diese Stelle aussortiert: Titel enthält «Senior»/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Wieder als offen markieren' })).toBeInTheDocument();
  });

  it('weist bei einem Vorbehalt mit Zeichen und Grund als Text darauf hin', async () => {
    server(detail({ vorfilter: 'vorbehalt', vorfilter_grund: 'Pensum 60 %, du suchst ab 80 %' }));
    zeige(routen, '/stellen/1');
    expect(await screen.findByText('Vorbehalt: Pensum 60 %, du suchst ab 80 %')).toBeInTheDocument();
    expect(screen.getByText('Der Vorfilter lässt die Stelle zu, ist sich aber nicht sicher. Prüfe sie selbst.')).toBeInTheDocument();
    expect(screen.queryByText(/hat diese Stelle aussortiert/)).not.toBeInTheDocument();
  });

  it('bietet bei einem abgelaufenen Inserat keine Hauptaktion an', async () => {
    server(detail({ abgelaufen: true }));
    zeige(routen, '/stellen/1');
    await screen.findByText(/nicht mehr online/);
    expect(screen.queryByRole('button', { name: 'Als beworben markieren' })).not.toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Bewerbungsseite öffnen' })).not.toBeInTheDocument();
    expect(screen.queryByRole('region', { name: 'Noch kein Dossier' })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Passt nicht' })).toBeInTheDocument();
  });

  it('zeigt den Gesprächstermin mit Ort und sonst ohne Termin den Hinweis', async () => {
    server(detail({ status: 'gespraech', beworben_am: '2026-12-10T12:00:00Z', gespraech_am: '2026-12-28T13:00:00Z', gespraech_ort: 'Seestrasse 4, Horgen' }));
    zeige(routen, '/stellen/1');
    expect(await screen.findByRole('heading', { name: 'Gespräch am 28. Dezember' })).toBeInTheDocument();
    expect(screen.getByText(/^Montag, \d\d:\d\d Uhr, Seestrasse 4, Horgen\.$/)).toBeInTheDocument();
  });

  it('zeigt Fundort und Daten nur einmal und nie «Von Hand hinzugefügt»', async () => {
    server(detail({ fundorte: [{ id: 1, job_id: 1, quelle_id: 0, url: 'https://beispiel.example/job/1', erstmals_gesehen: '2026-12-20T08:00:00Z', zuletzt_gesehen: '2026-12-21T08:00:00Z' }] }));
    zeige(routen, '/stellen/1');
    const fundorte = await screen.findByRole('region', { name: 'Fundorte' });
    expect(screen.queryByText(/Von Hand hinzugefügt/)).not.toBeInTheDocument();
    expect(within(fundorte).getByText('beispiel.example')).toBeInTheDocument();
    expect(screen.getAllByText(/21\.12\.2026/)).toHaveLength(1);
    expect(screen.queryByText(/Zuerst gesehen/)).not.toBeInTheDocument();
  });

  it('merkt sich die Liste für «Zurück zur Liste»', async () => {
    server(detail());
    zeige(routen, '/stellen/1');
    expect(await screen.findByRole('link', { name: 'Zurück zur Liste' })).toHaveAttribute('href', '/stellen');
  });

  it('zeigt bei 404 die Fehlerseite «Diese Stelle ist nicht mehr da»', async () => {
    apiErsatz(() => json(404, { fehler: 'Nicht gefunden' }));
    zeige(routen, '/stellen/99');
    expect(await screen.findByRole('heading', { name: 'Diese Stelle ist nicht mehr da' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Zu den Stellen' })).toHaveAttribute('href', '/stellen');
  });

  it('zeigt bei einer ungültigen Nummer ebenfalls 404', async () => {
    apiErsatz(() => json(404, { fehler: 'Nicht gefunden' }));
    zeige(routen, '/stellen/abc');
    expect(await screen.findByRole('heading', { name: 'Diese Stelle ist nicht mehr da' })).toBeInTheDocument();
  });

  it('zeigt bei einem Serverfehler eine Meldung mit «Nochmals versuchen»', async () => {
    let n = 0;
    apiErsatz((a) => (a.pfad === '/jobs/1' ? (++n === 1 ? json(500, { fehler: 'Interner Fehler' }) : json(200, detail())) : json(200, [])));
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen/1');
    expect(await screen.findByRole('alert')).toHaveTextContent('Stelle nicht geladen');
    await nutzer.click(screen.getByRole('button', { name: 'Nochmals versuchen' }));
    expect(await screen.findByRole('heading', { level: 1, name: 'Junior Softwareentwickler/-in' })).toBeInTheDocument();
  });

  it('zeigt Laden mit Platzhalter', () => {
    apiErsatz(() => new Promise<Response>(() => {}) as unknown as Response);
    zeige(routen, '/stellen/1');
    expect(screen.getAllByText('Wird geladen').length).toBeGreaterThan(0);
  });
});

describe('Stelle: Status, Notizen, abgelaufen', () => {
  it('setzt «Passt nicht» und nimmt es mit «Rückgängig» zurück', async () => {
    const { aufrufe } = server(detail());
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen/1');
    await nutzer.click(await screen.findByRole('button', { name: 'Passt nicht' }));
    expect(patches(aufrufe)[0]!.body).toEqual({ status: 'passt_nicht' });
    expect(await screen.findByText('Status: Passt nicht.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Passt nicht' })).not.toBeInTheDocument();

    await nutzer.click(screen.getByRole('button', { name: 'Rückgängig' }));
    expect(patches(aufrufe)[1]!.body).toEqual({ status: 'gefunden' });
    expect(await screen.findByRole('button', { name: 'Passt nicht' })).toBeInTheDocument();
  });

  it('ändert den Status mit der Auswahlliste', async () => {
    const { aufrufe } = server(detail());
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen/1');
    await screen.findByRole('combobox', { name: 'Status ändern' });
    await waehle(nutzer, 'Status ändern', 'Gespräch');
    expect(patches(aufrufe)[0]!.body).toEqual({ status: 'gespraech' });
    expect(await screen.findByText('Status: Gespräch.')).toBeInTheDocument();
    expect(within(screen.getByRole('region', { name: 'Verlauf' })).getAllByText('Gespräch')).toHaveLength(1);
  });

  it('zeigt einen Fehler und ändert nichts, wenn der Server nicht antwortet', async () => {
    server(detail(), (a) => (a.methode === 'PATCH' ? json(500, { fehler: 'Interner Fehler' }) : undefined));
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen/1');
    await nutzer.click(await screen.findByRole('button', { name: 'Passt nicht' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Interner Fehler Es wurde nichts geändert.');
    expect(screen.getByRole('button', { name: 'Passt nicht' })).toBeInTheDocument();
  });

  it('speichert Notizen und meldet es', async () => {
    const { aufrufe } = server(detail());
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen/1');
    const feld = await screen.findByLabelText('Notizen');
    const speichern = screen.getByRole('button', { name: 'Notiz speichern' });
    expect(speichern).toBeDisabled();
    await nutzer.type(feld, 'Nächste Woche anrufen');
    await nutzer.click(speichern);
    expect(patches(aufrufe)[0]!.body).toEqual({ notizen: 'Nächste Woche anrufen' });
    expect(await screen.findByText('Gespeichert.')).toBeInTheDocument();
    expect(speichern).toBeDisabled();
  });

  it('markiert ein Inserat als abgelaufen', async () => {
    const { aufrufe } = server(detail());
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen/1');
    await nutzer.click(await screen.findByRole('button', { name: 'Als abgelaufen markieren' }));
    expect(patches(aufrufe)[0]!.body).toEqual({ abgelaufen: true });
    expect(await screen.findByText(/nicht mehr online/)).toBeInTheDocument();
  });
});

describe('Stelle: Als beworben markieren', () => {
  it('setzt mit einem Klick den Status und das heutige Datum, ohne Formular', async () => {
    const { aufrufe } = server(detail());
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen/1');
    const vorher = Date.now();
    await nutzer.click(await screen.findByRole('button', { name: 'Als beworben markieren' }));
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    const body = patches(aufrufe)[0]!.body as Record<string, string>;
    expect(body.status).toBe('beworben');
    expect(Object.keys(body).sort()).toEqual(['beworben_am', 'status']);
    expect(new Date(body.beworben_am!).getTime()).toBeGreaterThanOrEqual(vorher - 1000);
    expect(new Date(body.beworben_am!).getTime()).toBeLessThanOrEqual(Date.now());
    expect(await screen.findByText('Als beworben markiert.')).toBeInTheDocument();
    expect(await screen.findByRole('heading', { name: /^Beworben am \d\d\.\d\d\.\d{4}$/ })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Im Tracker ansehen' })).toHaveAttribute('href', '/bewerbungen');
    expect(screen.queryByRole('button', { name: 'Als beworben markieren' })).not.toBeInTheDocument();
  });

  it('nimmt es mit «Rückgängig» zurück', async () => {
    const { aufrufe } = server(detail({ status: 'dossier_bereit' }));
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen/1');
    await nutzer.click(await screen.findByRole('button', { name: 'Als beworben markieren' }));
    await nutzer.click(await screen.findByRole('button', { name: 'Rückgängig' }));
    expect(patches(aufrufe)[1]!.body).toEqual({ status: 'dossier_bereit' });
    expect(await screen.findByRole('button', { name: 'Als beworben markieren' })).toBeInTheDocument();
  });

  it('zeigt einen Fehler und ändert nichts, wenn der Server nicht klappt', async () => {
    server(detail(), (a) => (a.methode === 'PATCH' ? json(422, { fehler: 'Bewerbungsdatum liegt in der Zukunft' }) : undefined));
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen/1');
    await nutzer.click(await screen.findByRole('button', { name: 'Als beworben markieren' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Bewerbungsdatum liegt in der Zukunft Es wurde nichts geändert.');
    expect(screen.getByRole('button', { name: 'Als beworben markieren' })).toBeInTheDocument();
  });

  it('bietet es bei schon beworbenen Stellen nicht mehr an', async () => {
    server(detail({ status: 'beworben', beworben_am: '2026-12-15T12:00:00Z' }));
    zeige(routen, '/stellen/1');
    expect(await screen.findByRole('heading', { name: 'Beworben am 15.12.2026' })).toBeInTheDocument();
    expect(screen.getByText('Ich erinnere dich am 25.12.2026, falls bis dann keine Antwort kommt.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Als beworben markieren' })).not.toBeInTheDocument();
  });
});

describe('Stelle: Dossier', () => {
  it('zeigt ohne Dossier «Noch kein Dossier» ohne Eingabe von Hand', async () => {
    server(detail());
    zeige(routen, '/stellen/1');
    expect(await screen.findByRole('heading', { name: 'Noch kein Dossier' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Anschreiben Lesen, Word und PDF laden' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /ablegen/i })).not.toBeInTheDocument();
  });

  it('zeigt das Dossier mit Version und liest Anschreiben und Lebenslauf', async () => {
    server(detail({ status: 'dossier_bereit', dossiers: [dossier()] }));
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen/1');
    expect(await screen.findByText('Version 1, gespeichert am 21.12.2026.')).toBeInTheDocument();
    await nutzer.click(screen.getByRole('button', { name: /Anschreiben/ }));
    const blatt = screen.getByRole('article', { name: 'Anschreiben' });
    expect(within(blatt).getByRole('heading', { name: 'Bewerbung als Junior Softwareentwickler' })).toBeInTheDocument();
    expect(within(blatt).getByText('Ich kann ab Februar beginnen.')).toBeInTheDocument();

    await nutzer.click(screen.getByRole('button', { name: 'Lebenslauf' }));
    const cv = screen.getByRole('article', { name: 'Lebenslauf' });
    expect(within(cv).getByText('Informatiker EFZ', { selector: 'p.stellen-papier-untertitel' })).toBeInTheDocument();
    expect(within(cv).getByText('Applikationsentwicklung')).toBeInTheDocument();

    await nutzer.click(screen.getByRole('button', { name: 'Zurück' }));
    expect(screen.getByRole('heading', { name: 'Dossier bereit' })).toBeInTheDocument();
  });

  it('zeigt einen Text im unbekannten Format unverändert', async () => {
    server(detail({ dossiers: [dossier({ json: '{"etwas":"anderes"}' })] }));
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen/1');
    await nutzer.click(await screen.findByRole('button', { name: /Anschreiben/ }));
    expect(screen.getByText('Der Text hat nicht das erwartete Format. Hier steht er unverändert.')).toBeInTheDocument();
    expect(screen.getByText('{"etwas":"anderes"}')).toBeInTheDocument();
  });

  describe('Download', () => {
    let angeklickt: { href: string; download: string }[];
    beforeEach(() => {
      angeklickt = [];
      URL.createObjectURL = vi.fn(() => 'blob:test');
      URL.revokeObjectURL = vi.fn();
      vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
        angeklickt.push({ href: this.href, download: this.download });
      });
    });
    afterEach(() => vi.restoreAllMocks());

    const datei = () => new Response('PDF', { status: 200, headers: { 'Content-Type': 'application/pdf' } });

    it('lädt das PDF', async () => {
      server(detail({ dossiers: [dossier()] }), (a) => (a.pfad === '/jobs/1/dossier/1/pdf' ? datei() : undefined));
      const nutzer = userEvent.setup();
      zeige(routen, '/stellen/1');
      await nutzer.click(await screen.findByRole('button', { name: /Anschreiben/ }));
      await nutzer.click(screen.getByRole('button', { name: 'PDF laden' }));
      await waitFor(() => expect(angeklickt).toHaveLength(1));
      expect(angeklickt[0]!.download).toBe('Dossier_1_v1.pdf');
    });

    it('erzeugt die Datei zuerst, wenn es sie noch nicht gibt', async () => {
      let erzeugt = false;
      const { aufrufe } = server(detail({ dossiers: [dossier()] }), (a) => {
        if (a.pfad === '/jobs/1/dossier/1/docx') return erzeugt ? datei() : json(404, { fehler: 'Datei noch nicht erzeugt' });
        if (a.pfad === '/jobs/1/dossier' && a.methode === 'POST') {
          erzeugt = true;
          return json(200, dossier());
        }
        return undefined;
      });
      const nutzer = userEvent.setup();
      zeige(routen, '/stellen/1');
      await nutzer.click(await screen.findByRole('button', { name: /Anschreiben/ }));
      await nutzer.click(screen.getByRole('button', { name: 'Word laden' }));
      await waitFor(() => expect(angeklickt).toHaveLength(1));
      expect(aufrufe.find((a) => a.methode === 'POST')!.body).toEqual({ version: 1 });
      expect(angeklickt[0]!.download).toBe('Dossier_1_v1.docx');
    });

    it('meldet einen gescheiterten Download und versucht es mit «Nochmals» wieder', async () => {
      let klappt = false;
      server(detail({ dossiers: [dossier()] }), (a) => {
        if (a.pfad === '/jobs/1/dossier/1/pdf') return klappt ? datei() : json(500, { fehler: 'Interner Fehler' });
        return undefined;
      });
      const nutzer = userEvent.setup();
      zeige(routen, '/stellen/1');
      await nutzer.click(await screen.findByRole('button', { name: /Anschreiben/ }));
      await nutzer.click(screen.getByRole('button', { name: 'PDF laden' }));
      expect(await screen.findByText('PDF konnte nicht geladen werden.')).toBeInTheDocument();
      klappt = true;
      await nutzer.click(screen.getByRole('button', { name: 'Nochmals' }));
      await waitFor(() => expect(angeklickt).toHaveLength(1));
    });
  });

  it('erzeugt Word und PDF neu und zeigt den Fehler, wenn es scheitert', async () => {
    let ok = false;
    server(detail({ dossiers: [dossier()] }), (a) =>
      a.pfad === '/jobs/1/dossier' && a.methode === 'POST' ? (ok ? json(200, dossier()) : json(501, { fehler: 'Dossier ist nicht eingerichtet' })) : undefined,
    );
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen/1');
    await nutzer.click(await screen.findByRole('button', { name: 'Word und PDF neu erzeugen' }));
    expect(await screen.findByRole('heading', { name: 'Word und PDF konnten nicht erstellt werden' })).toBeInTheDocument();
    expect(screen.getByText(/Dossier ist nicht eingerichtet Der Text ist gespeichert, nur die Umwandlung ist gescheitert/)).toBeInTheDocument();
    ok = true;
    await nutzer.click(screen.getByRole('button', { name: 'Nochmals erstellen' }));
    expect(await screen.findByRole('heading', { name: 'Dossier bereit' })).toBeInTheDocument();
  });
});

describe('Dossier fertig: Bewegung', () => {
  let a: ReturnType<typeof animateSpion>;
  const erzeugen = (ok = true) =>
    server(detail({ dossiers: [dossier()] }), (z) =>
      z.pfad === '/jobs/1/dossier' && z.methode === 'POST' ? (ok ? json(200, dossier()) : json(501, { fehler: 'Dossier ist nicht eingerichtet' })) : undefined,
    );
  const schrift = () => document.querySelector('.stellen-schrift');
  const zeilen = () => a.spion.mock.calls.filter(([k]) => 'strokeDashoffset' in k[0]!);
  beforeEach(() => {
    reduziert(false);
    a = animateSpion();
  });
  afterEach(() => a.entfernen());

  it('bewegt nichts, wenn eine Stelle mit fertigem Dossier nur geladen wird', async () => {
    erzeugen();
    zeige(routen, '/stellen/1');
    expect(await screen.findByRole('heading', { name: 'Dossier bereit' })).toBeInTheDocument();
    expect(a.spion).not.toHaveBeenCalled();
    expect(schrift()).toBeNull();
  });

  it('schreibt nach einer selbst gestarteten, gelungenen Erzeugung; Meldung und Fokus kommen sofort', async () => {
    erzeugen();
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen/1');
    const knopf = await screen.findByRole('button', { name: 'Word und PDF neu erzeugen' });
    await nutzer.click(knopf);
    // Die Meldung steht schon da, die Schreib-Bewegung läuft noch (sie hält die Karte nicht auf).
    expect(await screen.findByText('Dossier bereit. Word und PDF sind erzeugt.')).toHaveAttribute('role', 'status');
    expect(schrift()).toBeInTheDocument();
    expect(schrift()).toHaveAttribute('aria-hidden', 'true');
    expect(zeilen()).toHaveLength(20); // zwei Blätter mit je 10 Zeilen
    expect(zeilen()[0]![1]).toMatchObject({ duration: 240, fill: 'backwards' });
    expect(a.spion.mock.calls.some(([k]) => JSON.stringify(k).includes('scale(0.85)'))).toBe(true); // der Chip
    expect(knopf).toBeEnabled();
    expect(knopf).toHaveFocus();
    expect(screen.getByRole('button', { name: /Anschreiben/ })).toBeEnabled();
    // Danach räumt sie sich weg.
    await waitFor(() => expect(schrift()).toBeNull(), { timeout: 4000 });
  });

  it('bewegt nichts, wenn die Erzeugung scheitert', async () => {
    erzeugen(false);
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen/1');
    await nutzer.click(await screen.findByRole('button', { name: 'Word und PDF neu erzeugen' }));
    await screen.findByRole('heading', { name: 'Word und PDF konnten nicht erstellt werden' });
    expect(a.spion).not.toHaveBeenCalled();
    expect(schrift()).toBeNull();
    expect(screen.queryByText('Dossier bereit. Word und PDF sind erzeugt.')).toBeNull();
  });

  it('zeigt bei «Bewegung reduzieren» nur die Meldung, ohne Bewegung', async () => {
    reduziert(true);
    erzeugen();
    const nutzer = userEvent.setup();
    zeige(routen, '/stellen/1');
    await nutzer.click(await screen.findByRole('button', { name: 'Word und PDF neu erzeugen' }));
    expect(await screen.findByText('Dossier bereit. Word und PDF sind erzeugt.')).toBeInTheDocument();
    expect(a.spion).not.toHaveBeenCalled();
    expect(schrift()).toBeNull();
  });

  it('bricht die Bewegung ab, wenn man die Seite verlässt', async () => {
    erzeugen();
    const nutzer = userEvent.setup();
    const { unmount } = zeige(routen, '/stellen/1');
    await nutzer.click(await screen.findByRole('button', { name: 'Word und PDF neu erzeugen' }));
    await screen.findByText('Dossier bereit. Word und PDF sind erzeugt.');
    expect(a.abgebrochen()).toBe(0);
    unmount();
    expect(a.abgebrochen()).toBe(a.spion.mock.calls.length);
  });
});

describe('Stelle: Versand', () => {
  const mitVersand = (job: JobDetail, v: ReturnType<typeof versand>) => server(job, (a) => (a.pfad === '/jobs/1/versand' ? json(200, v) : undefined));

  it('macht «Versand prüfen» zur Hauptaktion und zeigt den Stand', async () => {
    mitVersand(detail({ status: 'dossier_bereit', dossiers: [dossier()] }), versand({ grund: 'Eine Beilage hat sich geändert.' }));
    zeige(routen, '/stellen/1');
    const link = await screen.findByRole('link', { name: 'Versand prüfen' });
    expect(link).toHaveAttribute('href', '/bewerbungen/1/versand');
    expect(link).toHaveClass('btn-primaer');
    expect(screen.getByRole('button', { name: 'Als beworben markieren' })).not.toHaveClass('btn-primaer');
    expect(await screen.findByText('Entwurf')).toBeInTheDocument();
    expect(screen.getByText('Eine Beilage hat sich geändert.')).toBeInTheDocument();
  });

  it('lädt nach «Beworben» nicht zu einem zweiten Versand ein', async () => {
    mitVersand(detail({ status: 'beworben', beworben_am: '2026-12-21T10:00:00Z', dossiers: [dossier()] }), versand());
    zeige(routen, '/stellen/1');
    await screen.findByText(/^Beworben am/);
    expect(screen.queryByRole('link', { name: /^Versand/ })).not.toBeInTheDocument();
  });

  it.each([
    ['laeuft', 'Text wird gesucht'],
    ['nicht_gefunden', 'Kein Text gefunden'],
  ] as const)('ohne Text, Suche %s: «%s»', async (text_suche, erwartet) => {
    server(detail({ text: '', text_suche }));
    zeige(routen, '/stellen/1');
    expect(await screen.findByText(erwartet)).toBeInTheDocument();
  });
});
