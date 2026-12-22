// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The requester's composer: pick the route, say why, and write the note the
// colleague can forward.
//
// Three pieces of copy, three fields, because they are three different
// messages. The reason and the value are read by the COLLEAGUE; the note is
// the only one a contact outside the company ever sees. A drawer that collapsed
// them would put the internal case for the ask in front of the contact.

import { useId, useState } from "react";
import type { components } from "../../api/schema";
import {
  Button,
  Checkbox,
  Field,
  Modal,
  Textarea,
} from "../../design-system/atoms";
import { ChoiceList } from "../../design-system/choicelist";
import { DialogCancel } from "../../design-system/dialogcancel";
import { Heading } from "../../design-system/heading";
import { WriteRefused } from "../../design-system/querystates";
import { useFieldFaults } from "../../design-system/savepage";
import { useLocale, useT } from "../../i18n";
import { blankRequired } from "../../lib/problem";
import { RouteLine } from "./contactroutes";
import {
  type IntroRequest,
  type IntroRequestInput,
  useCreateIntroRequest,
  useReplaceIntroRequest,
} from "./introrequests";

type RouteCandidate = components["schemas"]["ContactGraphRouteCandidate"];
type FallbackPolicy = components["schemas"]["IntroFallbackPolicy"];

/**
 * IntroDrawer composes one ask.
 *
 * The route arrives as a prop rather than being chosen in here: the reader
 * picked it on the routes list, and offering the choice twice would let the two
 * disagree about which colleague is being asked.
 */
export function IntroDrawer({
  contactId,
  contactName,
  route,
  open,
  onClose,
  replacement,
}: Readonly<{
  contactId: string;
  contactName: string;
  route: RouteCandidate | undefined;
  open: boolean;
  onClose: () => void;
  replacement?: Pick<IntroRequest, "id" | "version">;
}>) {
  const t = useT();
  const titleId = useId();
  const [reason, setReason] = useState("");
  const [value, setValue] = useState("");
  const [note, setNote] = useState("");
  const [nameDrop, setNameDrop] = useState(false);
  const [fallback, setFallback] = useState<FallbackPolicy>("none");

  const create = useCreateIntroRequest(contactId);
  const replace = useReplaceIntroRequest(contactId);
  const [replacementReason, setReplacementReason] = useState("");
  const saving = replacement ? replace : create;

  const { locale } = useLocale();
  const [faults, faultsRoot] = useFieldFaults<HTMLDivElement>();
  const labels = {
    reason: t("contact.intro.reasonLabel"),
    replacement: t("contact.intro.replaceReason"),
  };

  // An ask with no reason is a favour with no case behind it, and the server
  // refuses it too. Saying so here means the reader learns it before they send.
  const submit = () => {
    const blank = blankRequired(locale, {
      reason: [labels.reason, reason],
      ...(replacement
        ? { replacement: [undefined, replacementReason] as const }
        : {}),
    });
    if (faults.show(blank) || !route) {
      return;
    }
    const body: IntroRequestInput = {
      introducer_user_id: route.via_user_id,
      route_type: route.route_type,
      ...(route.through_contact_id
        ? { through_contact_id: route.through_contact_id }
        : {}),
      internal_reason: reason.trim(),
      ...(value.trim() ? { value_for_target: value.trim() } : {}),
      ...(note.trim() ? { forwardable_note: note.trim() } : {}),
      // The rep typed it. Nothing here drafts, so claiming a model wrote it
      // would mark honest copy as machine-authored.
      note_generated_by: "human",
      note_ai_generated: false,
      name_drop_allowed: nameDrop,
      fallback_policy: fallback,
    };
    if (replacement) {
      replace.mutate(
        { ...replacement, reason: replacementReason.trim(), request: body },
        { onSuccess: onClose },
      );
    } else {
      create.mutate(body, { onSuccess: onClose });
    }
  };

  return (
    <Modal
      open={open}
      onClose={onClose}
      closeDisabled={saving.isPending}
      labelledBy={titleId}
      intent="drawer"
    >
      <Heading size="large" id={titleId} className="modal-title">
        {t("contact.intro.askTitle", { name: contactName })}
      </Heading>

      <div className="form-stack" ref={faultsRoot}>
        {replacement ? (
          <>
            <p>{t("contact.intro.replaceHint")}</p>
            <Field
              label={labels.replacement}
              hint={t("contact.intro.replaceReasonHint")}
              required
              error={faults.of("replacement")}
            >
              {(control) => (
                <Textarea
                  {...control}
                  value={replacementReason}
                  onChange={(e) => {
                    setReplacementReason(e.target.value);
                    faults.edited("replacement");
                  }}
                  maxLength={2000}
                />
              )}
            </Field>
          </>
        ) : null}
        {route ? (
          <p className="pn-route">
            <RouteLine route={route} />
          </p>
        ) : (
          <p className="pn-route">{t("contact.graph.noRoute")}</p>
        )}
        <Field
          label={labels.reason}
          hint={t("contact.intro.reasonHint")}
          required
          error={faults.of("reason")}
        >
          {(control) => (
            <Textarea
              {...control}
              value={reason}
              onChange={(e) => {
                setReason(e.target.value);
                faults.edited("reason");
              }}
            />
          )}
        </Field>
        <Field
          label={t("contact.intro.valueLabel")}
          hint={t("contact.intro.valueHint")}
        >
          {(control) => (
            <Textarea
              {...control}
              value={value}
              onChange={(e) => setValue(e.target.value)}
            />
          )}
        </Field>
        <Field
          label={t("contact.intro.noteLabel")}
          hint={t("contact.intro.noteHint")}
        >
          {(control) => (
            <Textarea
              {...control}
              value={note}
              onChange={(e) => setNote(e.target.value)}
            />
          )}
        </Field>
        <Checkbox
          checked={nameDrop}
          label={t("contact.intro.nameDropAsk")}
          onChange={(e) => setNameDrop(e.target.checked)}
        />
        <ChoiceList<FallbackPolicy>
          legend={t("contact.intro.fallbackLegend")}
          value={fallback}
          onChange={setFallback}
          choices={[
            {
              value: "none",
              label: t("contact.intro.fallbackNone"),
              description: t("contact.intro.fallbackNoneHelp"),
            },
            {
              value: "name_drop",
              label: t("contact.intro.fallbackNameDrop"),
              description: t("contact.intro.fallbackNameDropHelp"),
            },
            {
              value: "next_route",
              label: t("contact.intro.fallbackNextRoute"),
              description: t("contact.intro.fallbackNextRouteHelp"),
            },
          ]}
        />
        <WriteRefused titleKey="contact.intro.notSaved" error={saving.error} />
      </div>
      {/* Not "Send": nothing here reaches the contact. */}
      <div className="actions">
        <DialogCancel
          onClose={onClose}
          variant="ghost"
          disabled={saving.isPending}
        >
          {t("contact.intro.cancel")}
        </DialogCancel>
        <Button
          onClick={submit}
          disabled={route === undefined}
          pending={saving.isPending}
        >
          {t("contact.intro.askAction")}
        </Button>
      </div>
    </Modal>
  );
}
