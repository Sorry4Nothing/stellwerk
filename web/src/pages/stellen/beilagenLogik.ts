import { ablageLesen, beilagenLesen, beilagenSetzen, type BeilagenWahl } from '../../api';

/**
 * Nimmt angekreuzte Dateien zur bisherigen Wahl dazu oder eine wieder weg. Beides frisch gelesen: die Wahl kann sich in
 * einem anderen Fenster geändert haben, und Dateien, die nicht mehr in der Ablage liegen, nimmt der Server nicht an.
 * `entfernt` nennt solche Dateien: sie waren gewählt und gehen nicht mehr mit.
 */
export async function beilagenErgaenzen(jobId: number, dazu: readonly string[], weg?: string): Promise<{ wahl: BeilagenWahl; entfernt: string[] }> {
  const [ablage, wahl] = await Promise.all([ablageLesen(), beilagenLesen(jobId)]);
  const bisher = ablage.erreichbar ? wahl.namen.filter((n) => ablage.beilagen.some((b) => b.name === n)) : wahl.namen;
  const neu = await beilagenSetzen(
    jobId,
    [...new Set([...bisher, ...dazu])].filter((n) => n !== weg),
  );
  return { wahl: neu, entfernt: wahl.namen.filter((n) => !bisher.includes(n) && n !== weg) };
}

export const entferntText = (namen: readonly string[]) => (namen.length > 0 ? `Nicht mehr in der Ablage und darum nicht mehr gewählt: ${namen.join(', ')}.` : '');
