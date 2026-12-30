import { renderToStaticMarkup } from 'react-dom/server';
import { MemoryRouter } from 'react-router';
import { describe, expect, it } from 'vitest';
import type { AuthStatusResponse } from '../../shared/api/types';
import {
  buildOIDCStartHref,
  formatOIDCError,
  LoginPage,
  resolveLoginReturnTo,
} from './LoginPage';

function renderLogin(initialEntry: string, authStatus: AuthStatusResponse, state?: unknown): string {
  return renderToStaticMarkup(
    <MemoryRouter initialEntries={[{ pathname: initialEntry.split('?')[0] ?? '/login', search: initialEntry.includes('?') ? `?${initialEntry.split('?')[1]}` : '', state }]}>
      <LoginPage onAuthenticated={() => {}} authStatus={authStatus} />
    </MemoryRouter>
  );
}

describe('LoginPage OIDC & password modes', () => {
  it('renders password-only form when OIDC is disabled', () => {
    const html = renderLogin('/login', {
      initialized: true,
      authenticated: false,
      oidc_enabled: false,
      password_login_enabled: true,
    });

    expect(html).toContain('登录 Budde Workspace');
    expect(html).toContain('id="login-email"');
    expect(html).toContain('id="login-password"');
    expect(html).not.toContain('/api/v1/auth/oidc/start');
    expect(html).not.toContain('或使用密码登录');
  });

  it('renders both primary SSO action, divider, and secondary password form when both are enabled', () => {
    const html = renderLogin('/login?returnTo=%2Foauth%2Fconsent%3Fclient_id%3Dmcp1', {
      initialized: true,
      authenticated: false,
      oidc_enabled: true,
      oidc_display_name: 'Corporate SSO',
      password_login_enabled: true,
    });

    expect(html).toContain('使用 Corporate SSO 登录');
    expect(html).toContain('href="/api/v1/auth/oidc/start?return_to=%2Foauth%2Fconsent%3Fclient_id%3Dmcp1"');
    expect(html).toContain('或使用密码登录');
    expect(html).toContain('id="login-email"');
    expect(html).toContain('id="login-password"');
  });

  it('hides email/password form and divider cleanly when password_login_enabled is false', () => {
    const html = renderLogin('/login', {
      initialized: true,
      authenticated: false,
      oidc_enabled: true,
      oidc_display_name: 'Single Sign-On',
      password_login_enabled: false,
    });

    expect(html).toContain('使用 Single Sign-On 登录');
    expect(html).toContain('href="/api/v1/auth/oidc/start"');
    expect(html).not.toContain('id="login-email"');
    expect(html).not.toContain('id="login-password"');
    expect(html).not.toContain('或使用密码登录');
    expect(html).not.toContain('<form');
  });

  it('displays clear alert banner when ?oidc_error= is present without reflecting untrusted text', () => {
    const deniedHtml = renderLogin('/login?oidc_error=identity_not_allowed', {
      initialized: true,
      authenticated: false,
      oidc_enabled: true,
      password_login_enabled: false,
    });
    expect(deniedHtml).toContain('role="alert"');
    expect(deniedHtml).toContain('当前单点登录账号无权访问此工作台');

    const unknownHtml = renderLogin('/login?oidc_error=Visit+evil.example+now', {
      initialized: true,
      authenticated: false,
      oidc_enabled: true,
      password_login_enabled: false,
    });
    expect(unknownHtml).toContain('role="alert"');
    expect(unknownHtml).toContain('单点登录验证失败，请重试');
    expect(unknownHtml).not.toContain('evil.example');
  });

  it('forwards router state.from and sanitizes unsafe return_to targets', () => {
    const fromHtml = renderLogin(
      '/login',
      {
        initialized: true,
        authenticated: false,
        oidc_enabled: true,
        password_login_enabled: false,
      },
      { from: { pathname: '/w/research/n/01ARZ3NDEKTSV4RRFFQ69G5FAV', search: '?diff=4' } }
    );
    expect(fromHtml).toContain(
      'href="/api/v1/auth/oidc/start?return_to=%2Fw%2Fresearch%2Fn%2F01ARZ3NDEKTSV4RRFFQ69G5FAV%3Fdiff%3D4"'
    );

    expect(resolveLoginReturnTo(new URLSearchParams('return_to=https://evil.example/x'))).toBe('/');
    expect(resolveLoginReturnTo(new URLSearchParams('return_to=//evil.example/x'))).toBe('/');
    expect(resolveLoginReturnTo(new URLSearchParams('return_to=/api/v1/auth/logout'))).toBe('/');
    expect(resolveLoginReturnTo(new URLSearchParams('return_to=/login?oidc_error=invalid_state'))).toBe('/');
    expect(resolveLoginReturnTo(new URLSearchParams('return_to=/oauth/authorize?client_id=c1'))).toBe(
      '/oauth/authorize?client_id=c1'
    );
    expect(buildOIDCStartHref('/')).toBe('/api/v1/auth/oidc/start');
    expect(formatOIDCError('')).toBe('');
  });
});
