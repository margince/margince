// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Callout } from "../design-system/callout";
import { OffsiteLink } from "../design-system/offsitelink";
import { useT } from "../i18n";
import { useMe } from "../lib/session";

const repository = "https://github.com/margince/margince";
export function SecurityReleaseBanner() {
  const notice = useMe(false).data?.security_release;
  const t = useT();
  if (!notice) return null;
  return (
    <div className="appbanner">
      <Callout
        kind="standing"
        tone="warning"
        title={`${t("securityRelease.title")} ${notice.version} · ${notice.severity}`}
        actions={
          <>
            <OffsiteLink
              href={`${repository}/security/advisories/${notice.advisory}`}
            >
              {notice.advisory}
            </OffsiteLink>
            <OffsiteLink
              href={`${repository}/blob/main/docs/how-to/install-on-a-server.md#upgrade-to-a-new-release`}
            >
              {t("securityRelease.upgrade")}
            </OffsiteLink>
            <OffsiteLink
              href={`${repository}/blob/main/docs/how-to/deploy-margince.md`}
            >
              {t("securityRelease.deploy")}
            </OffsiteLink>
          </>
        }
      />
    </div>
  );
}
