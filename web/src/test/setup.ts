import '@testing-library/jest-dom/vitest';
import { afterEach } from 'vitest';
import { cleanup, configure } from '@testing-library/react';

// jsdom kann nicht scrollen und meldet sonst bei jedem Seitenwechsel einen Fehler.
window.scrollTo = () => undefined;

afterEach(() => {
  cleanup();
  sessionStorage.clear();
  localStorage.clear();
});

// Eine Sekunde (Vorgabe) reicht nicht, wenn mehrere Testläufe den Rechner auslasten.
configure({ asyncUtilTimeout: 4000 });
