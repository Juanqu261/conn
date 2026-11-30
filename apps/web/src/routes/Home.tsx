import { useQuery } from "@tanstack/react-query";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { useEffect } from "react";
import { projectsQuery } from "../api/queries";
import { projectSlug } from "../names/directory";
import { lastProject } from "../theme/preferences";
import { ProjectsPage } from "./Projects";

/**
 * "/" opens the last Project this browser used, or the only one; otherwise
 * it shows the Projects page, where a Human can also start one.
 */
export function Home() {
  const projects = useQuery(projectsQuery);
  const navigate = useNavigate();

  const list = projects.data?.projects ?? [];
  const remembered = lastProject();
  const target =
    list.find((entry) => entry.project.project_id === remembered) ??
    (list.length === 1 ? list[0] : undefined);

  useEffect(() => {
    if (target) {
      void navigate({
        to: "/p/$project",
        params: { project: projectSlug(target.project.project_id, target.project.name) },
        replace: true,
      });
    }
  }, [target, navigate]);

  if (projects.isPending || target) {
    return (
      <div className="page" role="status">
        <p className="muted">Finding your Projects…</p>
      </div>
    );
  }
  return <ProjectsPage />;
}

/** "/projects": the Projects page, never a redirect. */
export function AllProjects() {
  const { new: focusNew } = useSearch({ from: "/projects" });
  return <ProjectsPage focusNew={focusNew} />;
}
