import type { VersandModus } from '../../api';

/** Warum gerade nichts verschickt wird, oder dass alles nur ein Test ist. Bei «ein» steht nichts. */
export function ModusHinweis({ modus, eingerichtet }: { modus: VersandModus; eingerichtet: boolean }) {
  if (modus === 'aus') {
    return (
      <p className="vs-modus">
        <strong>Der Versand ist ausgeschaltet.</strong> Prüfen geht, verschicken nicht. Mit STELLWERK_VERSAND auf dem Server schaltest du ihn ein.
      </p>
    );
  }
  if (!eingerichtet) {
    return (
      <p className="vs-modus">
        <strong>Die Zugangsdaten für den Mail-Server fehlen.</strong> Prüfen geht, verschicken erst, wenn sie auf dem Server eingetragen sind.
      </p>
    );
  }
  if (modus === 'test') {
    return (
      <p className="vs-modus">
        <strong>Testbetrieb:</strong> Die Mail geht nur an deine eigene Adresse. Die Firma bekommt nichts.
      </p>
    );
  }
  return null;
}
