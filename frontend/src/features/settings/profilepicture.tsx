// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useRef, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Avatar } from "../../design-system/atoms";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { ImageSlot } from "../../design-system/imageslot";
import type { Toast } from "../../design-system/toast";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { postMultipart } from "../../lib/multipart";
import {
  problemCodeOf,
  problemMessageOf,
  problemStatus,
  unwrap,
} from "../../lib/problem";
import { PICTURE_MAX_BYTES, PICTURE_TYPES } from "./picturelimits";
import { SHRINKABLE_MAX_BYTES, shrinkPicture } from "./pictureshrink";

type User = components["schemas"]["User"];

// The server is the authority on both; this only spares a reader the upload. A file over
// the server's ceiling may still shrink under it. So the pick is bounded only by what the
// browser will decode, and the ceiling is judged on the file that is sent.
export function pictureProblem(file: File): MessageKey | null {
  if (!PICTURE_TYPES.includes(file.type)) {
    return "account.pictureWrongType";
  }
  if (file.size > SHRINKABLE_MAX_BYTES) {
    return "account.pictureTooLarge";
  }
  return null;
}

class PictureTooLarge extends Error {}

const REFUSAL_BY_STATUS = new Map<number, MessageKey>([
  [413, "account.pictureTooLarge"],
  [415, "account.pictureWrongType"],
  [501, "account.pictureNoStorage"],
]);

// Written on pick, as a `Switch` writes when turned: a chosen file is not a
// draft the save bar could hold and discard.
function usePictureWrite(toast: Toast) {
  const t = useT();
  const client = useQueryClient();
  const write = useMutation({
    mutationFn: async (file: File | null): Promise<void> => {
      if (file === null) {
        unwrap(await api.DELETE("/me/avatar"));
        return;
      }
      const sending = await shrinkPicture(file);
      if (sending.size > PICTURE_MAX_BYTES) {
        throw new PictureTooLarge();
      }
      await postMultipart("/v1/me/avatar", { file: sending });
    },
    onSuccess: async (_done, file) => {
      toast.show(
        t(file === null ? "account.pictureRemoved" : "account.pictureSaved"),
      );
      await Promise.all([
        client.invalidateQueries({ queryKey: ["me"] }),
        client.invalidateQueries({ queryKey: ["users"] }),
      ]);
    },
  });
  const verb = write.variables === null ? "remove" : "upload";
  return { write, verb } as const;
}

/**
 * The seat's picture, changed in place at the head of the Profile card.
 * `children` are the identity lines it stands beside.
 */
export function ProfilePicture({
  user,
  name,
  toast,
  children,
}: Readonly<{
  user: User;
  /** The name the initials are drawn from. */
  name: string;
  toast: Toast;
  children: ReactNode;
}>) {
  const t = useT();
  const { write, verb } = usePictureWrite(toast);
  const [refused, setRefused] = useState<MessageKey | null>(null);
  const [asking, setAsking] = useState(false);
  const slot = useRef<HTMLDivElement>(null);
  const pick = (file: File) => {
    const problem = pictureProblem(file);
    setRefused(problem);
    if (problem === null) {
      write.mutate(file);
    } else {
      write.reset();
    }
  };
  const ask = () => {
    setRefused(null);
    write.reset();
    setAsking(true);
  };
  const close = () => {
    setAsking(false);
    write.reset();
  };
  const refusal = refusalText(refused, write.error, verb, t);
  const removing = write.isPending && verb === "remove";
  return (
    <div ref={slot}>
      <ImageSlot
        layout="compact"
        shape="round"
        filled={Boolean(user.avatar_url)}
        preview={
          <Avatar
            identity={user.id}
            name={name}
            photo={user.avatar_url}
            size="xl"
          />
        }
        editable
        name={t("account.pictureLabel")}
        refusal={verb === "upload" ? refusal : null}
        emptyLabel={t("account.pictureEmpty")}
        accept={PICTURE_TYPES.join(",")}
        verbs={{
          edit: t("account.pictureEdit"),
          editLabel: t("account.pictureEdit"),
          upload: t("account.pictureAdd"),
          remove: t("account.pictureRemove"),
        }}
        uploading={write.isPending && verb === "upload"}
        removing={removing}
        onPick={pick}
        onRemove={ask}
      >
        {children}
      </ImageSlot>
      <ConfirmModal
        open={asking}
        onClose={close}
        title={t("account.pictureRemoveTitle")}
        confirmLabel={t("account.pictureRemove")}
        confirmVariant="danger"
        pending={removing}
        error={verb === "remove" ? refusal : null}
        // The button that opened this is another one once the picture is gone.
        returnFocusTo={() =>
          slot.current?.querySelector<HTMLElement>(".image-slot-verb button") ??
          null
        }
        onConfirm={() => write.mutate(null, { onSuccess: close })}
      >
        <p>{t("account.pictureRemoveBody")}</p>
      </ConfirmModal>
    </div>
  );
}

function refusalText(
  refused: MessageKey | null,
  error: Error | null,
  verb: "upload" | "remove",
  t: ReturnType<typeof useT>,
): string | null {
  if (refused !== null) {
    return t(refused);
  }
  if (error === null) {
    return null;
  }
  if (error instanceof PictureTooLarge) {
    return t("account.pictureTooLarge");
  }
  const known =
    problemCodeOf(error) === "too_many_pixels"
      ? "account.pictureTooManyPixels"
      : REFUSAL_BY_STATUS.get(problemStatus(error));
  if (known !== undefined) {
    return t(known);
  }
  const fallback = t(
    verb === "remove"
      ? "account.pictureRemoveFailed"
      : "account.pictureUploadFailed",
  );
  return problemMessageOf(error, t, fallback);
}
