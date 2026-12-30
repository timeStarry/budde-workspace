import { lazy, Suspense, useCallback, useEffect, useState } from 'react';
import { BrowserRouter, Navigate, Route, Routes, useLocation } from 'react-router';
import { useQueryClient } from '@tanstack/react-query';
import { authApi } from '../shared/api/endpoints';
import type { AuthStatusResponse } from '../shared/api/types';
import { setCsrfToken, setUnauthorizedHandler } from '../shared/api/client';
import { ToastHost } from '../shared/ui/Toast';
import { SetupPage } from '../features/auth/SetupPage';
import { LoginPage } from '../features/auth/LoginPage';
import { applyColorSchemeToDom, useLayoutStore } from './stores/layoutStore';
import { useTabsStore } from './stores/tabsStore';
import './layout/workbench.css';

const AppShell = lazy(() => import('./AppShell').then((m) => ({ default: m.AppShell })));
const OAuthConsentPage = lazy(() => import('../features/oauth/OAuthConsentPage'));

type AuthGateState = 'loading' | 'uninitialized' | 'unauthenticated' | 'authenticated';

function AuthGate() {
  const location = useLocation();
  const queryClient = useQueryClient();
  const [authState, setAuthState] = useState<AuthGateState>('loading');
  const [authStatus, setAuthStatus] = useState<AuthStatusResponse | null>(null);
  const themeScheme = useLayoutStore((s) => s.themeScheme);
  const themeId = useLayoutStore((s) => s.themeId);

  useEffect(() => {
    applyColorSchemeToDom(themeScheme, themeId);
  }, [themeScheme, themeId]);

  const bootstrapAuth = useCallback(async () => {
    try {
      const status = await authApi.status();
      setAuthStatus(status);
      if (!status.initialized) {
        setAuthState('uninitialized');
        return;
      }
      if (status.authenticated === false) {
        setAuthState('unauthenticated');
        return;
      }
      const session = await authApi.session();
      if (session.user && session.csrf_token) {
        setAuthState('authenticated');
      } else {
        setAuthState('unauthenticated');
      }
    } catch {
      setAuthState('unauthenticated');
    }
  }, []);

  const handleLoggedOut = useCallback(() => {
    setCsrfToken('');
    useTabsStore.getState().clearAll();
    queryClient.clear();
    setAuthState('unauthenticated');
  }, [queryClient]);

  useEffect(() => {
    setUnauthorizedHandler(handleLoggedOut);
    void bootstrapAuth();
    return () => setUnauthorizedHandler(null);
  }, [bootstrapAuth, handleLoggedOut]);

  if (authState === 'loading') {
    return (
      <main className="auth-shell">
        <div style={{ color: 'var(--text-3-aa)', fontSize: '13px' }}>正在加载 Budde Workspace…</div>
      </main>
    );
  }

  if (authState === 'uninitialized') {
    return (
      <Routes>
        <Route path="/setup" element={<SetupPage onAuthenticated={() => setAuthState('authenticated')} />} />
        <Route path="*" element={<Navigate to="/setup" replace />} />
      </Routes>
    );
  }

  if (authState === 'unauthenticated') {
    const returnTo = encodeURIComponent(`${location.pathname}${location.search}${location.hash}`);
    return (
      <Routes>
        <Route
          path="/login"
          element={<LoginPage authStatus={authStatus} onAuthenticated={() => setAuthState('authenticated')} />}
        />
        <Route path="/setup" element={<Navigate to="/login" replace />} />
        <Route path="*" element={<Navigate to={`/login?returnTo=${returnTo}`} replace />} />
      </Routes>
    );
  }

  return (
    <Suspense
      fallback={
        <main className="auth-shell">
          <div style={{ color: 'var(--text-3-aa)', fontSize: '13px' }}>正在加载 Budde Workspace…</div>
        </main>
      }
    >
      <Routes>
        <Route path="/setup" element={<Navigate to="/" replace />} />
        <Route path="/login" element={<Navigate to="/" replace />} />
        <Route path="/oauth/consent" element={<OAuthConsentPage />} />
        <Route path="/w/:spaceSlug/lifecycle" element={<AppShell onLoggedOut={handleLoggedOut} />} />
        <Route path="/w/:spaceSlug/inbox" element={<AppShell onLoggedOut={handleLoggedOut} />} />
        <Route path="/w/:spaceSlug/sync" element={<AppShell onLoggedOut={handleLoggedOut} />} />
        <Route path="/w/:spaceSlug/n/:nodeId" element={<AppShell onLoggedOut={handleLoggedOut} />} />
        <Route path="/w/:spaceSlug" element={<AppShell onLoggedOut={handleLoggedOut} />} />
        <Route path="*" element={<AppShell onLoggedOut={handleLoggedOut} />} />
      </Routes>
    </Suspense>
  );
}

export function App() {
  return (
    <BrowserRouter>
      <AuthGate />
      <ToastHost />
    </BrowserRouter>
  );
}
