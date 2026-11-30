import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { apiPost } from "../api/client";
import { githubLogin } from "../api/ids";
import { projectKey, projectsQuery } from "../api/queries";
import type { ProjectMemberList, UUID } from "../api/types";
import { PeopleIcon, PersonIcon, PlusIcon } from "../components/icons";
import { Card, NextPanel, PageTop, Quiet } from "../components/page";
import { useDocumentTitle } from "../components/title";
import { Avatar, RelativeTime } from "../components/ui";
import { LABELS } from "../labels";
import { useProjectData } from "../project";
import { QueryState, useProjectId, useViewer } from "./common";

type Member = ProjectMemberList["members"][number];

/**
 * Lab hands: who is in this Project. Every member sees all of it; only the
 * owner adds people, by the GitHub login they signed in to Conn with.
 */
export function Crew() {
  const projectId = useProjectId();
  const { me, role } = useViewer(projectId);
  const { members, projects } = useProjectData(projectId);
  useDocumentTitle(LABELS.crew.plain);

  const list = sortMembers(members.data?.members ?? []);
  const project = projects.data?.projects.find(
    (entry) => entry.project.project_id === projectId,
  )?.project;
  const owner = list.find((member) => member.membership.role === "owner");
  const alone = members.isSuccess && list.length <= 1;

  return (
    <div className="page page-narrow page-dash">
      <PageTop
        label={LABELS.crew}
        facts={[
          {
            key: "count",
            icon: <PeopleIcon size={16} />,
            text: members.data
              ? `${list.length} ${list.length === 1 ? "person" : "people"} in ${project?.name ?? "this Project"}`
              : "Counting…",
          },
          {
            key: "owner",
            icon: <PersonIcon size={16} />,
            text: owner
              ? owner.human.human_id === me
                ? "You own this Project"
                : `Owned by @${owner.human.github_login}`
              : "Only the owner adds people",
          },
        ]}
        aside={
          role === "owner" ? (
            <NextPanel pill={alone ? "Your next step" : "Add someone"} title="Bring in a teammate">
              <AddMember projectId={projectId} />
            </NextPanel>
          ) : role ? (
            <NextPanel quiet pill="Members" title="Only the owner adds people">
              <p>
                Ask {owner ? <strong>@{owner.human.github_login}</strong> : "the owner"} to add a
                teammate by their GitHub login.
              </p>
            </NextPanel>
          ) : undefined
        }
      />

      <Card id="crew-title" title="Members" count={members.data ? list.length : undefined}>
        <QueryState query={members} what="the members">
          {() =>
            alone && role === "owner" ? (
              <>
                <ul className="dash-list">
                  {list.map((member) => (
                    <MemberRow key={member.human.human_id} member={member} me={me} />
                  ))}
                </ul>
                <Quiet icon={<PeopleIcon />}>
                  Just you so far. Add teammates by GitHub login; they see this Project the next
                  time they open the Lab.
                </Quiet>
              </>
            ) : (
              <ul className="dash-list">
                {list.map((member) => (
                  <MemberRow key={member.human.human_id} member={member} me={me} />
                ))}
              </ul>
            )
          }
        </QueryState>
      </Card>
    </div>
  );
}

/** The owner first, then everyone else by when they joined. */
function sortMembers(members: Member[]): Member[] {
  return [...members].sort((a, b) => {
    if (a.membership.role !== b.membership.role) return a.membership.role === "owner" ? -1 : 1;
    return a.membership.added_at < b.membership.added_at ? -1 : 1;
  });
}

function MemberRow({ member, me }: { member: Member; me: UUID | undefined }) {
  const owner = member.membership.role === "owner";
  return (
    <li className="dash-row member-row">
      <Avatar human={member.human} size={32} />
      <span className="dash-row-main">
        <span className="dash-row-title">
          @{member.human.github_login}
          {member.human.human_id === me && <span className="member-you"> (you)</span>}
        </span>
        <span className="dash-row-meta">
          {owner ? "Created the Project" : "Joined"}{" "}
          <RelativeTime value={member.membership.added_at} />
        </span>
      </span>
      <span className="dash-row-side">
        <span className={owner ? "badge badge-alive" : "badge"}>{owner ? "Owner" : "Member"}</span>
      </span>
    </li>
  );
}

function AddMember({ projectId }: { projectId: UUID }) {
  const queryClient = useQueryClient();
  const [input, setInput] = useState("");
  const [added, setAdded] = useState<string | undefined>();
  const login = githubLogin(input);
  const add = useMutation({
    mutationFn: async (name: string) =>
      apiPost(`/v1/projects/${encodeURIComponent(projectId)}/members`, { github_login: name }),
    onSuccess: (_, name) => {
      setAdded(name);
      setInput("");
      void queryClient.invalidateQueries({ queryKey: projectKey("members", projectId) });
      void queryClient.invalidateQueries({ queryKey: projectsQuery.queryKey });
    },
  });
  const invalid = input.trim() !== "" && !login;
  return (
    <form
      className="add-member"
      onSubmit={(event) => {
        event.preventDefault();
        if (login) add.mutate(login);
      }}
    >
      <label className="field-block">
        <span>GitHub login</span>
        <span className="login-field">
          <span className="login-at" aria-hidden="true">
            @
          </span>
          <input
            value={input}
            autoComplete="off"
            autoCapitalize="none"
            spellCheck={false}
            placeholder="octocat"
            aria-invalid={invalid || undefined}
            onChange={(event) => {
              setInput(event.target.value);
              setAdded(undefined);
              add.reset();
            }}
          />
        </span>
      </label>
      {invalid && (
        <p className="row-meta" role="status">
          A GitHub login has letters, digits, and dashes, up to 39 characters.
        </p>
      )}
      {add.error && (
        <p className="notice notice-failing" role="alert">
          {add.error.message}
        </p>
      )}
      {added && (
        <p className="notice notice-alive" role="status">
          @{added} is in. They see this Project the next time they open the Lab.
        </p>
      )}
      <button type="submit" className="button button-primary" disabled={add.isPending || !login}>
        <PlusIcon size={16} /> {add.isPending ? "Adding…" : "Add member"}
      </button>
      <p className="row-meta">
        They need to have signed in to Conn once, here or with{" "}
        <code className="mono">conn login</code>.
      </p>
    </form>
  );
}
