import type { PublicKeyCredentialCreationOptionsJSON } from "@simplewebauthn/browser";
import { startRegistration } from "@simplewebauthn/browser";
import { useCallback, useEffect, useState } from "react";
import { type About, api, type Project, post } from "../lib/api";
import { encodedId } from "../lib/opaque-id";
import { sshProof } from "../lib/ssh-proof";
import { AiSettings, OwnerSettings } from "./ai-settings";
import { GithubAccess } from "./github-access";
import { ProjectDefaults } from "./project-defaults";

type Credential = {
  id: string;
  kind: string;
  source?: string;
  label?: string;
  revokedAt?: string;
  createdAt: string;
};
export function Settings({
  projects,
  section,
  onSectionChange,
  onImported,
}: {
  projects: Project[];
  section?: string;
  onSectionChange: (section: string) => void;
  onImported: () => void;
}) {
  const sections = [
    ["profile", "Profile"],
    ["ai", "AI provider"],
    ["defaults", "Project defaults"],
    ["access", "Access & keys"],
    ["data", "Import & export"],
    ["about", "About"],
  ] as const;
  const selected = sections.some(([key]) => key === section)
    ? section
    : "profile";
  const [importProject, setImportProject] = useState(projects[0]?.id ?? "");
  const [importWarnings, setImportWarnings] = useState<
    { record?: number; code: string }[]
  >([]);
  async function importData(data: unknown) {
    const result = await api<{
      imported: number;
      skipped: number;
      warnings: { record?: number; code: string }[];
    }>(
      "/import",
      typeof data === "string" ? { method: "POST", body: data } : post(data),
    );
    setNotice(`Imported ${result.imported} items; skipped ${result.skipped}.`);
    setImportWarnings(result.warnings);
    onImported();
  }
  const [credentials, setCredentials] = useState<Credential[]>([]);
  const [about, setAbout] = useState<About | null>(null);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [publicKey, setPublicKey] = useState("");
  const [challenge, setChallenge] = useState<{
    challengeId: string;
    message: string;
    namespace: string;
  } | null>(null);
  const [signature, setSignature] = useState("");
  const refresh = useCallback(async () => {
    const data = await api<{ credentials: Credential[] }>("/auth/credentials");
    setCredentials(data.credentials);
  }, []);
  useEffect(() => {
    void refresh().catch((e: Error) => setError(e.message));
  }, [refresh]);
  useEffect(() => {
    // Servers that predate /about leave this section showing "Not reported".
    void api<About>("/about")
      .then(setAbout)
      .catch(() => setAbout(null));
  }, []);
  async function perform(work: () => Promise<void>) {
    setError("");
    setNotice("");
    try {
      await work();
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Request failed.");
    }
  }
  async function enrollPasskey() {
    const result = await api<{
      challengeId: string;
      options: PublicKeyCredentialCreationOptionsJSON;
    }>("/auth/register/options", post({ label: "Additional passkey" }));
    const response = await startRegistration({ optionsJSON: result.options });
    await api(
      "/auth/register/verify",
      post({ challengeId: result.challengeId, response }),
    );
    await refresh();
  }
  async function exportData() {
    const response = await fetch("/api/v1/export", {
      ...post({}),
      headers: { "Content-Type": "application/json" },
    });
    if (!response.ok)
      throw new Error(
        "Export failed. Check your connection and sign in again.",
      );
    const url = URL.createObjectURL(await response.blob());
    const a = document.createElement("a");
    a.href = url;
    a.download = "scratchpad-export.json";
    a.click();
    URL.revokeObjectURL(url);
    setNotice("Export downloaded.");
  }
  return (
    <section>
      <header className="page-heading">
        <div>
          <h1>Settings</h1>
          <p>Your memory. Your server. Your credentials.</p>
        </div>
      </header>
      {error && (
        <p role="alert" className="error">
          {error}
        </p>
      )}
      {notice && <p role="status">{notice}</p>}
      <nav className="section-nav" aria-label="Settings sections">
        {sections.map(([key, name]) => (
          <button
            type="button"
            key={key}
            aria-current={selected === key ? "page" : undefined}
            onClick={() => {
              setError("");
              setNotice("");
              onSectionChange(key);
            }}
          >
            {name}
          </button>
        ))}
      </nav>
      <div hidden={selected !== "profile"}>
        <OwnerSettings />
      </div>
      <div hidden={selected !== "ai"}>
        <AiSettings />
      </div>
      <div hidden={selected !== "defaults"}>
        <ProjectDefaults />
      </div>
      <div hidden={selected !== "access"}>
        <GithubAccess onChanged={refresh} />
        <section className="settings-section">
          <h2>Passkeys and identities</h2>
          <p>Revoking a credential ends its sessions immediately.</p>
          <button type="button" onClick={() => void perform(enrollPasskey)}>
            Add passkey
          </button>
          <ul className="credential-list">
            {credentials.map((c) => (
              <li key={c.id}>
                <div>
                  <strong>{c.label ?? c.kind}</strong>
                  <small>
                    {c.kind}
                    {c.source === "github"
                      ? " · GitHub-managed"
                      : " · Independent local credential"}
                    {c.revokedAt ? " · Revoked" : ""}
                  </small>
                </div>
                {!c.revokedAt && c.source !== "github" && (
                  <button
                    type="button"
                    onClick={() =>
                      void perform(async () => {
                        await api(`/auth/credentials/${encodedId(c.id)}`, {
                          method: "DELETE",
                        });
                        await refresh();
                      })
                    }
                  >
                    Revoke
                  </button>
                )}
              </li>
            ))}
          </ul>
        </section>
        <section className="settings-section">
          <h2>Connect an SSH key</h2>
          <p>
            Enroll a public SSH key and prove possession. Your private key stays
            on your machine.
          </p>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              void perform(async () => {
                const incoming = await api<{
                  challengeId: string;
                  namespace: string;
                }>(
                  "/auth/credentials/challenge",
                  post({ publicKey, label: "SSH key" }),
                );
                setChallenge({
                  ...incoming,
                  message: sshProof(
                    incoming,
                    publicKey,
                    window.location.origin,
                    "ssh_enroll",
                  ),
                });
              });
            }}
          >
            <label>
              Public key
              <textarea
                value={publicKey}
                onChange={(e) => setPublicKey(e.target.value)}
                placeholder="ssh-ed25519 …"
                required
              />
            </label>
            <button type="submit">Create enrollment challenge</button>
          </form>
          {challenge && (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                void perform(async () => {
                  await api(
                    "/auth/credentials/verify",
                    post({
                      challengeId: challenge.challengeId,
                      publicKey,
                      signature,
                    }),
                  );
                  setChallenge(null);
                  setSignature("");
                  setPublicKey("");
                  await refresh();
                  setNotice("SSH key enrolled.");
                });
              }}
            >
              <p>
                Sign this exact challenge using your key with namespace{" "}
                <code>{challenge.namespace}</code>.
              </p>
              <pre>{challenge.message}</pre>
              <label>
                Armored SSH signature
                <textarea
                  value={signature}
                  onChange={(e) => setSignature(e.target.value)}
                  required
                />
              </label>
              <button type="submit" className="primary">
                Verify and enroll key
              </button>
            </form>
          )}
        </section>
      </div>
      <section className="settings-section" hidden={selected !== "data"}>
        <h2>Portable memory</h2>
        <p>
          Export records and audit history. Credentials stay on this instance.
        </p>
        <button type="button" onClick={() => void perform(exportData)}>
          Download export
        </button>
        <label className="import-label">
          Import Scratchpad export
          <input
            type="file"
            accept="application/json,.json"
            onChange={(e) => {
              const file = e.target.files?.[0];
              if (file)
                void perform(async () => {
                  const data = await file.text();
                  await importData(data);
                });
            }}
          />
        </label>
        <h3>Import a decision log</h3>
        <p>
          Choose a project and a JSONL file. Original entries are preserved;
          missing historical authority remains unknown.
        </p>
        <label>
          Import into project
          <select
            aria-label="Import into project"
            value={importProject}
            onChange={(e) => setImportProject(e.target.value)}
          >
            <option value="">Choose a project</option>
            {projects.map((project) => (
              <option key={project.id} value={project.id}>
                {project.name}
              </option>
            ))}
          </select>
        </label>
        <label>
          Import JSONL decision log
          <input
            type="file"
            accept=".jsonl,application/x-ndjson,text/plain"
            disabled={!importProject}
            onChange={(e) => {
              const file = e.target.files?.[0];
              if (file)
                void perform(async () => {
                  await importData({
                    format: "jsonl",
                    projectId: importProject,
                    jsonl: await file.text(),
                    source: { filename: file.name },
                  });
                });
            }}
          />
        </label>
        {importWarnings.length > 0 && (
          <details>
            <summary>Import notes ({importWarnings.length})</summary>
            <ul>
              {importWarnings.map((warning) => (
                <li key={`${warning.record}-${warning.code}`}>
                  {warning.record ? `Line ${warning.record}: ` : ""}
                  {warning.code.replaceAll("_", " ").toLowerCase()}
                </li>
              ))}
            </ul>
          </details>
        )}
      </section>
      <section className="settings-section" hidden={selected !== "about"}>
        <h2>About this server</h2>
        <dl className="about-list">
          <dt>Version</dt>
          <dd>
            {about
              ? `${about.version}${about.commit ? ` · ${about.commit}` : ""}`
              : "Not reported"}
          </dd>
          <dt>Database</dt>
          <dd>
            {about
              ? `${about.database === "postgres" ? "PostgreSQL" : "SQLite"} · schema ${about.schemaVersion}`
              : "Not reported"}
          </dd>
          <dt>GitHub sign-in</dt>
          <dd>
            {about
              ? about.githubConfigured
                ? "Configured"
                : "Not configured"
              : "Not reported"}
          </dd>
          <dt>Mac app</dt>
          <dd>
            <span className="mono">
              brew install --cask alexcatdad/tap/scratchpad
            </span>
          </dd>
        </dl>
      </section>
    </section>
  );
}
