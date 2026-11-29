import { describe, expect, it } from "vitest";
import { type Figures, nextAction, stepState } from "../src/overview/journey";

// Protects the overview's guide: it points at exactly one next step, in the
// order Conn's flow needs it, and marks the steps before it as done.

const base: Figures = {
  objectives: 1,
  intents: 2,
  stitches: 0,
  undecided: 0,
  pairTrouble: 0,
  criteria: 3,
  proven: 3,
  lanes: { assembling: 0, stitching: 0, charging: 0, alive: 0, buried: 0 },
};

const lanes = (patch: Partial<Figures["lanes"]>) => ({ ...base.lanes, ...patch });

describe("the overview's next step", () => {
  it("asks for an Objective first, then an Intent", () => {
    expect(nextAction({ ...base, objectives: 0, intents: 0 }).kind).toBe("first_objective");
    expect(nextAction({ ...base, intents: 0 }).kind).toBe("first_intent");
  });

  it("puts undecided stitches ahead of proof and review", () => {
    const next = nextAction({
      ...base,
      stitches: 2,
      undecided: 2,
      lanes: lanes({ charging: 1, alive: 1 }),
    });
    expect(next).toEqual({ kind: "decide", step: "decide", count: 2 });
  });

  it("does not ask to decide a stitch that is already under review", () => {
    const next = nextAction({ ...base, stitches: 1, undecided: 0, lanes: lanes({ alive: 1 }) });
    expect(next.kind).toBe("review");
  });

  it("raises failing pair checks before proof", () => {
    expect(nextAction({ ...base, pairTrouble: 1, lanes: lanes({ charging: 3 }) }).kind).toBe(
      "pair_checks",
    );
  });

  it("asks for proof, then review, then reports quiet", () => {
    expect(nextAction({ ...base, lanes: lanes({ charging: 2, alive: 1 }) })).toEqual({
      kind: "prove",
      step: "prove",
      count: 2,
    });
    expect(nextAction({ ...base, lanes: lanes({ alive: 1 }) }).kind).toBe("review");
    expect(nextAction(base)).toEqual({ kind: "quiet", step: undefined, count: 0 });
  });

  it("marks steps before the next one done and after it todo", () => {
    const next = nextAction({ ...base, undecided: 1, stitches: 1 });
    expect(stepState("start", next)).toBe("done");
    expect(stepState("decide", next)).toBe("current");
    expect(stepState("review", next)).toBe("todo");
    expect(stepState("plan", nextAction(base))).toBe("done");
  });
});
