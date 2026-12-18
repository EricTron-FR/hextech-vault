import type { ReactNode } from "react";

/** The menu's icons: plain line drawings, one per screen, drawn on a 24-unit grid. */
const PATHS: Record<string, ReactNode> = {
  // four panels of a dashboard
  home: (
    <>
      <rect x="3" y="3" width="8" height="10" rx="1.5" />
      <rect x="13" y="3" width="8" height="6" rx="1.5" />
      <rect x="13" y="11" width="8" height="10" rx="1.5" />
      <rect x="3" y="15" width="8" height="6" rx="1.5" />
    </>
  ),
  // stacked layers: the sets
  sets: (
    <>
      <path d="M12 3 3 8l9 5 9-5-9-5Z" />
      <path d="m3 12 9 5 9-5" />
      <path d="m3 16 9 5 9-5" />
    </>
  ),
  // two cards fanned: the collection
  collection: (
    <>
      <rect x="4" y="6" width="11" height="15" rx="2" />
      <path d="M8 6V5a2 2 0 0 1 2-2h8a2 2 0 0 1 2 2v11a2 2 0 0 1-2 2h-3" />
    </>
  ),
  // a rising line: the market
  market: (
    <>
      <path d="M3 3v16a2 2 0 0 0 2 2h16" />
      <path d="m7 15 4-5 4 3 5-7" />
    </>
  ),
  // a speech bubble with lines of text: a card told in another language
  translate: (
    <>
      <path d="M4 5h16a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1h-8l-5 4v-4H4a1 1 0 0 1-1-1V6a1 1 0 0 1 1-1z" />
      <path d="M8 9h8" />
      <path d="M8 13h5" />
    </>
  ),
  // two crossed blades: the matches played
  games: (
    <>
      <path d="M5 4l10 10" />
      <path d="M19 4L9 14" />
      <path d="M13 16l3 3" />
      <path d="M11 16l-3 3" />
      <path d="M4 20l3-3" />
      <path d="M20 20l-3-3" />
    </>
  ),
  // a frame with a line across: the scanner
  scanner: (
    <>
      <path d="M4 8V6a2 2 0 0 1 2-2h2" />
      <path d="M16 4h2a2 2 0 0 1 2 2v2" />
      <path d="M20 16v2a2 2 0 0 1-2 2h-2" />
      <path d="M8 20H6a2 2 0 0 1-2-2v-2" />
      <path d="M7 12h10" />
    </>
  ),
  wishlist: <path d="m12 3 2.7 5.6 6.1.8-4.5 4.3 1.1 6.1L12 16.9 6.6 19.8l1.1-6.1L3.2 9.4l6.1-.8L12 3Z" />,
  // an open book: the binders
  binders: (
    <>
      <path d="M12 6c-2-1.6-5-2-9-2v14c4 0 7 .4 9 2" />
      <path d="M12 6c2-1.6 5-2 9-2v14c-4 0-7 .4-9 2" />
      <path d="M12 6v14" />
    </>
  ),
  // a pile of cards seen from the side: the decks
  decks: (
    <>
      <rect x="5" y="3" width="14" height="6" rx="1.5" />
      <path d="M5 13h14" />
      <path d="M5 17h14" />
      <path d="M5 21h14" />
    </>
  ),
  trades: (
    <>
      <path d="M4 8h15" />
      <path d="m15 4 4 4-4 4" />
      <path d="M20 16H5" />
      <path d="m9 12-4 4 4 4" />
    </>
  ),
  // a sealed box
  boxes: (
    <>
      <path d="M12 3 3 7.5v9L12 21l9-4.5v-9L12 3Z" />
      <path d="m3 7.5 9 4.5 9-4.5" />
      <path d="M12 12v9" />
    </>
  ),
  // a clock turning back: the journal
  journal: (
    <>
      <path d="M4 12a8 8 0 1 0 2.5-5.8" />
      <path d="M4 4v4h4" />
      <path d="M12 8v4l3 2" />
    </>
  ),
  settings: (
    <>
      <path d="M5 7h7" />
      <path d="M16 7h3" />
      <circle cx="14" cy="7" r="2" />
      <path d="M5 17h3" />
      <path d="M12 17h7" />
      <circle cx="10" cy="17" r="2" />
    </>
  ),
  // an arrow climbing: the cards that rose
  rises: (
    <>
      <path d="m3 17 6-6 4 4 8-8" />
      <path d="M15 7h6v6" />
    </>
  ),
  // a light bulb: an idea of what to buy, or to sell
  advice: (
    <>
      <path d="M9 18h6" />
      <path d="M10 21h4" />
      <path d="M12 3a6 6 0 0 0-3.5 10.9c.6.5 1 1.2 1 2.1h5c0-.9.4-1.6 1-2.1A6 6 0 0 0 12 3Z" />
    </>
  ),
  // a coin on its way up
  gains: (
    <>
      <circle cx="12" cy="12" r="9" />
      <path d="M12 16.5v-9" />
      <path d="m8.5 11 3.5-3.5 3.5 3.5" />
    </>
  ),
  search: (
    <>
      <circle cx="11" cy="11" r="6.5" />
      <path d="m20 20-4.2-4.2" />
    </>
  ),
  add: (
    <>
      <path d="M12 5v14" />
      <path d="M5 12h14" />
    </>
  ),
  more: (
    <>
      <circle cx="5" cy="12" r="1.2" />
      <circle cx="12" cy="12" r="1.2" />
      <circle cx="19" cy="12" r="1.2" />
    </>
  ),
};

export type IconName = keyof typeof PATHS;

export function Icon({ name, size = 16 }: { name: string; size?: number }) {
  return (
    <svg className="icon" width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
      {PATHS[name]}
    </svg>
  );
}
