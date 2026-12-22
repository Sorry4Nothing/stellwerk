import { useEffect, useId, useRef, type ReactNode } from 'react';
import { createPortal } from 'react-dom';

const FOKUSSIERBAR =
  'a[href], button:not(:disabled), input:not(:disabled), select:not(:disabled), textarea:not(:disabled), [tabindex]:not([tabindex="-1"])';

interface DialogProps {
  offen: boolean;
  onSchliessen: () => void;
  titel: string;
  children: ReactNode;
}

/**
 * Modaler Dialog: Fokus springt hinein, Tab bleibt drin (Fokusfalle), Escape und
 * Klick auf den Hintergrund schliessen, danach kehrt der Fokus zurück.
 */
export function Dialog({ offen, onSchliessen, titel, children }: DialogProps) {
  const titelId = useId();
  const panel = useRef<HTMLDivElement>(null);
  const schliessen = useRef(onSchliessen);
  useEffect(() => {
    schliessen.current = onSchliessen;
  });

  useEffect(() => {
    if (!offen) return;
    const vorher = document.activeElement as HTMLElement | null;
    document.body.classList.add('dialog-offen');
    const el = panel.current;
    (el?.querySelector<HTMLElement>(FOKUSSIERBAR) ?? el)?.focus();

    function taste(e: KeyboardEvent) {
      if (e.key === 'Escape') {
        e.preventDefault();
        schliessen.current();
        return;
      }
      if (e.key !== 'Tab' || !el) return;
      const liste = [...el.querySelectorAll<HTMLElement>(FOKUSSIERBAR)];
      const erstes = liste[0];
      const letztes = liste[liste.length - 1];
      if (!erstes || !letztes) {
        e.preventDefault();
        return;
      }
      const aktiv = document.activeElement;
      if (e.shiftKey && (aktiv === erstes || !el.contains(aktiv))) {
        e.preventDefault();
        letztes.focus();
      } else if (!e.shiftKey && (aktiv === letztes || !el.contains(aktiv))) {
        e.preventDefault();
        erstes.focus();
      }
    }
    document.addEventListener('keydown', taste);
    return () => {
      document.removeEventListener('keydown', taste);
      document.body.classList.remove('dialog-offen');
      vorher?.focus();
    };
  }, [offen]);

  if (!offen) return null;
  return createPortal(
    <div
      className="dialog-hintergrund"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onSchliessen();
      }}
    >
      <div ref={panel} className="dialog" role="dialog" aria-modal="true" aria-labelledby={titelId} tabIndex={-1}>
        <h2 id={titelId}>{titel}</h2>
        {children}
      </div>
    </div>,
    document.body,
  );
}

/** Zeile mit den Knöpfen am Ende eines Dialogs. */
export function DialogAktionen({ children }: { children: ReactNode }) {
  return <div className="dialog-aktionen">{children}</div>;
}
