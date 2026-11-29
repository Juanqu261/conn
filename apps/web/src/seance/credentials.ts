// Text that looks like a credential needs a confirmation before posting
// (decision 0014). These mirror internal/application/seance.go; the server
// refuses unconfirmed matches as well.

const PATTERNS: Array<{ what: string; pattern: RegExp }> = [
  { what: "a Conn CI credential", pattern: /conn_ci_[A-Za-z0-9_-]{16,}/ },
  { what: "a Conn session token", pattern: /conn_(sess|web)_[A-Za-z0-9_-]{16,}/ },
  {
    what: "a GitHub token",
    pattern: /\b(gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})/,
  },
  { what: "a private key", pattern: /-----BEGIN [A-Z ]*PRIVATE KEY-----/ },
  {
    what: "a Slack or Discord webhook URL",
    pattern: /hooks\.slack\.com\/services\/\S+|discord(app)?\.com\/api\/webhooks\/\S+/,
  },
  { what: "a Slack token", pattern: /\bxox[abposr]-[A-Za-z0-9-]{10,}/ },
  { what: "an AWS access key", pattern: /\bAKIA[0-9A-Z]{16}\b/ },
];

/** Names the kind of credential the text seems to contain, never the text. */
export function credentialWarning(text: string): string | undefined {
  return PATTERNS.find((item) => item.pattern.test(text))?.what;
}
