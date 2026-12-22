interface Props {
  anzahl: number;
  onZeigen: () => void;
}

/** Meldet Stellen, die beim Nachladen dazugekommen sind, ohne die Liste unter dir zu verschieben. Der Bereich bleibt als Live-Region stehen. */
export function NeueStellenHinweis({ anzahl, onZeigen }: Props) {
  return (
    <div className="neu-hinweis-bereich" role="status">
      {anzahl > 0 && (
        <div className="neu-hinweis">
          <span>{anzahl === 1 ? '1 neue Stelle' : `${anzahl} neue Stellen`}</span>
          <button type="button" onClick={onZeigen}>
            Neue zeigen
          </button>
        </div>
      )}
    </div>
  );
}
