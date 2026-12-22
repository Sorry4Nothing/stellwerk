import { useState, type FormEvent } from 'react';
import { Logo } from '../shell/icons';
import { Button, TextFeld, useSeitentitel } from '../ui';
import { anmeldeFehlerText, useAuth } from './Auth';
import './auth.css';

export function Anmeldung() {
  useSeitentitel('Anmelden');
  const { anmelden } = useAuth();
  const [token, setToken] = useState('');
  const [fehler, setFehler] = useState('');
  const [laeuft, setLaeuft] = useState(false);

  async function absenden(e: FormEvent) {
    e.preventDefault();
    if (!token.trim()) {
      setFehler('Gib dein Zugangstoken ein.');
      return;
    }
    setLaeuft(true);
    setFehler('');
    try {
      await anmelden(token.trim());
    } catch (err) {
      setFehler(anmeldeFehlerText(err));
      setLaeuft(false);
    }
  }

  return (
    <main className="anmeldung">
      <form className="anmeldung-karte" onSubmit={absenden} noValidate>
        <div className="anmeldung-logo">
          <Logo />
        </div>
        <h1>Anmelden</h1>
        <TextFeld
          label="Zugangstoken"
          type="password"
          autoComplete="current-password"
          spellCheck={false}
          autoFocus
          value={token}
          onChange={(e) => setToken(e.target.value)}
          fehler={fehler}
          hinweis="Das Token bleibt nur in diesem Browser-Tab. Es steht nie in einer Adresse oder in einem Protokoll."
        />
        <Button type="submit" variante="primaer" disabled={laeuft}>
          {laeuft ? 'Prüfe Token' : 'Anmelden'}
        </Button>
      </form>
    </main>
  );
}
