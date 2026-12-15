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
  apiKeyConfigured: boolean;
  version: number;
};

export function AiSettings() {
  const [configuration, setConfiguration] = useState<AiConfiguration | null>(
    null,
  );
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const refresh = useCallback(async () => {
    setConfiguration(await api<AiConfiguration>("/ai/settings"));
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
          onSubmit={(event) => {
            event.preventDefault();
            const form = new FormData(event.currentTarget);
            void perform(async () => {
              const apiKey = String(form.get("apiKey") ?? "");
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
                    ...(apiKey ? { apiKey } : {}),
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
              Used for the LLM, and for embeddings unless a separate endpoint is
              set below.
            </small>
          </div>
          <div className="field">
            <pl-input
              type="url"
              name="embeddingBaseUrl"
              placeholder="Same as the base URL"
              value={configuration.embeddingBaseUrl}
            >
              Separate embeddings endpoint
            </pl-input>
            <small>
              Optional. The API key is sent only to the base URL, never to this
              endpoint.
            </small>
          </div>
          <div className="form-grid">
            <pl-input name="model" required value={configuration.model}>
              LLM model
            </pl-input>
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
            {configuration.apiKeyConfigured && (
              <pl-button
                destructive
                type="button"
                disabled={busy}
                onClick={() =>
                  void perform(async () => {
                    setConfiguration(
                      await api<AiConfiguration>("/ai/settings", {
                        method: "PATCH",
                        body: JSON.stringify({
                          apiKey: "",
                          expectedVersion: configuration.version,
                        }),
                      }),
                    );
                    setNotice("Stored provider key removed.");
                  })
                }
              >
                Remove provider key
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
