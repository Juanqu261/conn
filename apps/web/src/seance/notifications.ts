import type { Notification, NotificationKind } from "../api/types";
import { anchorSegments, type Segment } from "../feed/sentences";
import type { Names } from "../names/directory";

// One sentence per Bell tower notification (decision 0014). Notifications
// are the recipient's own; the Lab derives no count or metric from them
// beyond the unread badge the recipient sees.

export const NOTIFICATION_LABELS: Record<NotificationKind, string> = {
  mention: "Someone mentions me",
  reply: "Someone replies to my comment",
  collision_opened: "A stitch opens on my Intent",
  collision_state: "A stitch on my Intent changes state",
  proposal: "A proposal is recorded on my stitch",
  combination_failing: "A pair check on my stitch fails",
  charter_assigned: "A Cell Charter is assigned to me",
  bridge_paused: "A bridge pauses after failures (owners)",
};

/** The record a notification opens. */
export function notificationTarget(n: Notification): { kind: string; id: string } {
  if (n.subject.kind === "blueprint_revision") return { kind: "objective", id: n.subject.id };
  return { kind: n.subject.kind, id: n.subject.id };
}

export function describeNotification(n: Notification, names: Names): Segment[] {
  const actor = { name: names.human(n.actor_human_id) };
  const subject = anchorSegments(
    { anchor_kind: n.subject.kind, anchor_id: n.subject.id, anchor_revision: n.subject.revision },
    names,
  );
  switch (n.kind) {
    case "mention":
      return [actor, " mentioned you in the séance of ", ...subject];
    case "reply":
      return [actor, " replied to your comment on ", ...subject];
    case "collision_opened":
      return [actor, " opened ", ...subject, " on your Intent"];
    case "collision_state":
      return [actor, " changed the state of ", ...subject, " on your Intent"];
    case "proposal":
      return [actor, " proposed a non-binding resolution for ", ...subject];
    case "combination_failing":
      return ["A pair check failed for ", ...subject];
    case "charter_assigned":
      return [actor, " assigned you a Cell Charter in ", ...subject];
    case "bridge_paused":
      return ["A Slack or Discord bridge paused after repeated delivery failures"];
    default:
      return ["Something needs you"];
  }
}
