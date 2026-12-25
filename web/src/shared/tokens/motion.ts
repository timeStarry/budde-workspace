export const MOTION_DURATION_MS = {
  instant: 0,
  press: 100,
  micro: 140,
  popover: 160,
  panel: 180,
  modal: 200,
  diffSettle: 1200,
  skeleton: 1600,
  reducedFade: 100,
} as const;

export const MOTION_EASING = {
  out: 'cubic-bezier(0.23, 1, 0.32, 1)',
  inOut: 'cubic-bezier(0.4, 0, 0.2, 1)',
  linear: 'linear',
} as const;

export function prefersReducedMotion(): boolean {
  return (
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function' &&
    window.matchMedia('(prefers-reduced-motion: reduce)').matches
  );
}

export function getScrollBehavior(): ScrollBehavior {
  return prefersReducedMotion() ? 'instant' : 'smooth';
}
