import { useMutation, useQueryClient } from "@tanstack/react-query";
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
import { readSession, sessionOptions, useMe } from "../../lib/session";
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

// Writes one name, and drops its draft once the page holds the saved one. It
// starts no session refetch: a refused one unmounts every draft on the page.
function useNameWrite(
  faults: FieldFaults,
  drop: (field: NameField, saved: string) => void,
) {
  const t = useT();
  const { locale } = useLocale();
  const queryClient = useQueryClient();
  const session = { queryKey: sessionOptions.queryKey, exact: true };
  const sessionUpdates = () =>
    queryClient.getQueryState(sessionOptions.queryKey)?.dataUpdateCount;
  // The names alone: another card's save may be newer than the rest of `user`.
  // `undefined` writes nothing; the same object would still count as an update.
  const holdNames = ({ id, display_name, greeting_name }: User) =>
    queryClient.setQueryData(sessionOptions.queryKey, (me) => {
      const held = me?.user;
      const known =
        held?.display_name === display_name &&
        (held.greeting_name ?? null) === (greeting_name ?? null);
      return !me || me.user.id !== id || known
        ? undefined
        : { ...me, user: { ...me.user, display_name, greeting_name } };
    });
  return useMutation({
    mutationFn: ({ field, name }: NameChange) => putName(field, name, t),
    onSuccess: (user, { field, name }) => {
      holdNames(user);
      // A read already out holds the old name, so it is asked again.
      if (queryClient.isFetching(session) > 0) {
        void queryClient.invalidateQueries(session);
      }
      void queryClient.invalidateQueries({ queryKey: ["scheduling-profile"] });
      if (field === "display_name") {
        // A closing without a signature signs with this name.
        void queryClient.invalidateQueries({ queryKey: [SIGN_OFF_QUERY] });
      }
      drop(field, name);
    },
    onError: (error) => {
      faults.show(problemFieldSentencesOf(error, locale));
      // The write may have landed though its answer was lost.
      const before = sessionUpdates();
      void readSession().then(
        ({ user }) => {
          // Dropped once the page took in another answer, such as a later save's.
          if (sessionUpdates() === before) holdNames(user);
        },
        // Silent: the refused write is already on screen, and nothing changed.
        () => undefined,
      );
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
