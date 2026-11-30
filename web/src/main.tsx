import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { App } from './App';
import { bootstrapSession } from './api/session';
import { I18nProvider } from './i18n';
import './styles/fonts.css';
import './styles/app.css';

// Before anything renders or routes: take the token out of the address.
bootstrapSession();

const root = document.getElementById('root');
if (root) {
  createRoot(root).render(
    <StrictMode>
      <I18nProvider>
        <App />
      </I18nProvider>
    </StrictMode>,
  );
}
