import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { useState } from "react";
import { apiSend } from "../api/client";
import { notificationsQuery, preferencesQuery, projectKey, seancePaths } from "../api/queries";
import type { Notification, NotificationKind, NotificationPreferences, UUID } from "../api/types";
import { BellIcon, PersonIcon } from "../components/icons";
import { Card, PageTop, Quiet } from "../components/page";
import { useDocumentTitle } from "../components/title";
import { RelativeTime } from "../components/ui";
import type { Segment } from "../feed/sentences";
import { LABELS } from "../labels";
import { useProjectData } from "../project";
import { RecordLink } from "../seance/CommentBody";
import {
  describeNotification,
  NOTIFICATION_LABELS,
  notificationTarget,
} from "../seance/notifications";
import { QueryState, useProjectId, useProjectSlug, useViewer } from "./common";

const KINDS = Object.keys(NOTIFICATION_LABELS) as NotificationKind[];

/**
 * The Bell tower (decision 0014): the signed-in Human's own notifications in
 * this Project, with read state, kinds, and muted threads. Nobody else can
 * see them, and the Lab derives no metric from them.
 */
export function BellTower() {
  const projectId = useProjectId();
  const slug = useProjectSlug();
  const queryClient = useQueryClient();
  const list = useQuery(notificationsQuery(projectId));
  const { names } = useProjectData(projectId);
  const { role } = useViewer(projectId);
  const [selected, setSelected] = useState<ReadonlySet<UUID>>(new Set());
  useDocumentTitle(LABELS.bell.themed);

  const mark = useMutation({
    mutationFn: (input: { read: boolean; ids?: UUID[]; all?: boolean }) =>
      apiSend<never>("PATCH", seancePaths.notifications, {
        read: input.read,
        ...(input.all ? { all: true, project_id: projectId } : { notification_ids: input.ids }),
      }),
    onSuccess: () => {
      setSelected(new Set());
      void queryClient.invalidateQueries({ queryKey: ["notifications"] });
    },
  });

  const toggle = (id: UUID) =>
    setSelected((current) => {
      const next = new Set(current);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });

  return (
    <div className="page page-narrow page-dash">
      <PageTop
        label={LABELS.bell}
        facts={[
          {
            key: "unread",
            icon: <BellIcon size={16} />,
            tone: (list.data?.unread_count ?? 0) > 0 ? "warning" : undefined,
            text: `${list.data?.unread_count ?? 0} unread`,
          },
          {
            key: "private",
            icon: <PersonIcon size={16} />,
            text: "Only you see these: mentions, replies, and changes on your work",
          },
        ]}
        actions={
          role === "owner" && (
            <Link
              className="button button-secondary button-small"
              to="/p/$project/bridges"
              params={{ project: slug }}
            >
              Slack and Discord bridges
            </Link>
          )
        }
      />
      <QueryState query={list} what="your notifications">
        {() => {
          const notifications = list.data?.notifications ?? [];
          return (
            <Card
              id="bell-list-title"
              title="Notifications"
              count={notifications.length}
              action={
                <div className="row-actions bell-actions">
                  <button
                    type="button"
                    className="button button-secondary button-small"
                    disabled={selected.size === 0 || mark.isPending}
                    onClick={() => mark.mutate({ read: true, ids: [...selected] })}
                  >
                    Mark selected read
                  </button>
                  <button
                    type="button"
                    className="button button-secondary button-small"
                    disabled={(list.data?.unread_count ?? 0) === 0 || mark.isPending}
                    onClick={() => mark.mutate({ read: true, all: true })}
                  >
                    Mark all read
                  </button>
                </div>
              }
            >
              {notifications.length === 0 ? (
                <Quiet icon={<BellIcon />}>
                  The bell is quiet. It rings when someone mentions you, replies to you, or touches
                  your Intents and Charters.
                </Quiet>
              ) : (
                <ol className="list bell-list">
                  {notifications.map((notification) => (
                    <BellItem
                      key={notification.notification_id}
                      notification={notification}
                      segments={describeNotification(notification, names)}
                      slug={slug}
                      selected={selected.has(notification.notification_id)}
                      onSelect={() => toggle(notification.notification_id)}
                      onOpen={() => {
                        if (!notification.read_at)
                          mark.mutate({ read: true, ids: [notification.notification_id] });
                      }}
                      onUnread={() =>
                        mark.mutate({ read: false, ids: [notification.notification_id] })
                      }
                    />
                  ))}
                </ol>
              )}
            </Card>
          );
        }}
      </QueryState>
      <Preferences projectId={projectId} />
    </div>
  );
}

function BellItem({
  notification,
  segments,
  slug,
  selected,
  onSelect,
  onOpen,
  onUnread,
}: {
  notification: Notification;
  segments: Segment[];
  slug: string;
  selected: boolean;
  onSelect(): void;
  onOpen(): void;
  onUnread(): void;
}) {
  const unread = !notification.read_at;
  const target = notificationTarget(notification);
  const text = segments.map((segment, index) => {
    const key = `${index}`;
    if (typeof segment === "string") return <span key={key}>{segment}</span>;
    if ("name" in segment) return <strong key={key}>{segment.name}</strong>;
    return (
      <code key={key} className="mono">
        {segment.code}
      </code>
    );
  });
  return (
    <li className={unread ? "row bell-item bell-unread" : "row bell-item"}>
      <input
        type="checkbox"
        checked={selected}
        onChange={onSelect}
        aria-label="Select this notification"
      />
      <span className="bell-dot" aria-hidden="true">
        {unread ? <BellIcon size={16} /> : null}
      </span>
      <span className="bell-text">
        <span className="sr-only">{unread ? "Unread: " : ""}</span>
        {target.kind === "bridge" ? (
          <Link to="/p/$project/bridges" params={{ project: slug }} onClick={onOpen}>
            {text}
          </Link>
        ) : (
          <span onClickCapture={onOpen}>
            <RecordLink slug={slug} kind={target.kind} id={target.id}>
              {text}
            </RecordLink>
          </span>
        )}
        <span className="feed-time">
          {" "}
          <RelativeTime value={notification.created_at} />
        </span>
      </span>
      {!unread && (
        <button type="button" className="link-button" onClick={onUnread}>
          Mark unread
        </button>
      )}
    </li>
  );
}

function Preferences({ projectId }: { projectId: UUID }) {
  const queryClient = useQueryClient();
  const prefs = useQuery(preferencesQuery(projectId));
  const save = useMutation({
    mutationFn: (next: NotificationPreferences) =>
      apiSend<NotificationPreferences>("PUT", seancePaths.preferences(projectId), next),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: projectKey("preferences", projectId) });
      void queryClient.invalidateQueries({ queryKey: projectKey("thread", projectId) });
    },
  });
  return (
    <section className="section" aria-labelledby="bell-prefs">
      <h2 id="bell-prefs" className="section-title">
        What rings the bell
      </h2>
      <QueryState query={prefs} what="your preferences">
        {() => {
          const data = prefs.data;
          if (!data) return null;
          return (
            <>
              <fieldset className="choice-group">
                <legend>Notify me when</legend>
                {KINDS.map((kind) => (
                  <label key={kind} className="choice">
                    <input
                      type="checkbox"
                      checked={data.kinds.includes(kind)}
                      disabled={save.isPending}
                      onChange={(event) =>
                        save.mutate({
                          ...data,
                          kinds: event.target.checked
                            ? KINDS.filter((item) => item === kind || data.kinds.includes(item))
                            : data.kinds.filter((item) => item !== kind),
                        })
                      }
                    />
                    {NOTIFICATION_LABELS[kind]}
                  </label>
                ))}
              </fieldset>
              <p className="muted">
                {data.muted_thread_ids.length === 0
                  ? "No muted threads. Mute a thread from its séance."
                  : `${data.muted_thread_ids.length} muted ${data.muted_thread_ids.length === 1 ? "thread" : "threads"}.`}{" "}
                {data.muted_thread_ids.length > 0 && (
                  <button
                    type="button"
                    className="link-button"
                    onClick={() => save.mutate({ ...data, muted_thread_ids: [] })}
                  >
                    Unmute all
                  </button>
                )}
              </p>
              {save.error && (
                <p className="notice notice-failing" role="alert">
                  {save.error.message}
                </p>
              )}
            </>
          );
        }}
      </QueryState>
    </section>
  );
}
