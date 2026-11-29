import { useParams } from "@tanstack/react-router";
import { BoltIcon, PersonIcon } from "../components/icons";
import { PageTop } from "../components/page";
import { useDocumentTitle } from "../components/title";
import { LiveDot } from "../components/ui";
import { LABELS } from "../labels";
import { projectIdFromSlug } from "../names/directory";
import { FeedPanel } from "../shell/FeedPanel";
import { useProjectStream } from "../stream/ProjectStream";

/** The Lightning feed as a page, for narrow screens and shareable links. */
export function FeedPage() {
  const { project } = useParams({ from: "/p/$project" });
  const { status } = useProjectStream();
  useDocumentTitle(LABELS.feed.themed);
  return (
    <div className="page page-narrow page-dash">
      <PageTop
        label={LABELS.feed}
        facts={[
          {
            key: "what",
            icon: <BoltIcon size={16} />,
            text: "One sentence per event, newest first",
          },
          {
            key: "who",
            icon: <PersonIcon size={16} />,
            text: "Records by name; nothing ranks or counts people",
          },
        ]}
        actions={<LiveDot state={status} />}
      />
      <section className="section feed-card" aria-label={LABELS.feed.plain}>
        <FeedPanel projectId={projectIdFromSlug(project)} />
      </section>
    </div>
  );
}
