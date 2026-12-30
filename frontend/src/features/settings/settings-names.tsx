import {
  notifyManager,
  type QueryClient,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Field, TextInput } from "../../design-system/atoms";
import { describedByIds } from "../../design-system/describedby";
import {
  type FieldFaults,
  useFieldFaults,
  useSaveDraft,
  useSavePage,
} from "../../design-system/savepage";
import { SettingRow } from "../../design-system/settingrow";
import { formatNumber } from "../../format/format";
import { greetingNameOf } from "../../format/greetingname";
import { type Locale, useLocale, useT } from "../../i18n";
import { characterCount } from "../../lib/charactercount";
import { isImeCommit } from "../../lib/imecommit";
import { problemFieldSentencesOf, unwrap } from "../../lib/problem";
import {
  endedAnswer,
  readSession,
  sessionOptions,
  useMe,
} from "../../lib/session";
import { SIGN_OFF_QUERY } from "../../lib/signoff";
import { TEXT_LIMITS } from "../../lib/textlimits_gen";

// The two names on the Profile card: the one colleagues see you by and the one
// they greet you by. They commit together through the page's save bar.

const DISPLAY_MAX_RUNES = TEXT_LIMITS.label;
const GREETING_MAX_RUNES = TEXT_LIMITS.label;

type User = components["schemas"]["User"];

type NameDraft = Readonly<{
  shown: string;
  set: (next: string) => void;
  /** Why this value cannot be sent, or undefined when it can. */
  invalid: string | undefined;
}>;

export type AccountNames = Readonly<{
  display: NameDraft;
  greeting: NameDraft;
  greetingFallback: string | undefined;
  /** The display name as typed, or the saved one while the draft is no name. */
  shownName: string;
}>;

// The names by their wire field, which is how a refusal names them.
const NAME_FIELDS = ["display_name", "greeting_name"] as const;
type NameField = (typeof NAME_FIELDS)[number];
type NameChange = Readonly<{ field: NameField; name: string }>;

/**
 * The drafts of both names, handed to the page's save bar. A null draft means
 * "not edited", so a `/me` refetch never overwrites what is being typed.
 */
export function useAccountNames(): AccountNames {
  const t = useT();
  const { locale } = useLocale();
  const me = useMe();
  const storedDisplay = me.data?.user.display_name ?? "";
  const storedGreeting = me.data?.user.greeting_name ?? "";
  const [displayDraft, setDisplay] = useState<string | null>(null);
  const [greetingDraft, setGreeting] = useState<string | null>(null);
  // Trimmed before comparing, or a trailing space reads as a change the server
  // then answers is none.
  const display = (displayDraft ?? storedDisplay).trim();
  const greeting = (greetingDraft ?? storedGreeting).trim();
  const displayChanged = display !== storedDisplay;
  const greetingChanged = greeting !== storedGreeting;

  const [faults] = useFieldFaults();
  const drop = (field: NameField, saved: string) => {
    const set = field === "display_name" ? setDisplay : setGreeting;
    // A name typed on while the write was out stays a draft.
    set((draft) => (draft?.trim() === saved ? null : draft));
  };
  const save = useNameWrite(faults, drop);
  // One write per name: a refused greeting name leaves the display name saved.
  const saveChanged = async () => {
    const changes: NameChange[] = [];
    if (displayChanged) changes.push({ field: "display_name", name: display });
    if (greetingChanged) {
      changes.push({ field: "greeting_name", name: greeting });
    }
    faults.show(new Map());
    for (const change of changes) await save.mutateAsync(change);
  };

  // A draft's own fault shows only once it is edited; a server refusal stays.
  const displayInvalid = displayChanged
    ? displayFault(display, t, locale)
    : undefined;
  const greetingInvalid = greetingChanged
    ? tooLong(greeting, GREETING_MAX_RUNES, t, locale)
    : undefined;
  const displayShown = displayInvalid ?? faults.of("display_name");
  useSaveDraft({
    dirty: displayChanged || greetingChanged,
    // The field already says what is wrong; the bar holds Save until it is fixed.
    invalid: displayInvalid !== undefined || greetingInvalid !== undefined,
    save: saveChanged,
    placed: NAME_FIELDS,
    discard: () => {
      save.reset();
      faults.show(new Map());
      setDisplay(null);
      setGreeting(null);
    },
  });

  return {
    display: {
      shown: displayDraft ?? storedDisplay,
      set: (next) => {
        faults.edited("display_name");
        setDisplay(next);
      },
      invalid: displayShown,
    },
    greeting: {
      shown: greetingDraft ?? storedGreeting,
      set: (next) => {
        faults.edited("greeting_name");
        setGreeting(next);
      },
      invalid: greetingInvalid ?? faults.of("greeting_name"),
    },
    // What greetings fall back to while the greeting name is empty.
    greetingFallback:
      greetingNameOf({ display_name: me.data?.user.display_name }) ?? undefined,
    shownName: displayShown === undefined ? display : storedDisplay,
  };
}

// Per name, the number of its last write or recovery read, over every visit to
// the page. An answer counts only while its number is last; else a read decides.
const lastTurns = new WeakMap<QueryClient, Map<NameField, number>>();

type Turn = Readonly<{ number: number; sessionAnswers: number | undefined }>;

// How many answers the session has taken in, from any source.
const sessionAnswers = (client: QueryClient) =>
  client.getQueryState(sessionOptions.queryKey)?.dataUpdateCount;

function takeTurn(client: QueryClient, field: NameField): Turn {
  const turns = lastTurns.get(client) ?? new Map<NameField, number>();
  const number = (turns.get(field) ?? 0) + 1;
  lastTurns.set(client, turns.set(field, number));
  return { number, sessionAnswers: sessionAnswers(client) };
}

const isLastTurn = (client: QueryClient, field: NameField, turn: Turn) =>
  lastTurns.get(client)?.get(field) === turn.number;

// An answer the session took in during the turn may be newer than the turn's own.
const sessionMoved = (client: QueryClient, turn: Turn) =>
  sessionAnswers(client) !== turn.sessionAnswers;

// Puts one name of the server's answer in the session. A session read already
// out may hold the old one, so it is asked again.
function holdName(client: QueryClient, field: NameField, user: User) {
  const session = { queryKey: sessionOptions.queryKey, exact: true };
  // A name confirms no session: an ended one stays ended, and one in doubt
  // stays so until it is asked for again.
  const error = client.getQueryState(sessionOptions.queryKey)?.error;
  if (endedAnswer(client, error)) return;
  notifyManager.batch(() => {
    client.setQueryData(sessionOptions.queryKey, (me) =>
      me?.user.id === user.id
        ? { ...me, user: { ...me.user, [field]: user[field] } }
        : me,
    );
    // Setting the data cleared the failure, so it is put back.
    if (error)
      client
        .getQueryCache()
        .find(session)
        ?.setState({ status: "error", error });
  });
  if (error || client.isFetching(session) > 0)
    void client.invalidateQueries(session);
}

// Asks again for what the server builds from a name.
function refreshNameUses(client: QueryClient, field: NameField) {
  void client.invalidateQueries({ queryKey: ["scheduling-profile"] });
  if (field === "display_name") {
    // A closing without a signature signs with this name.
    void client.invalidateQueries({ queryKey: [SIGN_OFF_QUERY] });
  }
}

// Beside the session query, whose refusal unmounts every draft on the page.
function recoverName(client: QueryClient, field: NameField) {
  const turn = takeTurn(client, field);
  void readSession().then(
    ({ user }) => {
      if (!isLastTurn(client, field, turn)) return;
      if (sessionMoved(client, turn)) {
        recoverName(client, field);
        return;
      }
      holdName(client, field, user);
      refreshNameUses(client, field);
    },
    // Silent: a refused write is already on screen, and nothing changed.
    () => undefined,
  );
}

// Writes one name, and drops its draft once the server has it.
function useNameWrite(
  faults: FieldFaults,
  drop: (field: NameField, saved: string) => void,
) {
  const t = useT();
  const { locale } = useLocale();
  const queryClient = useQueryClient();
  return useMutation({
    onMutate: ({ field }: NameChange) => takeTurn(queryClient, field),
    mutationFn: ({ field, name }: NameChange) => putName(field, name, t),
    onSuccess: (user, { field, name }, turn) => {
      const last = isLastTurn(queryClient, field, turn);
      const settled = last && !sessionMoved(queryClient, turn);
      // Held even when a read follows, so the field never flashes the old name.
      if (last) holdName(queryClient, field, user);
      if (!settled) recoverName(queryClient, field);
      refreshNameUses(queryClient, field);
      drop(field, name);
    },
    onError: (error, { field }) => {
      faults.show(problemFieldSentencesOf(error, locale));
      // The write may have landed though its answer was lost.
      recoverName(queryClient, field);
    },
  });
}

async function putName(
  field: NameField,
  name: string,
  t: ReturnType<typeof useT>,
): Promise<User> {
  if (field === "display_name") {
    return unwrap(
      await api.PUT("/me/display-name", { body: { display_name: name } }),
      t,
    );
  }
  // Empty clears the choice, and the greeting falls back to the display name.
  return unwrap(
    await api.PUT("/me/greeting-name", {
      body: { greeting_name: name === "" ? null : name },
    }),
    t,
  );
}

function displayFault(
  name: string,
  t: ReturnType<typeof useT>,
  locale: Locale,
): string | undefined {
  return name === ""
    ? t("record.fieldRequired")
    : tooLong(name, DISPLAY_MAX_RUNES, t, locale);
}

function tooLong(
  text: string,
  max: number,
  t: ReturnType<typeof useT>,
  locale: Locale,
): string | undefined {
  return characterCount(text) > max
    ? t("settings.nameTooLong", { max: formatNumber(max, locale) })
    : undefined;
}

/** Both name rows, editing the drafts `useAccountNames` holds. */
export function NameSettingRows({ names }: Readonly<{ names: AccountNames }>) {
  const t = useT();
  return (
    <>
      <NameSettingRow
        label={t("settings.displayName")}
        description={t("settings.displayNameHelp")}
        draft={names.display}
      />
      <NameSettingRow
        label={t("settings.greetingName")}
        description={t("settings.greetingNameHelp")}
        draft={names.greeting}
        placeholder={names.greetingFallback}
      />
    </>
  );
}

function NameSettingRow({
  label,
  description,
  draft,
  placeholder,
}: Readonly<{
  label: string;
  description: string;
  draft: NameDraft;
  placeholder?: string;
}>) {
  const page = useSavePage();
  return (
    <SettingRow
      label={label}
      description={description}
      control={(row) => (
        <Field
          label={label}
          labelHidden
          error={draft.invalid}
          className="settingrow-measure settings-name-field"
        >
          {(field) => (
            <TextInput
              {...field}
              aria-labelledby={row["aria-labelledby"]}
              aria-describedby={describedByIds(
                field["aria-describedby"],
                row["aria-describedby"],
              )}
              value={draft.shown}
              placeholder={placeholder}
              // No `maxLength`: the refusal and the save bar hold the limit.
              onChange={(event) => draft.set(event.target.value)}
              onKeyDown={(event) => {
                // Enter commits a changed name, as a rename does elsewhere. The
                // Enter that ends an IME composition picks the word instead.
                if (event.key === "Enter" && !isImeCommit(event)) {
                  page?.commit();
                }
              }}
            />
          )}
        </Field>
      )}
    />
  );
}
