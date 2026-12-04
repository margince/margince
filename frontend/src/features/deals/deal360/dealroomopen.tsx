// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { DoorOpen } from "lucide-react";
import { useState } from "react";
import { api } from "../../../api/client";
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

// A deal with no room yet: the one control that opens one, and nothing else —
// the room's own page draws everything a rep does once it exists.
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
  const [forDeal, setForDeal] = useState(dealId);
  if (forDeal !== dealId) {
    setForDeal(dealId);
    setCopyFrom(null);
    copied.clear();
  }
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
      roomTitle,
      sourceRoomId,
      welcomeMessage,
    }: {
      roomTitle: string;
      sourceRoomId: string | undefined;
      welcomeMessage: string | null;
    }) => {
      return unwrap(
        await api.POST("/deal-rooms", {
          body: {
            deal_id: dealId,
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
    // No navigation: the tab is already where a rep landed, and invalidating
    // the room read is what turns this same tab into the reading it just
    // opened, rather than sending the reader on to a page they did not ask
    // for.
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ["deal-rooms", dealId] });
      setCreating(false);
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
                copied.read(room.id);
              }}
            />
          )}
        </Field>
        {copyFrom && (
          <Button
            variant="link"
            onClick={() => {
              setCopyFrom(null);
              copied.clear();
              setTitle(defaultTitle);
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
              value={title}
              maxLength={TEXT_LIMITS.label}
              onChange={(e) => {
                setTitle(e.target.value);
                faults.edited("title");
              }}
            />
          )}
        </Field>
        {copyFrom && copied.welcome?.state === "failed" && (
          <Button variant="link" onClick={() => copied.read(copyFrom.id)}>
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
                value={copied.welcome?.text ?? ""}
                onChange={(e) => copied.edit(e.target.value)}
              />
            )}
          </Field>
        )}
      </ConfirmModal>
    </Panel>
  );
}
