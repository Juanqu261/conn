import { useQuery } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { apiGet } from "../api/client";
import { projectsQuery, seancePaths, sessionQuery } from "../api/queries";
import { ClockIcon, FlaskIcon } from "../components/icons";
import { PageTop } from "../components/page";
import { useDocumentTitle } from "../components/title";
import { Avatar } from "../components/ui";
import { LABELS } from "../labels";
import { useSession } from "../session";
import {
  lastProject,
  setPlainLabels,
  setTheme,
  type ThemeChoice,
  usePlainLabels,
  useTheme,
} from "../theme/preferences";

/**
 * The one page that shows identifiers (requirement 5.2). Owners add members
 * by GitHub login; the Conn ID is the fallback when a login is ambiguous and
 * what the CLI takes.
 */
export function Account() {
  const session = useQuery(sessionQuery);
  const projects = useQuery(projectsQuery);
  const { signOut } = useSession();
  const theme = useTheme();
  const plain = usePlainLabels();
  useDocumentTitle("Account");

  const human = session.data?.human;
  const remembered = lastProject();
  const project = projects.data?.projects.find(
    (entry) => entry.project.project_id === remembered,
  )?.project;

  return (
    <div className="page page-narrow page-dash">
      <PageTop
        label={LABELS.account}
        title={
          <span className="account-title">
            <Avatar human={human} size={48} />@{human?.github_login}
          </span>
        }
        facts={[
          {
            key: "session",
            icon: <ClockIcon size={16} />,
            text: session.data
              ? `Signed in to Conn Lab until ${new Date(session.data.expires_at).toLocaleString()}`
              : "Reading your session…",
          },
          {
            key: "projects",
            icon: <FlaskIcon size={16} />,
            text: `${projects.data?.projects.length ?? 0} Projects you belong to`,
          },
        ]}
      />

      <section className="section" aria-labelledby="ids-heading">
        <h2 id="ids-heading" className="section-title">
          Identifiers
        </h2>
        <p className="muted">
          A Project owner adds you by your GitHub login. The CLI and rare cases need this Conn ID
          instead.
        </p>
        <dl className="facts">
          {human && <IdFact label="Your Conn ID" value={human.human_id} />}
          {project && <IdFact label={`Project ID of ${project.name}`} value={project.project_id} />}
        </dl>
      </section>

      <section className="section" aria-labelledby="prefs-heading">
        <h2 id="prefs-heading" className="section-title">
          This browser
        </h2>
        <fieldset className="choice-group">
          <legend>Theme</legend>
          {(
            [
              ["system", "Match the system"],
              ["dark", "Lights out (dark)"],
              ["light", "Lights on (light)"],
            ] as Array<[ThemeChoice, string]>
          ).map(([value, text]) => (
            <label key={value} className="choice">
              <input
                type="radio"
                name="theme"
                value={value}
                checked={theme === value}
                onChange={() => setTheme(value)}
              />
              {text}
            </label>
          ))}
        </fieldset>
        <label className="choice">
          <input
            type="checkbox"
            checked={plain}
            onChange={(event) => setPlainLabels(event.target.checked)}
          />
          Plain labels: show “Overview” instead of “The Lab”, and so on
        </label>
      </section>

      <section className="section" aria-labelledby="export-heading">
        <h2 id="export-heading" className="section-title">
          Your comments
        </h2>
        <p className="muted">
          Conn keeps every comment, version, and tombstone for the life of its Project. Download
          everything you wrote, in every Project, as JSON.
        </p>
        <ExportComments />
      </section>

      <section className="section" aria-labelledby="session-heading">
        <h2 id="session-heading" className="section-title">
          Session
        </h2>
        <p className="muted">
          Signing out ends this browser session on the server. Your{" "}
          <code className="mono">conn login</code> session in the terminal is separate and stays
          signed in.
        </p>
        <button type="button" className="button button-secondary" onClick={() => void signOut()}>
          Sign out of Conn Lab
        </button>
      </section>
    </div>
  );
}

function ExportComments() {
  const [state, setState] = useState<"idle" | "working" | "failed">("idle");
  const download = async () => {
    setState("working");
    try {
      const export_ = (await apiGet<unknown>(seancePaths.export)).data;
      const blob = new Blob([JSON.stringify(export_, null, 2)], { type: "application/json" });
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      link.href = url;
      link.download = "conn-comments.json";
      link.click();
      URL.revokeObjectURL(url);
      setState("idle");
    } catch {
      setState("failed");
    }
  };
  return (
    <>
      <button
        type="button"
        className="button button-secondary"
        disabled={state === "working"}
        onClick={() => void download()}
      >
        {state === "working" ? "Preparing…" : "Export my comments"}
      </button>
      {state === "failed" && (
        <p className="notice notice-failing" role="alert">
          Conn could not export your comments. Try again.
        </p>
      )}
    </>
  );
}

function IdFact({ label, value }: { label: string; value: string }) {
  const [copied, setCopied] = useState(false);
  useEffect(() => {
    if (!copied) return;
    const timer = window.setTimeout(() => setCopied(false), 1500);
    return () => window.clearTimeout(timer);
  }, [copied]);
  return (
    <div className="fact">
      <dt>{label}</dt>
      <dd>
        <code className="mono">{value}</code>
        <button
          type="button"
          className="button button-small"
          onClick={() => void navigator.clipboard?.writeText(value).then(() => setCopied(true))}
        >
          {copied ? "Copied" : "Copy"}
        </button>
      </dd>
    </div>
  );
}
