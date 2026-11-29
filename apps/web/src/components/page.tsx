import { Link } from "@tanstack/react-router";
import type { CSSProperties, ReactNode } from "react";
import type { BoardCard, CollisionAssessment, UUID } from "../api/types";
import type { Label } from "../labels";
import { type Names, RULE_LABELS } from "../names/directory";
import { CopyButton } from "../routes/common";
import type { ProjectPath } from "../shell/views";
import { usePlainLabels } from "../theme/preferences";
import { Avatar } from "./ui";

// The Lab's page kit, shared by every tab so they read as one app: a top
// band (what this page is, its live facts, and the one next step), a track
// (a flow with live figures), and cards on three surfaces: the page ground,
// the card, and the rows inset in it. See styles/dash.css.

export interface Fact {
  key: string;
  icon: ReactNode;
  text: ReactNode;
  tone?: "warning" | "failing" | "alive" | undefined;
}

/**
 * The first band of a page. `label` gives the themed name as the eyebrow
 * and the plain name as the heading unless `title` replaces it (a record's
 * own name on a record page). `aside` holds the next-step panel.
 */
export function PageTop({
  label,
  title,
  facts,
  meta,
  actions,
  aside,
}: {
  label: Label;
  title?: ReactNode;
  facts?: Fact[];
  meta?: ReactNode;
  actions?: ReactNode;
  aside?: ReactNode;
}) {
  const plain = usePlainLabels();
  const themed = !plain && label.themed !== label.plain;
  // A record page names the record in the heading, so the eyebrow carries
  // the page kind with its plain caption; a view's heading is already plain.
  const eyebrow = title ? (
    themed ? (
      <span className="themed">
        <span className="themed-name">{label.themed}</span>
        <span className="themed-caption">{label.plain}</span>
      </span>
    ) : (
      label.plain
    )
  ) : themed ? (
    <span className="themed-name" aria-hidden="true">
      {label.themed}
    </span>
  ) : undefined;
  return (
    <section className={aside ? "dash-top" : "dash-top dash-top-solo"} aria-labelledby="page-title">
      <div className="dash-intro" data-enter>
        {eyebrow && <p className="dash-eyebrow">{eyebrow}</p>}
        <h1 id="page-title" className={title ? "dash-title dash-title-record" : "dash-title"}>
          {title ?? label.plain}
        </h1>
        {facts && facts.length > 0 && (
          <ul className="dash-facts" aria-label="Right now">
            {facts.map((fact) => (
              <li key={fact.key} className={fact.tone ? `fact-${fact.tone}` : undefined}>
                {fact.icon}
                <span>{fact.text}</span>
              </li>
            ))}
          </ul>
        )}
        {actions && <div className="dash-actions">{actions}</div>}
        {meta && <p className="dash-asof">{meta}</p>}
      </div>
      {aside}
    </section>
  );
}

/** The one primary panel of a page: a pill, a title, the record, one action. */
export function NextPanel({
  pill = "Your next step",
  quiet = false,
  title,
  children,
  footer,
}: {
  pill?: string;
  /** A panel that explains rather than asks: no accent on its pill. */
  quiet?: boolean;
  title: ReactNode;
  children?: ReactNode;
  footer?: ReactNode;
}) {
  return (
    <section className="next" aria-labelledby="next-title" data-enter-media>
      <header className="next-head">
        <span className={quiet ? "next-pill next-pill-quiet" : "next-pill"}>{pill}</span>
        <h2 id="next-title" className="next-title">
          {title}
        </h2>
      </header>
      {children && <div className="next-body">{children}</div>}
      {footer && <footer className="next-foot">{footer}</footer>}
    </section>
  );
}

export function Card({
  id,
  title,
  count,
  action,
  className,
  children,
}: {
  id: string;
  title: ReactNode;
  count?: number | undefined;
  action?: ReactNode;
  className?: string | undefined;
  children: ReactNode;
}) {
  return (
    <section className={["dash-card", className].filter(Boolean).join(" ")} aria-labelledby={id}>
      <header className="card-head">
        <h2 id={id} className="card-title">
          {title}
          {count !== undefined && (
            <span className="card-count">
              {count.toLocaleString()}
              <span className="sr-only"> in total</span>
            </span>
          )}
        </h2>
        {action}
      </header>
      {children}
    </section>
  );
}

export function CardLink({
  to,
  slug,
  search,
  children,
}: {
  to: ProjectPath;
  slug: string;
  search?: Record<string, unknown>;
  children: string;
}) {
  return (
    <Link to={to} params={{ project: slug }} search={search as never} className="card-link">
      {children} <span aria-hidden="true">→</span>
    </Link>
  );
}

/** What a card says when it has nothing to list: an icon and one sentence. */
export function Quiet({ icon, children }: { icon: ReactNode; children: ReactNode }) {
  return (
    <div className="quiet">
      <span className="quiet-icon" aria-hidden="true">
        {icon}
      </span>
      <div>{children}</div>
    </div>
  );
}

export type TrackTone = "warning" | "failing" | "alive" | "review";

export interface TrackStep {
  key: string;
  icon: ReactNode;
  title: ReactNode;
  value?: string | undefined;
  unit?: string | undefined;
  tone?: TrackTone | undefined;
  text?: ReactNode;
  state: "done" | "current" | "todo";
  /** The tag on the current step: "Next" by default. */
  tag?: string | undefined;
  to?: ProjectPath | undefined;
  search?: Record<string, unknown> | undefined;
}

/**
 * A flow as one track: steps with live figures, grouped by `phases`. When
 * `pulse` is set, a pulse runs along the track to the current step once on
 * load and again while the pointer is on it.
 */
export function Track({
  id,
  title,
  hint,
  label,
  steps,
  phases,
  slug,
  pulse = false,
}: {
  id: string;
  title: ReactNode;
  hint?: ReactNode;
  label: string;
  steps: TrackStep[];
  phases?: Array<{ label: string; span: number }> | undefined;
  slug: string;
  pulse?: boolean;
}) {
  const at = steps.findIndex((step) => step.state === "current");
  const reach = at >= 0 ? at : steps.every((step) => step.state === "done") ? steps.length - 1 : 0;
  const style = {
    "--steps": steps.length,
    "--to": steps.length > 1 ? reach / (steps.length - 1) : 0,
  } as CSSProperties;
  return (
    <section className="pipe" aria-labelledby={id} style={style}>
      <header className="card-head">
        <h2 id={id} className="card-title">
          {title}
        </h2>
        {hint && <span className="card-hint">{hint}</span>}
      </header>
      {phases && (
        <ul className="pipe-phases" aria-hidden="true">
          {phases.map((phase) => (
            <li key={phase.label} style={{ "--span": phase.span } as CSSProperties}>
              {phase.label}
            </li>
          ))}
        </ul>
      )}
      <div className="pipe-body">
        <div className="pipe-track" aria-hidden="true">
          <span className="pipe-fill" />
          {pulse && (
            <span className="pipe-run">
              <span className="pipe-pulse" />
            </span>
          )}
        </div>
        <ol className="pipe-steps" aria-label={label}>
          {steps.map((step, index) => {
            const body = (
              <>
                <span className="pipe-node" aria-hidden="true">
                  {step.icon}
                </span>
                <span className="pipe-title">
                  <span className="sr-only">Step {index + 1}: </span>
                  {step.title}
                  {step.state === "current" && (
                    <span className="pipe-next">{step.tag ?? "Next"}</span>
                  )}
                </span>
                {step.value !== undefined && (
                  <span className={`pipe-value${step.tone ? ` tone-${step.tone}` : ""}`}>
                    {step.value} {step.unit && <span className="pipe-unit">{step.unit}</span>}
                  </span>
                )}
                {step.text && <span className="pipe-text">{step.text}</span>}
              </>
            );
            return (
              <li
                key={step.key}
                className={`pipe-step pipe-${step.state}`}
                aria-current={step.state === "current" ? "step" : undefined}
              >
                {step.to ? (
                  <Link
                    to={step.to}
                    params={{ project: slug }}
                    search={step.search as never}
                    className="pipe-link"
                  >
                    {body}
                  </Link>
                ) : (
                  <div className="pipe-link pipe-static">{body}</div>
                )}
              </li>
            );
          })}
        </ol>
      </div>
    </section>
  );
}

/** Two Intents joined by the subjects they both change. */
export function StitchPair({ collision, names }: { collision: CollisionAssessment; names: Names }) {
  const side = (intentId: UUID) => {
    const owner = names.intentOwner(intentId);
    return (
      <span className="pair-side">
        <Avatar human={names.humanRecord(owner)} size={32} />
        <span className="pair-copy">
          <strong>{names.intent(intentId)}</strong>
          <span>{names.human(owner)}</span>
        </span>
      </span>
    );
  };
  return (
    <div className="pair">
      {side(collision.left_intent_id)}
      <span className="pair-link" aria-hidden="true">
        <span className="pair-thread" />
      </span>
      <span className="sr-only">collides with</span>
      {side(collision.right_intent_id)}
      <p className="pair-on">
        <span>{RULE_LABELS[collision.rule_id]} on</span>
        {collision.matched_subjects.slice(0, 2).map((subject) => (
          <code key={subject} className="subject-chip">
            {subject}
          </code>
        ))}
        {collision.matched_subjects.length > 2 && (
          <span>+{collision.matched_subjects.length - 2}</span>
        )}
      </p>
    </div>
  );
}

/** A command in a terminal frame, with a copy button. */
export function Command({ command, note }: { command: string; note: string }) {
  return (
    <div className="term">
      <div className="term-bar" aria-hidden="true">
        <span />
        <span />
        <span />
      </div>
      <p className="term-line">
        <span className="term-prompt" aria-hidden="true">
          $
        </span>
        <code>{command}</code>
        <CopyButton text={command} label="Copy" />
      </p>
      <p className="term-note">{note}</p>
    </div>
  );
}

export function MiniCards({
  cards,
  names,
  slug,
}: {
  cards: BoardCard[];
  names: Names;
  slug: string;
}) {
  return (
    <ul className="mini-cards">
      {cards.slice(0, 3).map((card) => (
        <li key={card.intent_id}>
          <Link
            to="/p/$project/intents/$intent"
            params={{ project: slug, intent: card.intent_id }}
            className="mini-card lift"
          >
            <Avatar human={names.humanRecord(card.owner_human_id)} size={24} />
            <span className="mini-name">{card.summary_line}</span>
            <Meter passing={card.acceptance.passing} total={card.acceptance.required} />
          </Link>
        </li>
      ))}
    </ul>
  );
}

export function Meter({ passing, total }: { passing: number; total: number }) {
  if (total === 0) return <span className="meter-text">No criteria</span>;
  return (
    <span className="meter">
      <span className="meter-bar" aria-hidden="true">
        <span style={{ "--fill": passing / total } as CSSProperties} />
      </span>
      <span className="meter-text">
        {passing}/{total}
        <span className="sr-only"> acceptance criteria proven</span>
      </span>
    </span>
  );
}
