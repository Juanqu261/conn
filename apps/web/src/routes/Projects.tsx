import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { useState } from "react";
import { apiPost } from "../api/client";
import { uuidv7 } from "../api/ids";
import { projectsQuery, sessionQuery } from "../api/queries";
import type { Project } from "../api/types";
import { FlaskIcon, PersonIcon, PlusIcon } from "../components/icons";
import { Card, NextPanel, PageTop, Quiet } from "../components/page";
import { useDocumentTitle } from "../components/title";
import { LABELS } from "../labels";
import { projectSlug } from "../names/directory";

const MAX_NAME = 200;

/**
 * Every Project the signed-in Human belongs to, and a form to start one.
 * "/" shows this page when there is no Project to open; "/projects" always
 * shows it, which is where "All Projects" and "New Project" lead.
 */
export function ProjectsPage({ focusNew = false }: { focusNew?: boolean | undefined }) {
  const projects = useQuery(projectsQuery);
  const session = useQuery(sessionQuery);
  useDocumentTitle("Projects");

  const list = projects.data?.projects ?? [];
  const owned = list.filter((entry) => entry.role === "owner").length;
  const login = session.data?.human.github_login;
  const empty = projects.isSuccess && list.length === 0;

  return (
    <div className="page page-narrow page-dash">
      <PageTop
        label={LABELS.projects}
        facts={[
          {
            key: "count",
            icon: <FlaskIcon size={16} />,
            text: empty
              ? "No Projects yet"
              : `${list.length} ${list.length === 1 ? "Project" : "Projects"}, ${owned} yours`,
          },
          ...(login
            ? [
                {
                  key: "join",
                  icon: <PersonIcon size={16} />,
                  text: (
                    <>
                      Joining a team? Give its owner your login, <strong>@{login}</strong>
                    </>
                  ),
                },
              ]
            : []),
        ]}
        aside={
          empty ? (
            <NextPanel title="Start your first Project">
              <CreateProject autoFocus />
            </NextPanel>
          ) : undefined
        }
      />

      {projects.isError && (
        <div className="notice notice-failing" role="alert">
          {projects.error.message}
        </div>
      )}

      {list.length > 0 && (
        <Card id="projects-title" title="Projects" count={list.length}>
          <ul className="dash-list">
            {list.map(({ project, role }) => (
              <ProjectRow key={project.project_id} project={project} owner={role === "owner"} />
            ))}
          </ul>
        </Card>
      )}

      {list.length > 0 && (
        <Card id="new-project-title" title="New Project">
          <CreateProject autoFocus={focusNew} />
        </Card>
      )}

      {projects.isPending && (
        <Quiet icon={<FlaskIcon />}>
          <span role="status">Finding your Projects…</span>
        </Quiet>
      )}
    </div>
  );
}

function ProjectRow({ project, owner }: { project: Project; owner: boolean }) {
  const slug = projectSlug(project.project_id, project.name);
  return (
    <li className="dash-row lift">
      <Link to="/p/$project" params={{ project: slug }} className="dash-row-link">
        <span className="dash-row-main">
          <span className="dash-row-title">{project.name}</span>
          <span className="dash-row-meta">{owner ? "You own it" : "You are a member"}</span>
        </span>
        <span className="dash-row-side">
          <span className={owner ? "badge badge-alive" : "badge"}>
            {owner ? "Owner" : "Member"}
          </span>
        </span>
      </Link>
    </li>
  );
}

/** Creates a Project owned by the signed-in Human, then opens its Members page. */
function CreateProject({ autoFocus }: { autoFocus: boolean }) {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [name, setName] = useState("");
  const trimmed = name.trim();
  const create = useMutation({
    mutationFn: async () =>
      (await apiPost<Project>("/v1/projects", { project_id: uuidv7(), name: trimmed })).data,
    onSuccess: async (project) => {
      await queryClient.invalidateQueries({ queryKey: projectsQuery.queryKey });
      void navigate({
        to: "/p/$project/crew",
        params: { project: projectSlug(project.project_id, project.name) },
      });
    },
  });
  return (
    <form
      className="create-project"
      onSubmit={(event) => {
        event.preventDefault();
        if (trimmed) create.mutate();
      }}
    >
      <label className="field-block">
        <span>Project name</span>
        <input
          // biome-ignore lint/a11y/noAutofocus: the form is the page's only next step
          autoFocus={autoFocus}
          value={name}
          maxLength={MAX_NAME}
          placeholder="Checkout reliability"
          onChange={(event) => setName(event.target.value)}
        />
      </label>
      {create.error && (
        <p className="notice notice-failing" role="alert">
          {create.error.message}
        </p>
      )}
      <button
        type="submit"
        className="button button-primary"
        disabled={create.isPending || trimmed === ""}
      >
        <PlusIcon size={16} /> {create.isPending ? "Creating…" : "Create Project"}
      </button>
      <p className="row-meta">You become its owner and can add teammates next.</p>
    </form>
  );
}
