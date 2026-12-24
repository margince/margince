// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";

type Need = components["schemas"]["ComposedExtensionNeed"];
type MailHooks = components["schemas"]["ComposedExtensionMailHooks"];
type ChatHooks = components["schemas"]["ComposedExtensionChatHooks"];
type SiteOverride = components["schemas"]["ComposedExtensionAiTaskOverride"];

// A capability this screen has no word for shows as its own name. A grant is
// never hidden from the admin.
function needLabel(capability: string, t: ReturnType<typeof useT>): string {
  switch (capability) {
    case "models":
      return t("extAccess.need.models");
    case "objects":
      return t("extAccess.need.objects");
    default:
      return capability;
  }
}

/** What a unit contributes: objects, routes, jobs, needs and hooks. */
export function bringsCount(
  unit: Readonly<{
    rbac_objects: readonly string[];
    routes: readonly unknown[];
    jobs: readonly string[];
    needs?: readonly Need[];
    mail_hooks?: MailHooks;
    chat_hooks?: ChatHooks;
    ai_task_overrides?: readonly SiteOverride[];
  }>,
): number {
  return (
    unit.rbac_objects.length +
    unit.routes.length +
    unit.jobs.length +
    (unit.needs?.length ?? 0) +
    (unit.mail_hooks ? 1 : 0) +
    (unit.chat_hooks ? 1 : 0) +
    (unit.ai_task_overrides?.length ?? 0)
  );
}

/** What a unit uses from the core, each with the reason its author gave. */
export function UnitNeeds({ needs }: Readonly<{ needs: readonly Need[] }>) {
  const t = useT();
  if (needs.length === 0) {
    return <>{t("extAccess.brings.none")}</>;
  }
  return (
    <ul className="ext-brings-list">
      {needs.map((need) => (
        <li key={need.capability}>
          <strong>{needLabel(need.capability, t)}</strong>
          {` — ${need.reason}`}
        </li>
      ))}
    </ul>
  );
}

/** The needs row of a unit's "brings" list. */
function needsFact(needs: readonly Need[] | undefined, term: string) {
  return { key: "needs", term, value: <UnitNeeds needs={needs ?? []} /> };
}

/**
 * What of each captured mail a unit's hooks read, as the server reports it. A
 * part this screen has no word for shows as its own name, as a need does.
 */
function UnitMailReads({ hooks }: Readonly<{ hooks: MailHooks }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const label = (read: string) => {
    switch (read) {
      case "subject":
        return t("extAccess.mail.subject");
      case "addresses":
        return t("extAccess.mail.addresses");
      case "body":
        return plural("extAccess.mail.body", hooks.body_characters, {
          count: formatNumber(hooks.body_characters, locale),
        });
      default:
        return read;
    }
  };
  return (
    <ul className="ext-brings-list">
      {hooks.reads.map((read) => (
        <li key={read}>{label(read)}</li>
      ))}
    </ul>
  );
}

/**
 * The mail row of a unit's "brings" list, present only for a unit with a mail
 * hook. The unit may send what its hooks read to its own provider, so the admin
 * learns of it before granting the unit anything.
 */
function mailHooksFacts(hooks: MailHooks | undefined, term: string) {
  return hooks
    ? [{ key: "mail", term, value: <UnitMailReads hooks={hooks} /> }]
    : [];
}

/** What of each captured chat message a unit's hooks read, as the server reports it. */
function UnitChatReads({ hooks }: Readonly<{ hooks: ChatHooks }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const label = (read: string) => {
    switch (read) {
      case "provider":
        return t("extAccess.chat.provider");
      case "channel":
        return t("extAccess.chat.channel");
      case "sender":
        return t("extAccess.chat.sender");
      case "text":
        return plural("extAccess.chat.text", hooks.text_characters, {
          count: formatNumber(hooks.text_characters, locale),
        });
      case "recap_record":
        return t("extAccess.chat.recapRecord");
      case "recap_note":
        return t("extAccess.chat.recapNote");
      default:
        return read;
    }
  };
  return (
    <ul className="ext-brings-list">
      {hooks.reads.map((read) => (
        <li key={read}>{label(read)}</li>
      ))}
    </ul>
  );
}

/** The chat row of a unit's "brings" list, present only for a unit with a chat hook. */
function chatHooksFacts(hooks: ChatHooks | undefined, term: string) {
  return hooks
    ? [{ key: "chat", term, value: <UnitChatReads hooks={hooks} /> }]
    : [];
}

/** The AI sites a unit rewrites, each with the mode and the author's reason. */
function UnitSiteOverrides({
  overrides,
}: Readonly<{ overrides: readonly SiteOverride[] }>) {
  const t = useT();
  const mode = (o: SiteOverride) => {
    if (!o.changes_text) {
      return t("extAccess.override.schemaOnly");
    }
    switch (o.mode) {
      case "prepend":
        return t("extAccess.override.prepend");
      case "replace":
        return t("extAccess.override.replace");
      default:
        return t("extAccess.override.append");
    }
  };
  return (
    <ul className="ext-brings-list">
      {overrides.map((o) => (
        <li key={`${o.task}/${o.site}`}>
          <strong>{`${o.task} / ${o.site}`}</strong>
          {` (${mode(o)}) — ${o.reason}`}
        </li>
      ))}
    </ul>
  );
}

/** The AI wording row of a unit's "brings" list, present only for a unit with an override. */
function siteOverrideFacts(
  overrides: readonly SiteOverride[] | undefined,
  term: string,
) {
  return overrides?.length
    ? [
        {
          key: "ai-overrides",
          term,
          value: <UnitSiteOverrides overrides={overrides} />,
        },
      ]
    : [];
}

/** The rows of a unit's "brings" list for what it uses beyond its own records. */
export function borrowedFacts(
  unit: Readonly<{
    needs?: readonly Need[];
    mail_hooks?: MailHooks;
    chat_hooks?: ChatHooks;
    ai_task_overrides?: readonly SiteOverride[];
  }>,
  t: ReturnType<typeof useT>,
) {
  return [
    needsFact(unit.needs, t("extAccess.brings.needs")),
    ...mailHooksFacts(unit.mail_hooks, t("extAccess.brings.mail")),
    ...chatHooksFacts(unit.chat_hooks, t("extAccess.brings.chat")),
    ...siteOverrideFacts(
      unit.ai_task_overrides,
      t("extAccess.brings.aiOverrides"),
    ),
  ];
}
