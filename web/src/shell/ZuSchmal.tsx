import { Fehlerseite, useSeitentitel } from '../ui';

/** Statt der App in Fenstern unter 1024 px. Sagt, was los ist und was hilft. */
export function ZuSchmal() {
  useSeitentitel('Fenster zu schmal');
  return (
    <main className="zu-schmal">
      <Fehlerseite
        gleis="pfeil"
        titel="Das Fenster ist zu schmal"
        text="Stellwerk braucht mindestens 1024 Pixel Breite. Mach das Fenster breiter oder öffne die Seite am Computer."
      />
    </main>
  );
}
