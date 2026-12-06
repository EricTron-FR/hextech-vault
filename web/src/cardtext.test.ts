import { describe, expect, it } from "vitest";
import { findCards, pieces, textIn, type Texts } from "./cardtext";

const texts: Texts = {
  "Annie, Fiery": { EN: { name: "Annie, Fiery", rules: "Your spells deal 1 Bonus Damage." }, TC: { name: "安妮, 火爆", rules: "你的法術造成1點額外傷害。" }, SC: { name: "安妮, 火爆", rules: "你的法术造成1点额外伤害。" } },
  "Lux, Illuminated": { EN: { name: "Lux, Illuminated" }, SC: { name: "拉克丝, 光辉" } },
};

describe("reading a rules text", () => {
  it("cuts it into words, keywords, symbols and reminders", () => {
    expect(pieces("[Accelerate] _(You may pay :rb_energy_1: :rb_rune_fury: as an additional cost.)_")).toEqual([
      { kind: "keyword", value: "Accelerate" },
      { kind: "text", value: " " },
      { kind: "text", value: "(You may pay ", note: true },
      { kind: "energy", value: "1", note: true },
      { kind: "text", value: " ", note: true },
      { kind: "rune", value: "fury", note: true },
      { kind: "text", value: " as an additional cost.)", note: true },
    ]);
  });
  it("knows might, exhaust, the arrow of an ability and line breaks", () => {
    expect(pieces(":rb_exhaust: [>] +2 :rb_might:\nDraw 1.")).toEqual([
      { kind: "exhaust", value: "" },
      { kind: "text", value: " " },
      { kind: "arrow", value: "" },
      { kind: "text", value: " +2 " },
      { kind: "might", value: "" },
      { kind: "break", value: "" },
      { kind: "text", value: "Draw 1." },
    ]);
  });
  it("leaves an unknown symbol readable", () => expect(pieces("pay :rb_new_thing:")).toEqual([{ kind: "text", value: "pay " }, { kind: "text", value: "new thing" }]));
});

describe("choosing the language shown", () => {
  it("gives the language asked for", () => expect(textIn(texts, "Annie, Fiery", "TC")).toEqual({ lang: "TC", text: texts["Annie, Fiery"].TC }));
  it("falls back from traditional to simplified Chinese, and says so", () => expect(textIn(texts, "Lux, Illuminated", "TC")).toEqual({ lang: "SC", text: texts["Lux, Illuminated"].SC }));
  it("has nothing for a card without text", () => expect(textIn(texts, "Unknown", "TC")).toBeNull());
});

describe("finding a card to translate", () => {
  const card = (key: string, name: string, base = true) => ({ key, name, set: key.split("-")[0].toUpperCase(), number: key.split("-")[1], type: "Unit", rarity: "Rare", domains: [], base, variant: base ? "Standard" : "Alt Art" });
  const cards = [card("ogs-001", "Annie, Fiery"), card("ogs-001a", "Annie, Fiery", false), card("ogn-200", "Lux, Illuminated")] as never[];
  it("by its English name or its number, one line per card", () => {
    expect(findCards(cards, texts, "annie").map((c) => c.key)).toEqual(["ogs-001"]);
    expect(findCards(cards, texts, "ogn 200").map((c) => c.key)).toEqual(["ogn-200"]);
  });
  it("by the name printed in Chinese", () => expect(findCards(cards, texts, "拉克丝").map((c) => c.key)).toEqual(["ogn-200"]));
  it("nothing for an empty search", () => expect(findCards(cards, texts, "  ")).toEqual([]));
});
