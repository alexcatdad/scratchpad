import { useCallback, useEffect, useState } from "react";
import { api, post } from "../lib/api";

export type AiConfiguration = {
  enabled: boolean;
  baseUrl: string;
  embeddingBaseUrl: string;
  model: string;
  embeddingModel: string;
  embeddingDimensions: number;
  scheduleMinutes: number;
  similarityThreshold: number;
  analysisModes: string[];
  requestTimeoutSeconds: number;
  reasoningEffort: string;
  maxOutputTokens: number;
  embeddingTimeoutSeconds?: number;
  embeddingApiKeyConfigured?: boolean;
  secretProtection?: { status: string };
  embeddingSecretProtection?: { status: string };
  apiKeyConfigured: boolean;
  version: number;
};

function ProviderTest({
  kind,
  saving,
}: {
  kind: "llm" | "embedding";
  saving: boolean;
}) {
  const [testing, setTesting] = useState(false);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  async function test() {
    setTesting(true);
    setError("");
    setMessage("");
    try {
      const result = await api<{
        ok: boolean;
        model?: string;
        embeddingModel?: string;
        dimensions?: number;
      }>(`/ai/test/${kind}`, post({}));
      if (!result.ok) throw new Error("Provider test failed.");
      setMessage(
        kind === "llm"
          ? `Connected to ${result.model}`
          : "Connected to " +
              result.embeddingModel +
              " · " +
              result.dimensions +
              " dimensions",
      );
    } catch (reason) {
      setError(
        reason instanceof Error ? reason.message : "Provider test failed.",
      );
    } finally {
      setTesting(false);
    }
  }
  return (
    <div className="action-row">
      <pl-button
        type="button"
        disabled={saving || testing}
        onClick={() => void test()}
      >
        {testing
          ? "Testing…"
          : kind === "llm"
            ? "Test saved LLM"
            : "Test saved embeddings"}
      </pl-button>
      {message && <span role="status">{message}</span>}
      {error && (
        <span role="alert" className="error">
          {error}
        </span>
      )}
    </div>
  );
}

export function AiSettings() {
  const [configuration, setConfiguration] = useState<AiConfiguration | null>(
    null,
  );
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const [separate, setSeparate] = useState(false);
  const split = configuration?.embeddingApiKeyConfigured !== undefined;
  const refresh = useCallback(async () => {
    const saved = await api<AiConfiguration>("/ai/settings");
    setSeparate(Boolean(saved.embeddingBaseUrl));
    setConfiguration(saved);
  }, []);
  useEffect(() => {
    void refresh().catch((reason: Error) => setError(reason.message));
  }, [refresh]);
  async function perform(work: () => Promise<void>) {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await work();
    } catch (reason) {
      setError(
        reason instanceof Error ? reason.message : "Provider request failed.",
      );
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="settings-section" aria-label="AI provider settings">
      <h2>Optional AI</h2>
      <p>
        Connect your provider for summaries, suggestions, and search by meaning.
        Choose participating projects in their settings. Original captures stay
        unchanged.
      </p>
      {error && (
        <p role="alert" className="error">
          {error}
        </p>
      )}
      {notice && <p role="status">{notice}</p>}
      {!configuration ? (
        <p role="status">Loading provider settings…</p>
      ) : (
        <form
          key={configuration.version}
          onInput={(event) => {
            const target = event.target as HTMLInputElement;
            if (target.name === "embeddingBaseUrl")
              setSeparate(Boolean(target.value.trim()));
          }}
          onSubmit={(event) => {
            event.preventDefault();
            const form = new FormData(event.currentTarget);
            void perform(async () => {
              const credentials: Record<string, string> = {};
              const embeddingTimeoutSeconds = Number(
                form.get("embeddingTimeoutSeconds"),
              );
              if (embeddingTimeoutSeconds > 0 && embeddingTimeoutSeconds < 5)
                throw new Error("Use 0 or at least 5 seconds for embeddings.");
              for (const [key, url, clear, stored, label] of [
                [
                  "apiKey",
                  "baseUrl",
                  "clearKey",
                  configuration.apiKeyConfigured,
                  "LLM",
                ],
                [
                  "embeddingApiKey",
                  "embeddingBaseUrl",
                  "clearEmbeddingKey",
                  configuration.embeddingApiKeyConfigured,
                  "embedding",
                ],
              ] as const) {
                const value = String(form.get(key) ?? "");
                if (value && form.has(clear))
                  throw new Error(
                    `Choose either replace or clear for the ${label} key.`,
                  );
                if (value || form.has(clear)) credentials[key] = value;
                else if (
                  stored &&
                  String(form.get(url) ?? "").trim() !== configuration[url]
                )
                  throw new Error(
                    "Replace or clear the saved " +
                      label +
                      " key before changing its URL.",
                  );
              }
              setConfiguration(
                await api<AiConfiguration>("/ai/settings", {
                  method: "PATCH",
                  body: JSON.stringify({
                    enabled: form.get("enabled") === "on",
                    baseUrl: form.get("baseUrl"),
                    model: form.get("model"),
                    embeddingBaseUrl: String(
                      form.get("embeddingBaseUrl") ?? "",
                    ).trim(),
                    embeddingModel: form.get("embeddingModel"),
                    embeddingDimensions: Number(
                      form.get("embeddingDimensions"),
                    ),
                    scheduleMinutes: Number(form.get("scheduleMinutes")),
                    similarityThreshold: Number(
                      form.get("similarityThreshold"),
                    ),
                    analysisModes: form.getAll("analysisModes"),
                    requestTimeoutSeconds: Number(
                      form.get("requestTimeoutSeconds"),
                    ),
                    reasoningEffort: form.get("reasoningEffort"),
                    maxOutputTokens: Number(form.get("maxOutputTokens")),
                    ...credentials,
                    ...(split ? { embeddingTimeoutSeconds } : {}),
                    expectedVersion: configuration.version,
                  }),
                }),
              );
              setNotice(
                "AI settings saved. Project participation is controlled separately.",
              );
            });
          }}
        >
          <pl-checkbox name="enabled" checked={configuration.enabled}>
            Enable AI processing
          </pl-checkbox>
          <section className="provider-panel">
            <h3>Language model</h3>
            <div className="field">
              <pl-input
                type="url"
                name="baseUrl"
                required
                value={configuration.baseUrl}
              >
                OpenAI-compatible base URL
              </pl-input>
              <small>
                Used for the LLM, and for embeddings unless a separate endpoint
                is set below.
              </small>
            </div>
            <div className="form-grid">
              <pl-input name="model" required value={configuration.model}>
                LLM model
              </pl-input>
              <div className="field">
                <pl-input
                  name="apiKey"
                  type="password"
                  autocomplete="new-password"
                  placeholder={
                    configuration.apiKeyConfigured
                      ? "Key stored; leave blank to keep"
                      : "Optional for local providers"
                  }
                >
                  Provider API key
                </pl-input>
                <small>
                  Stored keys are never shown here or included in exports.
                </small>
                {configuration.apiKeyConfigured && (
                  <pl-checkbox name="clearKey">
                    Clear saved LLM key on save
                  </pl-checkbox>
                )}
              </div>
              <div className="field">
                <pl-input
                  name="requestTimeoutSeconds"
                  type="number"
                  min="5"
                  max="3600"
                  required
                  value={String(configuration.requestTimeoutSeconds ?? 600)}
                >
                  Request timeout (seconds)
                </pl-input>
                <small>
                  Allow enough time for your local model to finish a request.
                </small>
              </div>
              <div className="field">
                <pl-select
                  name="reasoningEffort"
                  value={configuration.reasoningEffort ?? "none"}
                >
                  <span slot="label">Reasoning effort</span>
                  <pl-option value="default">Provider default</pl-option>
                  <pl-option value="none">None</pl-option>
                  <pl-option value="low">Low</pl-option>
                  <pl-option value="medium">Medium</pl-option>
                  <pl-option value="high">High</pl-option>
                  <pl-option value="xhigh">Extra high</pl-option>
                </pl-select>
                <small>
                  Choose provider default if your model does not support this
                  option.
                </small>
              </div>
              <div className="field">
                <pl-input
                  name="maxOutputTokens"
                  type="number"
                  min="256"
                  max="32768"
                  required
                  value={String(configuration.maxOutputTokens ?? 4096)}
                >
                  Maximum output tokens
                </pl-input>
                <small>
                  Longer outputs need more time, especially on local models.
                </small>
              </div>
            </div>
            {configuration.apiKeyConfigured && (
              <small>
                Saved LLM key ·{" "}
                {configuration.secretProtection?.status ?? "configured"}
              </small>
            )}
            {split && <ProviderTest kind="llm" saving={busy} />}
          </section>
          <section className="provider-panel">
            <h3>Embeddings</h3>
            <pl-input
              type="url"
              name="embeddingBaseUrl"
              placeholder="Same as the base URL"
              value={configuration.embeddingBaseUrl}
            >
              Separate embeddings endpoint
            </pl-input>
            <small>
              {!separate
                ? "Shared · Uses the language model endpoint and its key, if configured."
                : split
                  ? "Dedicated · The LLM key is never sent, even at the same URL. Leave the key unset for a keyless local model."
                  : "Dedicated · This server supports only keyless separate endpoints."}
            </small>
            <div className="form-grid">
              <pl-input
                name="embeddingModel"
                required
                value={configuration.embeddingModel}
              >
                Embedding model
              </pl-input>
              <pl-input
                name="embeddingDimensions"
                type="number"
                min="1"
                max="16384"
                required
                value={String(configuration.embeddingDimensions)}
              >
                Embedding dimensions
              </pl-input>
              {split && separate && (
                <pl-input
                  type="password"
                  name="embeddingApiKey"
                  autocomplete="new-password"
                  placeholder={
                    configuration.embeddingApiKeyConfigured
                      ? "Leave blank to keep saved key"
                      : "Optional for local models"
                  }
                >
                  Embedding API key
                </pl-input>
              )}
              {split && (
                <div className="field">
                  <pl-input
                    name="embeddingTimeoutSeconds"
                    type="number"
                    min="0"
                    max="3600"
                    required
                    value={String(configuration.embeddingTimeoutSeconds ?? 0)}
                  >
                    Embedding timeout (seconds)
                  </pl-input>
                  <small>
                    Use 0 to inherit the LLM timeout or 5–3600 seconds.
                  </small>
                </div>
              )}
            </div>
            {split && configuration.embeddingApiKeyConfigured && (
              <pl-checkbox name="clearEmbeddingKey">
                Clear saved embedding key on save
              </pl-checkbox>
            )}
            {split && (
              <small>
                Saved embedding connection ·{" "}
                {configuration.embeddingBaseUrl ? "Dedicated" : "Shared"} ·{" "}
                {(
                  configuration.embeddingBaseUrl
                    ? configuration.embeddingApiKeyConfigured
                    : configuration.apiKeyConfigured
                )
                  ? (configuration.embeddingSecretProtection?.status ??
                    "configured")
                  : "No key"}
              </small>
            )}
            {split && <ProviderTest kind="embedding" saving={busy} />}
          </section>
          <h3>Analysis</h3>
          <div className="form-grid">
            <div className="field">
              <pl-input
                name="scheduleMinutes"
                type="number"
                min="0"
                max="43200"
                required
                value={String(configuration.scheduleMinutes)}
              >
                Analysis interval (minutes)
              </pl-input>
              <small>Use 0 for manual processing only.</small>
            </div>
            <pl-input
              name="similarityThreshold"
              type="number"
              step="0.01"
              min="0"
              max="1"
              required
              value={String(configuration.similarityThreshold ?? 0.85)}
            >
              Similarity threshold
            </pl-input>
          </div>
          <fieldset>
            <legend>Analysis types</legend>
            {[
              "summary",
              "classification",
              "duplicate_candidate",
              "relationship_candidate",
              "contradiction",
              "cluster",
              "pattern",
              "recommendation",
            ].map((mode) => (
              <pl-checkbox
                key={mode}
                name="analysisModes"
                value={mode}
                checked={configuration.analysisModes?.includes(mode) ?? true}
              >
                {mode
                  .replaceAll("_", " ")
                  .replace(/^./, (letter) => letter.toUpperCase())}
              </pl-checkbox>
            ))}
          </fieldset>
          <div className="action-row">
            <pl-button type="submit" variant="primary" disabled={busy}>
              Save AI settings
            </pl-button>
            {!split && (
              <pl-button
                type="button"
                disabled={busy}
                onClick={() =>
                  void perform(async () => {
                    await api("/ai/test", post({}));
                    setNotice(
                      "Provider test passed using synthetic text for completion and embeddings.",
                    );
                  })
                }
              >
                Test saved provider
              </pl-button>
            )}
          </div>
        </form>
      )}
    </section>
  );
}

type OwnerProfile = {
  displayName: string;
  version: number;
  github?: {
    username: string;
    displayName: string | null;
    avatarUrl: string | null;
    profileUrl: string;
    fetchedAt: string;
  } | null;
};
export function OwnerSettings() {
  const [data, setData] = useState<{
    profile: OwnerProfile;
    database: { engine: string };
  } | null>(null);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    void api<typeof data>("/profile")
      .then(setData)
      .catch((reason: Error) => setError(reason.message));
  }, []);
  return (
    <section className="settings-section">
      <h2>Your profile and storage</h2>
      {error && (
        <p role="alert" className="error">
          {error}
        </p>
      )}
      {notice && <p role="status">{notice}</p>}
      {data && (
        <>
          <p>
            Database:{" "}
            {data.database.engine === "postgresql" ? "PostgreSQL" : "SQLite"}.
            Storage is selected in the server deployment configuration.
          </p>
          <form
            onSubmit={(event) => {
              event.preventDefault();
              const displayName = String(
                new FormData(event.currentTarget).get("displayName"),
              );
              setError("");
              setNotice("");
              void api<{ profile: OwnerProfile }>("/profile", {
                method: "PATCH",
                body: JSON.stringify({
                  displayName,
                  expectedVersion: data.profile.version,
                }),
              })
                .then((result) => {
                  setData({ ...data, profile: result.profile });
                  setNotice("Profile saved.");
                })
                .catch((reason: Error) => setError(reason.message));
            }}
          >
            <pl-input
              name="displayName"
              required
              maxlength="500"
              value={data.profile.displayName}
            >
              Owner display name
            </pl-input>
            <pl-button type="submit" disabled={busy}>
              Save profile
            </pl-button>
          </form>
          <h3>Public GitHub profile</h3>
          <p>
            Optional presentation only. Linking a public profile does not
            authenticate you or verify account ownership.
          </p>
          {data.profile.github && (
            <div>
              {data.profile.github.avatarUrl && (
                <img
                  src={data.profile.github.avatarUrl}
                  alt=""
                  width={48}
                  height={48}
                  referrerPolicy="no-referrer"
                />
              )}
              <p>
                GitHub profile linked:{" "}
                <a
                  href={data.profile.github.profileUrl}
                  target="_blank"
                  rel="noreferrer"
                >
                  {data.profile.github.username}
                </a>
                {data.profile.github.displayName &&
                  ` (${data.profile.github.displayName})`}
              </p>
              <p>
                Last retrieved:{" "}
                {new Date(data.profile.github.fetchedAt).toLocaleString()}
              </p>
              <pl-button
                destructive
                type="button"
                disabled={busy}
                onClick={() => {
                  setBusy(true);
                  setError("");
                  setNotice("");
                  void api<{ profile: OwnerProfile }>("/profile/github", {
                    method: "DELETE",
                    body: JSON.stringify({
                      expectedVersion: data.profile.version,
                    }),
                  })
                    .then((result) => {
                      setData({ ...data, profile: result.profile });
                      setNotice("GitHub profile unlinked.");
                    })
                    .catch((reason: Error) => setError(reason.message))
                    .finally(() => setBusy(false));
                }}
              >
                Unlink GitHub profile
              </pl-button>
            </div>
          )}
          <form
            onSubmit={(event) => {
              event.preventDefault();
              setBusy(true);
              setError("");
              setNotice("");
              const username = String(
                new FormData(event.currentTarget).get("githubUsername"),
              );
              void api<{ profile: OwnerProfile }>("/profile/github", {
                method: "POST",
                body: JSON.stringify({
                  username,
                  expectedVersion: data.profile.version,
                }),
              })
                .then((result) => {
                  setData({ ...data, profile: result.profile });
                  setNotice("Public GitHub profile saved.");
                })
                .catch((reason: Error) => setError(reason.message))
                .finally(() => setBusy(false));
            }}
          >
            <pl-input
              key={data.profile.github?.username ?? "unlinked"}
              name="githubUsername"
              required
              maxlength="39"
              value={data.profile.github?.username ?? ""}
              autocomplete="off"
            >
              GitHub username
            </pl-input>
            <pl-button disabled={busy} type="submit">
              {data.profile.github
                ? "Refresh GitHub profile"
                : "Link GitHub profile"}
            </pl-button>
          </form>
        </>
      )}
    </section>
  );
}
