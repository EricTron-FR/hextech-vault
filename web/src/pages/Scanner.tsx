import { useEffect, useRef, useState } from "react";
import { pullDraft, pushDraft, setPending } from "../drafts";
import { ApiError, LANGS, api, useWrite, type Card, type Lang } from "../api";
import { useCards } from "../data";
import { owned, refFinish } from "../derive";
import { code } from "../format";
import { Counter, FINISH_LABEL, Money, OriginSelect, Thumb, useLang, useOrigin, usePref, useShell } from "../ui";

const RATIO = 63 / 88; // a card, upright
const OUT_W = 252;
const OUT_H = 352;

// How sure the comparison must be. A score runs from 0 (nothing alike) to 1 (the same picture).
const SURE = 0.45; // above: the card is recognised
const CLEAR = 0.12; // and it must beat every other card by this much
const MAYBE = 0.28; // above: worth showing as a guess
const SAME = 0.05; // printings this close share their art: the person chooses

type Guess = { card: Card; score: number };

/** Cuts the centre of a picture to a card's proportions and returns it as a JPEG. */
export function cardShot(source: CanvasImageSource, width: number, height: number): Promise<Blob> {
  const w = width / height > RATIO ? height * RATIO : width;
  const h = width / height > RATIO ? height : width / RATIO;
  const canvas = document.createElement("canvas");
  canvas.width = OUT_W;
  canvas.height = OUT_H;
  canvas.getContext("2d")!.drawImage(source, (width - w) / 2, (height - h) / 2, w, h, 0, 0, OUT_W, OUT_H);
  return new Promise((resolve, reject) => canvas.toBlob((b) => (b ? resolve(b) : reject(new ApiError("Image illisible.", 400))), "image/jpeg", 0.8));
}

/** What a list of guesses amounts to: one card for sure, a choice to make, or nothing. */
export function verdict(guesses: Guess[]): { sure: Card | null; choices: Guess[] } {
  const top = guesses[0];
  if (!top || top.score < MAYBE) return { sure: null, choices: [] };
  const twins = guesses.filter((g) => g.card.name === top.card.name && top.score - g.score <= SAME);
  const rival = guesses.find((g) => g.card.name !== top.card.name);
  const clear = top.score >= SURE && top.score - (rival?.score ?? 0) >= CLEAR;
  if (!clear) return { sure: null, choices: guesses };
  if (twins.length === 1) return { sure: top.card, choices: [] };
  // Sure of the art but not of the printing. A promo or a metal card shares the art of the plain
  // card, which is the one people hold nine times out of ten: it is taken, and "Pas la bonne ?"
  // puts the rare other case right. Two plain printings (a rune reprinted) remain a choice.
  const plain = twins.filter((g) => g.card.variant === "Standard");
  if (plain.length === 1) return { sure: plain[0].card, choices: [] };
  return { sure: null, choices: plain.length ? plain : twins };
}

/** One line of the scanning session: cards seen, not yet in the collection. */
export interface Line {
  id: number;
  key: string;
  finish: "normal" | "foil";
  lang: Lang;
  qty: number;
  others: string[]; // the scanner's other guesses, to put a wrong match right
}

/** Adds a card to the session: one more copy when its line exists, a new line on top otherwise. */
export function stage(lines: Line[], key: string, finish: Line["finish"], lang: Lang, others: string[] = []): Line[] {
  const same = lines.find((l) => l.key === key && l.finish === finish && l.lang === lang);
  if (same) return [{ ...same, qty: same.qty + 1 }, ...lines.filter((l) => l !== same)];
  return [{ id: Date.now() + Math.random(), key, finish, lang, qty: 1, others }, ...lines];
}

const LANG_NAME: Record<Lang, string> = { EN: "Anglais", FR: "Français", ZH: "Chinois" };

/**
 * Hold a card in front of the camera: it is recognised without pressing anything and joins the
 * session list. The card can leave the frame at once; finish, language and quantity are set on its
 * line, and nothing enters the collection before "Ajouter à la collection".
 */
export function Scanner() {
  const { byKey } = useCards();
  const { toast, select } = useShell();
  const [lang, setLang] = useLang();
  const [origin] = useOrigin();
  const [saved, setSaved] = usePref<string>("scan-session", "[]");
  const lines: Line[] = (() => {
    try {
      return JSON.parse(saved) as Line[];
    } catch {
      return [];
    }
  })();
  const video = useRef<HTMLVideoElement>(null);
  const [camera, setCamera] = useState<"starting" | "on" | "refused" | "unavailable">("starting");
  const [status, setStatus] = useState("Présente une carte devant la caméra.");
  const [choices, setChoices] = useState<Guess[]>([]);
  const [swapping, setSwapping] = useState<number | null>(null);
  const [sending, setSending] = useState(false);
  const refresh = useWrite(async () => {});

  const setLines = (next: Line[]) => {
    setSaved(JSON.stringify(next));
    pushDraft("scan", next);
  };
  const waiting = lines.reduce((n, l) => n + l.qty, 0);
  // The menu asks before leaving while cards wait; the browser does when the tab is closed.
  useEffect(() => {
    setPending(waiting);
    if (waiting === 0) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => {
      setPending(0);
      window.removeEventListener("beforeunload", warn);
    };
  }, [waiting]);
  // A device whose own copy is gone (storage cleared, other address) takes back the list kept on the Raspberry.
  useEffect(() => {
    if (lines.length > 0) return;
    let gone = false;
    void pullDraft<Line[]>("scan").then((kept) => {
      if (!gone && Array.isArray(kept) && kept.length > 0 && live.current.lines.length === 0) {
        setSaved(JSON.stringify(kept));
        toast(`Liste de scan retrouvée : ${kept.reduce((n, l) => n + l.qty, 0)} cartes.`);
      }
    });
    return () => void (gone = true);
  }, []);
  const push = (card: Card, others: string[] = []) => {
    held.current = card.key;
    frozen.current = false;
    setChoices([]);
    navigator.vibrate?.(50);
    const finish = (refFinish(card)?.finish ?? "normal") as Line["finish"];
    setLines(stage(live.current.lines, card.key, finish, live.current.lang, others.filter((k) => k !== card.key)));
    setStatus(`${code(card.set, card.number)} ${card.name} : dans la liste. Carte suivante.`);
  };
  // The loop reads these through a ref so that it is started once, not at every render.
  const live = useRef({ byKey, lang, lines, push });
  const frozen = useRef(false); // guesses are on screen for the card still in the frame
  const shown = useRef(false);
  shown.current = choices.length > 0;
  const held = useRef<string | null>(null); // the card just handled, until another one or an empty frame
  live.current = { byKey, lang, lines, push };

  useEffect(() => {
    if (!window.isSecureContext || !navigator.mediaDevices?.getUserMedia) {
      setCamera("unavailable");
      return;
    }
    let stream: MediaStream | null = null;
    let gone = false;
    navigator.mediaDevices
      .getUserMedia({ video: { facingMode: { ideal: "environment" }, width: { ideal: 1280 }, height: { ideal: 720 } }, audio: false })
      .then((s) => {
        if (gone) return s.getTracks().forEach((t) => t.stop());
        stream = s;
        if (video.current) video.current.srcObject = s;
        setCamera("on");
      })
      .catch(() => setCamera("refused"));
    return () => {
      gone = true;
      stream?.getTracks().forEach((t) => t.stop());
    };
  }, []);

  // The watch: one picture after the other, as fast as the Raspberry answers.
  useEffect(() => {
    if (camera !== "on") return;
    let stop = false;
    let streakKey = "";
    let streak = 0;
    let unsure = 0;
    let empty = 0;
    const pause = (ms: number) => new Promise((r) => setTimeout(r, ms));
    (async () => {
      while (!stop) {
        const v = video.current;
        if (!v || v.videoWidth === 0 || document.hidden) {
          await pause(300);
          continue;
        }
        try {
          const list = await api.scan(await cardShot(v, v.videoWidth, v.videoHeight));
          if (stop) return;
          const guesses = list.flatMap((c) => (live.current.byKey.get(c.key) ? [{ card: live.current.byKey.get(c.key)!, score: c.score }] : []));
          const { sure, choices: open } = verdict(guesses);
          if (sure) {
            unsure = empty = 0;
            streak = sure.key === streakKey ? streak + 1 : 1;
            streakKey = sure.key;
            // Twice in a row, and not the card that was just handled.
            if (streak >= 2 && held.current !== sure.key) live.current.push(sure, guesses.map((g) => g.card.key));
          } else if (open.length > 0) {
            streak = empty = 0;
            // Guesses on screen stay as they are until the card has left the frame: they must not
            // shuffle under the finger, nor vanish when the card is put down to choose.
            if (++unsure >= 3 && !frozen.current && !open.some((g) => g.card.key === held.current)) {
              frozen.current = true;
              setChoices(open);
              setStatus(open.every((g) => g.card.name === open[0].card.name) ? "Plusieurs impressions de cette carte : laquelle ?" : "Pas sûr. Est-ce l'une de celles-ci ?");
            }
          } else {
            streak = unsure = 0;
            if (++empty >= 2) {
              held.current = null; // the frame is empty: the next card may be the same one again
              if (frozen.current) frozen.current = false; // the guesses stay; the next card may replace them
              else if (!shown.current) setStatus("Présente une carte devant la caméra.");
            }
          }
        } catch (e) {
          setStatus(e instanceof ApiError ? e.message : "Erreur");
          await pause(1500);
        }
        await pause(200);
      }
    })();
    return () => {
      stop = true;
    };
  }, [camera]);

  const fromFile = async (file: File) => {
    const bitmap = await createImageBitmap(file).catch(() => null);
    if (!bitmap) return toast("Cette image ne se lit pas.");
    try {
      const list = await api.scan(await cardShot(bitmap, bitmap.width, bitmap.height));
      const guesses = list.flatMap((c) => (byKey.get(c.key) ? [{ card: byKey.get(c.key)!, score: c.score }] : []));
      const { sure } = verdict(guesses);
      if (sure) return push(sure, guesses.map((g) => g.card.key));
      setChoices(guesses);
      setStatus(guesses.length ? "Touche la bonne carte." : "Aucune carte ne ressemble à cette image.");
    } catch (e) {
      toast(e instanceof ApiError ? e.message : "Erreur");
    }
  };

  const patch = (id: number, change: Partial<Line>) => setLines(lines.map((l) => (l.id === id ? { ...l, ...change } : l)).filter((l) => l.qty > 0));
  const total = lines.reduce((n, l) => n + l.qty, 0);
  const worth = lines.reduce((n, l) => n + l.qty * (byKey.get(l.key)?.finishes.find((f) => f.finish === l.finish)?.price ?? 0), 0);

  // Everything goes in, line after line; a refused line stays in the list with its reason.
  const sendAll = async () => {
    setSending(true);
    const left: Line[] = [];
    let done = 0;
    let why = "";
    for (const l of [...lines].reverse()) {
      try {
        await api.move({ key: l.key, finish: l.finish, lang: l.lang, qty: l.qty, origin });
        done += l.qty;
      } catch (e) {
        left.unshift(l);
        why = e instanceof ApiError ? e.message : "erreur";
      }
    }
    setLines(left);
    setSending(false);
    refresh.mutate(undefined);
    toast(left.length ? `${done} ajoutées, ${left.length} lignes refusées (${why}).` : `${done} cartes ajoutées à la collection.`);
  };

  const secure = `https://${location.hostname}:4443/scanner`;

  return (
    <div className="page scanner">
      <div className="head">
        <h1>Scanner</h1>
        <OriginSelect />
        <select className="input" value={lang} onChange={(e) => setLang(e.target.value as Lang)} aria-label="Langue des cartes scannées" title="Langue des cartes scannées">
          {LANGS.map((l) => (
            <option key={l} value={l}>
              {LANG_NAME[l]}
            </option>
          ))}
        </select>
      </div>

      {camera === "unavailable" || camera === "refused" ? (
        <div style={{ marginBottom: 12 }}>
          <p className="empty" style={{ padding: "0 0 12px" }}>
            {camera === "refused" ? (
              "La caméra a été refusée. Autorise-la pour ce site dans les réglages du navigateur."
            ) : (
              <>
                La détection en direct ne marche que sur l'adresse sécurisée : <a href={secure} style={{ color: "var(--accent)" }}>{secure}</a>. Ici, une photo à la fois.
              </>
            )}
          </p>
          <label className="btn primary">
            Prendre une photo
            <input
              type="file"
              accept="image/*"
              capture="environment"
              hidden
              onChange={(e) => {
                const file = e.target.files?.[0];
                e.target.value = "";
                if (file) void fromFile(file);
              }}
            />
          </label>
        </div>
      ) : (
        <div className={`viewfinder ${lines.length || choices.length ? "small" : ""}`}>
          <video ref={video} autoPlay playsInline muted />
          <div className="corners" aria-hidden />
        </div>
      )}

      <p className="scan-status" role="status">
        {camera === "starting" ? "Autorise la caméra quand le navigateur le demande." : status}
      </p>

      {choices.length > 0 && (
        <div className="row" style={{ marginBottom: 8 }}>
          <h2 className="grow">Laquelle est-ce ?</h2>
          <button
            className="btn ghost small"
            onClick={() => {
              frozen.current = false;
              setChoices([]);
              setStatus("Présente une carte devant la caméra.");
            }}
          >
            Aucune
          </button>
        </div>
      )}
      {choices.length > 0 && (
        <div className="binder" style={{ gridTemplateColumns: "repeat(auto-fill, minmax(84px, 1fr))", marginBottom: 16 }}>
          {choices.map(({ card }) => (
            <div key={card.key} className="tile" role="button" tabIndex={0} onClick={() => push(card, choices.map((g) => g.card.key))} onKeyDown={(e) => e.key === "Enter" && push(card)}>
              <Thumb card={card} />
              <div className="foot">
                <span className="num">{code(card.set, card.number)}</span>
              </div>
              <div className="foot" style={{ paddingTop: 0 }}>
                <span className="ellipsis">{card.variant && card.variant !== "Standard" ? card.variant : card.name}</span>
              </div>
            </div>
          ))}
        </div>
      )}

      {lines.length > 0 && (
        <>
          <div className="row" style={{ marginBottom: 8 }}>
            <h2 className="grow">
              À ajouter · <span className="num">{total}</span> · <Money cents={worth} />
            </h2>
          </div>
          <div className="scan-lines">
            {lines.map((l, i) => {
              const card = byKey.get(l.key);
              if (!card) return null;
              const f = card.finishes.find((x) => x.finish === l.finish);
              return (
                <div key={l.id} className={`scan-line ${i === 0 ? "latest" : ""}`}>
                  <button className="pic" onClick={() => select(card.key)} aria-label={`Fiche de ${card.name}`}>
                    <Thumb card={card} />
                  </button>
                  <div className="what">
                    <div className="row" style={{ gap: 6 }}>
                      <span className="num">{code(card.set, card.number)}</span>
                      {card.variant && card.variant !== "Standard" && <span className="tag">{card.variant}</span>}
                      <span className="grow" />
                      <Money cents={f?.price ?? null} />
                    </div>
                    <div className="ellipsis name">{card.name}</div>
                    <div className="row wrap" style={{ gap: 6 }}>
                      {card.finishes.length > 1 ? (
                        <select className="input small" value={l.finish} onChange={(e) => patch(l.id, { finish: e.target.value as Line["finish"] })} aria-label="Finition">
                          {card.finishes.map((x) => (
                            <option key={x.finish} value={x.finish}>
                              {FINISH_LABEL[x.finish]}
                            </option>
                          ))}
                        </select>
                      ) : (
                        <span className="tag">{FINISH_LABEL[l.finish]}</span>
                      )}
                      <select className="input small" value={l.lang} onChange={(e) => {
                          patch(l.id, { lang: e.target.value as Lang });
                          if (i === 0) setLang(e.target.value as Lang); // set on the latest card, it holds for the next ones
                        }}
                        aria-label="Langue"
                      >
                        {LANGS.map((x) => (
                          <option key={x} value={x}>
                            {x}
                          </option>
                        ))}
                      </select>
                      <Counter value={l.qty} onAdd={() => patch(l.id, { qty: l.qty + 1 })} onRemove={() => patch(l.id, { qty: l.qty - 1 })} />
                      {l.others.length > 0 && (
                        <button className="btn ghost small" onClick={() => setSwapping(swapping === l.id ? null : l.id)}>
                          Pas la bonne ?
                        </button>
                      )}
                      {owned(card) > 0 && <span className="faint num">déjà ×{owned(card)}</span>}
                    </div>
                    {swapping === l.id && (
                      <div className="binder" style={{ gridTemplateColumns: "repeat(auto-fill, minmax(64px, 1fr))", marginTop: 8 }}>
                        {l.others.flatMap((k) => (byKey.get(k) ? [byKey.get(k)!] : [])).map((other) => (
                          <div
                            key={other.key}
                            className="tile"
                            role="button"
                            tabIndex={0}
                            onClick={() => {
                              patch(l.id, { key: other.key, finish: (refFinish(other)?.finish ?? "normal") as Line["finish"], others: [l.key, ...l.others.filter((k) => k !== other.key)] });
                              setSwapping(null);
                            }}
                          >
                            <Thumb card={other} />
                            <div className="foot">
                              <span className="num">{code(other.set, other.number)}</span>
                            </div>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
          <div className="scan-send">
            <button className="btn primary" onClick={sendAll} disabled={sending}>
              {sending ? "Ajout en cours…" : `Ajouter ${total} carte${total > 1 ? "s" : ""} à la collection`}
            </button>
          </div>
        </>
      )}
    </div>
  );
}
