// Dauer und Kurven der Bewegung, wie in tokens.css (--kurve, --dauer-*). Das Web-Animations-API kennt
// keine CSS-Variablen, deshalb stehen die Werte hier nochmals; bewegung.test.ts hält beide gleich.

/** Eintritt: schnell los, weich aus. */
export const KURVE = 'cubic-bezier(0.2, 0.8, 0.2, 1)';
/** Austritt: weich los, schnell weg. */
export const KURVE_AUS = 'cubic-bezier(0.4, 0, 1, 1)';

/** Millisekunden. Der Schlüssel entspricht `--dauer-<schlüssel>` in tokens.css. */
export const DAUER = {
  druck: 120,
  schalter: 250,
  stichwort: 280,
  schliessen: 280,
  erscheinen: 300,
  aufklappen: 400,
  einblenden: 450,
  'panel-auf': 500,
  'panel-zu': 450,
  weg: 900,
  flug: 1100,
  rueckflug: 1000,
  pop: 420,
  ring: 900,
  umdrehung: 2100,
} as const;
