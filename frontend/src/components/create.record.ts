// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { awaitArrival } from "../design-system/arrivalfocus";
import { fromHere } from "../lib/navigatefrom";
import { navigate, type Screen } from "../lib/router";
import type { FormRows } from "./create.fields";

// The rail's WROTE head for a create here (agentrail-copy.ts). Only the three
// kinds a salesperson creates by hand have one; others leave the ticker silent.
const CREATE_MUTATION_HEAD: Readonly<Partial<Record<Screen, string>>> = {
  contacts: "contact-new",
  companies: "company-new",
  deals: "deal-new",
};

// A screen's create transport. `extra` carries body fields a refusal's own
// verb adds when it sends the same form again, such as the leads to convert.
export type CreateTransport<Created> = (
  values: Record<string, string>,
  rows: FormRows | undefined,
  idempotencyKey: string,
  extra?: Record<string, unknown>,
) => Promise<Created>;

// The shared post-create choreography: refresh the list, close the modal,
// open the fresh record's 360. Screens supply only their transport.
export function useCreateRecord<Created extends { id: string }>({
  create,
  invalidate,
  screen,
  onDone,
  stay = false,
  aboutId,
  onCreated,
}: Readonly<{
  create: CreateTransport<Created>;
  invalidate: string;
  screen: Screen;
  // `session` is the form opening the save came from, so a caller can tell a
  // late answer for a form already closed. `another` keeps that form open.
  onDone: (session: number, another: boolean) => void;
  // The created record, for a caller that reports what landed. Runs before
  // onDone, so a caller can name the record in a toast while the form it came
  // from is still the thing on screen.
  onCreated?: (created: Created, saved: Readonly<{ another: boolean }>) => void;
  // For a create that is a PROPERTY of the record on screen (a tag, a list
  // membership). Its id is not one `screen` can load, so the reader stays.
  stay?: boolean;
  // The record this create is ABOUT when not the one created: a new deal has no
  // id to name it by, so its company does. Absent, the ticker's plain phrase.
  aboutId?: string;
}>) {
  const queryClient = useQueryClient();
  const head = stay ? undefined : CREATE_MUTATION_HEAD[screen];
  return useMutation({
    mutationKey:
      head === undefined ? undefined : aboutId ? [head, aboutId] : [head],
    mutationFn: ({
      values,
      rows,
      idempotencyKey,
      extra,
    }: {
      values: Record<string, string>;
      rows: FormRows;
      idempotencyKey: string;
      session: number;
      // Saved from the verb that keeps the form open for the next record.
      another: boolean;
      extra?: Record<string, unknown>;
    }) => create(values, rows, idempotencyKey, extra),
    onMutate: fromHere,
    onSuccess: (created, { session, another }, from) => {
      // Asked before onDone, which may close the form's own address.
      const opens = !stay && !another && from.stillHere();
      queryClient.invalidateQueries({ queryKey: [invalidate] });
      onCreated?.(created, { another });
      onDone(session, another);
      if (opens) {
        // Focus is not on the new record's page, so its name takes it once
        // that page mounts (design-system/arrivalfocus.ts).
        const page = { screen, id: created.id };
        awaitArrival(page);
        navigate(page);
      }
    },
  });
}
