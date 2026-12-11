// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type QueryClient, useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import { api } from "../api/client";
import type { components } from "../api/schema";
import { Button } from "../design-system/atoms";
import { Callout } from "../design-system/callout";
import { useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { refreshCompanyContacts } from "../lib/companycontacts.keys";
import { contactQuery } from "../lib/contact.queries";
import { CONTACTS_INITIAL_SORT } from "../lib/listopenings";
import {
  ProblemError,
  problemCodeOf,
  problemExistingId,
  unwrap,
} from "../lib/problem";
import { heldByColleagueCopy } from "../lib/problemcodecopy";
import { navigateReplacing } from "../lib/router";
import { useAddedNotice } from "./addednotice";
import {
  companyChoice,
  type HomeCompany,
  mapContactBody,
} from "./contactformfields";
import { CreateAction, type CreateConflict, type FormRows } from "./create";
import { useObjectCustomFields } from "./customfields.form";
import { leadHeldNoticeFor } from "./leadheldnotice";
import { listOpening } from "./listquery.options";
import { paramsFromListQuery } from "./listqueryparams";
import { ExistingContactLink } from "./newcontact.existing";
import {
  needsFullCreate,
  newContactFields,
  refusedOnForm,
} from "./newcontact.fields";
import { NewContactIdentity } from "./newcontact.identity";
import { normalizeProfileUrl } from "./profileurl";

type Contact = components["schemas"]["Contact"];

type Sent = Readonly<{
  values: Record<string, string>;
  rows: FormRows;
  idempotencyKey: string;
  extra?: Record<string, unknown>;
}>;

// A blank box is a field the reader left alone, not a value they cleared.
function statedValue(values: Record<string, string>, key: string) {
  const value = values[key]?.trim();
  return value ? value : undefined;
}

function leadIdsOf(extra: Record<string, unknown> | undefined) {
  const ids = extra?.convert_lead_ids;
  return Array.isArray(ids)
    ? ids.filter((id): id is string => typeof id === "string")
    : undefined;
}

async function quickCapture(
  { values, idempotencyKey, extra }: Sent,
  t: (key: MessageKey) => string,
): Promise<Contact> {
  const profile = statedValue(values, "social.linkedin");
  const data = unwrap(
    await api.POST("/contacts/quick-capture", {
      params: { header: { "Idempotency-Key": idempotencyKey } },
      body: {
        full_name: values.full_name?.trim() ?? "",
        title: statedValue(values, "title"),
        ...companyChoice(values),
        profile_url: profile && normalizeProfileUrl(profile),
        email: statedValue(values, "email"),
        phone: statedValue(values, "phone"),
        convert_lead_ids: leadIdsOf(extra),
      },
    }),
    t,
  );
  return data.contact;
}

async function createInFull(
  { values, rows, idempotencyKey, extra }: Sent,
  customFields: Record<string, unknown>,
  t: (key: MessageKey) => string,
): Promise<Contact> {
  return unwrap(
    await api.POST("/contacts", {
      params: { header: { "Idempotency-Key": idempotencyKey } },
      body: { ...mapContactBody(values, rows), ...customFields, ...extra },
    }),
    t,
  );
}

// The field a refusal over a taken address stands beside. With none, it stands
// at the foot, since neither the box nor a row can be told to hold it.
type DuplicateAt = "email" | "emails" | undefined;

const DUPLICATE_CODES: ReadonlySet<string> = new Set([
  "duplicate_email",
  "contact_held_by_colleague",
]);

function addressOf(value: string | undefined): string {
  return (value ?? "").trim().toLowerCase();
}

// The 409 names no field. The holder's own addresses say which one collided;
// without them, only a form that sent addresses in one place can be placed.
function duplicateAt(sent: Sent, holder: Contact | undefined): DuplicateAt {
  const box = addressOf(sent.values.email);
  const rows = (sent.rows.emails ?? [])
    .map((row) => addressOf(row.email))
    .filter((address) => address !== "");
  const held = new Set(
    (holder?.emails ?? []).map((row) => addressOf(row.email)),
  );
  if (held.size > 0) {
    if (box !== "" && held.has(box)) return "email";
    return rows.some((address) => held.has(address)) ? "emails" : undefined;
  }
  if (rows.length === 0) return box === "" ? undefined : "email";
  return box === "" ? "emails" : undefined;
}

export const HOLDER_WAIT_MS = 3_000;

function withinWait(read: Promise<void>): Promise<void> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const late = new Promise<void>((resolve) => {
    timer = setTimeout(resolve, HOLDER_WAIT_MS);
  });
  return Promise.race([read, late]).finally(() => clearTimeout(timer));
}

async function createContact(
  sent: Sent,
  customFields: Record<string, unknown>,
  t: (key: MessageKey) => string,
  queryClient: QueryClient,
  placeDuplicate: (at: DuplicateAt) => void,
): Promise<Contact> {
  try {
    return needsFullCreate(sent.values, sent.rows)
      ? await createInFull(sent, customFields, t)
      : await quickCapture(sent, t);
  } catch (error) {
    const existing =
      error instanceof ProblemError ? problemExistingId(error.problem) : null;
    // The refusal names the contact holding the address, so it is read first,
    // but a read that never ends must not hold the refusal back.
    if (existing?.code === "duplicate_email") {
      await withinWait(queryClient.prefetchQuery(contactQuery(existing.id)));
    }
    if (DUPLICATE_CODES.has(problemCodeOf(error) ?? "")) {
      const holder =
        existing &&
        queryClient.getQueryData(contactQuery(existing.id).queryKey);
      placeDuplicate(duplicateAt(sent, holder ?? undefined));
    }
    throw refusedOnForm(error, sent.values, sent.rows, t);
  }
}

function duplicateConflicts(
  t: ReturnType<typeof useT>,
  queryClient: QueryClient,
  at: DuplicateAt,
): CreateConflict[] {
  if (at === undefined) return [];
  return [
    {
      field: at,
      code: "duplicate_email",
      sentence: (error) => {
        const existing =
          error instanceof ProblemError
            ? problemExistingId(error.problem)
            : null;
        const name =
          existing &&
          queryClient
            .getQueryData(contactQuery(existing.id).queryKey)
            ?.full_name?.trim();
        return name
          ? t("contact.duplicate.named", { name })
          : t("common.duplicate.email");
      },
    },
    {
      field: at,
      code: "contact_held_by_colleague",
      sentence: (error) =>
        t(
          (error instanceof ProblemError &&
            heldByColleagueCopy(error.problem)) ||
            "common.heldByColleague",
        ),
    },
  ];
}

// A key an earlier press of this form spent. That press may have made the
// contact, so a new key goes out only when the reader asks.
const SPENT_KEY_CODES: ReadonlySet<string> = new Set([
  "idempotency_key_conflict",
  "idempotency_key_failed",
]);

function spentKey(error: unknown): boolean {
  return SPENT_KEY_CODES.has(problemCodeOf(error) ?? "");
}

// The form's answer when its key is spent: look in Contacts, or create anyway.
function SpentKeyNotice({
  onOpenList,
  onCreateAnyway,
  pending,
}: Readonly<{
  onOpenList: () => void;
  onCreateAnyway: () => void;
  // False whenever this shows; it holds the press latch until the resend's
  // pending is drawn.
  pending: boolean;
}>) {
  const t = useT();
  return (
    <Callout
      tone="warning"
      kind="outcome"
      title={t("contact.savedBefore.title")}
      actions={
        <>
          <Button type="button" onClick={onOpenList}>
            {t("contact.savedBefore.openList")}
          </Button>
          <Button type="button" pending={pending} onClick={onCreateAnyway}>
            {t("contact.savedBefore.createAnyway")}
          </Button>
        </>
      }
    >
      {t("contact.savedBefore.body")}
    </Callout>
  );
}

// The whole contacts list, newest first: a search or filter can hide the
// contact the reader goes to look for.
function openWholeContacts() {
  const opening = listOpening(CONTACTS_INITIAL_SORT, undefined);
  navigateReplacing(
    { screen: "contacts" },
    paramsFromListQuery(opening, opening),
  );
}

function newContactNotice(
  error: unknown,
  resend: (extra: Record<string, unknown>) => void,
  pending: boolean,
  openList: () => void,
): ReactNode | null {
  return (
    leadHeldNoticeFor(error, resend, pending) ??
    (spentKey(error) ? (
      <SpentKeyNotice
        pending={pending}
        onOpenList={openList}
        onCreateAnyway={() => resend({})}
      />
    ) : null)
  );
}

/**
 * A contact typed in by hand. On a company's page the company is already
 * chosen, so its box is left out and the reader stays on the company.
 */
export function NewContactAction({
  company,
  listCreate,
  refusalId,
  primary,
}: Readonly<{
  company?: HomeCompany;
  listCreate?: Readonly<{ open: boolean }>;
  // See CreateAction: the page's one sentence saying why.
  refusalId?: string;
  primary?: boolean;
}>) {
  const t = useT();
  const queryClient = useQueryClient();
  const added = useAddedNotice();
  const cf = useObjectCustomFields("contact", "create");
  const fields = newContactFields(t, company === undefined, cf.formFields);
  const [duplicate, setDuplicate] = useState<DuplicateAt>();
  const listKey = company?.listKey ?? "contacts";
  return (
    <CreateAction
      label={t("create.contact")}
      title={company && t("create.contactAt", { company: company.name })}
      requires={{ object: "contact", action: "create" }}
      refusalId={refusalId}
      primary={primary}
      invalidate={listKey}
      screen="contacts"
      stay={company !== undefined}
      listCreate={listCreate}
      header={(values) => (
        <NewContactIdentity
          name={values.full_name ?? ""}
          title={values.title ?? ""}
          company={company?.name ?? values.company_name ?? ""}
        />
      )}
      submitLabel="create.saveContact"
      another={{ label: "create.saveAnother" }}
      create={(values, rows = {}, idempotencyKey, extra) => {
        const filed = company ? { ...values, company_id: company.id } : values;
        // Only the custom-field catalog knows each answer's type, and the
        // transport's arguments carry the form's strings alone.
        return createContact(
          { values: filed, rows, idempotencyKey, extra },
          cf.toBody(values),
          t,
          queryClient,
          setDuplicate,
        ).catch((error: unknown) => {
          // The press that spent the key may have saved the contact, so the
          // lists a save refreshes are read again before the reader looks.
          if (spentKey(error)) {
            void queryClient.invalidateQueries({ queryKey: [listKey] });
            void refreshCompanyContacts(
              queryClient,
              filed.company_id || undefined,
            );
          }
          throw error;
        });
      }}
      onCreated={(contact, saved) => {
        void refreshCompanyContacts(
          queryClient,
          company?.id ?? contact.employer?.company_id,
        );
        if (company || saved.another) {
          added(contact.full_name, { screen: "contacts", id: contact.id });
        }
      }}
      conflict={duplicateConflicts(t, queryClient, duplicate)}
      existingLink={(existing) => <ExistingContactLink id={existing.id} />}
      resolveExisting={(_code, id) => ({ screen: "contacts", id })}
      refusalNotice={(error, resend, pending, close) =>
        newContactNotice(error, resend, pending, () => {
          // Replaced first, so the close finds no create page to step back from.
          if (company === undefined) openWholeContacts();
          close();
        })
      }
      fields={fields}
    />
  );
}
