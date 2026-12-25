// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Handing a lead or a contact to a colleague, from wherever the reader meets
// it. The mail, the notice, Home, the Worklist and the record's page all end in
// this one list.

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useEffect, useState } from "react";
import { Button } from "../design-system/atoms";
import { useToast } from "../design-system/toast";
import { useT } from "../i18n";
import {
  assignRecord,
  type HandedRecordType,
  readHandedRecord,
} from "../lib/assignrecord";
import { useCanWrite } from "../lib/capability";
import { ACTION_PARAM, ASSIGN_ACTION } from "../lib/leads.address";
import { useMemberName } from "../lib/membernames";
import { accessRefused, isGone } from "../lib/problem";
import { invalidateRecord } from "../lib/recordwritekeys";
import { useMe } from "../lib/session";
import { useAddressWriters, useUrlParams } from "../lib/urlstate";
import { OwnerPick } from "./ownerpick";

type Handed = Readonly<{ type: HandedRecordType; id: string }>;

const LIST_KEY = { lead: "leads", contact: "contacts" } as const;

/** The second choice beside opening a record: the list of colleagues. */
export function AssignButton({
  type,
  id,
  name,
}: Handed & Readonly<{ name: string }>) {
  const t = useT();
  const may = useCanWrite(type, "update");
  const [open, setOpen] = useState(false);
  if (!may) {
    return null;
  }
  return (
    <>
      <Button
        action="changeOwner"
        aria-label={t("record.assign.actionFor", { name })}
        onClick={() => setOpen(true)}
      >
        {t("record.assign.action")}
      </Button>
      {open && (
        <AssignList type={type} id={id} onClose={() => setOpen(false)} />
      )}
    </>
  );
}

/**
 * The list on a record's own page. The address holds it open, so the link in a
 * mail or a notice lands on it, and Back closes it.
 */
export function useAssignOnPage(
  type: HandedRecordType,
  record: Readonly<{ id: string; archived_at?: unknown }>,
): Readonly<{ ask: () => void; list: ReactNode }> {
  const may = useCanWrite(type, "update");
  const [params] = useUrlParams();
  const { replaceDial } = useAddressWriters();
  const asked = params.get(ACTION_PARAM) === ASSIGN_ACTION;
  return {
    ask: () => replaceDial(ACTION_PARAM, ASSIGN_ACTION),
    list: asked && may && !record.archived_at && (
      <AssignList
        type={type}
        id={record.id}
        onClose={() => replaceDial(ACTION_PARAM, undefined)}
      />
    ),
  };
}

// Mounted only while it is open, and read afresh each time. The write names the
// version read here, which refuses the slower of two colleagues.
function AssignList({
  type,
  id,
  onClose,
}: Handed & Readonly<{ onClose: () => void }>) {
  const t = useT();
  const queryClient = useQueryClient();
  const me = useMe().data?.user?.id;
  const [lost, setLost] = useState(false);
  const record = useQuery({
    queryKey: [type, id, "assign"],
    queryFn: ({ signal }) => readHandedRecord(type, id, signal),
    gcTime: 0,
    refetchOnWindowFocus: false,
  });
  if (record.isError && !lost) {
    return <Said words={t("record.assign.unread")} onSaid={onClose} />;
  }
  const owner = record.data?.owner_id ?? undefined;
  const held =
    owner !== undefined && owner !== me && record.data?.writable === false;
  if (lost || held) {
    return <TakenNotice ownerId={owner} onSaid={onClose} />;
  }
  if (!record.data || me === undefined) {
    return null;
  }
  return (
    <OwnerPick
      opener="caller"
      open
      onClose={onClose}
      heading={t("record.assign.action")}
      record={record.data}
      assign={async (ownerId) => {
        // The record as it was last read, which after a refusal is newer than
        // the one the list opened on.
        const seen = record.data;
        try {
          await assignRecord(type, seen, ownerId, me);
        } catch (error) {
          const now = await record.refetch();
          await invalidateRecord(queryClient, type, id);
          const holder = now.data?.owner_id ?? undefined;
          // A reader who may see only their own records loses sight of this one
          // the moment a colleague has it. Any other failed read proves nothing.
          setLost(
            now.isError
              ? isGone(now.error) || accessRefused(now.error)
              : holder !== undefined && holder !== owner,
          );
          throw error;
        }
      }}
      invalidate={LIST_KEY[type]}
      recordKey={type}
      onAssigned={() => void invalidateRecord(queryClient, type, id)}
    />
  );
}

// Somebody has the record already, so there is no list to show. The colleague is
// named where their name can be read.
function TakenNotice({
  ownerId,
  onSaid,
}: Readonly<{ ownerId: string | undefined; onSaid: () => void }>) {
  const t = useT();
  const name = useMemberName(ownerId);
  if (ownerId !== undefined && name.isPending) {
    return null;
  }
  return (
    <Said
      words={
        name.data
          ? t("record.assign.takenBy", { name: name.data })
          : t("record.assign.taken")
      }
      onSaid={onSaid}
    />
  );
}

// Says one thing in a toast and closes, so the button can be pressed again.
function Said({
  words,
  onSaid,
}: Readonly<{ words: string; onSaid: () => void }>) {
  const toast = useToast();
  useEffect(() => {
    toast.show(words);
    onSaid();
  }, [words, toast, onSaid]);
  return null;
}
