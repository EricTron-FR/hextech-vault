import type React from "react";
import { useEffect, useMemo, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { NavLink, Navigate, Route, Routes, useLocation, useNavigate } from "react-router-dom";
import { getPending } from "./drafts";
import { CardPanel } from "./CardPanel";
import { CARD_MARK, cardStep } from "./cardhistory";
import { QuickEntry } from "./QuickEntry";
import { Search } from "./Search";
import { useSummary, useWishes } from "./api";
import { Icon } from "./icons";
import { freshNotices } from "./notices";
import { money, pct, reading, signed, trend } from "./format";
import { keepPictures, useOffline } from "./offline";
import { useCards } from "./data";
import { Scanner } from "./pages/Scanner";
import { ShellContext, useToast } from "./ui";
import { Dashboard } from "./pages/Dashboard";
import { Sets } from "./pages/Sets";
import { SetDetail } from "./pages/SetDetail";
import { Collection } from "./pages/Collection";
import { Market } from "./pages/Market";
import { Rises } from "./pages/Rises";
import { Wishlist } from "./pages/Wishlist";
import { Binders, BinderDetail } from "./pages/Binders";
import { Decks, DeckDetail } from "./pages/Decks";
import { Trades } from "./pages/Trades";
import { Products } from "./pages/Products";
import { Booster } from "./pages/Booster";
import { Profit } from "./pages/Profit";
import { Journal } from "./pages/Journal";
import { Settings } from "./pages/Settings";
import { Translate } from "./pages/Translate";
import { GamesPage } from "./pages/DeckLife";

// Each screen has its own hue, carried by its glyph: the menu reads by colour as much as by name.
const NAV: [string, string, string, string][] = [
  ["/", "Tableau de bord", "home", "var(--accent)"],
  ["/sets", "Sets", "sets", "var(--sky)"],
  ["/collection", "Collection", "collection", "var(--calm)"],
  ["/cours", "Cours", "market", "var(--up)"],
  ["/hausses", "Hausses", "rises", "var(--up)"],
  ["/gains", "Gains", "gains", "var(--accent)"],
  ["/scanner", "Scanner", "scanner", "var(--violet)"],
  ["/traduire", "Traduire", "translate", "var(--sky)"],
  ["/wishlist", "Wishlist", "wishlist", "var(--rose)"],
  ["/classeurs", "Classeurs", "binders", "var(--body)"],
  ["/decks", "Decks", "decks", "var(--violet)"],
  ["/parties", "Parties", "games", "var(--up)"],
  ["/echanges", "Échanges", "trades", "var(--sky)"],
  ["/coffrets", "Coffrets", "boxes", "var(--order)"],
  ["/journal", "Journal", "journal", "var(--muted)"],
  ["/reglages", "Réglages", "settings", "var(--muted)"],
];
// On a phone the scanner is one thumb away; the market view moves under "Plus".
const TABS = [NAV[0], NAV[1], NAV[2], NAV.find(([to]) => to === "/scanner")!];
// Reached by the search and from their parent screen, without a line of their own in the menu.
const SCREENS: typeof NAV = [...NAV, ["/booster", "Ouvrir un booster", "boxes", "var(--order)"]];

function SideValue() {
  const s = useSummary().data;
  if (!s || s.count === 0) return null;
  return (
    <div className="side-value">
      <span className="num big">{money(s.totalCents)}</span>
      <span className={`num ${trend(s.market1)}`}>
        {signed(s.market1)} {s.pct1 !== 0 && pct(s.pct1)}
      </span>
    </div>
  );
}

export function App() {
  // The open card lives in the address (?c=ogn-001) so that a page can be reloaded or shared as it is.
  const [selected, setSelected] = useState<string | null>(() => new URLSearchParams(window.location.search).get("c"));
  // Opening a card adds a step to the history, so that the phone's back gesture closes the card instead of leaving the page.
  const select = (key: string | null) => {
    const open = new URLSearchParams(window.location.search).get("c");
    const own = open !== null && window.history.state?.[CARD_MARK] === open;
    const step = cardStep(open, key, own); // read from the address, not from state: the Escape handler holds an older select
    setSelected(key);
    if (step === "back") return window.history.back(); // the popstate below finishes the closing
    const url = new URL(window.location.href);
    if (key) url.searchParams.set("c", key);
    else url.searchParams.delete("c");
    if (step === "push") window.history.pushState({ ...window.history.state, [CARD_MARK]: key }, "", url);
    else window.history.replaceState({ ...window.history.state, [CARD_MARK]: own && key ? key : undefined }, "", url);
  };
  useEffect(() => {
    const onPop = () => setSelected(new URLSearchParams(window.location.search).get("c"));
    window.addEventListener("popstate", onPop);
    return () => window.removeEventListener("popstate", onPop);
  }, []);
  const [quick, setQuick] = useState(() => window.location.hash === "#saisie");
  const [more, setMore] = useState(false);
  const [search, setSearch] = useState(false);
  const toast = useToast();
  const location = useLocation();
  const notices = freshNotices(useWishes().data).length;

  useEffect(() => setMore(false), [location.pathname]);

  // "/" or "a" opens the quick entry from anywhere, unless a field is being typed in.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement | null;
      const typing = t && (t.tagName === "INPUT" || t.tagName === "TEXTAREA" || t.tagName === "SELECT" || t.isContentEditable);
      if (e.key === "Escape" && !quick && !search) select(null);
      // Ctrl+K or ⌘K searches from anywhere, even from a field; a bare "k" does when nothing is being typed.
      if (e.key.toLowerCase() === "k" && (e.metaKey || e.ctrlKey || !typing) && !e.altKey) {
        e.preventDefault();
        setSearch(true);
        return;
      }
      if (typing || e.metaKey || e.ctrlKey || e.altKey) return;
      if (e.key === "/" || e.key === "a") {
        e.preventDefault();
        setQuick(true);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [quick, search]);

  // Leaving the scanner while cards wait in its list is asked first. The list is kept either way.
  const [leave, setLeave] = useState<string | null>(null);
  const go = useNavigate();
  const leaving = (e: React.MouseEvent, to: string) => {
    if (location.pathname !== "/scanner" || to === "/scanner" || getPending() === 0) return;
    e.preventDefault();
    setLeave(to);
  };

  // The panel stays a moment after its card is let go, the time to leave instead of vanishing.
  const [panel, setPanel] = useState<string | null>(selected);
  const [closing, setClosing] = useState(false);
  useEffect(() => {
    if (selected) {
      setPanel(selected);
      setClosing(false);
      return;
    }
    setClosing(true);
    const t = setTimeout(() => (setPanel(null), setClosing(false)), 280);
    return () => clearTimeout(t);
  }, [selected]);

  // Away from home the app shows what the phone kept; at home it has the thumbnails kept for then.
  const offline = useOffline();
  const { cards } = useCards();
  // While kept data is shown, the Raspberry is asked again every few seconds and whenever the network or the screen
  // comes back: the banner leaves by itself as soon as it answers (after a restart, say), without reloading the page.
  const client = useQueryClient();
  useEffect(() => {
    if (!offline) return;
    const again = () => void client.invalidateQueries();
    const timer = setInterval(again, 10_000);
    window.addEventListener("online", again);
    document.addEventListener("visibilitychange", again);
    return () => {
      clearInterval(timer);
      window.removeEventListener("online", again);
      document.removeEventListener("visibilitychange", again);
    };
  }, [offline, client]);
  useEffect(() => {
    if (cards.length > 0) keepPictures(cards);
  }, [cards.length]);

  const shell = useMemo(() => ({ selected, select, openQuick: () => setQuick(true), toast: toast.show }), [selected]);

  return (
    <ShellContext.Provider value={shell}>
      <div className={`app ${selected ? "with-panel" : ""}`}>
        <nav className="side">
          <div className="brand">
            <img src="/icon.svg" alt="" width="26" height="26" />
            <div>
              Hextech <span>Vault</span>
            </div>
          </div>
          {/* The scanner needs a camera held over a card: it is offered on the phone only. */}
          {NAV.filter(([to]) => to !== "/scanner").map(([to, label, glyph, hue]) => (
            <span key={to} style={{ display: "contents" }}>
              {(to === "/wishlist" || to === "/journal") && <div className="nav-sep" />}
              <NavLink to={to} end={to === "/"} onClick={(e) => leaving(e, to)} className={({ isActive }) => `nav ${isActive ? "active" : ""}`}>
                <span className="glyph" aria-hidden style={{ color: hue }}>
                  <Icon name={glyph} />
                </span>
                {label}
                {to === "/wishlist" && notices > 0 && <span className="badge num" aria-label={`${notices} sous ton prix`}>{notices}</span>}
              </NavLink>
            </span>
          ))}
          <div className="grow" />
          <SideValue />
          <button className="btn side-search" onClick={() => setSearch(true)}>
            <span className="row" style={{ gap: 8 }}>
              <Icon name="search" /> Rechercher
            </span>
            <kbd>K</kbd>
          </button>
          <button className="btn primary" onClick={() => setQuick(true)}>
            Saisie rapide <kbd style={{ color: "#14100a", borderColor: "#14100a55" }}>/</kbd>
          </button>
        </nav>

        <main className="main">
          {offline && (
            <p className="offline" role="status">
              Hors ligne : tu vois la collection telle qu'elle était le <span className="num">{reading(offline)}</span>. Ajouts, retraits et prix du jour reviendront à la maison.
            </p>
          )}
          <Routes>
            <Route path="/" element={<Dashboard />} />
            <Route path="/sets" element={<Sets />} />
            <Route path="/sets/:code" element={<SetDetail />} />
            <Route path="/collection" element={<Collection />} />
            <Route path="/cours" element={<Market />} />
            <Route path="/hausses" element={<Rises />} />
            <Route path="/scanner" element={<Scanner />} />
            <Route path="/traduire" element={<Translate />} />
            <Route path="/wishlist" element={<Wishlist />} />
            <Route path="/classeurs" element={<Binders />} />
            <Route path="/classeurs/:id" element={<BinderDetail />} />
            <Route path="/decks" element={<Decks />} />
            <Route path="/decks/:id" element={<DeckDetail />} />
            <Route path="/parties" element={<GamesPage />} />
            <Route path="/echanges" element={<Trades />} />
            <Route path="/coffrets" element={<Products />} />
            <Route path="/booster" element={<Booster />} />
            <Route path="/gains" element={<Profit />} />
            <Route path="/journal" element={<Journal />} />
            <Route path="/reglages" element={<Settings />} />
            <Route path="*" element={<Navigate to="/" replace />} />
          </Routes>
        </main>

        {panel && (
          <>
            <div className={`sheet-veil ${closing ? "out" : ""}`} onClick={() => select(null)} />
            <aside className={`panel ${closing ? "out" : ""}`}>
              <CardPanel cardKey={panel} onClose={() => select(null)} />
            </aside>
          </>
        )}

        {more && (
          <div className="more">
            <button className="btn side-search" style={{ marginBottom: 10 }} onClick={() => (setMore(false), setSearch(true))}>
              <span className="row" style={{ gap: 8 }}>
                <Icon name="search" size={18} /> Rechercher une carte
              </span>
            </button>
            {NAV.filter((n) => !TABS.includes(n)).map(([to, label, glyph, hue]) => (
              <NavLink key={to} to={to} onClick={(e) => leaving(e, to)} className={({ isActive }) => `nav ${isActive ? "active" : ""}`}>
                <span className="glyph" aria-hidden style={{ color: hue }}>
                  <Icon name={glyph} size={20} />
                </span>
                {label}
                {to === "/wishlist" && notices > 0 && <span className="badge num" aria-label={`${notices} sous ton prix`}>{notices}</span>}
              </NavLink>
            ))}
          </div>
        )}
        <nav className="tabs">
          {TABS.map(([to, label, glyph, hue]) => (
            <NavLink key={to} to={to} end={to === "/"} onClick={(e) => leaving(e, to)} className={({ isActive }) => (isActive && !more ? "active" : "")}>
              <span className="glyph" style={{ color: hue }}>
                <Icon name={glyph} size={21} />
              </span>
              {label === "Tableau de bord" ? "Accueil" : label}
            </NavLink>
          ))}
          <button onClick={() => setQuick(true)}>
            <span className="glyph" style={{ color: "var(--accent)" }}>
              <Icon name="add" size={21} />
            </span>
            Saisie
          </button>
          <button onClick={() => setMore((m) => !m)} className={more ? "active" : ""}>
            <span className="glyph"><Icon name="more" size={21} />{notices > 0 && <span className="dot" aria-label="Cartes sous ton prix dans la wishlist" />}</span>
            Plus
          </button>
        </nav>
      </div>
      {quick && <QuickEntry onClose={() => setQuick(false)} />}
      {search && <Search screens={SCREENS} onClose={() => setSearch(false)} />}
      {leave !== null && (
        <div className="veil" onMouseDown={(e) => e.target === e.currentTarget && setLeave(null)}>
          <div className="modal" role="alertdialog" aria-label="Quitter le scanner">
            <header>
              <h1>Quitter le scanner ?</h1>
            </header>
            <div className="body">
              <p style={{ margin: 0 }}>
                <strong className="num">{getPending()}</strong> cartes scannées ne sont pas encore dans la collection. La liste est gardée : tu la retrouveras en revenant sur le scanner.
              </p>
              <div className="row wrap">
                <button className="btn primary" onClick={() => setLeave(null)} autoFocus>
                  Rester sur le scanner
                </button>
                <button className="btn" onClick={() => (go(leave), setLeave(null))}>
                  Quitter quand même
                </button>
              </div>
            </div>
          </div>
        </div>
      )}
      {toast.node}
    </ShellContext.Provider>
  );
}
