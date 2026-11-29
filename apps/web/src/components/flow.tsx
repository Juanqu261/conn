import type { ReactNode } from "react";
import { setGuideFolded, useGuideFolded } from "../theme/preferences";
import { ChevronIcon, QuestionIcon } from "./icons";

// A page's foldable guide and a record's lifecycle stepper. Tracks with
// live figures live in components/page.tsx.

/**
 * A page's "How this works" strip: a short diagram where a paragraph used to
 * be. It starts open and folds into one line; the choice is remembered.
 */
export function PageGuide({
  id,
  title = "How this works",
  children,
}: {
  id: string;
  title?: string;
  children: ReactNode;
}) {
  const folded = useGuideFolded(id);
  const bodyId = `guide-${id}`;
  return (
    <section className={folded ? "guide guide-folded" : "guide"} aria-label={title}>
      <button
        type="button"
        className="guide-toggle"
        aria-expanded={!folded}
        aria-controls={bodyId}
        onClick={() => setGuideFolded(id, !folded)}
      >
        <QuestionIcon size={16} />
        <span>{title}</span>
        <span className="guide-toggle-hint">{folded ? "Show" : "Hide"}</span>
        <ChevronIcon size={16} className="guide-chevron" />
      </button>
      {!folded && (
        <div className="guide-body" id={bodyId}>
          {children}
        </div>
      )}
    </section>
  );
}

export interface Milestone {
  key: string;
  title: string;
  state: "done" | "current" | "blocked" | "todo";
}

/** Where one record stands in its lifecycle, as numbered dots on a track. */
export function Stepper({ milestones, label }: { milestones: Milestone[]; label: string }) {
  return (
    <ol className="stepper" aria-label={label}>
      {milestones.map((milestone, index) => (
        <li
          key={milestone.key}
          className={`stepper-item stepper-${milestone.state}`}
          aria-current={
            milestone.state === "current" || milestone.state === "blocked" ? "step" : undefined
          }
        >
          <span className="stepper-dot" aria-hidden="true">
            {milestone.state === "done" ? "✓" : milestone.state === "blocked" ? "!" : index + 1}
          </span>
          <span className="stepper-title">{milestone.title}</span>
          <span className="sr-only">
            {milestone.state === "done"
              ? " (done)"
              : milestone.state === "current"
                ? " (here now)"
                : milestone.state === "blocked"
                  ? " (waiting on a decision)"
                  : ""}
          </span>
        </li>
      ))}
    </ol>
  );
}
