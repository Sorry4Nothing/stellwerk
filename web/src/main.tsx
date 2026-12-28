import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { createBrowserRouter } from 'react-router';
import { RouterProvider } from 'react-router/dom';
import './styles/tokens.css';
import './styles/base.css';
import { App } from './App';
import { ToastProvider } from './ui';

const wurzel = document.getElementById('root');
if (!wurzel) throw new Error('#root fehlt');

// Die Routen stehen in App.tsx. Diese Form des Routers kann einen Seitenwechsel anhalten (UngespeichertWarnung).
const router = createBrowserRouter([{ path: '*', element: <App /> }]);

createRoot(wurzel).render(
  <StrictMode>
    <ToastProvider>
      <RouterProvider router={router} />
    </ToastProvider>
  </StrictMode>,
);
