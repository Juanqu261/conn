import { queryOptions } from "@tanstack/react-query";
import { apiGet, apiGetText } from "./client";
import type {
  BlueprintRevisionView,
  BoardView,
  BridgeList,
  CollisionList,
  CollisionState,
  CommentVersionList,
  ConflictContextPack,
  EvidenceReferenceList,
  IntentList,
  IntentView,
  NotificationList,
  NotificationPreferences,
  Objective,
  ProjectInsights,
  ProjectList,
  ProjectMemberList,
  ProjectStatus,
  RadarView,
  ReferenceKind,
  ReferenceList,
  ResolutionDecision,
  ResolutionProposalList,
  ReviewPacket,
  ThreadAnchor,
  ThreadView,
  UUID,
  WebLabStatus,
  WebSession,
} from "./types";

/**
 * Read models scoped to one Project; the stream invalidates them by kind.
 * Every key starts with [kind, projectId], so invalidating a kind also
 * refreshes its per-record queries.
 */
export type ProjectQueryKind =
  | "radar"
  | "intents"
  | "members"
  | "board"
  | "intent"
  | "evidence"
  | "review"
  | "collision"
  | "collisions"
  | "status"
  | "plans"
  | "insights"
  | "thread"
  | "bridges"
  | "preferences";

export const projectKey = (kind: ProjectQueryKind, projectId: UUID) => [kind, projectId] as const;

const path = (projectId: UUID, rest: string) =>
  `/v1/projects/${encodeURIComponent(projectId)}${rest}`;

const id = encodeURIComponent;

export const sessionQuery = queryOptions({
  queryKey: ["session"],
  queryFn: async () => (await apiGet<WebSession>("/v1/web/session")).data,
  retry: false,
  staleTime: 5 * 60_000,
});

export const labStatusQuery = queryOptions({
  queryKey: ["lab"],
  queryFn: async () => (await apiGet<WebLabStatus>("/v1/web/lab")).data,
  staleTime: 60_000,
});

export const projectsQuery = queryOptions({
  queryKey: ["projects"],
  queryFn: async () => (await apiGet<ProjectList>("/v1/projects")).data,
});

export const radarQuery = (projectId: UUID) =>
  queryOptions({
    queryKey: projectKey("radar", projectId),
    queryFn: async () => (await apiGet<RadarView>(path(projectId, "/radar"))).data,
  });

export const intentsQuery = (projectId: UUID) =>
  queryOptions({
    queryKey: projectKey("intents", projectId),
    queryFn: async () => (await apiGet<IntentList>(path(projectId, "/intents"))).data,
  });

export const membersQuery = (projectId: UUID) =>
  queryOptions({
    queryKey: projectKey("members", projectId),
    queryFn: async () => (await apiGet<ProjectMemberList>(path(projectId, "/members"))).data,
  });

export const boardQuery = (projectId: UUID, windowDays = 14) =>
  queryOptions({
    queryKey: [...projectKey("board", projectId), windowDays] as const,
    queryFn: async () =>
      (await apiGet<BoardView>(path(projectId, `/board?window_days=${windowDays}`))).data,
  });

/** One Intent, at its current revision or an exact earlier one. */
export const intentQuery = (projectId: UUID, intentId: UUID, revision?: number) =>
  queryOptions({
    queryKey: [...projectKey("intent", projectId), intentId, revision ?? "current"] as const,
    queryFn: async () =>
      (
        await apiGet<IntentView>(
          path(projectId, `/intents/${id(intentId)}${revision ? `?revision=${revision}` : ""}`),
        )
      ).data,
  });

export const evidenceQuery = (projectId: UUID, intentId: UUID) =>
  queryOptions({
    queryKey: [...projectKey("evidence", projectId), intentId] as const,
    queryFn: async () =>
      (await apiGet<EvidenceReferenceList>(path(projectId, `/intents/${id(intentId)}/evidence`)))
        .data,
  });

export const reviewPacketQuery = (projectId: UUID, intentId: UUID) =>
  queryOptions({
    queryKey: [...projectKey("review", projectId), intentId, "json"] as const,
    queryFn: async () =>
      (
        await apiGet<ReviewPacket>(
          path(projectId, `/intents/${id(intentId)}/review-packet?format=json`),
        )
      ).data,
  });

export const reviewMarkdownQuery = (projectId: UUID, intentId: UUID) =>
  queryOptions({
    queryKey: [...projectKey("review", projectId), intentId, "markdown"] as const,
    queryFn: () =>
      apiGetText(path(projectId, `/intents/${id(intentId)}/review-packet?format=markdown`)),
  });

/** A collision in any state, with both Intents, claims, and pair checks. */
export const collisionContextQuery = (projectId: UUID, collisionId: UUID) =>
  queryOptions({
    queryKey: [...projectKey("collision", projectId), collisionId, "context"] as const,
    queryFn: async () =>
      (await apiGet<ConflictContextPack>(path(projectId, `/collisions/${id(collisionId)}/context`)))
        .data,
  });

export const proposalsQuery = (projectId: UUID, collisionId: UUID) =>
  queryOptions({
    queryKey: [...projectKey("collision", projectId), collisionId, "proposals"] as const,
    queryFn: async () =>
      (
        await apiGet<ResolutionProposalList>(
          path(projectId, `/collisions/${id(collisionId)}/proposals`),
        )
      ).data,
  });

export const decisionQuery = (projectId: UUID, decisionId: UUID) =>
  queryOptions({
    queryKey: [...projectKey("collision", projectId), "decision", decisionId] as const,
    queryFn: async () =>
      (await apiGet<ResolutionDecision>(path(projectId, `/decisions/${id(decisionId)}`))).data,
    // Decisions are immutable.
    staleTime: Number.POSITIVE_INFINITY,
  });

export const collisionsInStateQuery = (projectId: UUID, state: CollisionState) =>
  queryOptions({
    queryKey: [...projectKey("collisions", projectId), state] as const,
    queryFn: async () =>
      (await apiGet<CollisionList>(path(projectId, `/collisions?state=${state}&limit=50`))).data,
  });

export const statusQuery = (projectId: UUID) =>
  queryOptions({
    queryKey: projectKey("status", projectId),
    queryFn: async () => (await apiGet<ProjectStatus>(path(projectId, "/status"))).data,
  });

export const objectiveRevisionQuery = (projectId: UUID, objectiveId: UUID, revision: number) =>
  queryOptions({
    queryKey: [...projectKey("plans", projectId), "objective", objectiveId, revision] as const,
    queryFn: async () =>
      (
        await apiGet<Objective>(
          path(projectId, `/objectives/${id(objectiveId)}/revisions/${revision}`),
        )
      ).data,
  });

export const blueprintRevisionQuery = (projectId: UUID, blueprintId: UUID, revision: number) =>
  queryOptions({
    queryKey: [...projectKey("plans", projectId), "blueprint", blueprintId, revision] as const,
    queryFn: async () =>
      (
        await apiGet<BlueprintRevisionView>(
          path(projectId, `/blueprints/${id(blueprintId)}/revisions/${revision}`),
        )
      ).data,
  });

export const insightsQuery = (projectId: UUID, sinceDays: number) =>
  queryOptions({
    queryKey: [...projectKey("insights", projectId), sinceDays] as const,
    queryFn: async () =>
      (await apiGet<ProjectInsights>(path(projectId, `/insights?since_days=${sinceDays}`))).data,
  });

export const decisionsPath = (projectId: UUID, collisionId: UUID) =>
  path(projectId, `/collisions/${id(collisionId)}/decisions`);

export const charterDecisionPath = (
  projectId: UUID,
  blueprintId: UUID,
  revision: number,
  cellId: UUID,
  outcome: "accept" | "reject",
) =>
  path(
    projectId,
    `/blueprints/${id(blueprintId)}/revisions/${revision}/cells/${id(cellId)}/${outcome}`,
  );

export const eventsPath = (projectId: UUID, after: number, limit: number) =>
  path(projectId, `/events?after=${after}&limit=${limit}`);

export const streamPath = (projectId: UUID, after: number) =>
  path(projectId, `/events/stream?after=${after}`);

// ---------- the Séance and the Bell tower (decision 0014) ----------

const anchorQuery = (anchor: ThreadAnchor) =>
  `anchor_kind=${anchor.kind}&anchor_id=${id(anchor.id)}${
    anchor.revision ? `&anchor_revision=${anchor.revision}` : ""
  }`;

export const anchorKey = (anchor: ThreadAnchor) =>
  [anchor.kind, anchor.id, anchor.revision ?? 0] as const;

/** One record's timeline; before pages to older entries. */
export const threadQuery = (projectId: UUID, anchor: ThreadAnchor, before?: number) =>
  queryOptions({
    queryKey: [...projectKey("thread", projectId), ...anchorKey(anchor), before ?? 0] as const,
    queryFn: async () =>
      (
        await apiGet<ThreadView>(
          path(projectId, `/threads?${anchorQuery(anchor)}${before ? `&before=${before}` : ""}`),
        )
      ).data,
  });

export const commentVersionsQuery = (projectId: UUID, commentId: UUID) =>
  queryOptions({
    queryKey: [...projectKey("thread", projectId), "versions", commentId] as const,
    queryFn: async () =>
      (await apiGet<CommentVersionList>(path(projectId, `/comments/${id(commentId)}/versions`)))
        .data,
  });

export const mentionedInQuery = (projectId: UUID, kind: ReferenceKind, recordId: UUID) =>
  queryOptions({
    queryKey: [...projectKey("thread", projectId), "mentioned-in", kind, recordId] as const,
    queryFn: async () =>
      (await apiGet<ReferenceList>(path(projectId, `/references/${kind}/${id(recordId)}`))).data,
  });

/** The signed-in Human's own notifications; never another Human's. */
export const notificationsQuery = (projectId?: UUID) =>
  queryOptions({
    queryKey: ["notifications", projectId ?? "all"] as const,
    queryFn: async () =>
      (
        await apiGet<NotificationList>(
          `/v1/notifications${projectId ? `?project_id=${id(projectId)}` : ""}`,
        )
      ).data,
    refetchInterval: 60_000,
  });

export const preferencesQuery = (projectId: UUID) =>
  queryOptions({
    queryKey: projectKey("preferences", projectId),
    queryFn: async () =>
      (await apiGet<NotificationPreferences>(path(projectId, "/notification-preferences"))).data,
  });

export const bridgesQuery = (projectId: UUID) =>
  queryOptions({
    queryKey: projectKey("bridges", projectId),
    queryFn: async () => (await apiGet<BridgeList>(path(projectId, "/bridges"))).data,
    retry: false,
  });

export const seancePaths = {
  comments: (projectId: UUID) => path(projectId, "/threads/comments"),
  comment: (projectId: UUID, commentId: UUID) => path(projectId, `/comments/${id(commentId)}`),
  hide: (projectId: UUID, commentId: UUID) => path(projectId, `/comments/${id(commentId)}/hide`),
  unhide: (projectId: UUID, commentId: UUID) =>
    path(projectId, `/comments/${id(commentId)}/unhide`),
  preferences: (projectId: UUID) => path(projectId, "/notification-preferences"),
  bridges: (projectId: UUID) => path(projectId, "/bridges"),
  bridge: (projectId: UUID, bridgeId: UUID) => path(projectId, `/bridges/${id(bridgeId)}`),
  testBridge: (projectId: UUID, bridgeId: UUID) => path(projectId, `/bridges/${id(bridgeId)}/test`),
  notifications: "/v1/notifications",
  export: "/v1/me/comments/export",
};
