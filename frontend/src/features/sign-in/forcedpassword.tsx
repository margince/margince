import { AuthCardTitle, AuthExperience } from "../../components/auth-core";
import { usePageTitle, Wordmark } from "../../components/auth-identity";
import { useT } from "../../i18n";
import { ChangePasswordCard } from "./passwordcard";
import "../../components/auth-core.css";

// The account whose password an operator chose.
//
// A configured bootstrap hands the first admin a credential from a deployment
// file. The server refuses every route but the one that replaces it, so the
// contact is authenticated and can do nothing — and the login screen is the
// wrong answer, because their credentials are correct and using them again
// lands in the same refusal.
//
// This stands at the boundary instead, carrying the same card the settings page
// uses. One implementation of "change your password", reached two ways. Only
// two things differ here: the form opens at once, since it is the one thing to
// do, and it does not warn about other sessions, since there are none.
export function ForcedPasswordChangeScreen({
  onChanged,
}: Readonly<{ onChanged: () => void }>) {
  const t = useT();
  usePageTitle(t("forcedPassword.pageTitle"));
  return (
    <AuthExperience phase="unavailable">
      <Wordmark alt={t("auth.title")} />
      <section className="auth-card">
        <AuthCardTitle>{t("forcedPassword.title")}</AuthCardTitle>
        <p>{t("forcedPassword.body")}</p>
      </section>
      <ChangePasswordCard onChanged={onChanged} forced />
    </AuthExperience>
  );
}
