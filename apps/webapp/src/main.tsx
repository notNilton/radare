import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider } from '@tanstack/react-router';
import './styles.css';
import ErrorBoundary from './components/Common/ErrorBoundary';
import { queryClient } from './lib/query-client';
import { router } from './router';

// Purge any legacy PWA Service Worker & Cache Storage so reloads never serve stale app shells.
if (typeof window !== 'undefined' && 'serviceWorker' in navigator) {
  const hadController = Boolean(navigator.serviceWorker.controller);
  void navigator.serviceWorker.getRegistrations().then(async (regs) => {
    if (regs.length === 0) return;
    await Promise.all(regs.map((r) => r.unregister()));
    if ('caches' in window) {
      const keys = await caches.keys();
      await Promise.all(keys.map((k) => caches.delete(k)));
    }
    if (hadController && !sessionStorage.getItem('radare_sw_purged')) {
      sessionStorage.setItem('radare_sw_purged', '1');
      window.location.reload();
    }
  });
}

// Apply persisted theme before first render to avoid flash
const storedTheme = (() => {
  try { return JSON.parse(localStorage.getItem('theme') || '{}').state?.theme ?? 'dark'; }
  catch { return 'dark'; }
})();
document.documentElement.classList.add(storedTheme);

const rootElement = document.getElementById('root');

if (!rootElement) {
  throw new Error('Root element not found');
}

createRoot(rootElement).render(
  <StrictMode>
    <ErrorBoundary>
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    </ErrorBoundary>
  </StrictMode>,
);
