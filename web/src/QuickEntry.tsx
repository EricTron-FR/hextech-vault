import { useEffect, useRef, useState } from "react";
import { ApiError, api, useWrite, type Movement } from "./api";
import { code, money } from "./format";
import { FINISH_LABEL, LangSelect, OriginSelect, useLang, useOrigin } from "./ui";

/**
 * Keyboard entry: "ven 27" then Enter, again and again, without the mouse.
 * The last entries stay in view so that a slip is undone at once.
 */
export function QuickEntry({ onClose }: { onClose: () => void }) {
  const [text, setText] = useState("");
  const [lang, setLang] = useLang();
  const [error, setError] = useState("");
  const [done, setDone] = useState<(Movement & { cancelled?: boolean })[]>([]);
  const input = useRef<HTMLInputElement>(null);
  const [origin] = useOrigin();
  const add = useWrite((t: string) => api.quick(t, lang, origin));
  const undo = useWrite((id: number) => api.undo(id));

  useEffect(() => {
    input.current?.focus();
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  const submit = () => {
    const t = text.trim();
    if (!t) return;
    // The field is free at once for the next card; a refused line comes back to be fixed.
    setText("");
    setError("");
    add.mutate(t, {
      onSuccess: (m) => setDone((d) => [m, ...d].slice(0, 30)),
      onError: (e) => {
        setError(`${t} : ${e instanceof ApiError ? e.message : "erreur"}`);
        setText((now) => (now === "" ? t : now));
      },
    });
    input.current?.focus();
  };

  const cancel = (m: Movement) =>
    undo.mutate(m.id, {
      onSuccess: () => setDone((d) => d.map((x) => (x.id === m.id ? { ...x, cancelled: true } : x))),
      onError: (e) => setError(e instanceof ApiError ? e.message : "Erreur"),
    });

  return (
    <div className="veil" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div className="modal" role="dialog" aria-label="Saisie rapide">
        <header>
          <h1 className="grow">Saisie rapide</h1>
          <OriginSelect />
          <LangSelect
            value={lang}
            onChange={(l) => {
              setLang(l);
              input.current?.focus();
            }}
          />
          <button className="btn ghost small" onClick={onClose} aria-label="Fermer">
            Échap
          </button>
        </header>
        <div className="body">
          <input
            ref={input}
            className="input quick-input"
            value={text}
            onChange={(e) => setText(e.target.value)}
            onKeyDown={(e) => e.key === "Enter" && submit()}
            placeholder="ven 27"
            autoCapitalize="none"
            autoCorrect="off"
            spellCheck={false}
            enterKeyHint="done"
            aria-label="Code du set et numéro"
          />
          {error ? (
            <div className="error">{error}</div>
          ) : (
            <div className="muted" style={{ fontSize: 12 }}>
              <span className="num">ven 27</span> ajoute un exemplaire · <span className="num">f</span> foil · <span className="num">n</span> non-foil ·{" "}
              <span className="num">fr</span> / <span className="num">zh</span> langue · <span className="num">x3</span> quantité · <span className="num">-1</span> retire · <span className="num">promo</span> <span className="num">metal</span> variante
            </div>
          )}
          {done.length > 0 && (
            <table className="table">
              <tbody>
                {done.map((m) => (
                  <tr key={m.id} className={m.cancelled ? "dim" : ""}>
                    <td className="num">{m.qty > 0 ? `+${m.qty}` : m.qty}</td>
                    <td className="num">{code(m.set, m.number)}</td>
                    <td className="ellipsis" style={{ maxWidth: 180, textDecoration: m.cancelled ? "line-through" : undefined }}>
                      {m.name}
                    </td>
                    <td className="muted">
                      {FINISH_LABEL[m.finish]} · {m.lang}
                    </td>
                    <td className="num right">{money(m.priceCents)}</td>
                    <td className="right">
                      {!m.cancelled && (
                        <button className="btn ghost small" onClick={() => cancel(m)} disabled={undo.isPending}>
                          Annuler
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      </div>
    </div>
  );
}
