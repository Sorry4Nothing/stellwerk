import type { ReactNode } from 'react';

interface Props {
  /** z. B. «404» */
  code?: string;
  titel: string;
  text?: string;
  /** «ende»: Abzweig endet am Prellbock (Seite fehlt), «ring»: Stelle fehlt. */
  gleis?: 'ende' | 'ring';
  /** Knöpfe, z. B. <ButtonLink to="/stellen" variante="primaer">Zu den Stellen</ButtonLink> */
  aktionen?: ReactNode;
}

/** Ganze Seite für 404 und Fehler, mit dem Gleis aus dem Design. */
export function Fehlerseite({ code, titel, text, gleis = 'ende', aktionen }: Props) {
  return (
    <div className="fehlerseite">
      <svg className="gleis" viewBox="0 0 800 200" aria-hidden="true" fill="none" strokeWidth="7" strokeLinecap="round">
        <path className="gleis-hauptgleis" d="M0 170H800" />
        <path className="gleis-abzweig" d="M210 170L290 60H560" />
        {gleis === 'ende' ? (
          <path className="gleis-abzweig" d="M560 30V90" />
        ) : (
          <circle className="gleis-abzweig" cx="572" cy="60" r="14" />
        )}
      </svg>
      <div className="fehlerseite-inhalt">
        {code && <p className="fehlerseite-code">{code}</p>}
        <div className="fehlerseite-text">
          <h1>{titel}</h1>
          {text && <p>{text}</p>}
          {aktionen && <div className="fehlerseite-aktionen">{aktionen}</div>}
        </div>
      </div>
    </div>
  );
}
