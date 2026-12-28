// Die Reiter «Person», «Lebenslauf, Seite 1», «Lebenslauf, Seite 2» und «Brief». Reihenfolge und Spalten wie auf dem Papier.
import type { AngabenEintrag, AngabenGruppe, BriefBeispiel } from '../../api';
import { Eingabe, Liste, ZahlEingabe } from './Formular';
import { LEERER_EINTRAG, type Pfad } from './logik';

const P = 'person';
const L = 'lebenslauf';

export function Person() {
  return (
    <div className="an-schmal an-paare">
      <Eingabe pfad={[P, 'name']} label="Name" />
      <Eingabe pfad={[P, 'beruf']} label="Beruf" />
      <Eingabe pfad={[P, 'schwerpunkt']} label="Schwerpunkt" />
      <Eingabe pfad={[P, 'geboren']} label="Geburtsdatum" />
      <Eingabe pfad={[P, 'strasse']} label="Strasse und Nummer" />
      <Eingabe pfad={[P, 'ort']} label="PLZ und Ort" />
      <Eingabe pfad={[P, 'telefon']} label="Telefon" />
      <Eingabe pfad={[P, 'mail']} label="E-Mail" />
      <Eingabe pfad={[P, 'web']} label="Website" hinweis="Ohne https://" />
    </div>
  );
}

/** `station`: mit Zeit und Firma. Projekte zeigen beides nicht, ausser es steht schon etwas drin. */
function Eintraege({ feld, titel, einzahl, station, hinweis }: { feld: string; titel: string; einzahl: string; station?: boolean; hinweis?: string }) {
  return (
    <Liste<AngabenEintrag>
      pfad={[L, feld]}
      titel={titel}
      einzahl={einzahl}
      hinweis={hinweis}
      neu={LEERER_EINTRAG}
      ebene={2}
      kopf={(e) => ({ titel: e.titel, unter: [e.zeit, e.firma].filter(Boolean).join(', ') })}
    >
      {(p, e) => (
        <>
          <Eingabe pfad={[...p, 'titel']} label="Titel" />
          {(station || e.zeit) && <Eingabe pfad={[...p, 'zeit']} label="Zeit" hinweis={station ? 'Zum Beispiel 08/2020 – 07/2024' : undefined} />}
          {(station || e.firma) && <Eingabe pfad={[...p, 'firma']} label="Firma und Ort" />}
          <Eingabe pfad={[...p, 'text']} label="Text" zeilen={3} />
          <Eingabe pfad={[...p, 'technik']} label="Technik" />
        </>
      )}
    </Liste>
  );
}

function Rand({ feld }: { feld: string }) {
  return (
    <Liste<AngabenGruppe>
      pfad={[L, feld]}
      titel="Randspalte"
      einzahl="Abschnitt"
      neu={{ titel: '', zeilen: [['', '']] }}
      ebene={2}
      kopf={(g) => ({ titel: g.titel, unter: (g.zeilen ?? []).map((z) => z[0]).filter(Boolean).join(', ') })}
    >
      {(p) => (
        <>
          <Eingabe pfad={[...p, 'titel']} label="Titel" />
          <Liste<[string, string]> pfad={[...p, 'zeilen']} titel="Zeilen" einzahl="Zeile" neu={['', '']} ebene={4}>
            {(z) => (
              <>
                <Eingabe pfad={[...z, 0]} label="Bezeichnung" />
                <Eingabe pfad={[...z, 1]} label="Text" zeilen={2} />
              </>
            )}
          </Liste>
        </>
      )}
    </Liste>
  );
}

export function Seite1() {
  return (
    <div className="an-spalten">
      <div className="an-spalte">
        <Eintraege feld="projekte" titel="Projekte" einzahl="Projekt" />
        <Eintraege feld="beruf" titel="Berufserfahrung" einzahl="Station" station />
        <Eingabe pfad={[L, 'abschluss']} label="Abschluss" hinweis="Steht über der Ausbildung." />
        <Eintraege feld="ausbildung" titel="Ausbildung" einzahl="Ausbildung" station />
      </div>
      <Rand feld="rand_1" />
    </div>
  );
}

export function Seite2() {
  return (
    <div className="an-spalten">
      <div className="an-spalte">
        <Eingabe pfad={[L, 'homelab_text']} label="Homelab, Einleitung" zeilen={3} />
        <Eintraege feld="homelab" titel="Homelab" einzahl="Eintrag" />
        <Eintraege feld="weitere_projekte" titel="Weitere Projekte" einzahl="Projekt" />
        <Eintraege feld="freizeit" titel="Freizeit und Ehrenamt" einzahl="Eintrag" station />
      </div>
      <Rand feld="rand_2" />
    </div>
  );
}

function Texte({ pfad, titel, einzahl, hinweis, zeilen }: { pfad: Pfad; titel: string; einzahl: string; hinweis?: string; zeilen?: number }) {
  return (
    <Liste<string> pfad={pfad} titel={titel} einzahl={einzahl} hinweis={hinweis} neu="">
      {(p, _, nr) => <Eingabe pfad={p} label={`${einzahl} ${nr}`} labelVersteckt zeilen={zeilen} />}
    </Liste>
  );
}

/** In der Reihenfolge des Briefs: Einstieg, Beispiel, Werdegang, Schluss, Gruss. */
export function Brief() {
  return (
    <div className="an-schmal an-spalte">
      <section className="an-block" aria-labelledby="an-einstieg">
        <h2 id="an-einstieg">Einstieg</h2>
        <p className="an-leise">Den Einstieg schreibt das lokale Modell für jede Stelle neu. Auftrag und Muster geben ihm Inhalt und Ton vor.</p>
        <Eingabe pfad={['einstieg', 'auftrag']} label="Auftrag" zeilen={4} />
        <Texte pfad={['einstieg', 'muster']} titel="Muster für den Einstieg" einzahl="Muster" zeilen={3} />
      </section>

      <section className="an-block" aria-labelledby="an-beispiele">
        <h2 id="an-beispiele">Beispiele</h2>
        <p className="an-leise">Fester Text. Das Modell wählt das Beispiel, das am besten zur Stelle passt, und ändert nichts daran.</p>
        <Liste<BriefBeispiel> pfad={['beispiele']} titel="Beispiele zur Auswahl" einzahl="Beispiel" neu={{ id: '', wann: '', text: '' }} kopf={(b) => ({ titel: b.wann || b.id, unter: b.text })}>
          {(p) => (
            <>
              <Eingabe pfad={[...p, 'id']} label="Kurzname" hinweis="Ein Wort, das kein anderes Beispiel hat." />
              <Eingabe pfad={[...p, 'wann']} label="Passt zu" />
              <Eingabe pfad={[...p, 'text']} label="Text" zeilen={5} />
            </>
          )}
        </Liste>
      </section>

      <section className="an-block" aria-labelledby="an-werdegang">
        <h2 id="an-werdegang">Werdegang</h2>
        <Eingabe pfad={['werdegang', 'text']} label="Text" zeilen={5} hinweis="Zwei Lücken müssen je einmal vorkommen: {technik} und {firmensatz}." />
        <Texte pfad={['werdegang', 'technik_erlaubt']} titel="Erlaubte Technik" einzahl="Technik" hinweis="Nur diese Texte dürfen in die Lücke {technik}." />
        <Eingabe pfad={['werdegang', 'firmensatz', 'auftrag']} label="Auftrag für den Firmensatz" zeilen={3} hinweis="Der Satz in der Lücke {firmensatz}. Ihn schreibt das Modell." />
        <Texte pfad={['werdegang', 'firmensatz', 'muster']} titel="Muster für den Firmensatz" einzahl="Muster" zeilen={2} />
      </section>

      <section className="an-block" aria-labelledby="an-schluss">
        <h2 id="an-schluss">Schluss und Gruss</h2>
        <Eingabe pfad={['schluss', 'du']} label="Schluss, wenn das Inserat duzt" zeilen={3} />
        <Eingabe pfad={['schluss', 'sie']} label="Schluss, wenn das Inserat siezt" zeilen={3} />
        <Eingabe pfad={['gruss']} label="Gruss" />
      </section>

      <section className="an-block" aria-labelledby="an-grenzen">
        <h2 id="an-grenzen">Wortgrenzen</h2>
        <div className="an-drei">
          <ZahlEingabe pfad={['regeln', 'woerter_max']} label="Ganzer Brief" />
          <ZahlEingabe pfad={['regeln', 'einstieg_woerter_max']} label="Einstieg" />
          <ZahlEingabe pfad={['regeln', 'firmensatz_woerter_max']} label="Firmensatz" />
        </div>
      </section>
    </div>
  );
}
