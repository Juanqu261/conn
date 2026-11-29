import type { BoardView, Lane, RadarView } from "../api/types";

// The overview's guide: where the Project stands in Conn's flow and the one
// step most worth taking next. Pure, so the choice can be tested without a
// browser. Every figure is Project-level; nothing here counts people.

export type JourneyStep = "plan" | "start" | "collide" | "decide" | "prove" | "review";

export const JOURNEY: JourneyStep[] = ["plan", "start", "collide", "decide", "prove", "review"];

export type NextKind =
  | "first_objective"
  | "first_intent"
  | "decide"
  | "pair_checks"
  | "prove"
  | "review"
  | "quiet";

export interface Figures {
  objectives: number;
  intents: number;
  /** Open and under-review collisions. */
  stitches: number;
  /** Collisions still in the Open state: no human has looked yet. */
  undecided: number;
  pairTrouble: number;
  criteria: number;
  proven: number;
  lanes: Record<Lane, number>;
}

export interface Next {
  kind: NextKind;
  /** The journey step the next action belongs to; undefined when all is quiet. */
  step: JourneyStep | undefined;
  count: number;
}

export function figures(radar: RadarView, board: BoardView | undefined): Figures {
  const current = new Map(radar.objectives.map((o) => [o.objective_id, o.revision]));
  const criteria = radar.evidence_coverage.filter(
    (entry) => current.get(entry.objective_id) === entry.objective_revision,
  );
  const lanes: Record<Lane, number> = {
    assembling: 0,
    stitching: 0,
    charging: 0,
    alive: 0,
    buried: 0,
  };
  for (const lane of board?.lanes ?? []) lanes[lane.lane] = lane.count;
  return {
    objectives: radar.objectives.length,
    intents: radar.active_intents.length,
    stitches: radar.open_collisions.length,
    undecided: radar.open_collisions.filter((c) => c.state === "open").length,
    pairTrouble: radar.open_collisions.filter(
      (c) => c.latest_combination_outcome && c.latest_combination_outcome !== "passing",
    ).length,
    criteria: criteria.length,
    proven: criteria.filter((entry) => entry.state === "passing" && !entry.stale).length,
    lanes,
  };
}

/** The single most useful next action, in the order Conn's flow needs them. */
export function nextAction(f: Figures): Next {
  if (f.objectives === 0) return { kind: "first_objective", step: "plan", count: 0 };
  if (f.intents === 0) return { kind: "first_intent", step: "start", count: 0 };
  if (f.undecided > 0) return { kind: "decide", step: "decide", count: f.undecided };
  if (f.pairTrouble > 0) return { kind: "pair_checks", step: "decide", count: f.pairTrouble };
  if (f.lanes.charging > 0) return { kind: "prove", step: "prove", count: f.lanes.charging };
  if (f.lanes.alive > 0) return { kind: "review", step: "review", count: f.lanes.alive };
  return { kind: "quiet", step: undefined, count: 0 };
}

/** done before the next step, current at it, todo after; all done when quiet. */
export function stepState(step: JourneyStep, next: Next): "done" | "current" | "todo" {
  if (!next.step) return "done";
  const at = JOURNEY.indexOf(next.step);
  const here = JOURNEY.indexOf(step);
  return here < at ? "done" : here === at ? "current" : "todo";
}

export const plural = (count: number, one: string, many: string) =>
  `${count.toLocaleString()} ${count === 1 ? one : many}`;
