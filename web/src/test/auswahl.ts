import { screen } from '@testing-library/react';
import type { UserEvent } from '@testing-library/user-event';

/** Öffnet die Auswahl mit dem Namen `feld` per Klick und wählt den Eintrag `option` aus. */
export async function waehle(nutzer: UserEvent, feld: string | RegExp, option: string, ausschnitt: Pick<typeof screen, 'getByRole'> = screen) {
  await nutzer.click(ausschnitt.getByRole('combobox', { name: feld }));
  await nutzer.click(screen.getByRole('option', { name: option }));
}
