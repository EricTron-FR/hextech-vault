import { useState } from "react";
import { ApiError, api, useMetaFlags, useSets, useWatches, useWishes, useWrite, type Card, type Watch, type Wish } from "./api";
import { useCards } from "./data";
import { code, money, parseEuros, shortDay } from "./format";
import { useShell } from "./ui";

/** Wished cards that reached their price and that the owner has not read about yet. */
export const freshNotices = (wishes: Wish[] | undefined) => (wishes ?? []).filter((w) => w.alertCents !== null && !w.alertSeen);
/** Owned cards that rose to the price asked, not read about yet. */
export const freshHighs = (watches: Watch[] | undefined) => (watches ?? []).filter((w) => w.alertCents !== null && !w.alertSeen);

function NoticeBlock({ title, rows, limit, onSeen, busy }: { title: string; rows: { key: string; price: number; asked: number }[]; limit: string; onSeen: () => void; busy: boolean }) {
  const { byKey } = useCards();
  const { select } = useShell();
  return (
    <section className="block notice" role="status">
      <h2>
        {title}
        <span className="grow" />
        <button className="btn small" onClick={onSeen} disabled={busy}>
          J'ai vu
        </button>
      </h2>
      <table className="table">
        <tbody>
          {rows.map((w) => {
            const c = byKey.get(w.key);
            return (
              <tr key={w.key} className="click" onClick={() => select(w.key)}>
                <td className="num" style={{ width: 90 }}>
                  {c ? code(c.set, c.number) : w.key}
                </td>
                <td className="ellipsis" style={{ maxWidth: 220 }}>
                  {c?.name}
                </td>
                <td className="num right">{money(w.price)}</td>
                <td className="num right muted hide-s">
                  {limit} {money(w.asked)}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </section>
  );
}

/** The unread price notices of the wishlist, on top of the dashboard and of the wishlist. Nothing to tell = nothing shown. */
export function PriceNotices() {
  const fresh = freshNotices(useWishes().data);
  const seen = useWrite(api.wishesSeen);
  if (fresh.length === 0) return null;
  return (
    <NoticeBlock
      title={fresh.length === 1 ? "1 carte voulue est sous ton prix" : `${fresh.length} cartes voulues sont sous ton prix`}
      rows={fresh.map((w) => ({ key: w.key, price: w.alertCents!, asked: w.maxCents ?? 0 }))}
      limit="sous"
      onSeen={() => seen.mutate()}
      busy={seen.isPending}
    />
  );
}

/** The same for owned cards that went up to the price asked: the time to sell. */
export function HighNotices() {
  const fresh = freshHighs(useWatches().data);
  const seen = useWrite(api.watchesSeen);
  if (fresh.length === 0) return null;
  return (
    <NoticeBlock
      title={fresh.length === 1 ? "1 de tes cartes a atteint ton prix" : `${fresh.length} de tes cartes ont atteint ton prix`}
      rows={fresh.map((w) => ({ key: w.key, price: w.alertCents!, asked: w.minCents }))}
      limit="dès"
      onSeen={() => seen.mutate()}
      busy={seen.isPending}
    />
  );
}

/** In the card's page: the price from which the owner wants to be told. Empty = no alert. */
export function WatchField({ card }: { card: Card }) {
  const { toast } = useShell();
  const watch = useWatches().data?.find((w) => w.key === card.key);
  const save = useWrite((cents: number | null) => api.watch(card.key, cents));
  const [text, setText] = useState<string | null>(null);
  const shown = text ?? (watch ? (watch.minCents / 100).toFixed(2).replace(".", ",") : "");
  const commit = () => {
    if (text === null) return;
    const cents = parseEuros(text);
    setText(null);
    if (Number.isNaN(cents)) return toast("Prix invalide");
    if (cents === (watch?.minCents ?? null)) return;
    save.mutate(cents, {
      onSuccess: () => toast(cents === null ? "Alerte retirée." : "Alerte posée : tu seras prévenu quand l'offre la plus basse atteint ce prix."),
      onError: (e) => toast(e instanceof ApiError ? e.message : "Erreur"),
    });
  };
  return (
    <label className="row" style={{ justifyContent: "space-between" }}>
      <span className={watch?.alertCents != null ? "" : "muted"} style={watch?.alertCents != null ? { color: "var(--up)" } : undefined}>
        {watch?.alertCents != null ? "Ton prix est atteint" : "Me prévenir si elle atteint"}
      </span>
      <input
        className="input num"
        style={{ width: 84, textAlign: "right", borderColor: watch ? "var(--accent-dim)" : undefined }}
        inputMode="decimal"
        placeholder="— €"
        aria-label="Me prévenir quand l'offre la plus basse sur Cardmarket atteint ce prix, en euros"
        value={shown}
        onChange={(e) => setText(e.target.value)}
        onBlur={commit}
        onKeyDown={(e) => e.key === "Enter" && (e.target as HTMLInputElement).blur()}
      />
    </label>
  );
}

/** Mark a card of a main set as rising in tournaments: a signal for the advice, for 60 days. */
export function MetaField({ card }: { card: Card }) {
  const { toast } = useShell();
  const sets = useSets().data;
  const flagged = useMetaFlags().data?.[card.key];
  const mark = useWrite((on: boolean) => (on ? api.metaFlag(card.key) : api.unflag(card.key)));
  if (!sets?.find((s) => s.code === card.set && s.rotatesOn)) return null;
  const toggle = (on: boolean) =>
    mark.mutate(on, {
      onSuccess: () => toast(on ? "Marquée méta pour 60 jours." : "Marque méta retirée."),
      onError: (e) => toast(e instanceof ApiError ? e.message : "Erreur"),
    });
  return flagged ? (
    <div className="row" style={{ justifyContent: "space-between" }}>
      <span>Marquée méta le {shortDay(flagged)}</span>
      <span className="row" style={{ gap: 6 }}>
        <button className="btn ghost small" onClick={() => toggle(true)}>
          Renouveler
        </button>
        <button className="btn ghost small" onClick={() => toggle(false)}>
          Retirer
        </button>
      </span>
    </div>
  ) : (
    <div className="row" style={{ justifyContent: "space-between" }}>
      <span className="muted">Tu la vois monter en tournoi ?</span>
      <button className="btn ghost small" onClick={() => toggle(true)}>
        Monte en méta
      </button>
    </div>
  );
}
