import { useMutation } from "@tanstack/react-query";
import { useId, useState } from "react";
import { api } from "../../api/client";
import {
  PasswordLinkModal,
  usePasswordLink,
} from "../../components/users-password-link";
import { Button, OverflowMenu } from "../../design-system/atoms";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { MenuGroup } from "../../design-system/overflowmenu";
import { undoAction, useToast } from "../../design-system/toast";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useMemberRefresh } from "../../lib/memberrefresh";
import { problemMessageOf, unwrap } from "../../lib/problem";
import { EditMember } from "./users-edit";
import { HandoverModal, HandoverSummary } from "./users-handover";
import {
  memberAnchorId,
  memberMutationKey,
  offers,
  refusalsOf,
  type User,
  useMemberBusy,
} from "./users-members";
import { RetireMember } from "./users-retire";

// Order matters: a service member is also an agent row.
function deactivateBodyKey(member: User) {
  if (member.service_extension) {
    return "users.deactivateServiceMemberBody";
  }
  return member.is_agent
    ? "users.deactivateAgentConfirmBody"
    : "users.deactivateConfirmBody";
}

// The Merge item the server refuses, kept in the menu with the sentence that
// says why.
function MergeRefused({ member }: Readonly<{ member: User }>) {
  const t = useT();
  const why = useId();
  const reasons = refusalsOf(member, "merge");
  if (offers(member, "merge") || reasons.length === 0) {
    return null;
  }
  return (
    <>
      <Button action="merge" disabled aria-describedby={why}>
        {t("users.merge")}
      </Button>
      <p id={why}>
        {reasons.map((reason) => t(mergeRefusedKey(reason))).join(" ")}
      </p>
    </>
  );
}

function mergeRefusedKey(reason: string): MessageKey {
  switch (reason) {
    case "sole_admin":
      return "users.mergeRefused.sole_admin";
    case "self":
      return "users.mergeRefused.self";
    case "agent_seat":
      return "users.mergeRefused.agent_seat";
    default:
      return "users.mergeRefused.other";
  }
}

// Mails an invited member a new link, which replaces any older one.
// Draws nothing unless the server offers it.
function ResendInvite({
  member,
  pending,
}: Readonly<{ member: User; pending: boolean }>) {
  const t = useT();
  const toast = useToast();
  const refresh = useMemberRefresh();
  const resend = useMutation({
    mutationKey: memberMutationKey(member.id, "resend_invite"),
    mutationFn: async (id: string) => {
      unwrap(
        await api.POST("/users/{id}/resend-invite", {
          params: { path: { id } },
        }),
      );
    },
    onSuccess: async () => {
      await refresh();
      toast.show(t("users.inviteResent", { name: member.email }));
    },
    onError: (error) =>
      toast.show(problemMessageOf(error, t), { tone: "danger", sticky: true }),
  });
  if (!offers(member, "resend_invite")) {
    return null;
  }
  return (
    <Button
      action="send"
      disabled={pending}
      onClick={() => resend.mutate(member.id)}
    >
      {t("users.resendInvite")}
    </Button>
  );
}

// A member's verbs behind one menu. Nothing to offer draws nothing: a trigger
// over an empty panel is a promise the row cannot keep.
export function MemberVerbs({
  member,
  members = [],
}: Readonly<{ member: User; members?: readonly User[] }>) {
  const t = useT();
  const toast = useToast();
  const refresh = useMemberRefresh();
  const pending = useMemberBusy(member.id);
  const [editOpen, setEditOpen] = useState(false);
  const [retirement, setRetirement] = useState<"merge" | "remove" | null>(null);
  const [confirmOff, setConfirmOff] = useState(false);
  const [confirmFactor, setConfirmFactor] = useState(false);
  const [linkOpen, setLinkOpen] = useState(false);
  const [handoverOpen, setHandoverOpen] = useState(false);
  const passwordLink = usePasswordLink();
  const openLink = () => {
    setLinkOpen(true);
    void passwordLink.mint(member.id);
  };

  const reactivate = useMutation({
    mutationKey: memberMutationKey(member.id, "reactivate"),
    mutationFn: async (id: string) => {
      unwrap(
        await api.POST("/users/{id}/reactivate", {
          params: { path: { id } },
        }),
      );
    },
    onSuccess: async () => {
      await refresh();
      toast.show(t("users.reactivated", { name: member.display_name }));
    },
    // Pressed from the menu or from an Undo toast, so the toast is the one
    // place a refusal can land.
    onError: (error) =>
      toast.show(problemMessageOf(error, t), { tone: "danger", sticky: true }),
  });

  const deactivate = useMutation({
    mutationKey: memberMutationKey(member.id, "deactivate"),
    mutationFn: async (id: string) => {
      unwrap(
        await api.POST("/users/{id}/deactivate", {
          params: { path: { id } },
        }),
      );
    },
    onSuccess: async () => {
      // The roster first: closing the dialog hands focus back to the row, which
      // must already read the new status.
      await refresh();
      setConfirmOff(false);
      toast.show(t("users.deactivated", { name: member.display_name }), {
        action: undoAction(t("common.undo"), () =>
          reactivate.mutate(member.id),
        ),
      });
    },
  });

  const removeFactor = useMutation({
    mutationKey: memberMutationKey(member.id, "remove_mfa"),
    mutationFn: async (id: string) => {
      unwrap(await api.DELETE("/users/{id}/mfa", { params: { path: { id } } }));
    },
    onSuccess: async () => {
      await refresh();
      setConfirmFactor(false);
      toast.show(t("users.mfaRemoved", { name: member.display_name }));
    },
  });

  const canEdit = offers(member, "edit");
  const canMerge = offers(member, "merge");
  const canRemove = offers(member, "remove");
  const canMintLink = offers(member, "issue_password_link");
  const canResendInvite = offers(member, "resend_invite");
  const canRemoveFactor = offers(member, "remove_mfa");
  const canDeactivate = offers(member, "deactivate");
  const canReactivate = offers(member, "reactivate");
  // Offered on a deactivated member too: a member who left keeps owning their
  // records until somebody takes them over.
  const canHandOver = offers(member, "hand_over");
  const focusMember = () => document.getElementById(memberAnchorId(member.id));
  if (
    ![
      canEdit,
      canMerge,
      refusalsOf(member, "merge").length,
      canRemove,
      editOpen,
      retirement,
      canMintLink,
      canResendInvite,
      canRemoveFactor,
      canDeactivate,
      canReactivate,
      canHandOver,
      linkOpen,
      confirmOff,
      confirmFactor,
    ].some(Boolean)
  ) {
    return null;
  }
  return (
    <>
      <OverflowMenu
        label={t("table.rowActions", { name: member.display_name })}
        glyphs="action"
      >
        <MenuGroup>
          {canEdit && (
            <Button
              action="edit"
              disabled={pending}
              onClick={() => setEditOpen(true)}
            >
              {t("users.edit")}
            </Button>
          )}
        </MenuGroup>
        <MenuGroup>
          <ResendInvite member={member} pending={pending} />
          {canMintLink && (
            <Button
              action="setPasswordLink"
              disabled={pending}
              onClick={openLink}
            >
              {t("users.link.action")}
            </Button>
          )}
          {canRemoveFactor && (
            <Button
              action="removeMfa"
              disabled={pending}
              onClick={() => setConfirmFactor(true)}
            >
              {t("users.removeMfa")}
            </Button>
          )}
        </MenuGroup>
        <MenuGroup>
          {canHandOver && (
            <Button
              action="handOver"
              disabled={pending}
              onClick={() => setHandoverOpen(true)}
            >
              {t("users.handover.action")}
            </Button>
          )}
          {canMerge && (
            <Button
              action="merge"
              disabled={pending}
              onClick={() => setRetirement("merge")}
            >
              {t("users.merge")}
            </Button>
          )}
          <MergeRefused member={member} />
        </MenuGroup>
        <MenuGroup>
          {canReactivate && (
            <Button
              action="reactivate"
              disabled={pending}
              onClick={() => reactivate.mutate(member.id)}
            >
              {t("users.reactivate")}
            </Button>
          )}
          {canDeactivate && (
            <Button
              action="deactivate"
              disabled={pending}
              onClick={() => setConfirmOff(true)}
            >
              {t("users.deactivate")}
            </Button>
          )}
          {canRemove && (
            <Button
              action="removeMember"
              disabled={pending}
              onClick={() => setRetirement("remove")}
            >
              {t("users.remove")}
            </Button>
          )}
        </MenuGroup>
      </OverflowMenu>
      <AccountDialogs
        member={member}
        members={members}
        editOpen={editOpen}
        retirement={retirement}
        closeEdit={() => setEditOpen(false)}
        closeRetirement={() => setRetirement(null)}
      />
      <ConfirmModal
        open={confirmOff}
        onClose={() => setConfirmOff(false)}
        title={t("users.deactivateConfirmTitle", { name: member.display_name })}
        confirmLabel={t("users.deactivate")}
        confirmVariant="danger"
        pending={deactivate.isPending}
        error={deactivate.error ? problemMessageOf(deactivate.error, t) : null}
        onConfirm={() => deactivate.mutate(member.id)}
        // The Deactivate item is gone once it worked; the member's own cell stays.
        returnFocusTo={focusMember}
        actionsLead={
          canHandOver ? (
            <Button
              onClick={() => {
                setConfirmOff(false);
                setHandoverOpen(true);
              }}
            >
              {t("users.handover.action")}
            </Button>
          ) : undefined
        }
      >
        {/* Scheduled extension jobs act as themselves, so the agent body says
            what does not stop. */}
        <p>{t(deactivateBodyKey(member))}</p>
        <HandoverSummary member={member} enabled={confirmOff && canHandOver} />
      </ConfirmModal>
      {handoverOpen && (
        <HandoverModal
          member={member}
          open={handoverOpen}
          onClose={() => setHandoverOpen(false)}
          returnFocusTo={focusMember}
        />
      )}
      <ConfirmModal
        open={confirmFactor}
        onClose={() => setConfirmFactor(false)}
        title={t("users.removeMfaConfirmTitle", { name: member.display_name })}
        confirmLabel={t("users.removeMfa")}
        confirmVariant="danger"
        pending={removeFactor.isPending}
        error={
          removeFactor.error ? problemMessageOf(removeFactor.error, t) : null
        }
        onConfirm={() => removeFactor.mutate(member.id)}
        returnFocusTo={() => document.getElementById(memberAnchorId(member.id))}
      >
        <p>{t("users.removeMfaConfirmBody")}</p>
      </ConfirmModal>
      {linkOpen && (
        <PasswordLinkModal
          memberName={member.display_name}
          link={passwordLink.state.link}
          pending={passwordLink.state.pending}
          error={passwordLink.state.error}
          onRetry={openLink}
          onClose={() => {
            // Drop the credential with the dialog, never merely hide it.
            passwordLink.clear();
            setLinkOpen(false);
          }}
        />
      )}
    </>
  );
}

function AccountDialogs({
  member,
  members,
  editOpen,
  retirement,
  closeEdit,
  closeRetirement,
}: Readonly<{
  member: User;
  members: readonly User[];
  editOpen: boolean;
  retirement: "merge" | "remove" | null;
  closeEdit: () => void;
  closeRetirement: () => void;
}>) {
  return (
    <>
      {editOpen && <EditMember member={member} onClose={closeEdit} />}
      {retirement && (
        <RetireMember
          member={member}
          members={members}
          merge={retirement === "merge"}
          onClose={closeRetirement}
        />
      )}
    </>
  );
}
