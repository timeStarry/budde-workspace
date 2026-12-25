import { createBrowserRouter, RouterProvider } from 'react-router';

function PlaceholderView({ title, subtitle }: { title: string; subtitle: string }) {
  return (
    <main className="flex min-h-dvh flex-col items-center justify-center bg-canvas px-6 text-ink-1">
      <div className="w-full max-w-md rounded-lg border border-hairline bg-elevated p-6">
        <h1 className="text-lg font-semibold text-ink-1">{title}</h1>
        <p className="mt-2 text-sm text-ink-2">{subtitle}</p>
      </div>
    </main>
  );
}

const router = createBrowserRouter([
  {
    path: '/',
    element: (
      <PlaceholderView
        title="Budde Workspace"
        subtitle="M1 Day-0 shell initialized with Precision Daylight semantic tokens."
      />
    ),
  },
  {
    path: '/setup',
    element: (
      <PlaceholderView
        title="Initial Owner Setup"
        subtitle="Connects to POST /api/v1/auth/setup when users table is empty."
      />
    ),
  },
  {
    path: '/login',
    element: (
      <PlaceholderView
        title="Sign In"
        subtitle="Owner session authentication with stateless HMAC CSRF protection."
      />
    ),
  },
  {
    path: '/w/:spaceSlug/n/:nodeId',
    element: (
      <PlaceholderView
        title="Document Workspace"
        subtitle="Canonical deep link target ready for M1 tree and editor slices."
      />
    ),
  },
]);

export function App() {
  return <RouterProvider router={router} />;
}
