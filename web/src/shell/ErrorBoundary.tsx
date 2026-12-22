import { Component, type ReactNode } from 'react';
import { FehlerAnsicht } from '../ui';

/** Fängt Fehler beim Zeichnen (und beim Laden einer Seite) ab und zeigt die 500er-Seite. */
export class ErrorBoundary extends Component<{ children: ReactNode }, { kaputt: boolean }> {
  state = { kaputt: false };

  static getDerivedStateFromError() {
    return { kaputt: true };
  }

  componentDidCatch(fehler: unknown) {
    // Nur in die Konsole, nichts nach aussen (SR-51).
    console.error('Darstellungsfehler', fehler);
  }

  render() {
    if (!this.state.kaputt) return this.props.children;
    return <FehlerAnsicht art="500" />;
  }
}
