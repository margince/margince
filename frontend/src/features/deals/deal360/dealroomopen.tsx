// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { DoorOpen } from "lucide-react";
import { useState } from "react";
import { api } from "../../../api/client";
import { keySpentBy, useIdempotencyKey } from "../../../api/idempotencykey";
import {
  Button,
  EmptyState,
  Field,
  Textarea,
  TextInput,
} from "../../../design-system/atoms";
import { ConfirmModal } from "../../../design-system/confirmmodal";
import { Panel, PanelBody } from "../../../design-system/panel";
import {
  RecordPicker,
  type RecordPickerCandidate,
} from "../../../design-system/recordpicker";
import { useFieldFaults } from "../../../design-system/savepage";
import { useLocale, useT } from "../../../i18n";
import { useCanWrite } from "../../../lib/capability";
import { blankRequired, problemMessageOf, unwrap } from "../../../lib/problem";
import { TEXT_LIMITS } from "../../../lib/textlimits_gen";
import { useCopiedWelcome, useRoomsToCopy } from "./dealroomcopy";

// A deal with no room yet: the one control that opens one, and nothing else.
// The room's own page draws everything a rep does once it exists.
export function OpenRoomCard({
  dealId,
  dealName,
}: Readonly<{ dealId: string; dealName: string }>) {
  const t = useT();
  const { locale } = useLocale();
  const [faults, faultsRoot] = useFieldFaults<HTMLDivElement>();
  const titleLabel = t("room.create.titleLabel");
  const mayCreate = useCanWrite("deal_room", "create");
  const queryClient = useQueryClient();
  const [creating, setCreating] = useState(false);
  const defaultTitle = t("room.create.defaultTitle", { deal: dealName });
  const [title, setTitle] = useState(defaultTitle);
  const [copyFrom, setCopyFrom] = useState<RecordPickerCandidate | null>(null);
  // The copied room's welcome, which the rep sees and may change before it
  // reaches this deal's buyers. A copy is not opened until it was read.
  const copied = useCopiedWelcome();
  // One key per attempt: a retry of the same request replays the room a lost
  // answer already opened. A change to what is sent, or an answer that spent
  // the key, starts a new attempt. The fields are locked while one is sent.
  const attempt = useIdempotencyKey();
  const freshAttempt = attempt.renew;
  const searchRooms = useRoomsToCopy(dealId);
  const welcomeReason = !copyFrom
    ? undefined
    : copied.welcome?.state === "failed"
      ? t("room.create.copyWelcomeFailed")
      : copied.welcome?.state !== "ready"
        ? t("room.create.copyWelcomeReading")
        : undefined;
  const create = useMutation({
    mutationFn: async ({
      deal,
      idempotencyKey,
      roomTitle,
      sourceRoomId,
      welcomeMessage,
    }: {
      deal: string;
      idempotencyKey: string;
      roomTitle: string;
      sourceRoomId: string | undefined;
      welcomeMessage: string | null;
    }) => {
      return unwrap(
        await api.POST("/deal-rooms", {
          params: { header: { "Idempotency-Key": idempotencyKey } },
          body: {
            deal_id: deal,
            source: "manual",
            ...(roomTitle ? { title: roomTitle } : {}),
            ...(sourceRoomId ? { source_room_id: sourceRoomId } : {}),
            ...(sourceRoomId && welcomeMessage !== null
              ? { welcome_message: welcomeMessage.trim() || null }
              : {}),
          },
        }),
        t,
      );
    },
    // No navigation: the tab is already where a rep landed. Invalidating the
    // room read turns this same tab into the room it just opened.
    onSuccess: async (_room, { deal }) => {
      await queryClient.invalidateQueries({ queryKey: ["deal-rooms", deal] });
      setCreating(false);
    },
    onError: (error) => {
      if (keySpentBy(error)) freshAttempt();
    },
  });
  if (!mayCreate) {
    return null;
  }
  return (
    <Panel title={t("room.card.title")}>
      <PanelBody>
        {/* The tab a reader opened on a deal with no room is a state, not a
            missing card: it says what a room is for and carries the one verb
            that opens one, the way every other empty surface on this product
            invites the thing it lacks. */}
        <EmptyState
          title={t("room.create.open")}
          action={
            <Button onClick={() => setCreating(true)}>
              <DoorOpen aria-hidden />
              {t("room.create.open")}
            </Button>
          }
        >
          {t("room.create.sub")}
        </EmptyState>
      </PanelBody>
      <ConfirmModal
        open={creating}
        onClose={() => {
          setCreating(false);
          faults.show(new Map());
          create.reset();
          freshAttempt();
        }}
        title={t("room.create.open")}
        intent="form"
        confirmLabel={t("room.create.confirm")}
        bodyRef={faultsRoot}
        pending={create.isPending}
        confirmReason={welcomeReason}
        error={create.isError ? problemMessageOf(create.error, t) : null}
        onConfirm={() => {
          // A copy may leave the title empty: it takes the source's.
          const blank = copyFrom
            ? new Map()
            : blankRequired(locale, { title: [titleLabel, title] });
          if (!faults.show(blank))
            create.mutate({
              deal: dealId,
              idempotencyKey: attempt.key,
              roomTitle: title.trim(),
              sourceRoomId: copyFrom?.id,
              welcomeMessage:
                copyFrom && copied.welcome?.roomId === copyFrom.id
                  ? copied.welcome.text
                  : null,
            });
        }}
      >
        <Field
          label={t("room.create.copyLabel")}
          hint={t("room.create.copyHint")}
        >
          {(control) => (
            <RecordPicker
              id={control.id}
              aria-describedby={control["aria-describedby"]}
              placeholder={t("room.create.copySearch")}
              searchTargets={searchRooms}
              selected={copyFrom}
              disabled={create.isPending}
              onPick={(room) => {
                setCopyFrom(room);
                setTitle("");
                faults.edited("title");
                freshAttempt();
                copied.read(room.id);
              }}
            />
          )}
        </Field>
        {copyFrom && (
          <Button
            variant="link"
            disabled={create.isPending}
            onClick={() => {
              setCopyFrom(null);
              copied.clear();
              setTitle(defaultTitle);
              freshAttempt();
            }}
          >
            {t("room.create.copyClear")}
          </Button>
        )}
        <Field
          label={titleLabel}
          hint={t(
            copyFrom ? "room.create.copyTitleHint" : "room.create.titleHint",
          )}
          required={!copyFrom}
          error={faults.of("title")}
        >
          {(control) => (
            <TextInput
              {...control}
              disabled={create.isPending}
              value={title}
              maxLength={TEXT_LIMITS.label}
              onChange={(e) => {
                setTitle(e.target.value);
                faults.edited("title");
                freshAttempt();
              }}
            />
          )}
        </Field>
        {copyFrom && copied.welcome?.state === "failed" && (
          <Button
            variant="link"
            disabled={create.isPending}
            onClick={() => copied.read(copyFrom.id)}
          >
            {t("room.create.copyWelcomeRetry")}
          </Button>
        )}
        {copyFrom && copied.welcome && copied.welcome.state === "ready" && (
          <Field
            label={t("roompage.text.welcomeLabel")}
            hint={t("room.create.copyWelcomeHint")}
          >
            {(control) => (
              <Textarea
                {...control}
                disabled={create.isPending}
                value={copied.welcome?.text ?? ""}
                onChange={(e) => {
                  copied.edit(e.target.value);
                  freshAttempt();
                }}
              />
            )}
          </Field>
        )}
      </ConfirmModal>
    </Panel>
  );
}
