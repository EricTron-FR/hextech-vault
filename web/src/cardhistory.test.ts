import { describe, expect, it } from "vitest";
import { cardStep } from "./cardhistory";

describe("cardStep", () => {
  it("opening a card from none adds a step, so the phone's back gesture closes it", () => {
    expect(cardStep(null, "ogn-001", false)).toBe("push");
  });
  it("going from one card to another replaces the step: back still closes the panel, not card by card", () => {
    expect(cardStep("ogn-001", "ogn-002", true)).toBe("replace");
  });
  it("closing a card the app opened goes back, so the closed card is not left ahead in the history", () => {
    expect(cardStep("ogn-001", null, true)).toBe("back");
  });
  it("closing a card that came with the address (a reload, a shared link) only rewrites it", () => {
    expect(cardStep("ogn-001", null, false)).toBe("replace");
  });
});
