import type {
  AuthenticationResponseJSON,
  PublicKeyCredentialCreationOptionsJSON,
  PublicKeyCredentialRequestOptionsJSON,
  RegistrationResponseJSON,
} from "@simplewebauthn/browser";
import {
  startAuthentication,
  startRegistration,
} from "@simplewebauthn/browser";
import { useState } from "react";
import { api, post, signInWithGithub } from "../lib/api";
import { Mark } from "./mark";
export async function authenticatePasskey(): Promise<void> {
  const result = await api<{
    challengeId: string;
    options: PublicKeyCredentialRequestOptionsJSON;
  }>("/auth/login/options", post({}));
  const response = await startAuthentication({ optionsJSON: result.options });
  await api(
    "/auth/login/verify",
    post({ challengeId: result.challengeId, response }),
  );
}
export function AuthScreen({
  initialized,
  githubConfigured,
  initialError,
  onAuthenticated,
}: {
  initialized: boolean;
  githubConfigured: boolean;
  initialError?: string;
  onAuthenticated: () => void;
}) {
  const [token, setToken] = useState("");
  const [recovery, setRecovery] = useState(false);
  const [error, setError] = useState(initialError ?? "");
  const [busy, setBusy] = useState(false);
  const enroll = !initialized || recovery;
  async function authenticate() {
    setError("");
    setBusy(true);
    try {
      let response: RegistrationResponseJSON | AuthenticationResponseJSON;
      if (enroll) {
        const result = await api<{
          challengeId: string;
          options: PublicKeyCredentialCreationOptionsJSON;
        }>(
          "/auth/register/options",
          post({ setupToken: token, label: "Browser passkey" }),
        );
        response = await startRegistration({ optionsJSON: result.options });
        await api(
          "/auth/register/verify",
          post({
            challengeId: result.challengeId,
            setupToken: token,
            response,
          }),
        );
      } else {
        await authenticatePasskey();
      }
      onAuthenticated();
    } catch (reason) {
      setError(
        reason instanceof Error ? reason.message : "Authentication failed.",
      );
    } finally {
      setBusy(false);
    }
  }
  async function githubSignIn() {
    setBusy(true);
    setError("");
    try {
      await signInWithGithub(
        recovery ? "recover" : initialized ? "login" : "setup",
        enroll ? token : undefined,
      );
    } catch (reason) {
      setError(
        reason instanceof Error ? reason.message : "GitHub sign-in failed.",
      );
    } finally {
      setBusy(false);
    }
  }
  return (
    <main className="auth-page">
      <div className="auth-box">
        <a className="wordmark" href="/">
          <Mark />
          Scratchpad
        </a>
        <h1>{enroll ? "Make room for your memory." : "Welcome back."}</h1>
        <p>
          {enroll
            ? "Use your administrator token to set up access. Your project history stays on your server."
            : "Sign in to pick up where you left off."}
        </p>
        <form
          onSubmit={(event) => {
            event.preventDefault();
            void authenticate();
          }}
        >
          {enroll && (
            <div className="field">
              <pl-input
                value={token}
                onpl-input={(event) => setToken(event.detail.value)}
                type="password"
                required
                autocomplete="off"
              >
                Setup or recovery token
              </pl-input>
              <small>
                Generate a single-use token with the administrator command on
                your server.
              </small>
            </div>
          )}
          {error && (
            <p role="alert" className="error">
              {error}
            </p>
          )}
          {githubConfigured && (
            <>
              <pl-button
                type="button"
                variant="primary"
                disabled={busy || (enroll && !token.trim())}
                onClick={() => void githubSignIn()}
              >
                {recovery ? "Recover with GitHub" : "Sign in with GitHub"}
              </pl-button>
              {recovery && (
                <p>
                  Recovery replaces the linked GitHub account and ends its
                  existing access. Project data and independent credentials are
                  preserved.
                </p>
              )}
              {enroll && <p>Passkeys are optional when using GitHub.</p>}
            </>
          )}
          <pl-button type="submit" variant="primary" disabled={busy}>
            {busy
              ? "Authenticating…"
              : enroll
                ? "Register passkey"
                : "Sign in with passkey"}
          </pl-button>
        </form>
        {initialized && (
          <pl-button
            variant="ghost"
            type="button"
            onClick={() => {
              setRecovery(!recovery);
              setError("");
            }}
          >
            {recovery ? "Back to sign in" : "Recover access"}
          </pl-button>
        )}
        <a className="quiet" href="https://alexcatdad.github.io/scratchpad/">
          Setup documentation
        </a>
      </div>
    </main>
  );
}
