import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { CommentBody } from "../src/seance/CommentBody";
import { credentialWarning } from "../src/seance/credentials";
import { parseInline, safeHref } from "../src/seance/markdown";
import {
  activeTrigger,
  applyPick,
  decodeBody,
  encodeBody,
  mentionToken,
  referenceDisplay,
  referenceToken,
  type TokenResolver,
} from "../src/seance/tokens";

// Protects decision 0014's rendering rules: comment Markdown passes an
// allowlist with no raw HTML, images, iframes, or script links; links open
// with noopener noreferrer nofollow; tokens render as current names and
// unresolved tokens as plain text without the identifier.

const ana = "019a8f00-0000-7000-8000-00000000000a";
const ghost = "019a8f00-0000-7000-8000-0000000000ff";
const intent = "019a8f00-0006-7000-8000-000000000001";

const resolver: TokenResolver = {
  human: (id) => (id === ana ? "@ana" : undefined),
  record: (kind, id) =>
    kind === "intent" && id === intent ? { name: "Retry failed payments" } : undefined,
};

const render = (markdown: string) =>
  renderToStaticMarkup(createElement(CommentBody, { markdown, resolver, slug: undefined }));

const ALLOWED_TAGS = new Set([
  "div",
  "p",
  "a",
  "code",
  "pre",
  "strong",
  "em",
  "ul",
  "ol",
  "li",
  "blockquote",
  "span",
]);

/** Every element is allowlisted and every link uses an allowed scheme. */
function expectSafe(markup: string) {
  for (const [, tag] of markup.matchAll(/<([a-z0-9]+)[\s>]/gi)) {
    expect(ALLOWED_TAGS.has((tag ?? "").toLowerCase()), `element <${tag}>`).toBe(true);
  }
  for (const [, href] of markup.matchAll(/href="([^"]*)"/g)) {
    expect(href).toMatch(/^(https?:|mailto:)/);
  }
  // Event-handler attributes inside real tags; escaped text may mention them.
  expect(markup).not.toMatch(/<[^>]*\son[a-z]+=/i);
}

describe("the comment sanitizer", () => {
  it.each([
    "<script>alert(1)</script>",
    '<img src="x" onerror="alert(1)">',
    '<iframe src="https://evil.example"></iframe>',
    '<a href="javascript:alert(1)">x</a>',
    "<b onclick=alert(1)>bold</b>",
  ])("keeps raw HTML as text: %s", (html) => {
    const markup = render(`Before ${html} after`);
    expectSafe(markup);
    expect(markup).toContain("&lt;");
  });

  it("renders no image, keeping its source as text", () => {
    const markup = render("![chart](https://evil.example/pixel.png)");
    expect(markup).not.toContain("<img");
    expect(markup).toContain("![chart]");
  });

  it.each([
    "javascript:alert(1)",
    "JaVaScRiPt:alert(1)",
    " javascript:alert(1)",
    "java\tscript:alert(1)",
    "data:text/html,<script>alert(1)</script>",
    "vbscript:msgbox(1)",
    "//evil.example/path",
    "file:///etc/passwd",
  ])("refuses the link target %j", (target) => {
    expect(safeHref(target)).toBeUndefined();
    const markup = render(`[click](${target})`);
    expect(markup).not.toContain("href=");
    expectSafe(markup);
  });

  it("opens allowed links without an opener, referrer, or endorsement", () => {
    const markup = render("See [the run](https://ci.example/run/1) and https://example.com/a.");
    expect(markup.match(/rel="noopener noreferrer nofollow"/g)).toHaveLength(2);
    expect(markup).toContain('href="https://ci.example/run/1"');
    expect(markup).toContain('target="_blank"');
  });

  it("keeps code, emphasis, quotes, and lists", () => {
    const markup = render("> **Keep** `status`\n\n- one\n- _two_\n\n```\n<b>raw</b>\n```");
    expect(markup).toContain(
      "<blockquote><p><strong>Keep</strong> <code>status</code></p></blockquote>",
    );
    expect(markup).toContain("<ul><li>one</li><li><em>two</em></li></ul>");
    expect(markup).toContain('<pre class="comment-code"><code>&lt;b&gt;raw&lt;/b&gt;</code></pre>');
  });
});

describe("mentions and references", () => {
  it("render current names", () => {
    const markup = render(`${mentionToken(ana)} please read ${referenceToken("intent", intent)}`);
    expect(markup).toContain("@ana");
    expect(markup).toContain("#Retry failed payments");
    expect(markup).not.toContain(ana);
    expect(markup).not.toContain(intent);
  });

  it("render unresolved tokens as plain text without the identifier", () => {
    const markup = render(`${mentionToken(ghost)} and ${referenceToken("collision", ghost)}`);
    expect(markup).toBe('<div class="comment-body"><p>@someone and an unknown record</p></div>');
  });

  it("parse only well-formed tokens", () => {
    expect(parseInline("<@human:not-an-id> <#task:019a8f00-0000-7000-8000-00000000000a>")).toEqual([
      { type: "text", text: "<@human:not-an-id> <#task:019a8f00-0000-7000-8000-00000000000a>" },
    ]);
  });

  it("encode only autocomplete picks, and decode for editing", () => {
    const picks = [
      { display: "@ana", token: mentionToken(ana) },
      {
        display: referenceDisplay("Retry failed payments"),
        token: referenceToken("intent", intent),
      },
    ];
    const typed = "@ana see #[Retry failed payments]; @luis typed by hand";
    const encoded = encodeBody(typed, picks);
    expect(encoded).toBe(
      `${mentionToken(ana)} see ${referenceToken("intent", intent)}; @luis typed by hand`,
    );
    expect(decodeBody(encoded, resolver)).toEqual({ text: typed, picks });
  });

  it("find the active trigger and insert a pick", () => {
    expect(activeTrigger("Hi @an", 6)).toEqual({ kind: "@", query: "an", start: 3 });
    expect(activeTrigger("mail me@example", 15)).toBeUndefined();
    expect(applyPick("Hi @an", 3, 6, "@ana")).toEqual({ text: "Hi @ana ", caret: 8 });
  });
});

describe("the credential warning", () => {
  it.each([
    ["conn_ci_0123456789abcdefghij", "a Conn CI credential"],
    ["ghp_0123456789abcdefghijABCDEFGHIJ", "a GitHub token"],
    ["-----BEGIN OPENSSH PRIVATE KEY-----", "a private key"],
    ["https://hooks.slack.com/services/T000/B000/XXXX", "a Slack or Discord webhook URL"],
  ])("warns about %s", (text, what) => {
    expect(credentialWarning(`here: ${text}`)).toBe(what);
  });

  it("stays quiet for ordinary text", () => {
    expect(credentialWarning("The refund flow only reads `status`.")).toBeUndefined();
  });
});
