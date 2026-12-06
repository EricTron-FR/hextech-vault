import { EN, RULES } from "./en";
import { translate } from "./translate";

export type UiLang = "fr" | "en";

/** The language of the screens, chosen per device in Réglages. Read once: changing it reloads the app. */
export const uiLang: UiLang = typeof localStorage !== "undefined" && localStorage.getItem("rb.ui") === "en" ? "en" : "fr";

const seen = new Map<string, string>();
/** French texts shown in English mode that the dictionary does not know (for whoever completes en.ts). */
export const missing = new Set<string>();

/** A text of the interface in the chosen language. */
export function tr(text: string): string {
  if (uiLang !== "en") return text;
  let out = seen.get(text);
  if (out === undefined) {
    out = translate(text, EN, RULES);
    if (seen.size < 5000) seen.set(text, out);
    if (out === text && /[À-ÿ]| (de|du|des|les|la|le|une|un|et|à|en|pour|sur) /.test(text)) missing.add(text.trim());
  }
  return out;
}

export function setUiLang(lang: UiLang) {
  localStorage.setItem("rb.ui", lang);
  location.reload();
}

if (typeof document !== "undefined") document.documentElement.lang = uiLang;
if (typeof window !== "undefined") (window as unknown as { __i18nMissing: Set<string> }).__i18nMissing = missing;
