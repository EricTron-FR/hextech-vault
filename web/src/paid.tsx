import { useState } from "react";
import { ApiError, api, useWrite } from "./api";
import { parseEuros } from "./format";
import { useShell } from "./ui";

const shownEuros = (cents: number | null | undefined) => (cents == null ? "" : (cents / 100).toFixed(2).replace(".", ","));

/** What was paid for an entry of the journal or for a sealed product, or what a removal was sold for ("sale").
 * Empty = not said; it can be filled in or corrected at any time. */
export function PaidField({ kind, id, cents, label }: { kind: "movement" | "holding" | "sale"; id: number; cents: number | null | undefined; label: string }) {
  const { toast } = useShell();
  const save = useWrite((c: number | null) => (kind === "sale" ? api.sold(id, c) : api.paid(kind, id, c)));
  const [text, setText] = useState<string | null>(null);
  const commit = () => {
    if (text === null) return;
    const next = parseEuros(text);
    setText(null);
    if (Number.isNaN(next)) return toast("Prix invalide");
    if (next === (cents ?? null)) return;
    save.mutate(next, { onError: (e) => toast(e instanceof ApiError ? e.message : "Erreur") });
  };
  return (
    <input
      className={`input num paid ${cents != null ? "on" : ""}`}
      inputMode="decimal"
      placeholder={kind === "sale" ? "vendu" : "payé"}
      aria-label={label}
      value={text ?? shownEuros(cents)}
      onClick={(e) => e.stopPropagation()}
      onChange={(e) => setText(e.target.value)}
      onBlur={commit}
      onKeyDown={(e) => e.key === "Enter" && (e.target as HTMLInputElement).blur()}
    />
  );
}
