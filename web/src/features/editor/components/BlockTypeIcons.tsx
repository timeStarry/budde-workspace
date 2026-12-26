import type { SlashCommandId } from './editorCommands';

/**
 * Cohesive 16x16 pixel-aligned SVG icon series for editor slash commands,
 * block-type converters, and drag handles.
 * Matches Budde's rounded 1.5px stroke language (same craft baseline as ShieldIcon).
 */
export function BlockTypeIcon({
  id,
  size = 15,
  className,
}: {
  id: SlashCommandId;
  size?: number;
  className?: string;
}) {
  const props = {
    width: size,
    height: size,
    viewBox: '0 0 16 16',
    fill: 'none',
    stroke: 'currentColor',
    strokeWidth: 1.5,
    strokeLinecap: 'round' as const,
    strokeLinejoin: 'round' as const,
    'aria-hidden': true as const,
    className,
  };

  switch (id) {
    case 'paragraph':
      return (
        <svg {...props}>
          <path d="M3.5 4h9M8 4v8.5M6 12.5h4" />
        </svg>
      );
    case 'h1':
      return (
        <svg {...props}>
          <path d="M2.5 3.5v9M7.5 3.5v9M2.5 8h5" />
          <path d="M11 6l1.75-1.5V12.5M11.25 12.5h3" />
        </svg>
      );
    case 'h2':
      return (
        <svg {...props}>
          <path d="M2.25 3.5v9M7.25 3.5v9M2.25 8h5" />
          <path d="M10.25 6.2c0-1 .8-1.7 1.85-1.7 1 0 1.8.65 1.8 1.6 0 .85-.55 1.4-1.4 2.15l-2.3 2.1v.65h3.8" />
        </svg>
      );
    case 'h3':
      return (
        <svg {...props}>
          <path d="M2.25 3.5v9M7.25 3.5v9M2.25 8h5" />
          <path d="M10.3 5.2c.35-.45.9-.7 1.6-.7 1.05 0 1.85.6 1.85 1.5 0 .75-.48 1.3-1.25 1.45.88.15 1.4.72 1.4 1.55 0 1.05-.88 1.7-2 1.7-.78 0-1.4-.3-1.75-.75" />
        </svg>
      );
    case 'ol':
      return (
        <svg {...props}>
          <path d="M7 4.5h6.5M7 8h6.5M7 11.5h6.5" />
          <path d="M2.5 4.2l1-.7v2.8M2.5 6.3h2" strokeWidth={1.35} />
          <path d="M2.5 10c0-.45.38-.8.88-.8s.87.35.87.75c0 .4-.32.65-.82 1.05l-.95.8h1.82" strokeWidth={1.35} />
        </svg>
      );
    case 'ul':
      return (
        <svg {...props}>
          <path d="M6.5 4.5h7M6.5 8h7M6.5 11.5h7" />
          <circle cx="3.2" cy="4.5" r="1.05" fill="currentColor" stroke="none" />
          <circle cx="3.2" cy="8" r="1.05" fill="currentColor" stroke="none" />
          <circle cx="3.2" cy="11.5" r="1.05" fill="currentColor" stroke="none" />
        </svg>
      );
    case 'task':
      return (
        <svg {...props}>
          <rect x="2.5" y="2.5" width="11" height="11" rx="2.75" />
          <path d="M5.5 8.1l1.8 1.8 3.35-3.55" />
        </svg>
      );
    case 'code':
      return (
        <svg {...props}>
          <path d="M5.4 5L2.4 8l3 3M10.6 5l3 3-3 3M9.1 3.5L6.9 12.5" />
        </svg>
      );
    case 'quote':
      return (
        <svg {...props}>
          <path d="M3.25 3.5v9" strokeWidth={2} />
          <path d="M6.75 5.2h6.5M6.75 8h5.2M6.75 10.8h3.8" />
        </svg>
      );
    case 'hr':
      return (
        <svg {...props}>
          <path d="M2.5 8h11" />
          <path d="M2.5 6.2v3.6M13.5 6.2v3.6" strokeOpacity={0.45} strokeWidth={1.25} />
        </svg>
      );
    case 'table':
      return (
        <svg {...props}>
          <rect x="2.5" y="2.75" width="11" height="10.5" rx="2" />
          <path d="M2.5 6.5h11M8 6.5v6.75" />
        </svg>
      );
    case 'callout':
      return (
        <svg {...props}>
          <rect x="2.5" y="2.5" width="11" height="11" rx="3" />
          <path d="M8 5.4v3.4" strokeWidth={1.65} />
          <circle cx="8" cy="11.2" r="0.85" fill="currentColor" stroke="none" />
        </svg>
      );
    case 'toggle':
      return (
        <svg {...props}>
          <path d="M3.2 4.3l2.6 2.1-2.6 2.1z" fill="currentColor" stroke="none" />
          <path d="M7.5 6.4h6M5.2 10.2h8.3M5.2 12.8h5.8" />
        </svg>
      );
    case 'image':
      return (
        <svg {...props}>
          <rect x="2.25" y="2.75" width="11.5" height="10.5" rx="2.25" />
          <circle cx="5.7" cy="6.1" r="1.15" />
          <path d="M2.9 11.4l3.15-3.15a.8.8 0 0 1 1.15 0L9.2 10.25l1.35-1.35a.8.8 0 0 1 1.15 0l1.65 1.8" />
        </svg>
      );
    case 'artifact':
      return (
        <svg {...props}>
          <rect x="2.25" y="2.75" width="11.5" height="10.5" rx="2.25" />
          <path d="M2.25 5.85h11.5" />
          <path d="M6.4 8.2L4.9 9.7l1.5 1.5M9.6 8.2l1.5 1.5-1.5 1.5" strokeWidth={1.35} />
        </svg>
      );
    case 'mermaid':
      return (
        <svg {...props}>
          <rect x="5.5" y="2.25" width="5" height="3.2" rx="1" />
          <rect x="2" y="10.55" width="4.8" height="3.2" rx="1" />
          <rect x="9.2" y="10.55" width="4.8" height="3.2" rx="1" />
          <path d="M8 5.45v2.35M4.4 10.55V8.6a.8.8 0 0 1 .8-.8h5.6a.8.8 0 0 1 .8.8v1.95" strokeWidth={1.35} />
        </svg>
      );
    case 'canvas':
      return (
        <svg {...props}>
          <rect x="2.25" y="2.75" width="5.2" height="5.2" rx="1.25" />
          <circle cx="11.2" cy="5.35" r="2.5" />
          <path d="M3.2 13.25l3.2-3.4 3.2 3.4z" />
          <path d="M10.4 10.4h3.3v2.85h-3.3z" />
        </svg>
      );
    case 'wikilink':
      return (
        <svg {...props}>
          <path d="M6.5 9.5l3-3" />
          <path d="M5.2 6.8L3.8 8.2a2.5 2.5 0 0 0 3.5 3.5l1.4-1.4" />
          <path d="M10.8 9.2l1.4-1.4a2.5 2.5 0 0 0-3.5-3.5L7.3 5.7" />
        </svg>
      );
    case 'secret':
      return (
        <svg {...props}>
          <rect x="3" y="7" width="10" height="6.5" rx="2" />
          <path d="M5.25 7V5.25a2.75 2.75 0 0 1 5.5 0V7" />
          <circle cx="8" cy="10.25" r="0.85" fill="currentColor" stroke="none" />
        </svg>
      );
    default:
      return (
        <svg {...props}>
          <path d="M3.5 4h9M8 4v8.5" />
        </svg>
      );
  }
}
