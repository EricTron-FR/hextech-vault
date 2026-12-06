import { useEffect, useMemo, useState } from "react";
import { useSearchParams } from "react-router-dom";
import { ApiError, api, useTexts, type Card } from "../api";
import { TEXT_LANGS, findCards, pieces, textIn, type CardText, type TextLang } from "../cardtext";
import { useCards } from "../data";
import { code } from "../format";
import { Loading, Seg, Thumb, usePref, useShell } from "../ui";
import { cardShot, verdict } from "./Scanner";

const MIGHT: Record<TextLang, string> = { EN: "Might", TC: "戰力", SC: "战力" };
const EXHAUST: Record<TextLang, string> = { EN: "Exhaust", TC: "休眠", SC: "休眠" };

/** A rules text drawn as on the card: keywords framed, costs as symbols, reminders in a lighter voice. */
function Rules({ text, lang }: { text: string; lang: TextLang }) {
  return (
    <p className="tr-rules" lang={lang === "EN" ? "en" : lang === "TC" ? "zh-Hant" : "zh-Hans"}>
      {pieces(text).map((p, i) => {
        const note = p.note ? " note" : "";
        if (p.kind === "break") return <br key={i} />;
        if (p.kind === "keyword") return <b key={i} className="tr-key">{p.value}</b>;
        if (p.kind === "energy") return <span key={i} className={`tr-sym energy${note}`}>{p.value}</span>;
        if (p.kind === "rune") return <span key={i} className={`tr-sym rune ${p.value}${note}`} />;
        if (p.kind === "might") return <span key={i} className={`tr-sym word${note}`}>{MIGHT[lang]}</span>;
        if (p.kind === "exhaust") return <span key={i} className={`tr-sym word${note}`}>↷ {EXHAUST[lang]}</span>;
        if (p.kind === "arrow") return <span key={i} className="tr-arrow">▸</span>;
        return <span key={i} className={p.note ? "tr-note" : undefined}>{p.value}</span>;
      })}
    </p>
  );
}

function Sheet({ card, text, lang }: { card: Card; text: CardText; lang: TextLang }) {
  return (
    <>
      <h2 className="tr-name">{text.name}</h2>
      <div className="tr-line">
        {card.energy !== null && <span className="tr-sym energy">{card.energy}</span>}
        {card.might !== null && (
          <span className="tr-sym word">
            {MIGHT[lang]} {card.might}
          </span>
        )}
        <span className="num">{code(card.set, card.number)}</span>
        {lang !== "EN" && <span>{card.name}</span>}
      </div>
      {text.rules && <Rules text={text.rules} lang={lang} />}
      {text.effect && <Rules text={text.effect} lang={lang} />}
    </>
  );
}

/** Find a card, by search or by photo, and read it in another language: to show an opponent what your card does, or to read theirs. */
export function Translate() {
  const { cards, byKey, isLoading, error } = useCards();
  const texts = useTexts();
  const { toast } = useShell();
  const [params, setParams] = useSearchParams();
  const [lang, setLang] = usePref<TextLang>("tr", "TC");
  const [q, setQ] = useState("");
  const [choices, setChoices] = useState<Card[]>([]);
  const [busy, setBusy] = useState(false);
  const [big, setBig] = useState(false);
  const card = byKey.get(params.get("carte") ?? "") ?? null;
  const found = useMemo(() => findCards(cards, texts.data ?? {}, q), [cards, texts.data, q]);

  useEffect(() => {
    if (!big) return;
    const close = (e: KeyboardEvent) => e.key === "Escape" && setBig(false);
    window.addEventListener("keydown", close);
    return () => window.removeEventListener("keydown", close);
  }, [big]);

  if (isLoading || error || texts.isLoading) return <div className="page"><Loading error={error} /></div>;

  const show = (c: Card) => {
    setParams({ carte: c.key }, { replace: true });
    setQ("");
    setChoices([]);
  };
  const fromPhoto = async (file: File) => {
    const bitmap = await createImageBitmap(file).catch(() => null);
    if (!bitmap) return toast("Cette image ne se lit pas.");
    setBusy(true);
    try {
      const list = await api.scan(await cardShot(bitmap, bitmap.width, bitmap.height));
      const guesses = list.flatMap((g) => (byKey.get(g.key) ? [{ card: byKey.get(g.key)!, score: g.score }] : []));
      const { sure } = verdict(guesses);
      if (sure) return show(sure);
      // Printings of one card say the same thing: one line per name is enough.
      const names = new Map(guesses.map((g) => [g.card.name, g.card]));
      if (names.size === 1) return show(guesses[0].card);
      setChoices([...names.values()].slice(0, 6));
      if (!names.size) toast("Aucune carte ne ressemble à cette image.");
    } catch (e) {
      toast(e instanceof ApiError ? (e.status === 0 ? "La photo a besoin de la Raspberry : cherche la carte par son nom ou son numéro." : e.message) : "Erreur");
    } finally {
      setBusy(false);
    }
  };

  const got = card && textIn(texts.data ?? {}, card.name, lang);
  const list = q.trim() ? found : choices;
  return (
    <div className="page">
      <div className="head">
        <h1>Traduire</h1>
        <Seg value={lang} onChange={setLang} options={TEXT_LANGS} />
      </div>
      <div className="row tr-find">
        <input className="input grow" value={q} onChange={(e) => setQ(e.target.value)} placeholder="Nom, numéro (ogn 27) ou nom chinois…" aria-label="Chercher une carte à traduire" autoFocus={!card} />
        <label className={`btn primary ${busy ? "busy" : ""}`}>
          {busy ? "Lecture…" : "Photo"}
          <input
            type="file"
            accept="image/*"
            capture="environment"
            hidden
            onChange={(e) => {
              const file = e.target.files?.[0];
              e.target.value = "";
              if (file) void fromPhoto(file);
            }}
          />
        </label>
      </div>

      {list.length > 0 && (
        <div className="tr-list">
          {!q.trim() && <p className="muted">Laquelle est-ce ?</p>}
          {list.map((c) => (
            <button key={c.key} className="tr-pick" onClick={() => show(c)}>
              <Thumb card={c} className="art" />
              <span className="grow">{c.name}</span>
              <span className="num muted">{code(c.set, c.number)}</span>
            </button>
          ))}
        </div>
      )}
      {q.trim() !== "" && found.length === 0 && <p className="muted">Aucune carte ne correspond.</p>}

      {card && !q.trim() && (
        <div className="tr-card">
          <div className="tr-art">
            <Thumb card={{ ...card, thumb: card.img || card.thumb }} className="art" />
          </div>
          <div className="tr-text">
            {got ? (
              <>
                <Sheet card={card} text={got.text} lang={got.lang} />
                {got.lang !== lang && <p className="muted tr-warn">Pas de texte en chinois traditionnel pour cette carte : chinois simplifié.</p>}
                {!got.text.rules && !got.text.effect && <p className="muted">Cette carte n'a pas de texte de règles.</p>}
                <button className="btn primary tr-show" onClick={() => setBig(true)}>
                  Montrer en grand
                </button>
              </>
            ) : (
              <p className="muted">Pas de texte dans cette langue pour {card.name}.</p>
            )}
          </div>
        </div>
      )}
      {!card && !list.length && !q.trim() && (
        <p className="muted tr-hint">
          Cherche une carte ou prends-la en photo : son texte s'affiche dans la langue choisie, à montrer à ton adversaire. La recherche marche aussi hors ligne ; la photo a besoin de la Raspberry.
        </p>
      )}

      {big && card && got && (
        <div className="tr-big" role="dialog" aria-label="Texte de la carte en grand" onClick={() => setBig(false)}>
          <div className="tr-big-in">
            <Sheet card={card} text={got.text} lang={got.lang} />
          </div>
          <span className="tr-big-close">✕</span>
        </div>
      )}
    </div>
  );
}
