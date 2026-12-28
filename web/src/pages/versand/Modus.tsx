import type { VersandModus } from '../../api';

const TEST = {
  mail: 'Die Mail geht nur an deine eigene Adresse. Die Firma bekommt nichts.',
  formular: 'Das Formular der Firma wird ausgefüllt, aber nicht abgesendet. Hat es mehrere Schritte, sieht die Firma die Angaben der früheren Schritte trotzdem.',
  beides: 'Mails gehen nur an deine eigene Adresse, Online-Formulare werden ausgefüllt, aber nicht abgesendet. Keine Firma bekommt eine Bewerbung.',
};

/** Warum gerade nichts verschickt wird, oder dass alles nur ein Test ist. Bei «ein» steht nichts. Ohne `weg` gilt der Hinweis für Mails und Formulare zusammen. */
export function ModusHinweis({ modus, eingerichtet, weg }: { modus: VersandModus; eingerichtet: boolean; weg?: 'mail' | 'formular' }) {
  if (modus === 'aus') {
    return (
      <p className="vs-modus">
        <strong>Der Versand ist ausgeschaltet.</strong> Prüfen geht, verschicken nicht. Mit STELLWERK_VERSAND auf dem Server schaltest du ihn ein.
      </p>
    );
  }
  if (!eingerichtet && weg !== 'formular') {
    return (
      <p className="vs-modus">
        <strong>Die Zugangsdaten für den Mail-Server fehlen.</strong> Prüfen geht, Mails verschicken erst, wenn sie auf dem Server eingetragen sind.
      </p>
    );
  }
  if (modus === 'test') {
    return (
      <p className="vs-modus">
        <strong>Testbetrieb:</strong> {TEST[weg ?? 'beides']}
      </p>
    );
  }
  return null;
}
