import { useId } from 'react';

/**
 * Canonical inline SVG brand mark for Budde Workspace (Symmetric Bud-Spine).
 * Automatically switches to the optical small-size geometry (wider spine channel & fuller leaf margins)
 * at <= 26px so tabbar badges stay crisp on 1x and HiDPI screens.
 * Master source files: web/brand/budde-mark.svg & web/brand/budde-mark-small.svg
 */
export function BuddeBrandMark({
  size = 22,
  className,
}: {
  size?: number;
  className?: string;
}) {
  const uid = useId().replace(/[^a-zA-Z0-9_-]/g, '');
  const isSmall = size <= 26;

  if (isSmall) {
    return (
      <svg
        width={size}
        height={size}
        viewBox="0 0 64 64"
        fill="none"
        aria-hidden="true"
        className={className}
        style={{ display: 'block', flexShrink: 0 }}
      >
        <rect width="64" height="64" rx="16" fill="#171C27" />
        <rect x="1" y="1" width="62" height="62" rx="15" stroke="#FFFFFF" strokeOpacity="0.14" strokeWidth="2" />
        <path
          d="M10.5 15.5C10.5 13.0147 12.5147 11 15 11H17.6C24.2274 11 29.6 16.3726 29.6 23V50C29.6 51.6569 28.2569 53 26.6 53H25C16.9919 53 10.5 46.5081 10.5 38.5V15.5Z"
          fill="#FFFFFF"
        />
        <path
          d="M53.5 15.5C53.5 13.0147 51.4853 11 49 11H46.4C39.7726 11 34.4 16.3726 34.4 23V50C34.4 51.6569 35.7431 53 37.4 53H39C47.0081 53 53.5 46.5081 53.5 38.5V15.5Z"
          fill="#4C88FF"
        />
      </svg>
    );
  }

  const plateGradId = `budde-plate-${uid}`;
  const blueGradId = `budde-blue-${uid}`;

  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 64 64"
      fill="none"
      aria-hidden="true"
      className={className}
      style={{ display: 'block', flexShrink: 0 }}
    >
      <defs>
        <linearGradient id={plateGradId} x1="8" y1="4" x2="56" y2="60" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor="#1E2432" />
          <stop offset="100%" stopColor="#121620" />
        </linearGradient>
        <linearGradient id={blueGradId} x1="34" y1="13" x2="52" y2="51" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor="#609BFF" />
          <stop offset="100%" stopColor="#2962EB" />
        </linearGradient>
      </defs>
      <rect width="64" height="64" rx="16" fill={`url(#${plateGradId})`} />
      <rect x="0.75" y="0.75" width="62.5" height="62.5" rx="15.25" stroke="#FFFFFF" strokeOpacity="0.12" strokeWidth="1.5" />
      <path
        d="M12 17C12 14.7909 13.7909 13 16 13H18.7C25.0513 13 30.2 18.1487 30.2 24.5V48.2C30.2 49.7464 28.9464 51 27.4 51H26C18.268 51 12 44.732 12 37V17Z"
        fill="#FFFFFF"
      />
      <path
        d="M52 17C52 14.7909 50.2091 13 48 13H45.3C38.9487 13 33.8 18.1487 33.8 24.5V48.2C33.8 49.7464 35.0536 51 36.6 51H38C45.732 51 52 44.732 52 37V17Z"
        fill={`url(#${blueGradId})`}
      />
    </svg>
  );
}
