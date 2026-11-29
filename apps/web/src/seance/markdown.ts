import type { ReferenceKind } from "../api/types";

// The Séance's allowlist Markdown (decision 0014). Comment text is parsed
// into a small tree of allowed nodes and rendered as React elements, never
// as an HTML string, so raw HTML is only ever text. There are no images,
// iframes, headings, or tables; only http, https, and mailto links become
// links. Mentions and references are autocomplete tokens stored by ID.

export type Inline =
  | { type: "text"; text: string }
  | { type: "code"; text: string }
  | { type: "strong"; children: Inline[] }
  | { type: "em"; children: Inline[] }
  | { type: "link"; href: string; children: Inline[] }
  | { type: "mention"; id: string }
  | { type: "reference"; kind: ReferenceKind; id: string };

export type Block =
  | { type: "paragraph"; children: Inline[] }
  | { type: "code"; text: string }
  | { type: "quote"; children: Block[] }
  | { type: "list"; ordered: boolean; items: Inline[][] };

const UUID = "[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}";
export const MENTION_TOKEN = new RegExp(`^<@human:(${UUID})>`);
export const REFERENCE_TOKEN = new RegExp(`^<#(intent|collision|objective):(${UUID})>`);
const BARE_URL = /^https?:\/\/[^\s<>()"'`]+[^\s<>().,;:!?"'`]/;

/** The href a link may carry, or undefined when the scheme is not allowed. */
export function safeHref(raw: string): string | undefined {
  const value = raw.trim();
  // Control characters and whitespace can disguise a scheme.
  for (const char of value) {
    const code = char.charCodeAt(0);
    if (code <= 0x20 || code === 0x7f) return undefined;
  }
  const scheme = /^([a-z][a-z0-9+.-]*):/i.exec(value)?.[1]?.toLowerCase();
  if (scheme === "http" || scheme === "https") {
    try {
      return new URL(value).href;
    } catch {
      return undefined;
    }
  }
  if (scheme === "mailto" && /^mailto:[^\s<>"]+@[^\s<>"]+$/i.test(value)) return value;
  return undefined;
}

/** Parses comment Markdown into allowed blocks. */
export function parseMarkdown(source: string): Block[] {
  const lines = source.replace(/\r\n?/g, "\n").split("\n");
  return parseBlocks(lines, 0);
}

function parseBlocks(lines: string[], depth: number): Block[] {
  const blocks: Block[] = [];
  let paragraph: string[] = [];
  const flush = () => {
    if (paragraph.length > 0) {
      blocks.push({ type: "paragraph", children: parseInline(paragraph.join("\n")) });
      paragraph = [];
    }
  };
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i] ?? "";
    const fence = /^\s{0,3}(```|~~~)/.exec(line);
    if (fence) {
      flush();
      const marker = fence[1] ?? "```";
      const body: string[] = [];
      i++;
      while (i < lines.length && !(lines[i] ?? "").trimStart().startsWith(marker)) {
        body.push(lines[i] ?? "");
        i++;
      }
      blocks.push({ type: "code", text: body.join("\n") });
      continue;
    }
    if (/^\s{0,3}>/.test(line) && depth < 3) {
      flush();
      const quoted: string[] = [];
      while (i < lines.length && /^\s{0,3}>/.test(lines[i] ?? "")) {
        quoted.push((lines[i] ?? "").replace(/^\s{0,3}>\s?/, ""));
        i++;
      }
      i--;
      blocks.push({ type: "quote", children: parseBlocks(quoted, depth + 1) });
      continue;
    }
    const bullet = /^\s{0,3}([-*+]|\d{1,9}[.)])\s+(.*)$/.exec(line);
    if (bullet) {
      flush();
      const ordered = /\d/.test(bullet[1] ?? "");
      const items: Inline[][] = [];
      while (i < lines.length) {
        const item = /^\s{0,3}([-*+]|\d{1,9}[.)])\s+(.*)$/.exec(lines[i] ?? "");
        if (!item || /\d/.test(item[1] ?? "") !== ordered) break;
        items.push(parseInline(item[2] ?? ""));
        i++;
      }
      i--;
      blocks.push({ type: "list", ordered, items });
      continue;
    }
    if (line.trim() === "") {
      flush();
      continue;
    }
    // A heading is shown as an ordinary paragraph: comments have no headings.
    paragraph.push(line.replace(/^\s{0,3}#{1,6}\s+/, ""));
  }
  flush();
  return blocks;
}

/** Parses inline Markdown. Anything not on the allowlist stays text. */
export function parseInline(source: string): Inline[] {
  const out: Inline[] = [];
  let text = "";
  const pushText = () => {
    if (text) out.push({ type: "text", text });
    text = "";
  };
  let i = 0;
  while (i < source.length) {
    const rest = source.slice(i);
    const ch = source[i] ?? "";
    if (ch === "\\" && i + 1 < source.length && /[\\`*_[\]()#<>!-]/.test(source[i + 1] ?? "")) {
      text += source[i + 1];
      i += 2;
      continue;
    }
    if (ch === "`") {
      const end = source.indexOf("`", i + 1);
      if (end > i) {
        pushText();
        out.push({ type: "code", text: source.slice(i + 1, end) });
        i = end + 1;
        continue;
      }
    }
    if (ch === "<") {
      const mention = MENTION_TOKEN.exec(rest);
      if (mention) {
        pushText();
        out.push({ type: "mention", id: mention[1] ?? "" });
        i += mention[0].length;
        continue;
      }
      const reference = REFERENCE_TOKEN.exec(rest);
      if (reference) {
        pushText();
        out.push({
          type: "reference",
          kind: reference[1] as ReferenceKind,
          id: reference[2] ?? "",
        });
        i += reference[0].length;
        continue;
      }
    }
    if (rest.startsWith("**") || rest.startsWith("__")) {
      const marker = rest.slice(0, 2);
      const end = source.indexOf(marker, i + 2);
      if (end > i + 2) {
        pushText();
        out.push({ type: "strong", children: parseInline(source.slice(i + 2, end)) });
        i = end + 2;
        continue;
      }
    }
    if ((ch === "*" || ch === "_") && source[i + 1] !== " ") {
      const end = source.indexOf(ch, i + 1);
      if (end > i + 1 && source[end - 1] !== " ") {
        pushText();
        out.push({ type: "em", children: parseInline(source.slice(i + 1, end)) });
        i = end + 1;
        continue;
      }
    }
    // An image is never rendered: its source text stays text.
    if (ch === "!" && source[i + 1] === "[") {
      text += "![";
      i += 2;
      continue;
    }
    if (ch === "[") {
      const link = /^\[([^\]\n]{1,500})\]\(([^)\s]{1,2048})\)/.exec(rest);
      if (link) {
        const href = safeHref(link[2] ?? "");
        if (href) {
          pushText();
          out.push({ type: "link", href, children: parseInline(link[1] ?? "") });
        } else {
          text += link[0];
        }
        i += link[0].length;
        continue;
      }
    }
    if (ch === "h" && (rest.startsWith("http://") || rest.startsWith("https://"))) {
      const bare = BARE_URL.exec(rest);
      const href = bare ? safeHref(bare[0]) : undefined;
      if (bare && href) {
        pushText();
        out.push({ type: "link", href, children: [{ type: "text", text: bare[0] }] });
        i += bare[0].length;
        continue;
      }
    }
    text += ch;
    i++;
  }
  pushText();
  return out;
}

/** The plain text of a tree, for previews and accessible names. */
export function plainInline(nodes: Inline[], name: (node: Inline) => string): string {
  return nodes
    .map((node) => {
      switch (node.type) {
        case "text":
        case "code":
          return node.text;
        case "strong":
        case "em":
        case "link":
          return plainInline(node.children, name);
        default:
          return name(node);
      }
    })
    .join("");
}
