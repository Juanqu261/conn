import { useQuery } from "@tanstack/react-query";
import { Link, useParams, useSearch } from "@tanstack/react-router";
import { type CSSProperties, type ReactNode, useEffect } from "react";
import { boardQuery } from "../api/queries";
import type {
  BoardView,
  CollisionAssessment,
  EvidenceCoverage,
  Lane,
  RadarObjective,
  RadarView,
  UUID,
} from "../api/types";
import { LANE_ORDER, LANES, lanesById } from "../board/lanes";
import { PageGuide } from "../components/flow";
import {
  BellIcon,
  BlueprintIcon,
  BoltIcon,
  FogIcon,
  JarIcon,
  MapIcon,
  PulseIcon,
  QuestionIcon,
  ReviewIcon,
  ScalesIcon,
  ScreenIcon,
  SearchIcon,
  TerminalIcon,
} from "../components/icons";
import { LogoMark } from "../components/Logo";
import {
  Card,
  CardLink,
  Command,
  MiniCards,
  NextPanel,
  PageTop,
  Quiet,
  StitchPair,
  Track,
  type TrackTone,
} from "../components/page";

import { useDocumentTitle } from "../components/title";
import {
  Avatar,
  CollisionBadge,
  CopyIdMenu,
  EvidenceBadge,
  formatRelative,
  OutcomeBadge,
  ThemedLabel,
  useNow,
} from "../components/ui";
import { LABELS } from "../labels";
import { type Names, projectIdFromSlug, RULE_LABELS } from "../names/directory";
import {
  type Figures,
  figures,
  JOURNEY,
  type JourneyStep,
  type Next,
  nextAction,
  plural,
  stepState,
} from "../overview/journey";
import { useProjectData } from "../project";
import type { ProjectPath } from "../shell/views";

const SOURCE_KINDS: Record<NonNullable<RadarObjective["source_kind"]>, string> = {
  kiro_spec: "Kiro spec",
  speckit_feature: "Spec Kit feature",
  github_issue: "GitHub issue",
};

/**
 * The Lab: where the Project stands and what to do next (requirement 6).
 * The top band names the one next action and shows the record it is about;
 * the pipeline teaches Conn's flow with the Project's live figures; the
 * cards below hold the records behind them. Nothing here counts or ranks
 * people.
 */
export function Overview() {
  const { project: slug } = useParams({ from: "/p/$project" });
  const { focus } = useSearch({ from: "/p/$project/" });
  const projectId = projectIdFromSlug(slug);
  const { radar, names } = useProjectData(projectId);
  const board = useQuery(boardQuery(projectId));
  const now = useNow();
  useDocumentTitle(
    radar.data ? `${LABELS.lab.themed} · ${radar.data.project.name}` : LABELS.lab.themed,
  );

  useEffect(() => {
    if (!focus || !radar.data) return;
    const element = document.getElementById(focus.replace(":", "-"));
    if (!element) return;
    element.scrollIntoView({ block: "center" });
    element.classList.add("focused");
    element.focus({ preventScroll: true });
    const timer = window.setTimeout(() => element.classList.remove("focused"), 2400);
    return () => window.clearTimeout(timer);
  }, [focus, radar.data]);

  if (radar.isPending) {
    return (
      <div className="page" role="status">
        <p className="muted">Reading the Lab…</p>
      </div>
    );
  }
  if (radar.isError) {
    return (
      <div className="page">
        <div className="notice notice-failing" role="alert">
          <p>{radar.error.message}</p>
          <button
            type="button"
            className="button button-secondary"
            onClick={() => void radar.refetch()}
          >
            Try again
          </button>
        </div>
      </div>
    );
  }

  const view = radar.data;
  const f = figures(view, board.data);
  const next = nextAction(f);

  return (
    <div className="page page-dash">
      <PageTop
        label={LABELS.lab}
        title={view.project.name}
        facts={[
          {
            key: "work",
            icon: <JarIcon size={16} />,
            text: plural(f.intents, "piece of work in flight", "pieces of work in flight"),
          },
          {
            key: "stitches",
            icon: <ScalesIcon size={16} />,
            tone: f.undecided > 0 ? "warning" : undefined,
            text:
              f.undecided > 0
                ? `${plural(f.undecided, "stitch waits", "stitches wait")} on a human`
                : "No stitch waits on a human",
          },
          {
            key: "proof",
            icon: <BoltIcon size={16} />,
            text:
              f.criteria > 0
                ? `${f.proven} of ${f.criteria} acceptance criteria proven`
                : "No acceptance criteria yet",
          },
        ]}
        meta={
          <>
            Event {view.as_of_event.toLocaleString()} · read{" "}
            {formatRelative(radar.dataUpdatedAt, now)}
          </>
        }
        aside={<NextStep next={next} slug={slug} view={view} board={board.data} names={names} />}
      />

      <Pipeline f={f} next={next} slug={slug} />

      <div className="bento">
        <StitchesCard view={view} names={names} slug={slug} />
        <ProofCard view={view} />
        <WorkCard view={view} board={board.data} names={names} slug={slug} />
        <QuestionsCard view={view} />
      </div>

      <PageGuide id="overview" title="How the Lab fits in">
        <div className="guide-columns">
          <WorkLoop />
          <Tools slug={slug} />
        </div>
      </PageGuide>
    </div>
  );
}

// ---------- The next step ----------

const NEXT: Record<
  Next["kind"],
  (count: number) => {
    title: string;
    to: ProjectPath;
    search?: Record<string, unknown>;
    action: string;
  }
> = {
  first_objective: () => ({
    title: "Add the first Objective",
    to: "/p/$project/blueprints",
    action: "Open Plans",
  }),
  first_intent: () => ({
    title: "Start the first piece of work",
    to: "/p/$project/board",
    action: "Open the board",
  }),
  decide: (count) => ({
    title: `Decide ${plural(count, "stitch", "stitches")}`,
    to: "/p/$project/stitches",
    action: "Open Stitches",
  }),
  pair_checks: (count) => ({
    title: `${plural(count, "pair check is", "pair checks are")} not passing`,
    to: "/p/$project/stitches",
    action: "Open Stitches",
  }),
  prove: (count) => ({
    title: `${plural(count, "Intent needs", "Intents need")} proof`,
    to: "/p/$project/board",
    search: { lane: "charging" },
    action: "See what is missing",
  }),
  review: (count) => ({
    title: `${plural(count, "Intent is", "Intents are")} ready for review`,
    to: "/p/$project/board",
    search: { lane: "alive" },
    action: "Open ready work",
  }),
  quiet: () => ({
    title: "All quiet",
    to: "/p/$project/feed",
    action: "Open the feed",
  }),
};

/** The one primary action on the page, shown with the record it is about. */
function NextStep({
  next,
  slug,
  view,
  board,
  names,
}: {
  next: Next;
  slug: string;
  view: RadarView;
  board: BoardView | undefined;
  names: Names;
}) {
  const content = NEXT[next.kind](next.count);
  const lane = (name: Lane) => board?.lanes.find((item) => item.lane === name)?.cards ?? [];
  const stitch =
    next.kind === "decide"
      ? view.open_collisions.find((c) => c.state === "open")
      : next.kind === "pair_checks"
        ? view.open_collisions.find(
            (c) => c.latest_combination_outcome && c.latest_combination_outcome !== "passing",
          )
        : undefined;
  return (
    <NextPanel
      title={content.title}
      footer={
        <>
          {stitch ? (
            <Link
              to="/p/$project/stitches/$collision"
              params={{ project: slug, collision: stitch.collision_id }}
              className="button button-primary"
            >
              Review both sides
            </Link>
          ) : (
            <Link
              to={content.to}
              params={{ project: slug }}
              search={content.search as never}
              className="button button-primary"
            >
              {content.action}
            </Link>
          )}
          {stitch && next.count > 1 && (
            <Link to="/p/$project/stitches" params={{ project: slug }} className="next-more">
              All {next.count} on Stitches
            </Link>
          )}
        </>
      }
    >
      {stitch ? (
        <StitchPair collision={stitch} names={names} />
      ) : next.kind === "first_objective" ? (
        <Command
          command="conn start --spec .kiro/specs/<feature>"
          note="Import a Kiro spec, a Spec Kit feature, or a GitHub issue."
        />
      ) : next.kind === "first_intent" ? (
        <Command command="/conn-start" note="Run it in Kiro, or conn start in a terminal." />
      ) : next.kind === "prove" ? (
        <MiniCards cards={lane("charging")} names={names} slug={slug} />
      ) : next.kind === "review" ? (
        <MiniCards cards={lane("alive")} names={names} slug={slug} />
      ) : (
        <p className="next-quiet">Nothing waits on you. New collisions show up in the feed.</p>
      )}
    </NextPanel>
  );
}

// ---------- The pipeline ----------

const STEPS: Record<
  JourneyStep,
  {
    icon: ReactNode;
    title: string;
    text: string;
    to: ProjectPath;
    search?: Record<string, unknown>;
  }
> = {
  plan: {
    icon: <BlueprintIcon />,
    title: "Plan",
    text: "Objectives say what to build",
    to: "/p/$project/blueprints",
  },
  start: {
    icon: <JarIcon />,
    title: "Start",
    text: "An agent publishes its Intent",
    to: "/p/$project/board",
  },
  collide: {
    icon: <MapIcon />,
    title: "Collide",
    text: "Conn spots overlapping work",
    to: "/p/$project/map",
  },
  decide: {
    icon: <ScalesIcon />,
    title: "Decide",
    text: "A human settles each stitch",
    to: "/p/$project/stitches",
  },
  prove: {
    icon: <BoltIcon />,
    title: "Prove",
    text: "Checks prove the criteria",
    to: "/p/$project/board",
    search: { lane: "charging" },
  },
  review: {
    icon: <ReviewIcon />,
    title: "Review",
    text: "Read the proof, then merge",
    to: "/p/$project/board",
    search: { lane: "alive" },
  },
};

function figure(
  step: JourneyStep,
  f: Figures,
): { value: string; unit: string; tone?: TrackTone | undefined } {
  switch (step) {
    case "plan":
      return { value: String(f.objectives), unit: f.objectives === 1 ? "Objective" : "Objectives" };
    case "start":
      return { value: String(f.intents), unit: "active" };
    case "collide":
      return { value: String(f.stitches), unit: "open", tone: f.stitches ? "warning" : undefined };
    case "decide":
      return f.pairTrouble > 0 && f.undecided === 0
        ? { value: String(f.pairTrouble), unit: "checks failing", tone: "failing" }
        : {
            value: String(f.undecided),
            unit: "to decide",
            tone: f.undecided ? "warning" : undefined,
          };
    case "prove":
      return f.criteria > 0
        ? { value: `${f.proven}/${f.criteria}`, unit: "proven", tone: "review" }
        : { value: "0", unit: "criteria" };
    case "review":
      return {
        value: String(f.lanes.alive),
        unit: "ready",
        tone: f.lanes.alive ? "alive" : undefined,
      };
  }
}

/** Conn's flow as one track, with a pulse running to the step that waits. */
function Pipeline({ f, next, slug }: { f: Figures; next: Next; slug: string }) {
  return (
    <Track
      id="pipe-title"
      title="How work moves through Conn"
      hint="Select a step to open it"
      label="Conn's flow, with this Project's figures"
      slug={slug}
      pulse
      phases={[
        { label: "Before editing", span: 2 },
        { label: "During work", span: 2 },
        { label: "Before merging", span: 2 },
      ]}
      steps={JOURNEY.map((step) => {
        const meta = STEPS[step];
        const fig = figure(step, f);
        return {
          key: step,
          icon: meta.icon,
          title: meta.title,
          value: fig.value,
          unit: fig.unit,
          tone: fig.tone,
          text: meta.text,
          state: stepState(step, next),
          to: meta.to,
          search: meta.search,
        };
      })}
    />
  );
}

// ---------- Cards ----------

function StitchesCard({ view, names, slug }: { view: RadarView; names: Names; slug: string }) {
  const collisions = view.open_collisions;
  return (
    <Card
      id="stitches-heading"
      className="span-7"
      title={<ThemedLabel label={LABELS.stitches} />}
      count={collisions.length}
      action={
        <CardLink to="/p/$project/stitches" slug={slug}>
          Board
        </CardLink>
      }
    >
      <span id="stitches" className="anchor" />
      {collisions.length === 0 ? (
        <Quiet icon={<ScalesIcon />}>No two Intents change the same thing right now.</Quiet>
      ) : (
        <ul className="dash-list">
          {collisions.map((collision) => (
            <CollisionRow
              key={collision.collision_id}
              collision={collision}
              names={names}
              slug={slug}
            />
          ))}
        </ul>
      )}
      <footer className="card-foot">
        <p className="card-foot-title">A decision moves a stitch to</p>
        <p className="card-foot-row">
          <CollisionBadge state="under_review" />
          <CollisionBadge state="resolved" />
          <CollisionBadge state="dismissed" />
        </p>
        <p className="card-foot-note">
          It takes a rationale and is recorded. A comment never decides a stitch.
        </p>
      </footer>
    </Card>
  );
}

function CollisionRow({
  collision,
  names,
  slug,
}: {
  collision: CollisionAssessment;
  names: Names;
  slug: string;
}) {
  const end = (intentId: UUID) => {
    const owner = names.intentOwner(intentId);
    return (
      <span className="stitch-end">
        <Avatar human={names.humanRecord(owner)} size={22} />
        <strong>{names.intent(intentId)}</strong>
      </span>
    );
  };
  return (
    <li className="dash-row lift" id={`collision-${collision.collision_id}`} tabIndex={-1}>
      <Link
        to="/p/$project/stitches/$collision"
        params={{ project: slug, collision: collision.collision_id }}
        className="dash-row-link"
      >
        <span className="dash-row-main">
          <span className="stitch-pair">
            {end(collision.left_intent_id)}
            <span className="stitch-line" aria-hidden="true" />
            <span className="sr-only">collides with</span>
            {end(collision.right_intent_id)}
          </span>
          <span className="dash-row-meta">
            {RULE_LABELS[collision.rule_id]} ·{" "}
            <code className="mono">{collision.matched_subjects[0]}</code>
            {collision.matched_subjects.length > 1 && ` +${collision.matched_subjects.length - 1}`}
          </span>
        </span>
        <span className="dash-row-side">
          <CollisionBadge state={collision.state} />
          {collision.latest_combination_outcome && (
            <OutcomeBadge outcome={collision.latest_combination_outcome} />
          )}
        </span>
      </Link>
      <CopyIdMenu id={collision.collision_id} what={names.collisionName(collision)} />
    </li>
  );
}

function ProofCard({ view }: { view: RadarView }) {
  return (
    <Card
      id="objectives-heading"
      className="span-5"
      title={<ThemedLabel label={LABELS.objectives} />}
      count={view.objectives.length}
    >
      <span id="objectives" className="anchor" />
      {view.objectives.length === 0 ? (
        <Quiet icon={<BlueprintIcon />}>
          Import a Kiro spec, Spec Kit feature, or GitHub issue with{" "}
          <code className="mono">conn start</code>.
        </Quiet>
      ) : (
        <ul className="dash-list">
          {view.objectives.map((objective) => (
            <ObjectiveRow
              key={objective.objective_id}
              objective={objective}
              coverage={view.evidence_coverage}
            />
          ))}
        </ul>
      )}
    </Card>
  );
}

function ObjectiveRow({
  objective,
  coverage,
}: {
  objective: RadarObjective;
  coverage: EvidenceCoverage[];
}) {
  const criteria = coverage.filter(
    (entry) =>
      entry.objective_id === objective.objective_id &&
      entry.objective_revision === objective.revision,
  );
  const passing = criteria.filter((entry) => entry.state === "passing" && !entry.stale).length;
  const share = criteria.length ? passing / criteria.length : 0;
  return (
    <li className="dash-row" id={`objective-${objective.objective_id}`} tabIndex={-1}>
      <span className="proof-ring" style={{ "--share": share } as CSSProperties} aria-hidden="true">
        <span>{criteria.length ? `${Math.round(share * 100)}%` : "–"}</span>
      </span>
      <div className="dash-row-main">
        <p className="dash-row-title">{objective.title}</p>
        <p className="dash-row-meta">
          {criteria.length
            ? `${passing} of ${criteria.length} criteria proven`
            : "No criteria tracked"}
          {objective.source_kind && ` · ${SOURCE_KINDS[objective.source_kind]}`}
        </p>
        {criteria.length > 0 && (
          <ul className="key-chips" aria-label="Acceptance criteria">
            {criteria.map((entry) => (
              <li key={entry.acceptance_key} className="key-chip">
                <code className="mono">{entry.acceptance_key}</code>
                <EvidenceBadge
                  state={entry.stale && entry.state === "passing" ? "stale" : entry.state}
                />
              </li>
            ))}
          </ul>
        )}
      </div>
      <CopyIdMenu id={objective.objective_id} what={objective.title} />
    </li>
  );
}

const LANE_TONE: Record<Lane, string> = {
  assembling: "neutral",
  stitching: "warning",
  charging: "review",
  alive: "alive",
  buried: "muted",
};

function WorkCard({
  view,
  board,
  names,
  slug,
}: {
  view: RadarView;
  board: BoardView | undefined;
  names: Names;
  slug: string;
}) {
  const lanes = lanesById(board);
  const total = board?.lanes.reduce((sum, lane) => sum + lane.count, 0) ?? 0;
  return (
    <Card
      id="specimens-heading"
      className="span-7"
      title={<ThemedLabel label={LABELS.specimens} />}
      count={view.active_intents.length}
      action={
        <CardLink to="/p/$project/board" slug={slug}>
          Board
        </CardLink>
      }
    >
      <span id="specimens" className="anchor" />
      {total > 0 && board && (
        <div className="lanes-bar">
          <div className="lanes-track" aria-hidden="true">
            {LANE_ORDER.map((lane) => {
              const count = board.lanes.find((item) => item.lane === lane)?.count ?? 0;
              return count > 0 ? (
                <span
                  key={lane}
                  className={`lanes-seg tone-bg-${LANE_TONE[lane]}`}
                  style={{ flexGrow: count }}
                />
              ) : null;
            })}
          </div>
          <ul className="lanes-legend" aria-label="Intents by lane">
            {LANE_ORDER.map((lane) => {
              const count = board.lanes.find((item) => item.lane === lane)?.count ?? 0;
              return (
                <li key={lane}>
                  <Link
                    to="/p/$project/board"
                    params={{ project: slug }}
                    search={{ lane } as never}
                    className="lanes-key"
                  >
                    <span className={`lanes-dot tone-bg-${LANE_TONE[lane]}`} aria-hidden="true" />
                    {LANES[lane].plain} <strong>{count}</strong>
                  </Link>
                </li>
              );
            })}
          </ul>
        </div>
      )}
      {view.active_intents.length === 0 ? (
        <Quiet icon={<JarIcon />}>
          Run <code className="mono">/conn-start</code> in Kiro or{" "}
          <code className="mono">conn start</code> in a terminal.
        </Quiet>
      ) : (
        <ul className="dash-list">
          {view.active_intents.map((intent) => {
            const owner = names.intentOwner(intent.intent_id);
            const name = names.intent(intent.intent_id);
            const lane = lanes.get(intent.intent_id);
            return (
              <li
                key={intent.intent_id}
                className="dash-row lift"
                id={`intent-${intent.intent_id}`}
                tabIndex={-1}
              >
                <Link
                  to="/p/$project/intents/$intent"
                  params={{ project: slug, intent: intent.intent_id }}
                  className="dash-row-link"
                >
                  <Avatar human={names.humanRecord(owner)} size={30} />
                  <span className="dash-row-main">
                    <span className="dash-row-title">{name}</span>
                    <span className="dash-row-meta">
                      {names.human(owner)}
                      {intent.branch_ref && (
                        <>
                          {" "}
                          · <code className="mono">{intent.branch_ref}</code>
                        </>
                      )}
                    </span>
                  </span>
                  {lane && (
                    <span className={`lane-chip tone-${LANE_TONE[lane]}`}>
                      <span className={`lanes-dot tone-bg-${LANE_TONE[lane]}`} aria-hidden="true" />
                      {LANES[lane].plain}
                    </span>
                  )}
                </Link>
                <CopyIdMenu id={intent.intent_id} what={name} />
              </li>
            );
          })}
        </ul>
      )}
    </Card>
  );
}

function QuestionsCard({ view }: { view: RadarView }) {
  return (
    <Card
      id="questions-heading"
      className="span-5"
      title={<ThemedLabel label={LABELS.questions} />}
      count={view.open_questions.length + view.known_unknowns.length}
    >
      <span id="questions" className="anchor" />
      <span id="unknowns" className="anchor" />
      {view.open_questions.length + view.known_unknowns.length === 0 ? (
        <Quiet icon={<QuestionIcon />}>No open questions or known unknowns.</Quiet>
      ) : (
        <ul className="notes">
          {view.open_questions.map((item) => (
            <li key={`q-${item}`} className="note">
              <span className="note-icon" aria-hidden="true">
                <QuestionIcon size={16} />
              </span>
              <span>
                <span className="note-kind">Open question</span>
                {item}
              </span>
            </li>
          ))}
          {view.known_unknowns.map((item) => (
            <li key={`u-${item}`} className="note">
              <span className="note-icon" aria-hidden="true">
                <FogIcon size={16} />
              </span>
              <span>
                <span className="note-kind">Known unknown</span>
                {item}
              </span>
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}

// ---------- How the Lab fits in ----------

/** Agents and the CLI write; Conn compares; the Lab shows and records decisions. */
function WorkLoop() {
  return (
    <ol className="work-loop" aria-label="Where each part happens">
      <li className="work-node">
        <span className="work-icon" aria-hidden="true">
          <TerminalIcon />
        </span>
        <span className="work-title">Kiro or a terminal</span>
        <span className="work-text">
          Agents publish Intents and evidence with <code className="mono">/conn-start</code>
        </span>
      </li>
      <li className="work-node work-hub">
        <span className="work-icon" aria-hidden="true">
          <LogoMark size={28} />
        </span>
        <span className="work-title">Conn</span>
        <span className="work-text">Compares every Intent with all the others</span>
      </li>
      <li className="work-node">
        <span className="work-icon" aria-hidden="true">
          <ScreenIcon />
        </span>
        <span className="work-title">This Lab</span>
        <span className="work-text">Shows it live; you decide stitches and Charters</span>
      </li>
    </ol>
  );
}

const TOOLS: Array<{ to: ProjectPath; icon: ReactNode; title: string; text: string; key: string }> =
  [
    {
      to: "/p/$project/feed",
      icon: <BoltIcon />,
      title: "Feed",
      text: "What just happened",
      key: "f",
    },
    {
      to: "/p/$project/bell",
      icon: <BellIcon />,
      title: "Bell",
      text: "Mentions and stitches on your work",
      key: "n",
    },
    {
      to: "/p/$project/pulse",
      icon: <PulseIcon />,
      title: "Pulse",
      text: "How the Project is trending",
      key: "p",
    },
  ];

function Tools({ slug }: { slug: string }) {
  return (
    <ul className="tools">
      {TOOLS.map((tool) => (
        <li key={tool.to}>
          <Link to={tool.to} params={{ project: slug }} className="tool">
            <span className="tool-icon" aria-hidden="true">
              {tool.icon}
            </span>
            <span className="tool-copy">
              <span className="tool-title">{tool.title}</span>
              <span className="tool-text">{tool.text}</span>
            </span>
            <span className="tool-keys" aria-hidden="true">
              <kbd className="kbd">g</kbd> <kbd className="kbd">{tool.key}</kbd>
            </span>
          </Link>
        </li>
      ))}
      <li className="tool tool-static">
        <span className="tool-icon" aria-hidden="true">
          <SearchIcon />
        </span>
        <span className="tool-copy">
          <span className="tool-title">Search</span>
          <span className="tool-text">Jump to any record by name</span>
        </span>
        <span className="tool-keys">
          <kbd className="kbd">Ctrl K</kbd>
        </span>
      </li>
    </ul>
  );
}
