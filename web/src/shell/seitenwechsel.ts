import { DAUER, animiere } from '../bewegung';

/** Breite des Panels der Kartenseite: so schmal startet und endet das Panel der anderen Seiten. */
const PANEL_SCHMAL = '22rem';
const VOLL = 'inset(0px 0px 0px 0px)';
const schmal = `inset(0px calc(100% - ${PANEL_SCHMAL}) 0px 0px)`;

/** Das Panel «fährt» in der Breite: der Ausschnitt wächst oder schrumpft, die Inhalte darin bleiben stehen (kein Neu-Umbruch). */
export function fahren(panel: Element, auf: boolean, von?: string) {
  const [a, b] = auf ? [von ?? schmal, VOLL] : [von ?? VOLL, schmal];
  return animiere(panel, [{ clipPath: a }, { clipPath: b }], auf ? DAUER['panel-auf'] : DAUER['panel-zu']);
}

/** Aktueller Ausschnitt einer laufenden Fahrt, damit eine Unterbrechung von dort weiterfährt statt zu springen. */
export function ausschnitt(panel: Element): string | undefined {
  const w = getComputedStyle(panel).clipPath;
  return w && w !== 'none' ? w : undefined;
}

/** Die Inhalte kommen gestaffelt nach (40 ms Abstand). Einzelne Hüllen werden übersprungen, damit mehrere Blöcke gestaffelt werden. */
export function staffeln(wurzel: Element | null | undefined, start = 80) {
  let ziel = wurzel;
  for (let i = 0; i < 2 && ziel?.children.length === 1; i++) ziel = ziel.firstElementChild;
  return [...(ziel?.children ?? [])].slice(0, 12).map((el, i) =>
    animiere(el, [{ opacity: 0, transform: 'translateY(14px)' }, { opacity: 1, transform: 'none' }], DAUER.einblenden, {
      delay: start + i * 40,
      fill: 'backwards',
    }),
  );
}
