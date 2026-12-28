import { ablageLesen, beilagenLesen, beilagenSetzen, type BeilagenWahl } from '../../api';

/**
 * Nimmt angekreuzte Dateien zur bisherigen Wahl dazu oder eine wieder weg. Beides frisch gelesen: die Wahl kann sich in
 * einem anderen Fenster geändert haben, und Dateien, die nicht mehr in der Ablage liegen, nimmt der Server nicht an.
 */
export async function beilagenErgaenzen(jobId: number, dazu: readonly string[], weg?: string): Promise<BeilagenWahl> {
  const [ablage, wahl] = await Promise.all([ablageLesen(), beilagenLesen(jobId)]);
  const bisher = ablage.erreichbar ? wahl.namen.filter((n) => ablage.beilagen.some((b) => b.name === n)) : wahl.namen;
  return beilagenSetzen(
    jobId,
    [...new Set([...bisher, ...dazu])].filter((n) => n !== weg),
  );
}
