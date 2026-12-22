// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type FormEvent, useId, useState } from "react";
import {
  Badge,
  Button,
  EmptyState,
  OverflowMenu,
} from "../../design-system/atoms";
import { DataTable, type DataTableColumn } from "../../design-system/datatable";
import { DialogCancel } from "../../design-system/dialogcancel";
import { ErrorLine } from "../../design-system/errorline";
import { FilterPills } from "../../design-system/filterpills";
import { Panel, PanelBody, PanelIntro } from "../../design-system/panel";
import { QueryStates, WriteRefused } from "../../design-system/querystates";
import { RecordFormDialog } from "../../design-system/recordformdialog";
import { useFieldFaults } from "../../design-system/savepage";
import { jurisdictionName } from "../../format/jurisdiction";
import { type Locale, type Translator, useLocale, useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import {
  type CreateLegalEntity,
  type LegalEntity,
  useArchivedLegalEntities,
  useCreateLegalEntity,
  useLegalEntities,
  useRestoreLegalEntity,
} from "../../lib/legalentities.queries";
import { problemMessageOf } from "../../lib/problem";
import { TEXT_LIMITS } from "../../lib/textlimits_gen";
import { useInstallationJurisdiction } from "./jurisdictionentities";
import {
  ArchiveEntityDialog,
  CountryField,
  EditEntityDialog,
  JurisdictionField,
  TextField,
} from "./legalentityeditor";
import {
  entityLabels,
  entityRefusal,
  missingEntityFields,
} from "./legalentityfields";

type EntityView = "live" | "archived";

// The companies this installation trades as. With one entity the card lists
// the default alone, named after the company profile. An installation that
// never adds a second one sees what it always had. The Archived view shows
// only once an entity is archived.
export function LegalEntitiesCard() {
  const t = useT();
  const { locale } = useLocale();
  const live = useLegalEntities();
  const archivedQuery = useArchivedLegalEntities();
  const archived = archivedQuery.data ?? [];
  const [chosenView, setView] = useState<EntityView>("live");
  // An empty archive hides the Archived view, whichever tab restored the last
  // entity, so the next archive must not reopen it unasked.
  if (
    archivedQuery.isSuccess &&
    archived.length === 0 &&
    chosenView !== "live"
  ) {
    setView("live");
  }
  const view = archived.length > 0 ? chosenView : "live";
  const query = view === "archived" ? archivedQuery : live;
  const restore = useRestoreLegalEntity();
  const installation = useInstallationJurisdiction();
  const canCreate = useCanWrite("legal_entity", "create");
  const verbs = {
    canEdit: useCanWrite("legal_entity", "update"),
    canArchive: useCanWrite("legal_entity", "delete"),
    archivedView: view === "archived",
  };
  const [open, setOpen] = useState(false);
  const [editing, setEditing] = useState<LegalEntity | null>(null);
  const [archiving, setArchiving] = useState<LegalEntity | null>(null);
  const entities = query.data ?? [];
  return (
    <Panel
      title={t("legalEntities.title")}
      titleAction={
        canCreate && (
          <Button onClick={() => setOpen(true)}>
            {t("legalEntities.addOpen")}
          </Button>
        )
      }
    >
      <PanelBody>
        <PanelIntro>{t("legalEntities.sub")}</PanelIntro>
        {archived.length > 0 && (
          <FilterPills
            value={view}
            pills={[
              {
                value: "live",
                label: t("legalEntities.viewLive"),
                count: live.data?.length,
              },
              {
                value: "archived",
                label: t("legalEntities.viewArchived"),
                count: archived.length,
              },
            ]}
            label={t("legalEntities.viewLabel")}
            onChange={(next) => {
              restore.reset();
              setView(next);
            }}
          />
        )}
        {restore.isError && (
          <ErrorLine>{problemMessageOf(restore.error, t)}</ErrorLine>
        )}
      </PanelBody>
      {query.isSuccess && entities.length > 0 ? (
        <DataTable
          bleed
          fold
          label={t("legalEntities.title")}
          columns={entityColumns(
            {
              t,
              locale,
              installationLaw: installation.data?.selected ?? null,
              offered: installation.data?.available.map((unit) => unit.code),
            },
            {
              ...verbs,
              onEdit: setEditing,
              onArchive: setArchiving,
              onRestore: (entity) =>
                restore.mutate({ id: entity.id, version: entity.version }),
            },
          )}
          rows={entities}
          rowKey={(entity) => entity.id}
          rowTestId={(entity) => `legal-entity-${entity.id}`}
        />
      ) : (
        <PanelBody>
          <QueryStates query={query} pendingLabel={t("legalEntities.loading")}>
            <EmptyState>{t("common.empty")}</EmptyState>
          </QueryStates>
        </PanelBody>
      )}
      {open && <NewEntityDialog onClose={() => setOpen(false)} />}
      {editing && (
        <EditEntityDialog entity={editing} onClose={() => setEditing(null)} />
      )}
      <ArchiveEntityDialog
        entity={archiving}
        onClose={() => setArchiving(null)}
      />
    </Panel>
  );
}

type RowVerbs = Readonly<{
  canEdit: boolean;
  canArchive: boolean;
  // An archived entity is only restored; restoring asks the archive's grant.
  archivedView: boolean;
  onEdit: (entity: LegalEntity) => void;
  onArchive: (entity: LegalEntity) => void;
  onRestore: (entity: LegalEntity) => void;
}>;

type LawContext = Readonly<{
  t: Translator;
  locale: Locale;
  // The installation's jurisdiction, which the default entity follows.
  installationLaw: string | null;
  // The packs this build offers; undefined until they load.
  offered: readonly string[] | undefined;
}>;

// A further entity with no jurisdiction sends under the installation's, which
// may be the wrong law for it. The list shows an admin the gap.
function jurisdictionCell(
  entity: LegalEntity,
  { t, locale, installationLaw, offered }: LawContext,
) {
  if (!offered) return null;
  const law = entity.is_default ? installationLaw : entity.jurisdiction;
  // A copied address country that no pack covers is flagged, not named.
  if (law && offered.includes(law)) return jurisdictionName(law, locale);
  if (entity.is_default) return t("jurisdiction.entities.none");
  return <Badge tone="warning">{t("legalEntities.jurisdictionMissing")}</Badge>;
}

// The default entity keeps no legal name of its own: the server fills in the
// company profile's confirmed one. Until there is one, the cell says where it
// is set.
function legalNameCell(entity: LegalEntity, t: Translator) {
  if (entity.legal_name || !entity.is_default) return entity.legal_name ?? "";
  return (
    <span className="t-caption">{t("legalEntities.fromCompanyProfile")}</span>
  );
}

// The default entity's country is the installation's, the one its offers
// print, so the cell names that rather than a stored value.
function countryCell(
  entity: LegalEntity,
  { t, locale, installationLaw, offered }: LawContext,
) {
  if (entity.is_default && !offered) return null;
  const country = entity.is_default ? installationLaw : entity.country;
  if (country) return jurisdictionName(country, locale);
  if (!entity.is_default) return "";
  return <span className="t-caption">{t("jurisdiction.entities.none")}</span>;
}

function entityColumns(
  law: LawContext,
  verbs: RowVerbs,
): DataTableColumn<LegalEntity>[] {
  const { t } = law;
  const columns: DataTableColumn<LegalEntity>[] = [
    {
      key: "name",
      header: t("legalEntities.colName"),
      grow: true,
      render: (entity) => (
        <span className="t-name">
          {nameOf(entity, t)}{" "}
          {entity.is_default && (
            <Badge>{t("legalEntities.defaultBadge")}</Badge>
          )}
        </span>
      ),
    },
    {
      key: "legal",
      header: t("legalEntities.colLegalName"),
      render: (entity) => legalNameCell(entity, t),
    },
    {
      key: "country",
      header: t("legalEntities.colCountry"),
      fold: "end",
      render: (entity) => countryCell(entity, law),
    },
    {
      key: "jurisdiction",
      header: t("legalEntities.colJurisdiction"),
      fold: "end",
      render: (entity) => jurisdictionCell(entity, law),
    },
  ];
  if (
    verbs.archivedView ? !verbs.canArchive : !verbs.canEdit && !verbs.canArchive
  )
    return columns;
  return [
    ...columns,
    {
      key: "verbs",
      header: t("table.actions"),
      headerHidden: true,
      fold: "end",
      render: (entity) => (
        <span className="cell-actions">
          <OverflowMenu
            label={t("table.rowActions", { name: nameOf(entity, t) })}
            glyphs="action"
          >
            {verbs.archivedView && (
              <Button action="restore" onClick={() => verbs.onRestore(entity)}>
                {t("legalEntities.restore")}
              </Button>
            )}
            {verbs.canEdit && !verbs.archivedView && (
              <Button action="edit" onClick={() => verbs.onEdit(entity)}>
                {t("legalEntities.edit")}
              </Button>
            )}
            {/* The default is the entity every unassigned colleague works
                for, so it is never offered for archiving. */}
            {verbs.canArchive && !entity.is_default && !verbs.archivedView && (
              <Button action="archive" onClick={() => verbs.onArchive(entity)}>
                {t("legalEntities.archive")}
              </Button>
            )}
          </OverflowMenu>
        </span>
      ),
    },
  ];
}

function nameOf(entity: LegalEntity, t: Translator): string {
  return entity.display_name || t("legalEntities.defaultUnnamed");
}

const NEW_ENTITY_FIELDS = [
  "display_name",
  "legal_name",
  "country",
  "jurisdiction",
] as const;

const EMPTY_FORM: CreateLegalEntity = {
  display_name: "",
  legal_name: "",
  country: "",
  jurisdiction: "",
};

// The four fields every further entity needs. The rest of its description
// is added in the editor once it exists.
function NewEntityDialog({ onClose }: Readonly<{ onClose: () => void }>) {
  const t = useT();
  const { locale } = useLocale();
  const formId = useId();
  const create = useCreateLegalEntity();
  const [form, setForm] = useState<CreateLegalEntity>(EMPTY_FORM);
  const labels = entityLabels(t, NEW_ENTITY_FIELDS);
  const [faults, faultsRoot] = useFieldFaults();
  const refused = entityRefusal(create.error, t, labels);
  const field = (key: (typeof NEW_ENTITY_FIELDS)[number]) => ({
    value: form[key] ?? "",
    error: faults.of(key),
    onChange: (value: string) => {
      setForm((current) => ({ ...current, [key]: value }));
      faults.edited(key);
    },
  });
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (create.isPending) return;
    if (faults.show(missingEntityFields(form, labels, locale))) {
      create.reset();
      return;
    }
    create.mutate(form, {
      onSuccess: onClose,
      onError: (error) => faults.show(entityRefusal(error, t, labels).byField),
    });
  };
  return (
    <RecordFormDialog
      open
      title={t("legalEntities.addTitle")}
      onClose={onClose}
      fieldCount={NEW_ENTITY_FIELDS.length}
      unsaved={NEW_ENTITY_FIELDS.some((key) => (form[key] ?? "").trim() !== "")}
      form={
        <form
          id={formId}
          ref={faultsRoot}
          onSubmit={submit}
          className="form-stack"
          noValidate
        >
          <TextField
            label={t("legalEntities.displayName")}
            required
            maxLength={TEXT_LIMITS.label}
            {...field("display_name")}
          />
          <TextField
            label={t("legalEntities.legalName")}
            required
            maxLength={TEXT_LIMITS.line}
            {...field("legal_name")}
          />
          <CountryField {...field("country")} />
          <JurisdictionField {...field("jurisdiction")} />
          <WriteRefused
            titleKey="legalEntities.notSaved"
            message={refused.rest}
          />
        </form>
      }
      actions={
        <>
          <DialogCancel disabled={create.isPending} onClose={onClose}>
            {t("deals.cancel")}
          </DialogCancel>
          <Button
            type="submit"
            form={formId}
            variant="primary"
            pending={create.isPending}
          >
            {t("legalEntities.addConfirm")}
          </Button>
        </>
      }
    />
  );
}
