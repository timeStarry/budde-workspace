import { useCallback, useEffect, useState } from 'react';
import { BrowserRouter, Navigate, Route, Routes, useLocation } from 'react-router';
import { authApi } from '../shared/api/endpoints';
import { setUnauthorizedHandler } from '../shared/api/client';
import { ToastHost } from '../shared/ui/Toast';
import { SetupPage } from '../features/auth/SetupPage';
import { LoginPage } from '../features/auth/LoginPage';
import { applyColorSchemeToDom, useLayoutStore } from './stores/layoutStore';
import { AppShell } from './AppShell';
import './layout/workbench.css';

type AuthGateState = 'loading' | 'uninitialized' | 'unauthenticated' | 'authenticated';

function AuthGate() {
  const location = useLocation();
  const [authState, setAuthState] = useState<AuthGateState>('loading');
  const themeScheme = useLayoutStore((s) => s.themeScheme);
  const themeId = useLayoutStore((s) => s.themeId);

  useEffect(() => {
    applyColorSchemeToDom(themeScheme, themeId);
  }, [themeScheme, themeId]);

  const bootstrapAuth = useCallback(async () => {
    try {
      const status = await authApi.status();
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

  useEffect(() => {
    setUnauthorizedHandler(() => setAuthState('unauthenticated'));
    void bootstrapAuth();
    return () => setUnauthorizedHandler(null);
  }, [bootstrapAuth]);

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
        <Route path="/login" element={<LoginPage onAuthenticated={() => setAuthState('authenticated')} />} />
        <Route path="/setup" element={<Navigate to="/login" replace />} />
        <Route path="*" element={<Navigate to={`/login?returnTo=${returnTo}`} replace />} />
      </Routes>
    );
  }

  return (
    <Routes>
      <Route path="/setup" element={<Navigate to="/" replace />} />
      <Route path="/login" element={<Navigate to="/" replace />} />
      <Route path="/w/:spaceSlug/lifecycle" element={<AppShell onLoggedOut={() => setAuthState('unauthenticated')} />} />
      <Route path="/w/:spaceSlug/inbox" element={<AppShell onLoggedOut={() => setAuthState('unauthenticated')} />} />
      <Route path="/w/:spaceSlug/sync" element={<AppShell onLoggedOut={() => setAuthState('unauthenticated')} />} />
      <Route path="/w/:spaceSlug/n/:nodeId" element={<AppShell onLoggedOut={() => setAuthState('unauthenticated')} />} />
      <Route path="/w/:spaceSlug" element={<AppShell onLoggedOut={() => setAuthState('unauthenticated')} />} />
      <Route path="*" element={<AppShell onLoggedOut={() => setAuthState('unauthenticated')} />} />
    </Routes>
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
