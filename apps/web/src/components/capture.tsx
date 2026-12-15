import { useState } from "react";
import { api, label, type Project, post, types } from "../lib/api";
import { Dialog } from "./dialog";

const fields: Record<string, string[]> = {
  decision: ["decision", "rationale"],
  adr: ["decision", "context", "rationale"],
  business_decision: ["decision", "rationale", "requestedBy"],
  finding: ["finding", "environment"],
  qa: ["question", "answer"],
  failure: ["observed", "expected", "lesson"],
  constraint: ["constraint", "reason", "scope"],
  project_state: ["state", "reason", "followUp"],
};
export function Capture({
  projects,
  initialProjectId,
  onClose,
  onSaved,
}: {
  projects: Project[];
  initialProjectId?: string;
  onClose: () => void;
  onSaved: (projectId: string) => void;
}) {
  const initialProject =
    projects.find((project) => project.id === initialProjectId) ?? projects[0];
  const initialTypes = initialProject?.settings.enabledRecordTypes ?? types;
  const [type, setType] = useState(
    initialTypes.includes("finding") ? "finding" : (initialTypes[0] ?? ""),
  );
  const [projectId, setProjectId] = useState(initialProject?.id ?? "");
  const availableTypes: readonly string[] =
    projects.find((project) => project.id === projectId)?.settings
      .enabledRecordTypes ?? types;
  const [title, setTitle] = useState("");
  const [payload, setPayload] = useState<Record<string, string>>({});
  const [authority, setAuthority] = useState("explicit");
  const [confidence, setConfidence] = useState("unknown");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [requestId, setRequestId] = useState(() => crypto.randomUUID());
  function change() {
    setRequestId(crypto.randomUUID());
  }
  async function save() {
    setBusy(true);
    setError("");
    try {
      await api("/records", {
        ...post({
          projectId,
          record: {
            type,
            title,
            authority,
            confidence,
            payload,
            actor: { kind: "user", client: "browser" },
          },
        }),
        headers: { "Idempotency-Key": requestId },
      });
      onSaved(projectId);
    } catch (reason) {
      setError(
        reason instanceof Error ? reason.message : "Could not save record.",
      );
    } finally {
      setBusy(false);
    }
  }
  return (
    <Dialog title="New record" busy={busy} onClose={onClose}>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          void save();
        }}
        onInput={change}
        inert={busy}
      >
        <div className="form-grid">
          <pl-select
            value={projectId}
            onpl-change={(e) => {
              setProjectId(e.detail.value);
              const allowed: readonly string[] =
                projects.find((project) => project.id === e.detail.value)
                  ?.settings.enabledRecordTypes ?? types;
              if (!allowed.includes(type)) {
                setType(allowed[0] ?? "");
                setPayload({});
              }
            }}
            required
          >
            <span slot="label">Project</span>
            {projects.map((p) => (
              <pl-option key={p.id} value={p.id}>
                {p.name}
              </pl-option>
            ))}
          </pl-select>
          <pl-select
            value={type}
            onpl-change={(e) => {
              setType(e.detail.value);
              setPayload({});
            }}
          >
            <span slot="label">Type</span>
            {availableTypes.map((t) => (
              <pl-option key={t} value={t}>
                {t === "adr"
                  ? "Decision · Architecture"
                  : t === "business_decision"
                    ? "Decision · Business"
                    : label(t)}
              </pl-option>
            ))}
          </pl-select>
        </div>
        <pl-input
          ref={(field) => field?.setAttribute("autofocus", "")}
          value={title}
          onpl-input={(e) => setTitle(e.detail.value)}
          required
          maxlength="500"
        >
          Title
        </pl-input>
        {fields[type]?.map((field, index) => (
          <pl-textarea
            key={field}
            rows="3"
            value={payload[field] ?? ""}
            onpl-input={(e) =>
              setPayload({ ...payload, [field]: e.detail.value })
            }
            required={index === 0 || type === "qa"}
          >
            {label(field)}
            {index > 0 && !(type === "qa" && field === "answer") && (
              <small>Optional</small>
            )}
          </pl-textarea>
        ))}
        <div className="form-grid">
          <pl-select
            value={authority}
            onpl-change={(e) => setAuthority(e.detail.value)}
          >
            <span slot="label">Authority</span>
            {["explicit", "observed", "inferred"].map((t) => (
              <pl-option key={t} value={t}>
                {label(t)}
              </pl-option>
            ))}
          </pl-select>
          <pl-select
            value={confidence}
            onpl-change={(e) => setConfidence(e.detail.value)}
          >
            <span slot="label">Confidence</span>
            {["unknown", "low", "medium", "high"].map((t) => (
              <pl-option key={t} value={t}>
                {label(t)}
              </pl-option>
            ))}
          </pl-select>
        </div>
        {error && (
          <p role="alert" className="error">
            {error}
          </p>
        )}
        <pl-button
          type="submit"
          variant="primary"
          disabled={busy || !projectId || !availableTypes.includes(type)}
        >
          {busy ? "Saving…" : "Save record"}
        </pl-button>
        {!projects.length && <p>Create a project first.</p>}
        {!availableTypes.length && (
          <p>
            Capture is disabled for this project. Enable a record type in
            project settings.
          </p>
        )}
      </form>
    </Dialog>
  );
}
