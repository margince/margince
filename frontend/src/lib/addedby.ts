// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { agentName } from "../design-system/provenance";
import {
  importProvenance,
  provenanceOf,
  withCreator,
} from "../design-system/provenanceof";
import type { Provenance } from "../design-system/trust";
import { providerName } from "../format/connectorprovider";
import { sourceSystemName } from "../format/sourcesystem";
import type { Translator } from "../i18n";
import { addedViaFor, writtenByLabel } from "./leadorigins";

type PrincipalAttribution = components["schemas"]["PrincipalAttribution"];
type SourceAuthor = components["schemas"]["SourceAuthor"];

// What a record says about how it reached Margince. `source` is the channel
// (`manual`, `import`, `capture`, `webform`, `api`, `automation`) and
// captured_by the principal that wrote the row; neither alone answers "who put
// this here, and how", so the row reads both.
export type AddedByRecord = Readonly<{
  source?: string | null;
  source_system?: string | null;
  captured_by?: string | null;
  created_by?: PrincipalAttribution;
  imported_from?: string | null;
  author?: SourceAuthor | null;
  web_form_name?: string | null;
  created_from_activity_id?: string | null;
}>;

export type AddedByReader = Readonly<{
  viewerId: string | undefined;
  // The writer's current name from the member directory, when it resolves.
  memberName: string | undefined;
}>;

/** The row's value, and the facts behind it that the value leaves out. */
export type AddedByReading = Readonly<{
  value: string;
  details: readonly string[];
}>;

/** The principal behind the record, with what its create row adds. */
export function addedByActor(
  record: AddedByRecord,
  viewerId: string | undefined,
): Provenance {
  return withCreator(
    provenanceOf(record.captured_by ?? undefined, viewerId),
    record.created_by,
  );
}

/**
 * "Who, and how" in one phrase: "You, typed in", "Lena Fischer, by import",
 * "Web form". An import is told by its channel, its stamp or the wire's
 * `imported_from`, because captured_by on an imported row names only the seat
 * that ran it.
 */
export function addedByReading(
  record: AddedByRecord,
  reader: AddedByReader,
  t: Translator,
): AddedByReading {
  const actor = addedByActor(record, reader.viewerId);
  const who = actorWords(actor, record, reader);
  const upload =
    importProvenance(record.source)?.uploadName ??
    (record.imported_from || undefined);
  const imported =
    record.source === "import" ||
    Boolean(importProvenance(record.source)) ||
    (record.imported_from !== null && record.imported_from !== undefined) ||
    Boolean(record.author);
  if (imported) {
    return importedReading(record, actor, who, upload, t);
  }
  const channel = channelReading(record, actor, who, t);
  const shown = channel.namesSystem ? undefined : systemDetail(record, t);
  return {
    value: channel.value,
    details: [shown, activityDetail(record, t)].filter(isWords),
  };
}

type Who =
  | Readonly<{ kind: "you" }>
  | Readonly<{ kind: "named"; name: string }>
  | Readonly<{ kind: "colleague" }>;

// A human writer in words; any other principal has no "who" of its own.
function actorWords(
  actor: Provenance,
  record: AddedByRecord,
  reader: AddedByReader,
): Who | undefined {
  if (actor.kind !== "human") return undefined;
  if (actor.self) return { kind: "you" };
  const named =
    reader.memberName ??
    (record.created_by?.actor_type === "human"
      ? record.created_by.actor_name
      : undefined);
  return named ? { kind: "named", name: named } : { kind: "colleague" };
}

function importedReading(
  record: AddedByRecord,
  actor: Provenance,
  who: Who | undefined,
  upload: string | undefined,
  t: Translator,
): AddedByReading {
  const fromUpload = upload
    ? t("trust.addedByFromImport", { name: sourceSystemName(upload) })
    : undefined;
  const author = record.author;
  if (author) {
    // The author wrote it in the other system; the seat that ran the import
    // only carried it over, so that seat moves behind the value.
    const value = author.via
      ? t("trust.addedByAuthorIn", {
          name: author.display_name,
          via: sourceSystemName(author.via),
        })
      : t("trust.addedByNameImported", { name: author.display_name });
    return {
      value,
      details: [importRunBy(who, t), fromUpload].filter(isWords),
    };
  }
  return {
    value: whoImported(who, actor, t),
    details: [fromUpload].filter(isWords),
  };
}

function whoImported(
  who: Who | undefined,
  actor: Provenance,
  t: Translator,
): string {
  if (who?.kind === "you") return t("trust.addedByYouImported");
  if (who?.kind === "named") {
    return t("trust.addedByNameImported", { name: who.name });
  }
  if (who?.kind === "colleague") return t("trust.addedByColleagueImported");
  if (actor.kind === "connector") {
    return t("trust.addedByNameImported", {
      name: systemName(actor.connector, t),
    });
  }
  return t("lead.source.import");
}

function importRunBy(who: Who | undefined, t: Translator): string | undefined {
  if (who?.kind === "you") return t("trust.addedByImportRunByYou");
  if (who?.kind === "named") {
    return t("trust.addedByImportRunBy", { name: who.name });
  }
  return undefined;
}

type ChannelReading = Readonly<{ value: string; namesSystem: boolean }>;

// The channel decides first: a web form or an integration reads as itself
// whatever principal the server stamped for it.
function channelReading(
  record: AddedByRecord,
  actor: Provenance,
  who: Who | undefined,
  t: Translator,
): ChannelReading {
  const system = record.source_system || undefined;
  switch (record.source) {
    case "webform":
      return { value: addedViaFor(record, t), namesSystem: false };
    case "api":
      return system
        ? {
            value: t("trust.addedByIntegration", {
              system: systemName(system, t),
            }),
            namesSystem: true,
          }
        : { value: t("lead.source.api"), namesSystem: false };
    case "capture": {
      const connector = actor.kind === "connector" ? actor.connector : system;
      return connector
        ? {
            value: t("trust.addedByCaptureFrom", {
              connector: providerName(connector, t),
            }),
            namesSystem: true,
          }
        : { value: t("trust.addedByCapture"), namesSystem: false };
    }
    case "automation":
      return {
        value:
          actor.kind === "agent"
            ? agentWords(actor, t)
            : t("lead.source.automation"),
        namesSystem: false,
      };
    case "manual":
      return {
        value: typedReading(actor, who, t) ?? t("lead.source.manual"),
        namesSystem: false,
      };
    case "":
    case null:
    case undefined:
      return {
        value: typedReading(actor, who, t) ?? t("trust.addedByUnknown"),
        namesSystem: false,
      };
    default:
      // A value the background correction has not reached yet.
      return { value: writtenByLabel(record.source, t), namesSystem: false };
  }
}

// `manual` is anything typed, by a member or an assistant working for one, so
// captured_by says which of them it was.
function typedReading(
  actor: Provenance,
  who: Who | undefined,
  t: Translator,
): string | undefined {
  if (who?.kind === "you") return t("trust.addedByYouTyped");
  if (who?.kind === "named") {
    return t("trust.addedByNameTyped", { name: who.name });
  }
  if (who?.kind === "colleague") return t("trust.addedByColleagueTyped");
  switch (actor.kind) {
    case "agent":
      return agentWords(actor, t);
    case "buyer":
      return t("trust.addedByBuyer");
    case "connector":
      return providerName(actor.connector, t);
    case "system":
      return t("lead.source.automation");
    default:
      return undefined;
  }
}

function agentWords(
  actor: Extract<Provenance, { kind: "agent" }>,
  t: Translator,
): string {
  const agent = agentName(actor, t) ?? t("trust.addedByAgent");
  return actor.forName
    ? t("trust.addedByAgentFor", { agent, name: actor.forName })
    : agent;
}

// The connector or other system a typed or automated record names, which the
// value has not said already. An import's own namespace is never shown.
function systemDetail(
  record: AddedByRecord,
  t: Translator,
): string | undefined {
  const system = record.source_system;
  if (!system || system.startsWith("mirror:") || system === "web_form") {
    return undefined;
  }
  return t("trust.connectorTag", { connector: systemName(system, t) });
}

// A mailbox or calendar reads as its product; any other system as its maker spells it.
function systemName(system: string, t: Translator): string {
  const provider = providerName(system, t);
  return provider === system ? sourceSystemName(system) : provider;
}

// Said, not linked: `activity` has no 360 route, so there is no page to send
// a reader to.
function activityDetail(
  record: AddedByRecord,
  t: Translator,
): string | undefined {
  return record.created_from_activity_id
    ? t("contact.readFromARecord")
    : undefined;
}

function isWords(words: string | undefined): words is string {
  return Boolean(words);
}
