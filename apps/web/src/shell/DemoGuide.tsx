import { useMutation, useQuery } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { Popover } from "radix-ui";
import { useState } from "react";
import { apiSend } from "../api/client";
import { radarQuery, sessionQuery } from "../api/queries";
import type { UUID } from "../api/types";
import { BoltIcon, CheckIcon } from "../components/icons";
import { useProjectData } from "../project";
import type { ProjectPath } from "./views";

// The demo's live beats, for a demo visitor (CONN_DEMO) only. Each beat
// links to the view where it happens and ticks itself off from the
// Project's real state, so the guide never claims something that did not
// happen. The last beat asks the server to land Mara's final proof.

const CAST_SIZE = 5; // the visitor and four fictional teammates

interface Beat {
  key: string;
  title: string;
  text: string;
  to: ProjectPath;
  done: boolean;
}

export function DemoGuide({ projectId, slug }: { projectId: UUID; slug: string }) {
  const session = useQuery(sessionQuery);
  if (!session.data?.demo) return null;
  return <Guide projectId={projectId} slug={slug} />;
}

function Guide({ projectId, slug }: { projectId: UUID; slug: string }) {
  const navigate = useNavigate();
  const radar = useQuery(radarQuery(projectId));
  const { members } = useProjectData(projectId);
  const [alive, setAlive] = useState(false);
  const [open, setOpen] = useState(false);

  const land = useMutation({
    mutationFn: () => apiSend<never>("POST", "/v1/web/demo/alive", { project_id: projectId }),
    onSuccess: () => setAlive(true),
    onError: () => setOpen(true),
  });

  const beats: Beat[] = [
    {
      key: "people",
      title: "Add a teammate",
      text: "Add someone who has signed in by their GitHub login.",
      to: "/p/$project/crew",
      done: (members.data?.members.length ?? 0) > CAST_SIZE,
    },
    {
      key: "stitch",
      title: "Decide the open stitch",
      text: "Two branches conflict. Read the agent's proposal, then drag the card to Resolved.",
      to: "/p/$project/stitches",
      done: radar.isSuccess && radar.data.open_collisions.length === 0,
    },
    {
      key: "charter",
      title: "Accept your Charter",
      text: "Everyone else has accepted theirs. Yours activates the Blueprint.",
      to: "/p/$project/blueprints",
      done: Boolean(radar.data?.active_blueprint),
    },
  ];
  const remaining = beats.filter((beat) => !beat.done).length + (alive ? 0 : 1);

  const playAlive = () => {
    setOpen(false);
    void navigate({ to: "/p/$project/board", params: { project: slug } });
    // Give the Slab a moment to render, so the card visibly comes alive.
    window.setTimeout(() => land.mutate(), 900);
  };

  return (
    <Popover.Root open={open} onOpenChange={setOpen}>
      <Popover.Trigger className="demo-trigger">
        <BoltIcon size={14} className="demo-bolt" />
        <span>Demo guide</span>
        {remaining > 0 && (
          <span className="demo-count">
            {remaining}
            <span className="sr-only"> steps left</span>
          </span>
        )}
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Content className="demo-guide" align="end" sideOffset={8}>
          <p className="demo-guide-title">Your demo Lab</p>
          <p className="demo-guide-lede">
            Northwind Checkout is fictional, and so are your teammates. Everything you change here
            is yours alone.
          </p>
          <ol className="demo-beats">
            {beats.map((beat) => (
              <li key={beat.key} className={beat.done ? "demo-beat done" : "demo-beat"}>
                <span className="demo-tick" aria-hidden="true">
                  {beat.done && <CheckIcon size={12} />}
                </span>
                <span className="demo-beat-body">
                  <Link
                    to={beat.to}
                    params={{ project: slug }}
                    className="demo-beat-title"
                    onClick={() => setOpen(false)}
                  >
                    {beat.title}
                  </Link>
                  <span className="demo-beat-text">
                    {beat.done ? "Done." : beat.text}
                    {beat.done && <span className="sr-only"> {beat.title}</span>}
                  </span>
                </span>
              </li>
            ))}
            <li className={alive ? "demo-beat done" : "demo-beat"}>
              <span className="demo-tick" aria-hidden="true">
                {alive && <CheckIcon size={12} />}
              </span>
              <span className="demo-beat-body">
                <span className="demo-beat-title">Watch it come alive</span>
                <span className="demo-beat-text">
                  {alive
                    ? "Mara's last proof landed. Her Intent is ready for review."
                    : "Mara's Intent is one proof short. Land it and watch the Slab."}
                </span>
                {!alive && (
                  <button
                    type="button"
                    className="button button-primary button-small"
                    disabled={land.isPending}
                    onClick={playAlive}
                  >
                    {land.isPending ? "Landing…" : "Land the last proof"}
                  </button>
                )}
                {land.error && (
                  <span className="demo-beat-error" role="alert">
                    {land.error.message}
                  </span>
                )}
              </span>
            </li>
          </ol>
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  );
}
