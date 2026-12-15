import { useState } from "react";
import {
  api,
  label,
  type MemoryRecord,
  type Project,
  post,
  types,
} from "../lib/api";
import { encodedId } from "../lib/opaque-id";
import { Dialog } from "./dialog";

export function Projects({
  projects,
  onChanged,
  onInspect,
  onOpen,
}: {
  projects: Project[];
  onChanged: () => void;
  onInspect: (id: string) => void;
  onOpen: (id: string) => void;
}) {
  const [name, setName] = useState("");
  const [kind, setKind] = useState("normal");
  const [error, setError] = useState("");
  async function create() {
    try {
      await api("/projects/resolve-explicit", post({ name, kind }));
      setName("");
      setError("");
      onChanged();
    } catch (reason) {
      setError(
        reason instanceof Error ? reason.message : "Could not create project.",
      );
    }
  }
  return (
    <section>
      <header className="page-heading">
        <div>
          <h1>Projects</h1>
          <p>A place for every project's reasoning.</p>
        </div>
      </header>
      <form
        className="inline-form"
        onSubmit={(e) => {
          e.preventDefault();
          void create();
        }}
      >
        <pl-input
          value={name}
          onpl-input={(e) => setName(e.detail.value)}
          required
          placeholder="My project"
        >
          Project name
        </pl-input>
        <pl-select value={kind} onpl-change={(e) => setKind(e.detail.value)}>
          <span slot="label">Classification</span>
          <pl-option value="normal">Personal / internal</pl-option>
          <pl-option value="external">External / client</pl-option>
        </pl-select>
        <pl-button type="submit" variant="primary">
          Create project
        </pl-button>
      </form>
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      <div className="project-list">
        {projects.map((project) => (
          <ProjectCard
            key={project.id}
            project={project}
            onChanged={onChanged}
            onInspect={onInspect}
            onOpen={onOpen}
          />
        ))}
      </div>
      {!projects.length && (
        <div className="empty">
          <h2>Start with a project.</h2>
          <p>
            Create one here, or let the scratchpad command discover your Git
            repository.
          </p>
        </div>
      )}
    </section>
  );
}

function ProjectCard({
  project,
  onChanged,
  onInspect,
  onOpen,
}: {
  project: Project;
  onChanged: () => void;
  onInspect: (id: string) => void;
  onOpen: (id: string) => void;
}) {
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [panel, setPanel] = useState<"settings" | "edit" | "context" | null>(
    null,
  );
  const [context, setContext] = useState<{
    state: MemoryRecord[];
    recentDecisions: MemoryRecord[];
    constraints: MemoryRecord[];
    openFindings: MemoryRecord[];
    failures: MemoryRecord[];
  } | null>(null);
  async function save(path: string, body: unknown) {
    setError("");
    setBusy(true);
    try {
      await api(path, {
        method: "PATCH",
        headers: { "If-Match": String(project.version) },
        body: JSON.stringify(body),
      });
      setPanel(null);
      onChanged();
    } catch (reason) {
      setError(
        reason instanceof Error ? reason.message : "Could not save settings.",
      );
    } finally {
      setBusy(false);
    }
  }
  return (
    <article className="project-card">
      <div>
        <h2>{project.name}</h2>
        <p>
          {project.kind === "external"
            ? "External / client"
            : "Personal / internal"}{" "}
          <span className="mono" title={project.id}>
            {" "}
            · {project.id.slice(-6)}
          </span>
        </p>
      </div>
      <div className="action-row">
        <pl-button
          variant="primary"
          type="button"
          onClick={() => onOpen(project.id)}
        >
          Open memory
        </pl-button>
      </div>
      <div className="action-row">
        <pl-button
          type="button"
          onClick={() => {
            setError("");
            setPanel("settings");
          }}
        >
          Project settings
        </pl-button>
        <pl-button
          type="button"
          onClick={() => {
            setError("");
            setPanel("edit");
          }}
        >
          Edit project
        </pl-button>
        <pl-button
          type="button"
          onClick={() => {
            setError("");
            setContext(null);
            setPanel("context");
            void api<typeof context>(
              `/projects/${encodedId(project.id)}/context`,
            )
              .then(setContext)
              .catch((reason: Error) => setError(reason.message));
          }}
        >
          Show project context
        </pl-button>
      </div>
      {panel && (
        <Dialog
          title={`${panel === "settings" ? "Project settings" : panel === "edit" ? "Edit project" : "Project context"} · ${project.name}`}
          busy={busy}
          onClose={() => setPanel(null)}
        >
          {error && (
            <p role="alert" className="error">
              {error}
            </p>
          )}
          {panel === "settings" && (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                const form = new FormData(e.currentTarget);
                void save(`/projects/${encodedId(project.id)}/settings`, {
                  ...project.settings,
                  repoMirroring: {
                    enabled: form.get("mirroring") === "on",
                    recordTypes: form.getAll("mirrorTypes"),
                  },
                  crossProjectAnalysis: form.get("crossProject") === "on",
                  agentEvents: form.get("agentEvents") === "on",
                  aiProcessing: form.get("aiProcessing") === "on",
                  enabledRecordTypes: form.getAll("enabledTypes"),
                });
              }}
            >
              <pl-checkbox
                name="mirroring"
                checked={project.settings.repoMirroring.enabled}
              >
                Allow repository mirroring
              </pl-checkbox>
              <fieldset>
                <legend>Record types to mirror</legend>
                {types.map((type) => (
                  <pl-checkbox
                    key={type}
                    name="mirrorTypes"
                    value={type}
                    checked={project.settings.repoMirroring.recordTypes.includes(
                      type,
                    )}
                  >
                    {label(type)}
                  </pl-checkbox>
                ))}
              </fieldset>
              <pl-checkbox
                name="crossProject"
                checked={project.settings.crossProjectAnalysis}
              >
                Include in cross-project analysis
              </pl-checkbox>
              <pl-checkbox
                name="aiProcessing"
                checked={project.settings.aiProcessing}
              >
                Allow AI processing for this project
              </pl-checkbox>
              <p className="quiet">
                Enabling this sends this project's records to your configured AI
                provider. Cross-project analysis requires both permissions.
              </p>
              <pl-checkbox
                name="agentEvents"
                checked={project.settings.agentEvents}
              >
                Collect agent activity for this project
              </pl-checkbox>
              <p className="quiet">
                Installed hooks can send prompts, failure details and session
                events to your server. Default retention is 30 days.
              </p>
              <fieldset>
                <legend>Enabled capture types</legend>
                {types.map((type) => (
                  <pl-checkbox
                    key={type}
                    name="enabledTypes"
                    value={type}
                    checked={
                      !project.settings.enabledRecordTypes ||
                      project.settings.enabledRecordTypes.includes(type)
                    }
                  >
                    {label(type)}
                  </pl-checkbox>
                ))}
              </fieldset>
              <pl-button type="submit" disabled={busy}>
                Save project settings
              </pl-button>
            </form>
          )}
          {panel === "edit" && (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                const form = new FormData(e.currentTarget);
                void save(
                  `/projects/${encodedId(project.id)}`,
                  Object.fromEntries(form),
                );
              }}
            >
              <pl-input name="name" value={project.name} required>
                Project display name
              </pl-input>
              <pl-select name="kind" value={project.kind}>
                <span slot="label">Project classification</span>
                <pl-option value="normal">Personal / internal</pl-option>
                <pl-option value="external">External / client</pl-option>
              </pl-select>
              <p>
                Review mirroring and cross-project settings after changing
                classification.
              </p>
              <pl-button type="submit" disabled={busy}>
                Save project
              </pl-button>
            </form>
          )}
          {panel === "context" && !context && !error && (
            <p role="status">Loading project context…</p>
          )}
          {panel === "context" && context && (
            <section aria-label={`${project.name} context`}>
              {(
                [
                  ["State", context.state],
                  ["Decisions", context.recentDecisions],
                  ["Constraints", context.constraints],
                  ["Findings", context.openFindings],
                  ["Failures and lessons", context.failures],
                ] as [string, MemoryRecord[]][]
              ).map(([title, records]) => (
                <section key={title}>
                  <h4>{title}</h4>
                  {records.length ? (
                    records.map((record) => (
                      <p key={record.id}>
                        <pl-button
                          type="button"
                          onClick={() => {
                            setPanel(null);
                            onInspect(record.id);
                          }}
                        >
                          {record.title}
                        </pl-button>
                        <small className="preserve">{record.content}</small>
                        {record.applicability &&
                          record.applicability !== "current" && (
                            <small>{label(record.applicability)}</small>
                          )}
                        {record.actor?.kind === "import" && (
                          <small>
                            Imported history; verify applicability before
                            relying on it.
                          </small>
                        )}
                      </p>
                    ))
                  ) : (
                    <p className="quiet">None recorded.</p>
                  )}
                </section>
              ))}
            </section>
          )}
        </Dialog>
      )}
    </article>
  );
}
