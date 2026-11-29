import { Link } from "@tanstack/react-router";
import type { ReactNode } from "react";
import { type Block, type Inline, parseMarkdown } from "./markdown";
import { type TokenResolver, UNRESOLVED_HUMAN, UNRESOLVED_RECORD } from "./tokens";

// Renders comment Markdown from the allowlist tree as React elements only.
// Nothing here sets HTML: raw HTML in a comment is text, and every link
// opens with rel="noopener noreferrer nofollow".

export const LINK_REL = "noopener noreferrer nofollow";

export function CommentBody({
  markdown,
  resolver,
  slug,
}: {
  markdown: string;
  resolver: TokenResolver;
  /** The Project URL segment, for links to referenced records. */
  slug: string | undefined;
}) {
  return (
    <div className="comment-body">{renderBlocks(parseMarkdown(markdown), resolver, slug)}</div>
  );
}

export function renderBlocks(
  blocks: Block[],
  resolver: TokenResolver,
  slug: string | undefined,
): ReactNode[] {
  return blocks.map((block, i) => {
    const key = `${block.type}-${i}`;
    switch (block.type) {
      case "paragraph":
        return <p key={key}>{renderInline(block.children, resolver, slug)}</p>;
      case "code":
        return (
          <pre key={key} className="comment-code">
            <code>{block.text}</code>
          </pre>
        );
      case "quote":
        return <blockquote key={key}>{renderBlocks(block.children, resolver, slug)}</blockquote>;
      case "list": {
        const items = block.items.map((item, j) => (
          // biome-ignore lint/suspicious/noArrayIndexKey: list items have no identity beyond position
          <li key={j}>{renderInline(item, resolver, slug)}</li>
        ));
        return block.ordered ? <ol key={key}>{items}</ol> : <ul key={key}>{items}</ul>;
      }
      default:
        return null;
    }
  });
}

export function renderInline(
  nodes: Inline[],
  resolver: TokenResolver,
  slug: string | undefined,
): ReactNode[] {
  return nodes.map((node, i) => {
    const key = `${node.type}-${i}`;
    switch (node.type) {
      case "text":
        return node.text;
      case "code":
        return <code key={key}>{node.text}</code>;
      case "strong":
        return <strong key={key}>{renderInline(node.children, resolver, slug)}</strong>;
      case "em":
        return <em key={key}>{renderInline(node.children, resolver, slug)}</em>;
      case "link":
        return (
          <a key={key} href={node.href} target="_blank" rel={LINK_REL}>
            {renderInline(node.children, resolver, slug)}
          </a>
        );
      case "mention": {
        const login = resolver.human(node.id);
        return login ? (
          <span key={key} className="mention">
            {login}
          </span>
        ) : (
          UNRESOLVED_HUMAN
        );
      }
      case "reference": {
        const record = resolver.record(node.kind, node.id);
        if (!record) return UNRESOLVED_RECORD;
        if (!slug || !record.to) {
          return (
            <span key={key} className="reference">
              #{record.name}
            </span>
          );
        }
        return (
          <RecordLink key={key} slug={slug} kind={record.to.kind} id={record.to.id}>
            #{record.name}
          </RecordLink>
        );
      }
      default:
        return null;
    }
  });
}

/** A link to an Intent, a stitch, or the Objectives page. */
export function RecordLink({
  slug,
  kind,
  id,
  children,
}: {
  slug: string;
  kind: string;
  id: string;
  children: ReactNode;
}) {
  if (kind === "intent") {
    return (
      <Link
        className="reference"
        to="/p/$project/intents/$intent"
        params={{ project: slug, intent: id }}
      >
        {children}
      </Link>
    );
  }
  if (kind === "collision") {
    return (
      <Link
        className="reference"
        to="/p/$project/stitches/$collision"
        params={{ project: slug, collision: id }}
      >
        {children}
      </Link>
    );
  }
  return (
    <Link className="reference" to="/p/$project/blueprints" params={{ project: slug }}>
      {children}
    </Link>
  );
}
