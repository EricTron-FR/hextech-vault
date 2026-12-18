import { useEffect, useState } from "react";
import { ApiError, api, useAdvice, useSets, useSummary, useWrite } from "../api";
import { useCards } from "../data";
import { parseEuros, reading } from "../format";
import { setUiLang, uiLang, type UiLang } from "../i18n";
import { disablePush, enablePush, pushState, type PushState } from "../push";
import { Seg, usePref, useShell } from "../ui";

export function Settings() {
  const [foil, setFoil] = usePref<"on" | "off">("foil", "on");
  const { cards, priceDay } = useCards();
  const sets = useSets();
  const summary = useSummary();
  const { toast, select } = useShell();
  const hide = useWrite(({ code, hidden }: { code: string; hidden: boolean }) => api.hideSet(code, hidden));
  const create = useWrite(api.createCard);
  const [form, setForm] = useState({ set: "", number: "", name: "", price: "" });
  const [finish, setFinish] = useState<"normal" | "foil">("normal");
  const unlinked = cards.filter((c) => !c.off && c.finishes.every((f) => !f.linked)).length;

  const submit = () => {
    const p = form.price.trim().replace(",", ".");
    const manualCents = p === "" ? null : Math.round(parseFloat(p) * 100);
    if (manualCents !== null && !Number.isFinite(manualCents)) return toast("Cote invalide");
    create.mutate(
      { set: form.set, number: form.number, name: form.name, finish, manualCents },
      {
        onSuccess: (r) => {
          toast("Carte créée.");
          setForm({ set: form.set, number: "", name: "", price: "" });
          select(r.key);
        },
        onError: (e) => toast(e instanceof ApiError ? e.message : "Erreur"),
      },
    );
  };
  const field = (name: keyof typeof form, label: string, width: number) => (
    <input className="input" style={{ width }} placeholder={label} aria-label={label} value={form[name]} onChange={(e) => setForm({ ...form, [name]: e.target.value })} />
  );

  return (
    <div className="page" style={{ maxWidth: 760 }}>
      <div className="head">
        <h1>Réglages</h1>
      </div>

      <section style={{ marginBottom: 26 }}>
        <h2 style={{ marginBottom: 8 }}>Affichage sur cet appareil</h2>
        <label className="row" style={{ gap: 8, marginBottom: 10 }}>
          Langue de l'app
          <select className="input" value={uiLang} onChange={(e) => setUiLang(e.target.value as UiLang)} aria-label="Langue de l'app">
            <option value="fr">Français</option>
            <option value="en">English</option>
          </select>
        </label>
        <label className="row" style={{ gap: 8 }}>
          <input type="checkbox" checked={foil === "on"} onChange={(e) => setFoil(e.target.checked ? "on" : "off")} />
          Reflet sur les cartes foil (celles que tu as en foil, et celles qui n'existent qu'en foil)
        </label>
      </section>

      <section style={{ marginBottom: 26 }}>
        <h2 style={{ marginBottom: 8 }}>Données</h2>
        <dl className="kv" style={{ maxWidth: 420 }}>
          <dt>Dernier relevé de prix</dt>
          <dd className="num">{reading(priceDay)}</dd>
          <dt>Cartes au catalogue</dt>
          <dd className="num">{cards.length}</dd>
          <dt>Cartes sans produit Cardmarket</dt>
          <dd className="num">{unlinked}</dd>
          <dt>Finitions possédées sans cote</dt>
          <dd className="num">{summary.data?.unpriced ?? "—"}</dd>
        </dl>
        <div className="row wrap" style={{ marginTop: 12 }}>
          <a className="btn" href="/api/export/collection.csv">
            Exporter la collection (CSV)
          </a>
          <a className="btn" href="/api/export/journal.csv">
            Exporter le journal (CSV)
          </a>
          <a className="btn" href="/api/backup" title="La base complète, à garder ailleurs que sur la Raspberry">
            Télécharger la sauvegarde
          </a>
        </div>
      </section>

      <Notifications />

      <AdviceSettings />

      <section style={{ marginBottom: 26 }}>
        <h2 style={{ marginBottom: 8 }}>Sets suivis</h2>
        <p className="muted" style={{ marginTop: 0 }}>
          Un set masqué disparaît de la liste des sets et de la wishlist. Ses cartes restent dans la collection.
        </p>
        <div className="row wrap">
          {(sets.data ?? []).map((s) => (
            <button key={s.code} className={`btn small ${s.hidden ? "ghost" : ""}`} onClick={() => hide.mutate({ code: s.code, hidden: !s.hidden })} title={s.name}>
              {s.hidden ? "○" : "●"} {s.code}
            </button>
          ))}
        </div>
      </section>

      <section>
        <h2 style={{ marginBottom: 8 }}>Carte hors catalogue</h2>
        <p className="muted" style={{ marginTop: 0 }}>
          Pour une carte qu'aucune source ne référence (coffret régional, par exemple) : elle entre dans la collection avec une cote saisie à la main.
        </p>
        <div className="row wrap">
          {field("set", "Code du set", 110)}
          {field("number", "Numéro", 90)}
          {field("name", "Nom", 220)}
          <Seg value={finish} onChange={setFinish} options={[["normal", "Non-foil"], ["foil", "Foil"]]} />
          {field("price", "Cote €", 80)}
          <button className="btn primary" onClick={submit} disabled={create.isPending || !form.set || !form.number || !form.name}>
            Créer
          </button>
        </div>
      </section>
    </div>
  );
}

/** Notifications on this device, for the wished cards that reach their price. */
function Notifications() {
  const { toast } = useShell();
  const [state, setState] = useState<PushState | null>(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    pushState().then(setState, () => setState("unsupported"));
  }, []);
  const run = (what: () => Promise<PushState>, done: (s: PushState) => string) => async () => {
    setBusy(true);
    try {
      const next = await what();
      setState(next);
      toast(done(next));
    } catch (e) {
      toast(e instanceof ApiError ? e.message : `Impossible : ${e instanceof Error ? e.message : "erreur"}`);
    } finally {
      setBusy(false);
    }
  };
  const secure = `https://${window.location.hostname}:4443`;
  return (
    <section style={{ marginBottom: 26 }}>
      <h2 style={{ marginBottom: 8 }}>Notifications sur cet appareil</h2>
      <p className="muted" style={{ marginTop: 0, maxWidth: "68ch" }}>
        Après chaque relevé (10 h et 22 h), une notification signale les cartes voulues passées sous ton prix. Elle transite, chiffrée, par le service de notification du
        navigateur (Apple, Google ou Mozilla).
      </p>
      {state === null && <p className="muted">Vérification…</p>}
      {state === "insecure" && (
        <p>
          Les notifications demandent l'adresse sécurisée. Installe une fois le certificat sur cet appareil (<a href={`${secure}/racine.crt`} style={{ color: "var(--accent)" }}>racine.crt</a>),
          puis ouvre <a href={`${secure}/reglages`} style={{ color: "var(--accent)" }}>{secure}</a>.
        </p>
      )}
      {state === "unsupported" && (
        <p>
          Ce navigateur ne propose pas les notifications ici. Sur iPhone ou iPad : ajoute d'abord l'app à l'écran d'accueil (Partager, puis « Sur l'écran d'accueil »), ouvre-la
          depuis son icône et reviens dans Réglages.
        </p>
      )}
      {state === "denied" && <p>Les notifications sont bloquées pour ce site dans les réglages du navigateur. Autorise-les là-bas, puis reviens ici.</p>}
      {state === "off" && (
        <button className="btn primary" disabled={busy} onClick={run(enablePush, (s) => (s === "on" ? "Notifications activées sur cet appareil." : "Notifications non autorisées."))}>
          Activer les notifications
        </button>
      )}
      {state === "on" && (
        <div className="row wrap">
          <span className="tag gold">activées</span>
          <button
            className="btn"
            disabled={busy}
            onClick={run(
              async () => (await api.pushTest(), "on"),
              () => "Notification d'essai envoyée.",
            )}
          >
            Envoyer un essai
          </button>
          <button className="btn ghost" disabled={busy} onClick={run(disablePush, () => "Notifications désactivées sur cet appareil.")}>
            Désactiver
          </button>
        </div>
      )}
      <p className="muted" style={{ marginBottom: 0, maxWidth: "68ch" }}>
        Pour installer l'app : sur Android, menu du navigateur puis « Ajouter à l'écran d'accueil » ; sur iPhone, Partager puis « Sur l'écran d'accueil ».
      </p>
    </section>
  );
}

/** What the advice needs from Eric: the day each main set leaves Standard, and what a sale costs. */
function AdviceSettings() {
  const { toast } = useShell();
  const sets = (useSets().data ?? []).filter((s) => s.baseSize !== null);
  const fees = useAdvice().data?.fees;
  const rotation = useWrite((v: { code: string; date: string | null }) => api.rotation(v.code, v.date));
  const saveFees = useWrite(api.fees);
  const fail = (e: unknown) => toast(e instanceof ApiError ? e.message : "Erreur");
  const commitFees = (share: string, fixed: string) => {
    const bp = Math.round(Number(share.replace(",", ".")) * 100);
    const fixedCents = /^\s*0*([.,]0*)?\s*€?\s*$/.test(fixed) ? 0 : parseEuros(fixed);
    if (!Number.isFinite(bp) || bp < 0 || bp >= 10000 || fixedCents === null || Number.isNaN(fixedCents)) return toast("Frais invalides");
    if (fees && bp === fees.basisPoints && fixedCents === fees.fixedCents) return;
    saveFees.mutate({ basisPoints: bp, fixedCents }, { onSuccess: () => toast("Frais enregistrés."), onError: fail });
  };
  return (
    <section style={{ marginBottom: 26 }}>
      <h2 style={{ marginBottom: 8 }}>Conseils</h2>
      <p className="muted" style={{ marginTop: 0 }}>
        Le jour où chaque set sort du Standard : aucune carte n'est conseillée à moins de 6 mois, et la vente est conseillée dans les 3
        derniers mois. Sans date, le set n'est jamais conseillé.
      </p>
      <div className="row wrap" style={{ gap: "8px 18px", marginBottom: 12 }}>
        {sets.map((s) => (
          <label key={s.code} className="row" style={{ gap: 6 }} title={s.name}>
            <span className="num">{s.code}</span>
            <input
              className="input num"
              type="date"
              defaultValue={s.rotatesOn}
              onBlur={(e) => e.target.value !== s.rotatesOn && rotation.mutate({ code: s.code, date: e.target.value || null }, { onError: fail })}
            />
          </label>
        ))}
      </div>
      {fees && (
        <FeesFields key={`${fees.basisPoints}-${fees.fixedCents}`} share={(fees.basisPoints / 100).toString().replace(".", ",")} fixed={(fees.fixedCents / 100).toFixed(2).replace(".", ",")} onCommit={commitFees} />
      )}
    </section>
  );
}

function FeesFields({ share, fixed, onCommit }: { share: string; fixed: string; onCommit: (share: string, fixed: string) => void }) {
  const [s, setS] = useState(share);
  const [f, setF] = useState(fixed);
  return (
    <div className="row wrap" style={{ gap: "8px 18px" }}>
      <label className="row" style={{ gap: 6 }}>
        Commission Cardmarket
        <input className="input num" style={{ width: 60, textAlign: "right" }} inputMode="decimal" value={s} onChange={(e) => setS(e.target.value)} onBlur={() => onCommit(s, f)} />
        %
      </label>
      <label className="row" style={{ gap: 6 }}>
        Frais fixes par vente
        <input className="input num" style={{ width: 70, textAlign: "right" }} inputMode="decimal" value={f} onChange={(e) => setF(e.target.value)} onBlur={() => onCommit(s, f)} />
        €
      </label>
    </div>
  );
}
