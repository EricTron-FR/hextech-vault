import { describe, expect, it } from "vitest";
import { translate } from "./translate";

const en = { "Tableau de bord": "Dashboard", "# cartes ajoutées à la collection.": "# cards added to the collection.", "cartes,": "cards,", "Main de #": "Hand of #", "# sur #": "# of #" };
const rules: [RegExp, string][] = [[/^Voir la fiche de (.+)$/, "Open $1"]];
const tr = (s: string) => translate(s, en, rules);

describe("translating what the screens say", () => {
  it("takes a text as a whole", () => expect(tr("Tableau de bord")).toBe("Dashboard"));
  it("keeps the spaces around a piece of a sentence", () => expect(tr(" cartes, ")).toBe(" cards, "));
  it("keeps the numbers of a sentence, in their order", () => {
    expect(tr("12 cartes ajoutées à la collection.")).toBe("12 cards added to the collection.");
    expect(tr("Main de 4")).toBe("Hand of 4");
    expect(tr("3 sur 39")).toBe("3 of 39");
  });
  it("follows a rule for a sentence built around a name", () => expect(tr("Voir la fiche de Rek'Sai, Breacher")).toBe("Open Rek'Sai, Breacher"));
  it("leaves alone what it does not know: card names, prices, codes", () => {
    expect(tr("Falling Star")).toBe("Falling Star");
    expect(tr("732,63 €")).toBe("732,63 €");
    expect(tr("OGN-027")).toBe("OGN-027");
    expect(tr("")).toBe("");
  });
});
