import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useId, useState } from "react";
import { ApiError, apiPost, apiSend } from "../api/client";
import { bridgesQuery, projectKey, seancePaths } from "../api/queries";
import type { Bridge, BridgeEventKind, BridgeTestResult, UUID } from "../api/types";
import { BoltIcon, CrossIcon, StitchIcon } from "../components/icons";
import { PageTop } from "../components/page";
import { useDocumentTitle } from "../components/title";
import { EmptyState, RelativeTime } from "../components/ui";
import { useProjectData } from "../project";
import { QueryState, useProjectId, useViewer } from "./common";

// Outbound Slack and Discord bridges (decision 0014), for Project owners.
// Conn posts names, the event sentence, and a Lab link; it never posts
// comments, proposals, or rationale, and never reads from Slack or Discord.

export const BRIDGE_KINDS: Array<{ kind: BridgeEventKind; text: string }> = [
  { kind: "collision_opened", text: "A stitch opens" },
  { kind: "collision_decided", text: "A stitch is decided" },
  { kind: "combination_failing", text: "A pair check fails" },
  { kind: "intent_alive", text: "An Intent is ready for review (“It’s alive!”)" },
  { kind: "objective_revision", text: "An Objective revision is published" },
  { kind: "charter_decided", text: "A Cell Charter is accepted or rejected" },
];

const DEFAULT_KINDS: BridgeEventKind[] = [
  "collision_opened",
  "collision_decided",
  "combination_failing",
];

export function Bridges() {
  const projectId = useProjectId();
  const { role } = useViewer(projectId);
  const bridges = useQuery({ ...bridgesQuery(projectId), enabled: role === "owner" });
  useDocumentTitle("Bridges");
  return (
    <div className="page page-narrow page-dash">
      <PageTop
        label={{ themed: "Bridges", plain: "Slack and Discord bridges" }}
        facts={[
          {
            key: "posts",
            icon: <BoltIcon size={16} />,
            text: "Posts collisions and decisions where your team already talks",
          },
          {
            key: "content",
            icon: <StitchIcon size={16} />,
            text: "Names, the event sentence, and a Lab link; never comments or rationale",
          },
          {
            key: "reads",
            icon: <CrossIcon size={16} />,
            text: "Conn never reads from Slack or Discord",
          },
        ]}
        meta={
          bridges.data
            ? `${bridges.data.bridges.length} ${bridges.data.bridges.length === 1 ? "bridge" : "bridges"}`
            : undefined
        }
      />
      {role !== "owner" ? (
        <EmptyState title="Only Project owners manage bridges.">
          Ask a Project owner to add or change a bridge.
        </EmptyState>
      ) : (
        <QueryState query={bridges} what="the bridges">
          {() => {
            const data = bridges.data;
            if (!data) return null;
            return (
              <>
                {!data.available && (
                  <p className="notice notice-warning" role="status">
                    {data.unavailable_reason}
                  </p>
                )}
                {data.bridges.length === 0 ? (
                  <EmptyState title="No bridges yet.">
                    Add a Slack or Discord webhook below.
                  </EmptyState>
                ) : (
                  <section className="section" aria-labelledby="bridges-title">
                    <h2 id="bridges-title" className="section-title">
                      Your bridges
                    </h2>
                    <ul className="list bridge-list">
                      {data.bridges.map((bridge) => (
                        <BridgeRow key={bridge.bridge_id} projectId={projectId} bridge={bridge} />
                      ))}
                    </ul>
                  </section>
                )}
                {data.available && <AddBridge projectId={projectId} />}
              </>
            );
          }}
        </QueryState>
      )}
    </div>
  );
}

function KindChoices({
  value,
  onChange,
  disabled,
}: {
  value: BridgeEventKind[];
  onChange(next: BridgeEventKind[]): void;
  disabled?: boolean;
}) {
  return (
    <fieldset className="choice-group">
      <legend>Post when</legend>
      {BRIDGE_KINDS.map(({ kind, text }) => (
        <label key={kind} className="choice">
          <input
            type="checkbox"
            checked={value.includes(kind)}
            disabled={disabled}
            onChange={(event) =>
              onChange(
                event.target.checked
                  ? BRIDGE_KINDS.map((item) => item.kind).filter(
                      (item) => item === kind || value.includes(item),
                    )
                  : value.filter((item) => item !== kind),
              )
            }
          />
          {text}
        </label>
      ))}
    </fieldset>
  );
}

function AddBridge({ projectId }: { projectId: UUID }) {
  const queryClient = useQueryClient();
  const [url, setUrl] = useState("");
  const [kinds, setKinds] = useState<BridgeEventKind[]>(DEFAULT_KINDS);
  const ids = useId();
  const add = useMutation({
    mutationFn: () =>
      apiPost<Bridge>(seancePaths.bridges(projectId), { url: url.trim(), event_kinds: kinds }),
    onSuccess: () => {
      // The URL is a secret: forget it as soon as Conn has it.
      setUrl("");
      void queryClient.invalidateQueries({ queryKey: projectKey("bridges", projectId) });
    },
  });
  return (
    <section className="section" aria-labelledby={`${ids}-title`}>
      <h2 id={`${ids}-title`} className="section-title">
        Add a bridge
      </h2>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          add.mutate();
        }}
      >
        <label className="field-block">
          <span>Webhook URL</span>
          <input
            type="password"
            autoComplete="off"
            spellCheck={false}
            value={url}
            placeholder="https://hooks.slack.com/services/… or https://discord.com/api/webhooks/…"
            onChange={(event) => setUrl(event.target.value)}
          />
        </label>
        <p className="row-meta">
          Only Slack incoming-webhook and Discord webhook URLs are accepted. Conn stores the URL
          encrypted and shows only its host and last four characters afterwards.
        </p>
        <KindChoices value={kinds} onChange={setKinds} />
        {add.error && (
          <p className="notice notice-failing" role="alert">
            {add.error.message}
          </p>
        )}
        <button
          type="submit"
          className="button button-primary"
          disabled={add.isPending || url.trim() === "" || kinds.length === 0}
        >
          Add bridge
        </button>
      </form>
    </section>
  );
}

function BridgeRow({ projectId, bridge }: { projectId: UUID; bridge: Bridge }) {
  const queryClient = useQueryClient();
  const { names } = useProjectData(projectId);
  const [replacing, setReplacing] = useState(false);
  const [url, setUrl] = useState("");
  const [test, setTest] = useState<BridgeTestResult | undefined>();
  const refresh = () =>
    void queryClient.invalidateQueries({ queryKey: projectKey("bridges", projectId) });
  const update = useMutation({
    mutationFn: (input: {
      state?: "active" | "paused";
      event_kinds?: BridgeEventKind[];
      url?: string;
    }) => apiSend<Bridge>("PATCH", seancePaths.bridge(projectId, bridge.bridge_id), input),
    onSuccess: () => {
      setReplacing(false);
      setUrl("");
      refresh();
    },
  });
  const remove = useMutation({
    mutationFn: () => apiSend<never>("DELETE", seancePaths.bridge(projectId, bridge.bridge_id)),
    onSuccess: refresh,
  });
  const send = useMutation({
    mutationFn: async () =>
      (await apiPost<BridgeTestResult>(seancePaths.testBridge(projectId, bridge.bridge_id))).data,
    onSuccess: (result) => {
      setTest(result);
      refresh();
    },
  });
  const service = bridge.kind === "slack" ? "Slack" : "Discord";
  const error = update.error ?? remove.error ?? send.error;
  return (
    <li className="row bridge">
      <div className="row-main">
        <span className="row-title">
          {service} · <code className="mono">{bridge.url_hint}</code>
        </span>
        <span className={`badge badge-${bridge.state === "active" ? "alive" : "warning"}`}>
          {bridge.state === "active" ? "Active" : "Paused"}
        </span>
      </div>
      <p className="row-meta">
        Added by {names.human(bridge.created_by_human_id)} ·{" "}
        <RelativeTime value={bridge.created_at} />
      </p>
      {bridge.state === "paused" && (
        <p
          className={`notice ${bridge.paused_reason === "failures" ? "notice-failing" : "notice-warning"}`}
        >
          {bridge.paused_reason === "failures"
            ? "Paused after five failed delivery attempts in a row. Check the webhook, replace it if needed, then resume."
            : "Paused by a Project owner. Messages wait and are sent on resume."}
        </p>
      )}
      <KindChoices
        value={bridge.event_kinds}
        disabled={update.isPending}
        onChange={(next) => next.length > 0 && update.mutate({ event_kinds: next })}
      />
      {bridge.recent_attempts.length > 0 && (
        <details className="bridge-attempts">
          <summary>Recent deliveries</summary>
          <ul>
            {bridge.recent_attempts.map((attempt) => (
              <li key={`${attempt.attempted_at}-${attempt.outcome}`}>
                {attempt.outcome}
                {attempt.http_status ? ` · HTTP ${attempt.http_status}` : ""}
                {attempt.error_class ? ` · ${attempt.error_class}` : ""} ·{" "}
                <RelativeTime value={attempt.attempted_at} />
              </li>
            ))}
          </ul>
        </details>
      )}
      {replacing && (
        <form
          onSubmit={(event) => {
            event.preventDefault();
            update.mutate({ url: url.trim() });
          }}
        >
          <label className="field-block">
            <span>New webhook URL</span>
            <input
              type="password"
              autoComplete="off"
              value={url}
              onChange={(event) => setUrl(event.target.value)}
            />
          </label>
          <div className="row-actions">
            <button
              type="button"
              className="button button-secondary button-small"
              onClick={() => setReplacing(false)}
            >
              Cancel
            </button>
            <button
              type="submit"
              className="button button-primary button-small"
              disabled={url.trim() === ""}
            >
              Replace URL
            </button>
          </div>
        </form>
      )}
      {test && (
        <p className={`notice ${test.delivered ? "notice-alive" : "notice-failing"}`} role="status">
          {test.delivered
            ? "Test message delivered."
            : `The test message failed${test.http_status ? ` with HTTP ${test.http_status}` : ""}${test.error_class ? ` (${test.error_class})` : ""}.`}
        </p>
      )}
      {error && (
        <p className="notice notice-failing" role="alert">
          {error instanceof ApiError ? error.message : String(error)}
        </p>
      )}
      <div className="row-actions">
        <button
          type="button"
          className="button button-secondary button-small"
          disabled={send.isPending}
          onClick={() => send.mutate()}
        >
          {send.isPending ? "Sending…" : "Send test message"}
        </button>
        <button
          type="button"
          className="button button-secondary button-small"
          disabled={update.isPending}
          onClick={() => update.mutate({ state: bridge.state === "active" ? "paused" : "active" })}
        >
          {bridge.state === "active" ? "Pause" : "Resume"}
        </button>
        {!replacing && (
          <button
            type="button"
            className="button button-secondary button-small"
            onClick={() => setReplacing(true)}
          >
            Replace URL…
          </button>
        )}
        <button
          type="button"
          className="button button-secondary button-small"
          disabled={remove.isPending}
          onClick={() => {
            if (window.confirm(`Delete the ${service} bridge? Pending messages are dropped.`))
              remove.mutate();
          }}
        >
          Delete
        </button>
      </div>
    </li>
  );
}
