import type { ReferenceKind, UUID } from "../api/types";
import type { Names } from "../names/directory";
import { FALLBACK } from "../names/directory";

// Mentions and references (decision 0014). The composer shows @login and
// #[Name]; only picks from autocomplete become <@human:ID> and
// <#kind:ID> tokens. The renderer shows current names, and plain text
// without the identifier when the viewer cannot resolve a token.

export interface ResolvedRecord {
  name: string;
  /** A Lab path to the record, when it has a page. */
  to?: { kind: ReferenceKind; id: UUID };
}

export interface TokenResolver {
  human(id: UUID): string | undefined;
  record(kind: ReferenceKind, id: UUID): ResolvedRecord | undefined;
}

export const UNRESOLVED_HUMAN = "@someone";
export const UNRESOLVED_RECORD = "an unknown record";

/** A resolver over the Project's name directory. */
export function namesResolver(names: Names): TokenResolver {
  return {
    human: (id) => (names.humanRecord(id) ? names.human(id) : undefined),
    record: (kind, id) => {
      if (kind === "intent") {
        const name = names.intent(id);
        return name === FALLBACK.intent ? undefined : { name, to: { kind, id } };
      }
      if (kind === "objective") {
        const name = names.objective(id);
        return name === FALLBACK.objective ? undefined : { name, to: { kind, id } };
      }
      const collision = names.collision(id);
      return collision ? { name: names.collisionName(collision), to: { kind, id } } : undefined;
    },
  };
}

/** One autocomplete pick: what the composer shows and the token it stands for. */
export interface Pick {
  display: string;
  token: string;
}

export const mentionToken = (id: UUID) => `<@human:${id}>`;
export const referenceToken = (kind: ReferenceKind, id: UUID) => `<#${kind}:${id}>`;
export const referenceDisplay = (name: string) => `#[${name.replace(/[[\]]/g, "")}]`;

/**
 * Replaces each pick's display text with its token. Text the author typed
 * that matches no pick stays plain text.
 */
export function encodeBody(text: string, picks: Pick[]): string {
  let out = text;
  // Longer displays first, so "@ana" never eats part of "@anabel".
  for (const pick of [...picks].sort((a, b) => b.display.length - a.display.length)) {
    out = out.split(pick.display).join(pick.token);
  }
  return out;
}

const TOKEN = /<@human:([0-9a-f-]{36})>|<#(intent|collision|objective):([0-9a-f-]{36})>/g;

/** Turns stored tokens back into display text and picks, for editing. */
export function decodeBody(body: string, resolver: TokenResolver): { text: string; picks: Pick[] } {
  const picks: Pick[] = [];
  const text = body.replace(TOKEN, (token, human?: string, kind?: string, id?: string) => {
    const display = human
      ? resolver.human(human)
      : kind && id
        ? (() => {
            const record = resolver.record(kind as ReferenceKind, id);
            return record ? referenceDisplay(record.name) : undefined;
          })()
        : undefined;
    if (!display) return token;
    if (!picks.some((pick) => pick.display === display)) picks.push({ display, token });
    return display;
  });
  return { text, picks };
}

/** The active "@query" or "#query" before the caret, if any. */
export function activeTrigger(
  text: string,
  caret: number,
): { kind: "@" | "#"; query: string; start: number } | undefined {
  const before = text.slice(0, caret);
  const match = /(^|[\s(])([@#])([^\s@#]{0,40})$/.exec(before);
  if (!match) return undefined;
  const kind = match[2] as "@" | "#";
  const query = match[3] ?? "";
  return { kind, query, start: caret - query.length - 1 };
}

/** Inserts a pick's display text in place of the active trigger. */
export function applyPick(
  text: string,
  start: number,
  caret: number,
  display: string,
): { text: string; caret: number } {
  const next = `${text.slice(0, start)}${display} ${text.slice(caret)}`;
  return { text: next, caret: start + display.length + 1 };
}
