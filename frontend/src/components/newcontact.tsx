// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type QueryClient, useQueryClient } from "@tanstack/react-query";
import { api } from "../api/client";
import type { components } from "../api/schema";
import { useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { contactQuery } from "../lib/contact.queries";
import { ProblemError, problemExistingId, unwrap } from "../lib/problem";
import { heldByColleagueCopy } from "../lib/problemcodecopy";
import { useAddedNotice } from "./addednotice";
import {
  companyChoice,
  type HomeCompany,
  mapContactBody,
  refreshCompaniesAfterContact,
} from "./contactformfields";
import { CreateAction, type CreateConflict, type FormRows } from "./create";
import { useObjectCustomFields } from "./customfields.form";
import { leadHeldNoticeFor } from "./leadheldnotice";
import { ExistingContactLink } from "./newcontact.existing";
import {
  holdsMoreDetails,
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

// The leads a resend names to convert, read back off the notice's extra fields.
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

// The quick path carries only the boxes above More details, so a form that
// filled nothing there sends that; anything folded needs the full create.
async function createContact(
  sent: Sent,
  full: boolean,
  customFields: Record<string, unknown>,
  t: (key: MessageKey) => string,
  queryClient: QueryClient,
): Promise<Contact> {
  try {
    return full
      ? await createInFull(sent, customFields, t)
      : await quickCapture(sent, t);
  } catch (error) {
    const existing =
      error instanceof ProblemError ? problemExistingId(error.problem) : null;
    // The refusal names the contact holding the address, so it is read first.
    if (existing?.code === "duplicate_email") {
      await queryClient.prefetchQuery(contactQuery(existing.id));
    }
    throw refusedOnForm(error, sent.values, t);
  }
}

function duplicateConflicts(
  t: ReturnType<typeof useT>,
  queryClient: QueryClient,
): CreateConflict[] {
  return [
    {
      field: "email",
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
      field: "email",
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
  return (
    <CreateAction
      label={
        company
          ? t("create.contactAt", { company: company.name })
          : t("create.contact")
      }
      requires={{ object: "contact", action: "create" }}
      refusalId={refusalId}
      primary={primary}
      invalidate={company?.listKey ?? "contacts"}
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
        return createContact(
          { values: filed, rows, idempotencyKey, extra },
          holdsMoreDetails(fields, values, rows),
          cf.toBody(values),
          t,
          queryClient,
        );
      }}
      onCreated={(contact, saved) => {
        void refreshCompaniesAfterContact(queryClient);
        if (company || saved.another) {
          added(contact.full_name, { screen: "contacts", id: contact.id });
        }
      }}
      conflict={duplicateConflicts(t, queryClient)}
      existingLink={(existing) => <ExistingContactLink id={existing.id} />}
      resolveExisting={(_code, id) => ({ screen: "contacts", id })}
      refusalNotice={leadHeldNoticeFor}
      fields={fields}
    />
  );
}
