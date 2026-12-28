// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useEffect, useId, useState } from "react";
import { api } from "../../api/client";
import { useExitAsking } from "../../components/unsaved";
import {
  Avatar,
  Badge,
  Button,
  SegmentedControl,
} from "../../design-system/atoms";
import { describedByIds } from "../../design-system/describedby";
import { ErrorLine } from "../../design-system/errorline";
import { Heading } from "../../design-system/heading";
import { IdentityFact, IdentityLine } from "../../design-system/identityline";
import { useJumpTo } from "../../design-system/jumpbar";
import { LanguageSelect } from "../../design-system/languageselect";
import { Panel, PanelBody, PanelIntro } from "../../design-system/panel";
import { QueryGate } from "../../design-system/querystates";
import { RoleBadge } from "../../design-system/rbac";
import { useSaveDraft } from "../../design-system/savepage";
import { SettingList, SettingRow } from "../../design-system/settingrow";
import { Switch } from "../../design-system/switch";
import { TimezoneSelect } from "../../design-system/timezoneselect";
import { type Toast, useToast } from "../../design-system/toast";
import {
  LOCALES,
  type Locale,
  localeNameKey,
  useLocale,
  useT,
} from "../../i18n";
import { problemMessageOf, unwrap } from "../../lib/problem";
import { useInstallState } from "../../lib/pwa";
import { useLogout, useMe } from "../../lib/session";
import {
  ACCOUNT_FOCUS_PARAM,
  ACCOUNT_LANGUAGE_SECTION,
} from "../../lib/setup-checklist";
import {
  setSingleKeyShortcutsOn,
  useSingleKeyShortcuts,
} from "../../lib/shortcuts";
import {
  setThemeChoice,
  THEME_CHOICES,
  THEME_LABEL_KEYS,
  useThemeChoice,
} from "../../lib/theme";
import { useAddressWriters, useUrlParams } from "../../lib/urlstate";
import { useSaveMyTimezone, useViewerZone } from "../../lib/viewerzone";
import { MfaSettingRow } from "../sign-in/mfacard";
import { PasswordSettingRow } from "../sign-in/passwordcard";
import {
  AiDraftNotesPanel,
  AiInstructionsPanel,
  AiRewriteNotesPanel,
} from "./aiinstructions";
import { ChatIdentitiesPanel } from "./chatidentities";
import { reloadReaderLanguageReads } from "./languagereads";
import { ProfilePictureRow } from "./profilepicture";
import { NameSettingRows, useAccountNames } from "./settings-names";
import { SignatureSettingRow } from "./settingssignaturerow";
import { SignedInDevicesPanel } from "./signeddevices";
import { InstallSettingRow } from "./thisdevice";

// The Account page as task cards, each one job a reader comes here to do. They
// cover how colleagues see you, how you sign in, the language that follows the
// account, and what this browser alone remembers. Every field and choice
// commits through the page's save bar.
export function AccountSettings() {
  // The page owns where an announcement lands, not the row that produced it.
  // A toast region between two rows would take the hairline the list draws.
  const toast = useToast();
  return (
    <>
      <ProfilePanel toast={toast} />
      <ChatIdentitiesPanel toast={toast} />
      <AiInstructionsPanel toast={toast} />
      <AiDraftNotesPanel toast={toast} />
      <AiRewriteNotesPanel toast={toast} />
      <SignInPanel />
      <SignedInDevicesPanel />
      <LanguagePanel />
      <BrowserPanel />
    </>
  );
}

function ProfilePanel({ toast }: Readonly<{ toast: Toast }>) {
  const t = useT();
  const query = useMe();
  const names = useAccountNames();
  return (
    <Panel title={t("account.profileCard")}>
      <PanelBody>
        <QueryGate query={query} pendingLabel={t("account.profileCard")}>
          {(me) => (
            <div className="settings-identity">
              {/* Both halves are required on the wire, so `|| ""` is the promise
                  that a server answering with neither costs an unnamed chip. */}
              <Avatar
                size="lg"
                identity={me.user.id}
                name={me.user.display_name || me.user.email || ""}
                photo={me.user.avatar_url}
              />
              <div className="settings-identity-id">
                <div className="settings-identity-name">
                  <Heading size="medium">
                    {me.user.display_name || me.user.email}
                  </Heading>
                  {me.roles.map((role) => (
                    <RoleBadge
                      key={role}
                      roleKey={role}
                      name={me.role_names?.[role]}
                    />
                  ))}
                </div>
                <IdentityLine>
                  <IdentityFact>{me.user.email}</IdentityFact>
                  <IdentityFact quiet>{me.workspace_name}</IdentityFact>
                </IdentityLine>
              </div>
            </div>
          )}
        </QueryGate>
      </PanelBody>
      <SettingList bleed="settings">
        {query.data && (
          <ProfilePictureRow user={query.data.user} toast={toast} />
        )}
        <NameSettingRows names={names} />
        <SignatureSettingRow toast={toast} />
      </SettingList>
    </Panel>
  );
}

// The credential and the session, together. The password row ends every other
// session, and Sign out ends this one.
function SignInPanel() {
  const t = useT();
  const me = useMe();
  const logout = useLogout();
  const askFirst = useExitAsking();
  const email = me.data?.user.email;
  return (
    <Panel title={t("account.signInCard")}>
      <SettingList bleed="settings">
        <PasswordSettingRow
          description={email ? t("account.passwordHelp", { email }) : undefined}
        />
        <MfaSettingRow />
        <SettingRow
          label={t("auth.signOut")}
          description={t("account.signOutHelp")}
          control={
            <Button
              variant="ghost"
              disabled={logout.isPending}
              onClick={() => askFirst(() => logout.mutate())}
            >
              {t("auth.signOut")}
            </Button>
          }
        />
      </SettingList>
    </Panel>
  );
}

// The setup checklist's language and time zone steps land here, with the card
// scrolled into view. The dial is cleared so the same step moves focus again.
function useSetupFocus() {
  const [params] = useUrlParams();
  const jump = useJumpTo();
  const { replaceDial } = useAddressWriters();
  const asked = params.get(ACCOUNT_FOCUS_PARAM) === ACCOUNT_LANGUAGE_SECTION;
  useEffect(() => {
    if (!asked) return;
    jump(ACCOUNT_LANGUAGE_SECTION);
    replaceDial(ACCOUNT_FOCUS_PARAM, undefined);
  }, [asked, jump, replaceDial]);
}

function LanguagePanel() {
  const t = useT();
  useSetupFocus();
  return (
    <div id={ACCOUNT_LANGUAGE_SECTION} tabIndex={-1}>
      <Panel title={t("account.languageCard")}>
        <PanelBody>
          <PanelIntro>{t("account.languageScope")}</PanelIntro>
        </PanelBody>
        <SettingList bleed="settings">
          <LanguageSettingRow />
          <TimeZoneSettingRow />
        </SettingList>
      </Panel>
    </div>
  );
}

// What this browser keeps and the account does not. The card is always drawn
// because Appearance always is; only the install row is absent where the
// browser cannot install.
function BrowserPanel() {
  const t = useT();
  const install = useInstallState();
  return (
    <Panel title={t("account.browserCard")}>
      <SettingList bleed="settings">
        <AppearanceSettingRow />
        <SingleKeyShortcutsRow />
        <InstallSettingRow install={install} />
      </SettingList>
    </Panel>
  );
}

function LanguageSettingRow() {
  const t = useT();
  const { locale, setLocale } = useLocale();
  const queryClient = useQueryClient();
  const [draft, setDraft] = useState<Locale | null>(null);
  // Written to the seat so it follows this colleague to their next browser. The
  // page switches language only once the seat kept it, so a refusal changes
  // nothing on screen.
  const remember = useMutation({
    mutationFn: async (next: Locale) => {
      unwrap(await api.PUT("/me/locale", { body: { locale: next } }), t);
      return next;
    },
    onSuccess: (next) => {
      setLocale(next);
      setDraft(null);
      void queryClient.invalidateQueries({ queryKey: ["me"] });
      void reloadReaderLanguageReads(queryClient);
    },
  });
  const refusalId = useId();
  const shown = draft ?? locale;
  // Absent means the account never chose, so the language on screen is a guess.
  // Choosing it again makes no draft, so it gets a one-click keep.
  const unchosen = useMe().data?.user.locale === undefined;
  useSaveDraft({
    dirty: shown !== locale,
    save: () => remember.mutateAsync(shown),
    discard: () => {
      remember.reset();
      setDraft(null);
    },
  });
  return (
    <SettingRow
      label={t("locale.switchLabel")}
      control={(control) => (
        <div className="form-stack settingrow-measure">
          <LanguageSelect
            {...control}
            aria-describedby={describedByIds(
              control["aria-describedby"],
              remember.isError && refusalId,
            )}
            className="settingrow-measure"
            languages={LOCALES}
            value={shown}
            onChange={setDraft}
          />
          {unchosen && draft === null && (
            <Button
              variant="ghost"
              disabled={remember.isPending}
              onClick={() => remember.mutate(locale)}
            >
              {t("account.keepChoice", { value: t(localeNameKey(locale)) })}
            </Button>
          )}
          {/* The bar carries the summary; this names the field it is about. */}
          <ErrorLine id={refusalId}>
            {remember.isError ? problemMessageOf(remember.error, t) : null}
          </ErrorLine>
        </div>
      )}
    />
  );
}

// The user's own time zone. Times on screen, booking hours and mail sent to
// them follow it. Saving marks it as chosen, so a later browser guess never
// replaces it.
function TimeZoneSettingRow() {
  const readerZone = useViewerZone();
  const me = useMe();
  // Drawn once /me has answered, so the row never shows a guess first.
  if (!me.data) return null;
  return (
    <TimeZoneSettingControl
      stored={me.data.user.timezone ?? readerZone}
      chosen={me.data.user.timezone_chosen === true}
      setByAgent={Boolean(me.data.user.timezone_set_by)}
    />
  );
}

function TimeZoneSettingControl({
  stored,
  chosen,
  setByAgent,
}: Readonly<{ stored: string; chosen: boolean; setByAgent: boolean }>) {
  const t = useT();
  const save = useSaveMyTimezone();
  const [draft, setDraft] = useState<string | null>(null);
  const refusalId = useId();
  const shown = draft ?? stored;
  useSaveDraft({
    dirty: shown !== stored,
    save: async () => {
      await save.mutateAsync({ timezone: shown, source: "chosen" });
      setDraft(null);
    },
    discard: () => {
      save.reset();
      setDraft(null);
    },
  });
  return (
    <SettingRow
      label={t("account.timezoneLabel")}
      description={t("account.timezoneHelp")}
      control={(control) => (
        <div className="form-stack settingrow-measure">
          <TimezoneSelect
            {...control}
            aria-describedby={describedByIds(
              control["aria-describedby"],
              save.isError && refusalId,
            )}
            className="settingrow-measure"
            value={shown}
            onChange={setDraft}
          />
          {!chosen && draft === null && (
            <Button
              variant="ghost"
              disabled={save.isPending}
              onClick={() =>
                save.mutate({ timezone: stored, source: "chosen" })
              }
            >
              {t("account.keepChoice", { value: stored })}
            </Button>
          )}
          {setByAgent && (
            <Badge
              job="category"
              tone="ai"
              detail={t("account.timezoneSetByAgent")}
            >
              {t("aiBadge.yourAgent")}
            </Badge>
          )}
          <ErrorLine id={refusalId}>
            {save.isError ? problemMessageOf(save.error, t) : null}
          </ErrorLine>
        </div>
      )}
    />
  );
}

/**
 * The appearance choice, here as well as in the account menu.
 *
 * Both read `useThemeChoice` and write `setThemeChoice` on the click, so the two
 * never show different themes and this row stays out of the page's save bar.
 */
function AppearanceSettingRow() {
  const t = useT();
  const choice = useThemeChoice();
  const labels = {
    light: t(THEME_LABEL_KEYS.light),
    dark: t(THEME_LABEL_KEYS.dark),
    system: t(THEME_LABEL_KEYS.system),
  };
  return (
    <SettingRow
      label={t("settings.appearance")}
      description={t("account.appearanceHelp")}
      control={
        <SegmentedControl
          label={t("settings.appearance")}
          options={THEME_CHOICES}
          value={choice}
          labels={labels}
          onChange={setThemeChoice}
        />
      }
    />
  );
}

// A Switch writes when turned, so this row stays out of the page's save bar.
function SingleKeyShortcutsRow() {
  const t = useT();
  const on = useSingleKeyShortcuts();
  return (
    <SettingRow
      label={t("account.singleKeyShortcuts")}
      description={t("account.singleKeyShortcutsHelp")}
      control={(control) => (
        <Switch
          describedBy={control["aria-describedby"]}
          label={t("account.singleKeyShortcuts")}
          labelHidden
          checked={on}
          testId="single-key-shortcuts-switch"
          onChange={setSingleKeyShortcutsOn}
        />
      )}
    />
  );
}
