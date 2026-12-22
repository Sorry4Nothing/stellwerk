import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';

export interface ToastEingabe {
  text: string;
  /** z. B. { label: 'Rückgängig', onClick: ... } */
  aktion?: { label: string; onClick: () => void };
  /** Standard 8 s; mit Aktion genug Zeit zum Reagieren. */
  dauerMs?: number;
}

interface ToastKontext {
  zeige: (t: ToastEingabe) => void;
}

const Kontext = createContext<ToastKontext | null>(null);

export function useToast(): ToastKontext {
  const k = useContext(Kontext);
  if (!k) throw new Error('useToast braucht einen ToastProvider');
  return k;
}

/** Ein Toast zugleich; ein neuer ersetzt den alten. Der Bereich ist eine Live-Region. */
export function ToastProvider({ children }: { children: ReactNode }) {
  const [toast, setToast] = useState<(ToastEingabe & { nr: number }) | null>(null);
  const zaehler = useRef(0);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);

  const schliessen = useCallback(() => {
    clearTimeout(timer.current);
    setToast(null);
  }, []);

  const zeige = useCallback(
    (t: ToastEingabe) => {
      clearTimeout(timer.current);
      setToast({ ...t, nr: ++zaehler.current });
      timer.current = setTimeout(schliessen, t.dauerMs ?? 8000);
    },
    [schliessen],
  );

  useEffect(() => () => clearTimeout(timer.current), []);
  const wert = useMemo(() => ({ zeige }), [zeige]);

  return (
    <Kontext.Provider value={wert}>
      {children}
      <div className="toast-bereich" role="status" aria-live="polite">
        {toast && (
          <div className="toast" key={toast.nr}>
            <span>{toast.text}</span>
            {toast.aktion && (
              <button
                type="button"
                onClick={() => {
                  toast.aktion?.onClick();
                  schliessen();
                }}
              >
                {toast.aktion.label}
              </button>
            )}
          </div>
        )}
      </div>
    </Kontext.Provider>
  );
}
