import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Dialog } from "radix-ui";
import { type ReactNode, useId, useMemo, useState } from "react";
import { ApiError, apiPost, apiSend } from "../api/client";
import {
  commentVersionsQuery,
  mentionedInQuery,
  preferencesQuery,
  projectKey,
  seancePaths,
  threadQuery,
} from "../api/queries";
import type {
  Comment,
  CommentInput,
  NotificationPreferences,
  ReferenceKind,
  ThreadAnchor,
  ThreadEntry,
  ThreadView,
  UUID,
} from "../api/types";
import { CrossIcon, TombstoneIcon } from "../components/icons";
import { Avatar, CollisionBadge, RelativeTime } from "../components/ui";
import { describeEvent, type Segment } from "../feed/sentences";
import type { Names } from "../names/directory";
import { useProjectData } from "../project";
import { MarkdownText, useProjectSlug, useViewer } from "../routes/common";
import { KIND_LABELS } from "../stitches/decision";
import { CommentBody, RecordLink } from "./CommentBody";
import { Composer } from "./Composer";
import { decodeBody, namesResolver, type TokenResolver } from "./tokens";

// The Séance (decision 0014): the discussion on one record, read like a
// pull-request conversation. Comments carry no authority; decisions appear
// as their own entries and say that they, not any comment, set the state.

const AGENT_ADAPTERS = new Set(["kiro", "mcp"]);

export function Seance({
  projectId,
  anchor,
  title = "Séance",
}: {
  projectId: UUID;
  anchor: ThreadAnchor;
  title?: string;
}) {
  const slug = useProjectSlug();
  const queryClient = useQueryClient();
  const { names } = useProjectData(projectId);
  const { me } = useViewer(projectId);
  const thread = useQuery(threadQuery(projectId, anchor));
  const [older, setOlder] = useState<number[]>([]);
  const resolver = useMemo(() => namesResolver(names), [names]);
  const headingId = useId();

  const refresh = () => {
    void queryClient.invalidateQueries({ queryKey: projectKey("thread", projectId) });
  };
  const post = useMutation({
    mutationFn: (input: CommentInput) => apiPost<Comment>(seancePaths.comments(projectId), input),
    onSuccess: refresh,
  });

  const data = thread.data;
  const referenceKind: ReferenceKind | undefined =
    anchor.kind === "blueprint_revision" ? undefined : anchor.kind;

  return (
    <section className="section seance" aria-labelledby={headingId}>
      <header className="seance-header">
        <h2 id={headingId} className="section-title">
          {title}
          {data && data.comment_count > 0 && (
            <span className="muted"> · {data.comment_count} comments</span>
          )}
        </h2>
        {data?.thread_id && (
          <MuteToggle projectId={projectId} threadId={data.thread_id} muted={data.viewer.muted} />
        )}
      </header>
      <p className="muted seance-note">
        Discussion only. A comment never decides a stitch, accepts a Charter, or approves anything.
      </p>
      {thread.isPending ? (
        <p className="muted" role="status">
          Reading the séance…
        </p>
      ) : thread.isError || !data ? (
        <p className="notice notice-failing" role="alert">
          {thread.error?.message ?? "Conn could not read this thread."}
        </p>
      ) : (
        <>
          {[...older].reverse().map((before) => (
            <OlderPage
              key={before}
              projectId={projectId}
              anchor={anchor}
              before={before}
              names={names}
              resolver={resolver}
              slug={slug}
              me={me}
              onMore={(next) =>
                setOlder((current) => (current.includes(next) ? current : [...current, next]))
              }
              isOldest={before === older[older.length - 1]}
            />
          ))}
          {data.older_before && older.length === 0 && (
            <button
              type="button"
              className="button button-secondary button-small seance-older"
              onClick={() => setOlder([data.older_before ?? 0])}
            >
              Show older entries
            </button>
          )}
          <Timeline view={data} names={names} resolver={resolver} slug={slug} me={me} />
          <Composer
            projectId={projectId}
            placeholder="Write in the séance… @ to mention, # to reference"
            submitLabel="Post"
            busy={post.isPending}
            error={post.error ? errorText(post.error) : undefined}
            onSubmit={async (body, confirmSensitive) => {
              try {
                await post.mutateAsync({
                  anchor,
                  body_markdown: body,
                  confirm_sensitive: confirmSensitive,
                });
                return true;
              } catch {
                return false;
              }
            }}
          />
          {referenceKind && (
            <MentionedIn
              projectId={projectId}
              kind={referenceKind}
              recordId={anchor.id}
              names={names}
              slug={slug}
            />
          )}
        </>
      )}
    </section>
  );
}

function errorText(error: Error): string {
  if (error instanceof ApiError && error.code === "browser_only") {
    return "Comments are posted only from Conn Lab.";
  }
  return error.message;
}

function OlderPage({
  projectId,
  anchor,
  before,
  names,
  resolver,
  slug,
  me,
  onMore,
  isOldest,
}: {
  projectId: UUID;
  anchor: ThreadAnchor;
  before: number;
  names: Names;
  resolver: TokenResolver;
  slug: string;
  me: UUID | undefined;
  onMore(before: number): void;
  isOldest: boolean;
}) {
  const page = useQuery(threadQuery(projectId, anchor, before));
  if (!page.data) {
    return <p className="muted">Reading older entries…</p>;
  }
  return (
    <>
      {isOldest && page.data.older_before && (
        <button
          type="button"
          className="button button-secondary button-small seance-older"
          onClick={() => onMore(page.data.older_before ?? 0)}
        >
          Show older entries
        </button>
      )}
      <Timeline view={page.data} names={names} resolver={resolver} slug={slug} me={me} />
    </>
  );
}

/** Top-level entries in cursor order, with replies under their parent. */
function Timeline({
  view,
  names,
  resolver,
  slug,
  me,
}: {
  view: ThreadView;
  names: Names;
  resolver: TokenResolver;
  slug: string;
  me: UUID | undefined;
}) {
  const replies = new Map<UUID, Comment[]>();
  const shown = new Set<UUID>();
  for (const entry of view.entries) {
    if (entry.comment && !entry.comment.parent_comment_id) shown.add(entry.comment.comment_id);
  }
  for (const entry of view.entries) {
    const parent = entry.comment?.parent_comment_id;
    if (entry.comment && parent && shown.has(parent)) {
      replies.set(parent, [...(replies.get(parent) ?? []), entry.comment]);
    }
  }
  return (
    <ol className="seance-timeline">
      {view.entries.map((entry) => {
        const comment = entry.comment;
        if (comment?.parent_comment_id && shown.has(comment.parent_comment_id)) return null;
        return (
          <li
            key={`${entry.kind}-${entry.event_sequence}`}
            className={`seance-entry seance-${entryClass(entry)}`}
          >
            {comment ? (
              <>
                {comment.parent_comment_id && (
                  <p className="row-meta">↳ Reply to an earlier comment</p>
                )}
                <CommentView
                  comment={comment}
                  view={view}
                  names={names}
                  resolver={resolver}
                  slug={slug}
                  me={me}
                />
                {(replies.get(comment.comment_id) ?? []).map((reply) => (
                  <div key={reply.comment_id} className="seance-reply">
                    <CommentView
                      comment={reply}
                      view={view}
                      names={names}
                      resolver={resolver}
                      slug={slug}
                      me={me}
                    />
                  </div>
                ))}
              </>
            ) : (
              <EventEntry entry={entry} names={names} slug={slug} />
            )}
          </li>
        );
      })}
    </ol>
  );
}

function entryClass(entry: ThreadEntry): string {
  if (entry.decision) return "decision";
  if (entry.proposal) return "proposal";
  return entry.kind;
}

function Sentence({ segments }: { segments: Segment[] }) {
  return (
    <>
      {segments.map((segment, index) => {
        const key = `${index}`;
        if (typeof segment === "string") return <span key={key}>{segment}</span>;
        if ("name" in segment) return <strong key={key}>{segment.name}</strong>;
        return (
          <code key={key} className="mono">
            {segment.code}
          </code>
        );
      })}
    </>
  );
}

/** An event entry reads exactly like its Lightning feed line. */
function EventEntry({ entry, names, slug }: { entry: ThreadEntry; names: Names; slug: string }) {
  const event = entry.event;
  if (!event) return null;
  const line = describeEvent(event, names);
  const link = eventLink(event.entity_type, event.entity_id, event.payload, slug);
  if (entry.decision) {
    return (
      <div className="seance-decision">
        <p className="seance-event-line">
          <span aria-hidden="true">▣ </span>
          <strong>Decision</strong> by {names.human(entry.decision.decided_by_human_id)}:{" "}
          {entry.decision.binding ? "binding" : "non-binding"}{" "}
          {KIND_LABELS[entry.decision.kind].toLowerCase()}
          {entry.decision_state && (
            <>
              {" "}
              → <CollisionBadge state={entry.decision_state} />
            </>
          )}
          <span className="feed-time">
            {" "}
            <RelativeTime value={event.occurred_at} />
          </span>
        </p>
        <MarkdownText text={entry.decision.rationale_markdown} />
        <p className="seance-authority">
          This decision set the stitch state. Comments carry no authority.
        </p>
      </div>
    );
  }
  if (entry.proposal) {
    const agent =
      entry.proposal_author_adapter && AGENT_ADAPTERS.has(entry.proposal_author_adapter);
    return (
      <div className="seance-proposal">
        <p className="seance-event-line">
          <span aria-hidden="true">◇ </span>
          <strong>Proposal</strong> · {KIND_LABELS[entry.proposal.kind].toLowerCase()} ·{" "}
          {agent
            ? `agent-authored via ${entry.proposal_author_adapter === "kiro" ? "Kiro" : "an MCP client"} by `
            : "by "}
          {names.human(event.actor_human_id)} ·{" "}
          <span className="badge badge-neutral">non-binding</span>
          <span className="feed-time">
            {" "}
            <RelativeTime value={event.occurred_at} />
          </span>
        </p>
        <MarkdownText text={entry.proposal.rationale_markdown} />
      </div>
    );
  }
  return (
    <p className={`seance-event-line tone-${line.tone}`}>
      <span aria-hidden="true">⚡ </span>
      {link ? (
        <RecordLink slug={slug} kind={link.kind} id={link.id}>
          <Sentence segments={line.segments} />
        </RecordLink>
      ) : (
        <Sentence segments={line.segments} />
      )}
      <span className="feed-time">
        {" "}
        <RelativeTime value={event.occurred_at} />
      </span>
    </p>
  );
}

/** The record an event names, for its link. */
function eventLink(
  entityType: string,
  entityId: UUID,
  payload: Record<string, unknown>,
  _slug: string,
): { kind: string; id: UUID } | undefined {
  if (entityType === "intent") return { kind: "intent", id: entityId };
  if (entityType === "collision") return { kind: "collision", id: entityId };
  if (entityType === "semantic_claim" && typeof payload.intent_id === "string")
    return { kind: "intent", id: payload.intent_id };
  if (entityType === "combination_check" && typeof payload.collision_id === "string")
    return { kind: "collision", id: payload.collision_id };
  if (entityType === "objective" || entityType === "blueprint" || entityType === "charter_decision")
    return { kind: "objective", id: entityId };
  return undefined;
}

function CommentView({
  comment,
  view,
  names,
  resolver,
  slug,
  me,
}: {
  comment: Comment;
  view: ThreadView;
  names: Names;
  resolver: TokenResolver;
  slug: string;
  me: UUID | undefined;
}) {
  const projectId = view.project_id;
  const queryClient = useQueryClient();
  const [mode, setMode] = useState<"read" | "reply" | "edit">("read");
  const [history, setHistory] = useState(false);
  const [hiding, setHiding] = useState(false);
  const owner = view.viewer.role === "owner";
  const mine = comment.author_human_id === me;
  const refresh = () =>
    void queryClient.invalidateQueries({ queryKey: projectKey("thread", projectId) });

  const reply = useMutation({
    mutationFn: (input: CommentInput) => apiPost<Comment>(seancePaths.comments(projectId), input),
    onSuccess: () => {
      setMode("read");
      refresh();
    },
  });
  const edit = useMutation({
    mutationFn: (input: { body_markdown: string; confirm_sensitive: boolean }) =>
      apiSend<Comment>("PATCH", seancePaths.comment(projectId, comment.comment_id), {
        expected_version: comment.version,
        ...input,
      }),
    onSuccess: () => {
      setMode("read");
      refresh();
    },
  });
  const remove = useMutation({
    mutationFn: () =>
      apiSend<Comment>("DELETE", seancePaths.comment(projectId, comment.comment_id)),
    onSuccess: refresh,
  });
  const unhide = useMutation({
    mutationFn: () => apiPost<Comment>(seancePaths.unhide(projectId, comment.comment_id)),
    onSuccess: refresh,
  });

  const author = (
    <span className="comment-author">
      <Avatar human={names.humanRecord(comment.author_human_id)} size={22} />{" "}
      {names.human(comment.author_human_id)}
    </span>
  );
  const time = (
    <span className="feed-time">
      <RelativeTime value={comment.created_at} />
    </span>
  );

  let body: ReactNode;
  if (comment.state === "deleted") {
    body = (
      <p className="comment-tombstone">
        <TombstoneIcon size={14} /> Comment deleted by its author.
      </p>
    );
  } else if (comment.state === "hidden") {
    body = (
      <div className="comment-tombstone">
        <p>Hidden by a Project owner.</p>
        {owner && comment.hidden_reason && (
          <p className="row-meta">
            Hidden by {names.human(comment.hidden_by_human_id)}: {comment.hidden_reason}
          </p>
        )}
      </div>
    );
  } else if (mode === "edit") {
    const decoded = decodeBody(comment.body_markdown ?? "", resolver);
    body = (
      <Composer
        projectId={projectId}
        initialText={decoded.text}
        initialPicks={decoded.picks}
        placeholder="Edit your comment"
        submitLabel="Save"
        busy={edit.isPending}
        error={
          edit.error instanceof ApiError && edit.error.code === "stale_revision"
            ? "This comment changed since you opened it. Reload the thread and edit again."
            : edit.error?.message
        }
        onCancel={() => setMode("read")}
        onSubmit={async (text, confirmSensitive) => {
          try {
            await edit.mutateAsync({ body_markdown: text, confirm_sensitive: confirmSensitive });
            return true;
          } catch {
            return false;
          }
        }}
      />
    );
  } else {
    body = <CommentBody markdown={comment.body_markdown ?? ""} resolver={resolver} slug={slug} />;
  }

  return (
    <article className="comment" aria-label={`Comment by ${names.human(comment.author_human_id)}`}>
      <header className="comment-header">
        {author} {time}
        {comment.edited && comment.state === "visible" && (
          <button type="button" className="link-button" onClick={() => setHistory(true)}>
            (edited)
          </button>
        )}
      </header>
      {body}
      {mode === "read" && (
        <div className="comment-actions">
          {!comment.parent_comment_id && (
            <button type="button" className="link-button" onClick={() => setMode("reply")}>
              Reply
            </button>
          )}
          {mine && comment.state === "visible" && (
            <button type="button" className="link-button" onClick={() => setMode("edit")}>
              Edit
            </button>
          )}
          {mine && comment.state !== "deleted" && (
            <button
              type="button"
              className="link-button"
              disabled={remove.isPending}
              onClick={() => {
                if (
                  window.confirm(
                    "Delete this comment? A tombstone with your name and the time stays.",
                  )
                ) {
                  remove.mutate();
                }
              }}
            >
              Delete
            </button>
          )}
          {owner && comment.state === "visible" && (
            <button type="button" className="link-button" onClick={() => setHiding(true)}>
              Hide
            </button>
          )}
          {owner && comment.state === "hidden" && (
            <button
              type="button"
              className="link-button"
              disabled={unhide.isPending}
              onClick={() => unhide.mutate()}
            >
              Unhide
            </button>
          )}
          {owner && comment.state === "hidden" && (
            <button type="button" className="link-button" onClick={() => setHistory(true)}>
              Show hidden versions
            </button>
          )}
        </div>
      )}
      {mode === "reply" && (
        <div className="seance-reply">
          <Composer
            projectId={projectId}
            placeholder={`Reply to ${names.human(comment.author_human_id)}`}
            submitLabel="Reply"
            busy={reply.isPending}
            error={reply.error?.message}
            onCancel={() => setMode("read")}
            onSubmit={async (text, confirmSensitive) => {
              try {
                await reply.mutateAsync({
                  anchor: view.anchor,
                  parent_comment_id: comment.comment_id,
                  body_markdown: text,
                  confirm_sensitive: confirmSensitive,
                });
                return true;
              } catch {
                return false;
              }
            }}
          />
        </div>
      )}
      {history && (
        <HistoryDialog
          projectId={projectId}
          commentId={comment.comment_id}
          resolver={resolver}
          slug={slug}
          onClose={() => setHistory(false)}
        />
      )}
      {hiding && (
        <HideDialog
          projectId={projectId}
          commentId={comment.comment_id}
          onClose={() => setHiding(false)}
        />
      )}
    </article>
  );
}

function HistoryDialog({
  projectId,
  commentId,
  resolver,
  slug,
  onClose,
}: {
  projectId: UUID;
  commentId: UUID;
  resolver: TokenResolver;
  slug: string;
  onClose(): void;
}) {
  const versions = useQuery(commentVersionsQuery(projectId, commentId));
  return (
    <Dialog.Root open onOpenChange={(open) => !open && onClose()}>
      <Dialog.Portal>
        <Dialog.Overlay className="dialog-overlay" />
        <Dialog.Content className="dialog dialog-wide" aria-describedby={undefined}>
          <header className="dialog-header">
            <Dialog.Title className="dialog-title">Comment history</Dialog.Title>
            <Dialog.Close className="icon-button" aria-label="Close">
              <CrossIcon />
            </Dialog.Close>
          </header>
          {versions.isPending ? (
            <p className="muted">Reading versions…</p>
          ) : versions.data && versions.data.versions.length > 0 ? (
            <ol className="seance-versions">
              {[...versions.data.versions].reverse().map((version) => (
                <li key={version.version}>
                  <p className="row-meta">
                    Version {version.version} · <RelativeTime value={version.created_at} />
                  </p>
                  <CommentBody markdown={version.body_markdown} resolver={resolver} slug={slug} />
                </li>
              ))}
            </ol>
          ) : (
            <p className="muted">No versions are shown for this comment.</p>
          )}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}

function HideDialog({
  projectId,
  commentId,
  onClose,
}: {
  projectId: UUID;
  commentId: UUID;
  onClose(): void;
}) {
  const queryClient = useQueryClient();
  const [reason, setReason] = useState("");
  const ids = useId();
  const hide = useMutation({
    mutationFn: () =>
      apiPost<Comment>(seancePaths.hide(projectId, commentId), { reason: reason.trim() }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: projectKey("thread", projectId) });
      onClose();
    },
  });
  return (
    <Dialog.Root open onOpenChange={(open) => !open && onClose()}>
      <Dialog.Portal>
        <Dialog.Overlay className="dialog-overlay" />
        <Dialog.Content className="dialog" aria-describedby={`${ids}-desc`}>
          <header className="dialog-header">
            <Dialog.Title className="dialog-title">Hide this comment</Dialog.Title>
            <Dialog.Close className="icon-button" aria-label="Close without hiding">
              <CrossIcon />
            </Dialog.Close>
          </header>
          <Dialog.Description id={`${ids}-desc`} className="dialog-description">
            Everyone sees “Hidden by a Project owner” instead. Owners see your name and reason, and
            any owner can unhide it.
          </Dialog.Description>
          <label className="field-block">
            <span>Reason</span>
            <textarea
              value={reason}
              maxLength={1000}
              rows={3}
              onChange={(event) => setReason(event.target.value)}
            />
          </label>
          {hide.error && (
            <p className="notice notice-failing" role="alert">
              {hide.error.message}
            </p>
          )}
          <footer className="dialog-footer">
            <Dialog.Close className="button button-secondary">Cancel</Dialog.Close>
            <button
              type="button"
              className="button button-primary"
              disabled={reason.trim() === "" || hide.isPending}
              onClick={() => hide.mutate()}
            >
              Hide comment
            </button>
          </footer>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}

function MuteToggle({
  projectId,
  threadId,
  muted,
}: {
  projectId: UUID;
  threadId: UUID;
  muted: boolean;
}) {
  const queryClient = useQueryClient();
  const prefs = useQuery(preferencesQuery(projectId));
  const toggle = useMutation({
    mutationFn: async () => {
      const current = prefs.data;
      if (!current) throw new Error("Preferences are still loading.");
      const muted_thread_ids = muted
        ? current.muted_thread_ids.filter((id) => id !== threadId)
        : [...current.muted_thread_ids, threadId];
      return apiSend<NotificationPreferences>("PUT", seancePaths.preferences(projectId), {
        ...current,
        muted_thread_ids,
      });
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: projectKey("preferences", projectId) });
      void queryClient.invalidateQueries({ queryKey: projectKey("thread", projectId) });
    },
  });
  return (
    <button
      type="button"
      className="chip"
      aria-pressed={muted}
      disabled={!prefs.data || toggle.isPending}
      onClick={() => toggle.mutate()}
      title="A muted thread sends you no notifications"
    >
      {muted ? "Muted" : "Mute thread"}
    </button>
  );
}

function MentionedIn({
  projectId,
  kind,
  recordId,
  names,
  slug,
}: {
  projectId: UUID;
  kind: ReferenceKind;
  recordId: UUID;
  names: Names;
  slug: string;
}) {
  const list = useQuery(mentionedInQuery(projectId, kind, recordId));
  const threads = list.data?.threads ?? [];
  if (threads.length === 0) return null;
  return (
    <div className="seance-mentioned">
      <h3 className="subsection-title">Mentioned in</h3>
      <ul className="list">
        {threads.map((thread) => (
          <li key={thread.thread_id} className="row">
            <RecordLink
              slug={slug}
              kind={thread.anchor.kind === "blueprint_revision" ? "objective" : thread.anchor.kind}
              id={thread.anchor.id}
            >
              {anchorName(thread.anchor, names)}
            </RecordLink>
            <span className="row-meta">
              {" "}
              · {thread.comment_count} {thread.comment_count === 1 ? "comment" : "comments"} ·{" "}
              <RelativeTime value={thread.last_at} />
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}

/** The current name of a thread's record. */
export function anchorName(anchor: ThreadAnchor, names: Names): string {
  switch (anchor.kind) {
    case "intent":
      return names.intent(anchor.id);
    case "objective":
      return names.objective(anchor.id);
    case "collision": {
      const collision = names.collision(anchor.id);
      return collision ? names.collisionName(collision) : "A stitch";
    }
    default:
      return `Blueprint revision ${anchor.revision ?? "?"}`;
  }
}
