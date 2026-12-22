import { useState, type FormEvent } from 'react';
import { Button, Feld } from '../../ui';

interface Props {
  onSuchen: (text: string) => Promise<boolean>;
  sucht: boolean;
  fehler?: string;
}

/** Das einzige, was auf der leeren Karte steht: ein Adressfeld. */
export function AdresseEingeben({ onSuchen, sucht, fehler }: Props) {
  const [text, setText] = useState('');
  function absenden(e: FormEvent) {
    e.preventDefault();
    if (text.trim() && !sucht) void onSuchen(text);
  }
  return (
    <form className="karte-adresse" onSubmit={absenden}>
      <h1>Noch kein Zuhause gesetzt</h1>
      <p>Mit deiner Adresse zeige ich dir die Stellen rundherum.</p>
      <Feld
        label="Strasse und Ort"
        fehler={fehler ? `${fehler === 'Adresse nicht gefunden' ? 'Diese Adresse finde ich nicht. Prüf Strasse und Ort, zum Beispiel Dorfstrasse 12, Beispieldorf.' : fehler}` : undefined}
        hinweis="Die Adresse geht einmal an OpenStreetMap (Nominatim) und wird nur auf diesem Server gespeichert."
      >
        {(p) => <input {...p} type="text" value={text} autoComplete="off" maxLength={200} onChange={(e) => setText(e.target.value)} />}
      </Feld>
      <Button variante="primaer" type="submit" disabled={sucht || text.trim() === ''}>
        {sucht ? 'Adresse wird gesucht' : 'Adresse suchen'}
      </Button>
    </form>
  );
}
