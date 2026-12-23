interface Props {
  /** Grund des Vorfilters, z. B. «IT, aber kein Stichwort». Leer: nur das Wort «Vorbehalt». */
  grund?: string;
}

/**
 * Warnzeichen, Wort «Vorbehalt» und Grund als Text. Die Stelle bleibt in der Liste, aber der Vorfilter war
 * nicht sicher: nie nur Farbe oder Zeichen. Das Zeichen ist für Screenreader verborgen, der Text trägt alles.
 */
export function Vorbehalt({ grund }: Props) {
  return (
    <span className="vorbehalt">
      <svg className="vorbehalt-zeichen" viewBox="0 0 20 20" width="16" height="16" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <path d="M10 3 18 17H2L10 3Z" />
        <path d="M10 8.5v4M10 14.8v.1" />
      </svg>
      <span>{grund ? `Vorbehalt: ${grund}` : 'Vorbehalt'}</span>
    </span>
  );
}
