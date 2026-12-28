// Zeigt Seiten in einem Daten-Router: nur er kennt `useBlocker` (UngespeichertWarnung).
import { render } from '@testing-library/react';
import type { ReactElement } from 'react';
import { createMemoryRouter } from 'react-router';
import { RouterProvider } from 'react-router/dom';
import { ToastProvider } from '../ui';

export function zeigeRouter(routen: Record<string, ReactElement>, start: string) {
  const router = createMemoryRouter(
    Object.entries(routen).map(([path, element]) => ({ path, element })),
    { initialEntries: [start] },
  );
  render(
    <ToastProvider>
      <RouterProvider router={router} />
    </ToastProvider>,
  );
  return router;
}
