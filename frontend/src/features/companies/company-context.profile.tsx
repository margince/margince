import { useEffect, useId, useRef, useState } from "react";
import {
  CompanyFieldInput,
  type CompanyInput,
  missingCompanyFields,
} from "../../components/companyprofilefields";
import { Button, Modal, SectionHeader } from "../../design-system/atoms";
import { DialogCancel } from "../../design-system/dialogcancel";
import {
  DrawerBody,
  DrawerFoot,
  DrawerHead,
} from "../../design-system/drawerbands";
import { Heading } from "../../design-system/heading";
import { WriteRefused } from "../../design-system/querystates";
import { useFieldFaults } from "../../design-system/savepage";
import { useLocale, useT } from "../../i18n";
import { companyRefusal } from "../../lib/installationcompany";
import { PROFILE_GROUPS } from "./companycontextfacts";

/**
 * The one form every row's Edit verb opens. One drawer, because one PUT writes
 * the profile: a dialog per group would commit the others' unsaved drafts.
 */
export function CompanyProfileDialog({
  form,
  focus,
  pending,
  error,
  refusedAt,
  dirty,
  onChange,
  onClose,
  onSubmit,
}: Readonly<{
  form: CompanyInput;
  /** Which row's Edit was pressed, and so where focus lands. */
  focus: keyof CompanyInput;
  pending: boolean;
  /** The refused save, and when it was sent, so each refusal is shown once. */
  error: unknown;
  refusedAt: number | undefined;
  dirty: boolean;
  onChange: (next: CompanyInput) => void;
  /** Discards the draft. Cancel calls it at once; the X, Escape and the backdrop ask first. */
  onClose: () => void;
  onSubmit: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const titleId = useId();
  const formId = useId();
  const [faults, faultsRoot] = useFieldFaults();
  const refused = companyRefusal(error, t);
  const [refusalShown, setRefusalShown] = useState<number>();
  if (refusedAt !== refusalShown) {
    setRefusalShown(refusedAt);
    faults.show(refusedAt === undefined ? new Map() : refused.byField);
  }
  // Not `autoFocus`: the a11y lint refuses it. A callback, because the field
  // it lands on is an input for some rows and a textarea for others.
  const asked = useRef<HTMLElement | null>(null);
  const capture = (node: HTMLElement | null) => {
    asked.current = node;
  };
  useEffect(() => {
    asked.current?.focus();
  }, []);
  return (
    <Modal
      open
      onClose={onClose}
      labelledBy={titleId}
      intent="drawer"
      unsaved={dirty}
    >
      <DrawerHead>
        <Heading size="large" id={titleId} className="t-h2">
          {t("settings.companyContextTitle")}
        </Heading>
      </DrawerHead>
      <DrawerBody>
        <form
          id={formId}
          ref={faultsRoot}
          className="form-stack"
          noValidate
          onSubmit={(event) => {
            event.preventDefault();
            if (pending) return;
            if (!faults.show(missingCompanyFields(form, t, locale))) {
              onSubmit();
            }
          }}
        >
          {/* The site the read starts from, above the statements a read would
              propose changes to: it is the precondition for everything below. */}
          <CompanyFieldInput
            field="website"
            form={form}
            faults={faults}
            asked={focus === "website" ? capture : undefined}
            onChange={onChange}
          />
          {PROFILE_GROUPS.map((group) => (
            <div className="form-stack" key={group.title}>
              <SectionHeader title={t(group.title)} level={3} />
              {group.fields.map((field) => (
                <CompanyFieldInput
                  key={field}
                  field={field}
                  form={form}
                  faults={faults}
                  asked={focus === field ? capture : undefined}
                  onChange={onChange}
                />
              ))}
            </div>
          ))}
          <WriteRefused
            titleKey="settings.companySaveFailed"
            message={refused.rest}
          />
        </form>
      </DrawerBody>
      <DrawerFoot className="actions">
        <DialogCancel variant="ghost" type="button" onClose={onClose}>
          {t("create.cancel")}
        </DialogCancel>
        <Button
          type="submit"
          form={formId}
          variant="primary"
          pending={pending}
          busyLabel={t("common.saving")}
        >
          {t("settings.companySave")}
        </Button>
      </DrawerFoot>
    </Modal>
  );
}
