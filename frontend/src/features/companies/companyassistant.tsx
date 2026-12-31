import type { OpenReceipt } from "../../components/citations";
import { AiTag } from "../../design-system/aitag";
import { Disclosure } from "../../design-system/disclosure";
import { Panel } from "../../design-system/panel";
import type { PickableProject } from "../../design-system/projectpicker";
import { useT } from "../../i18n";
import { usePhoneViewport } from "../../lib/viewport";
import { AskSection } from "./company360";
import "./companyassistant.css";

/**
 * What you can ask about this account, at the top of the record's side column.
 * It takes the details panels' head and inset; on a phone it is shut until
 * opened, so it does not push the tab's content down.
 */
export function AssistantPanel({
  companyId,
  onOpenRecord,
  onOpenReceipt,
  onOpenEmail,
  projects,
}: Readonly<{
  companyId: string;
  onOpenRecord?: (entityType: string, entityId: string) => void;
  onOpenReceipt?: OpenReceipt;
  // Opens a cited message in the page's email drawer; see `Citations`.
  onOpenEmail?: (activityId: string) => void;
  // The account's projects, for the question to be asked about one of them.
  projects?: readonly PickableProject[];
}>) {
  const t = useT();
  const phone = usePhoneViewport();
  const ask = (
    <AskSection
      companyId={companyId}
      onOpenRecord={onOpenRecord}
      onOpenReceipt={onOpenReceipt}
      onOpenEmail={onOpenEmail}
      projects={projects}
    />
  );
  if (phone) {
    return (
      <Panel className="recorddetails-panel recorddetails-fold co-railask-panel">
        <Disclosure
          className="recorddetails-disclosure"
          summary={
            <span className="co-railask-summary">
              {t("co.assistant.title")}
              <AiTag />
            </span>
          }
        >
          {ask}
        </Disclosure>
      </Panel>
    );
  }
  return (
    <Panel
      flatHead
      className="recorddetails-panel co-railask-panel"
      title={t("co.assistant.title")}
      titleAction={<AiTag />}
    >
      <div className="recorddetails-body">{ask}</div>
    </Panel>
  );
}
