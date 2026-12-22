// Liest den Dossier-Text (JSON) für die Leseansicht. Das Format folgt dossier.py:
//   brief: { empfaenger[], ort_datum, betreff, anrede, absaetze[], gruss }
//   cv:    [ { titel, eintraege: [[von, was, wo, text]], zeilen: [[links, rechts]] } ]
// Der Text kommt von Claude oder von Hand und ist unvollständig oder anders gebaut möglich:
// alles wird geprüft, nichts wird als HTML gerendert, und was nicht passt, zeigt die Ansicht als Rohtext.

export interface Brief {
  empfaenger: string[];
  ortDatum: string;
  betreff: string;
  anrede: string;
  absaetze: string[];
  gruss: string;
}

export interface CvAbschnitt {
  titel: string;
  eintraege: { zeit: string; was: string; wo: string; text: string }[];
  zeilen: { links: string; rechts: string }[];
}

export interface DossierInhalt {
  brief: Brief | null;
  cv: CvAbschnitt[] | null;
  untertitel: string;
}

const text = (v: unknown): string => (typeof v === 'string' ? v : typeof v === 'number' ? String(v) : '');
const texte = (v: unknown): string[] => (Array.isArray(v) ? v.map(text).filter(Boolean) : []);
const objekt = (v: unknown): Record<string, unknown> | null =>
  v && typeof v === 'object' && !Array.isArray(v) ? (v as Record<string, unknown>) : null;

export function dossierLesen(json: string): DossierInhalt {
  let wurzel: Record<string, unknown> | null = null;
  try {
    wurzel = objekt(JSON.parse(json));
  } catch {
    // kein JSON: die Leseansicht zeigt dann den Rohtext
  }
  const leer: DossierInhalt = { brief: null, cv: null, untertitel: '' };
  if (!wurzel) return leer;

  const b = objekt(wurzel.brief);
  const brief: Brief | null = b
    ? {
        empfaenger: texte(b.empfaenger),
        ortDatum: text(b.ort_datum),
        betreff: text(b.betreff),
        anrede: text(b.anrede),
        absaetze: texte(b.absaetze),
        gruss: text(b.gruss),
      }
    : null;

  const cv: CvAbschnitt[] | null = Array.isArray(wurzel.cv)
    ? wurzel.cv.flatMap((a): CvAbschnitt[] => {
        const o = objekt(a);
        if (!o) return [];
        return [
          {
            titel: text(o.titel),
            eintraege: (Array.isArray(o.eintraege) ? o.eintraege : []).map((e) => {
              const z = Array.isArray(e) ? e : [];
              return { zeit: text(z[0]), was: text(z[1]), wo: text(z[2]), text: text(z[3]) };
            }),
            zeilen: (Array.isArray(o.zeilen) ? o.zeilen : []).map((e) => {
              const z = Array.isArray(e) ? e : [];
              return { links: text(z[0]), rechts: text(z[1]) };
            }),
          },
        ];
      })
    : null;

  return { brief, cv, untertitel: text(wurzel.untertitel) };
}
