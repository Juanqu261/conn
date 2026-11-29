import { useId, useMemo, useRef, useState } from "react";
import type { UUID } from "../api/types";
import { useProjectData } from "../project";
import { credentialWarning } from "./credentials";
import {
  activeTrigger,
  applyPick,
  encodeBody,
  mentionToken,
  type Pick,
  referenceDisplay,
  referenceToken,
} from "./tokens";

const MAX_CHARS = 8000;

interface Suggestion {
  key: string;
  label: string;
  hint: string;
  pick: Pick;
}

/**
 * The Séance composer. "@" suggests members of this Project by login; "#"
 * suggests its Objectives, Intents, and open stitches by name. Only picks
 * become ID tokens; anything typed stays plain text.
 */
export function Composer({
  projectId,
  initialText = "",
  initialPicks = [],
  placeholder,
  submitLabel,
  busy,
  error,
  onSubmit,
  onCancel,
}: {
  projectId: UUID;
  initialText?: string;
  initialPicks?: Pick[];
  placeholder: string;
  submitLabel: string;
  busy: boolean;
  error?: string | undefined;
  onSubmit(body: string, confirmSensitive: boolean): Promise<boolean>;
  onCancel?(): void;
}) {
  const { members, intents, radar, names } = useProjectData(projectId);
  const [text, setText] = useState(initialText);
  const [picks, setPicks] = useState<Pick[]>(initialPicks);
  const [caret, setCaret] = useState(initialText.length);
  const [active, setActive] = useState(0);
  const [confirming, setConfirming] = useState<string | undefined>();
  const area = useRef<HTMLTextAreaElement>(null);
  const ids = useId();

  const trigger = activeTrigger(text, caret);
  const suggestions = useMemo<Suggestion[]>(() => {
    if (!trigger) return [];
    const query = trigger.query.toLowerCase();
    if (trigger.kind === "@") {
      return (members.data?.members ?? [])
        .filter((member) => member.human.github_login.toLowerCase().includes(query))
        .slice(0, 8)
        .map((member) => ({
          key: member.human.human_id,
          label: `@${member.human.github_login}`,
          hint: member.membership.role,
          pick: {
            display: `@${member.human.github_login}`,
            token: mentionToken(member.human.human_id),
          },
        }));
    }
    const records: Suggestion[] = [];
    for (const objective of radar.data?.objectives ?? []) {
      records.push({
        key: `objective-${objective.objective_id}`,
        label: objective.title,
        hint: "Objective",
        pick: {
          display: referenceDisplay(objective.title),
          token: referenceToken("objective", objective.objective_id),
        },
      });
    }
    for (const view of intents.data?.intents ?? []) {
      const id = view.intent_revision.intent_id;
      const name = names.intent(id);
      records.push({
        key: `intent-${id}`,
        label: name,
        hint: view.status === "active" ? "Intent" : `Intent, ${view.status}`,
        pick: { display: referenceDisplay(name), token: referenceToken("intent", id) },
      });
    }
    for (const collision of radar.data?.open_collisions ?? []) {
      const name = names.collisionName(collision);
      records.push({
        key: `collision-${collision.collision_id}`,
        label: name,
        hint: "Stitch",
        pick: {
          display: referenceDisplay(name),
          token: referenceToken("collision", collision.collision_id),
        },
      });
    }
    return records.filter((item) => item.label.toLowerCase().includes(query)).slice(0, 8);
  }, [trigger, members.data, intents.data, radar.data, names]);

  const choose = (suggestion: Suggestion) => {
    if (!trigger) return;
    const next = applyPick(text, trigger.start, caret, suggestion.pick.display);
    setText(next.text);
    setCaret(next.caret);
    setPicks((current) =>
      current.some((pick) => pick.display === suggestion.pick.display)
        ? current
        : [...current, suggestion.pick],
    );
    setActive(0);
    requestAnimationFrame(() => {
      area.current?.focus();
      area.current?.setSelectionRange(next.caret, next.caret);
    });
  };

  const body = encodeBody(text, picks);
  const length = [...body].length;
  const submit = async (confirmed: boolean) => {
    const warning = credentialWarning(body);
    if (warning && !confirmed) {
      setConfirming(warning);
      return;
    }
    setConfirming(undefined);
    if (await onSubmit(body, confirmed)) {
      setText("");
      setPicks([]);
      setCaret(0);
    }
  };

  const open = suggestions.length > 0;
  return (
    <form
      className="composer"
      onSubmit={(event) => {
        event.preventDefault();
        void submit(false);
      }}
    >
      <label className="sr-only" htmlFor={`${ids}-text`}>
        {placeholder}
      </label>
      <div className="composer-field">
        <textarea
          id={`${ids}-text`}
          ref={area}
          value={text}
          placeholder={placeholder}
          rows={3}
          maxLength={MAX_CHARS * 2}
          role="combobox"
          aria-expanded={open}
          aria-controls={`${ids}-list`}
          aria-autocomplete="list"
          aria-activedescendant={open ? `${ids}-option-${active}` : undefined}
          onChange={(event) => {
            setText(event.target.value);
            setCaret(event.target.selectionStart);
            setActive(0);
          }}
          onSelect={(event) => setCaret(event.currentTarget.selectionStart)}
          onKeyDown={(event) => {
            if (open && (event.key === "ArrowDown" || event.key === "ArrowUp")) {
              event.preventDefault();
              const step = event.key === "ArrowDown" ? 1 : -1;
              setActive((current) => (current + step + suggestions.length) % suggestions.length);
            } else if (open && (event.key === "Enter" || event.key === "Tab")) {
              const chosen = suggestions[active];
              if (chosen) {
                event.preventDefault();
                choose(chosen);
              }
            } else if (open && event.key === "Escape") {
              event.preventDefault();
              setCaret(-1);
            } else if (event.key === "Enter" && (event.metaKey || event.ctrlKey)) {
              event.preventDefault();
              void submit(false);
            }
          }}
        />
        {open && (
          <div className="composer-suggestions" id={`${ids}-list`} role="listbox" tabIndex={-1}>
            {suggestions.map((suggestion, index) => (
              <div
                key={suggestion.key}
                id={`${ids}-option-${index}`}
                role="option"
                tabIndex={-1}
                aria-selected={index === active}
                className={index === active ? "suggestion suggestion-active" : "suggestion"}
                onMouseDown={(event) => {
                  event.preventDefault();
                  choose(suggestion);
                }}
              >
                <span className="suggestion-label">{suggestion.label}</span>
                <span className="suggestion-hint">{suggestion.hint}</span>
              </div>
            ))}
          </div>
        )}
      </div>
      {confirming && (
        <div className="notice notice-warning" role="alert">
          <p>
            This text looks like it contains {confirming}. Anyone in this Project can read it, and
            Conn keeps every version. Remove it, or post anyway.
          </p>
          <div className="row-actions">
            <button
              type="button"
              className="button button-secondary button-small"
              onClick={() => setConfirming(undefined)}
            >
              Keep editing
            </button>
            <button type="button" className="button button-small" onClick={() => void submit(true)}>
              Post anyway
            </button>
          </div>
        </div>
      )}
      {error && (
        <p className="notice notice-failing" role="alert">
          {error}
        </p>
      )}
      <div className="composer-actions">
        <span className={length > MAX_CHARS ? "composer-count over" : "composer-count"}>
          {length > MAX_CHARS * 0.9 ? `${length} / ${MAX_CHARS}` : "@ to mention, # to reference"}
        </span>
        {onCancel && (
          <button type="button" className="button button-secondary button-small" onClick={onCancel}>
            Cancel
          </button>
        )}
        <button
          type="submit"
          className="button button-primary button-small"
          disabled={busy || text.trim() === "" || length > MAX_CHARS}
        >
          {busy ? "Posting…" : submitLabel}
        </button>
      </div>
    </form>
  );
}
