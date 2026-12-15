import { useEffect, useRef, useState } from "react";
import { api, type Project, post } from "../lib/api";
import { encodedId } from "../lib/opaque-id";
import { Dialog } from "./dialog";

const states = {
  todo: "To do",
  active: "In progress",
  blocked: "Blocked",
  done: "Done",
};
const fields = {
  title: "Task",
  owner: "Assigned to",
  branch: "Branch",
  progress: "Progress",
  blocker: "Blocker",
  nextAction: "Next step",
  verification: "Verification",
};
type Task = Record<keyof typeof fields, string> & {
  id: string;
  projectId: string;
  version: number;
  parentId?: string;
  subtaskCount?: number;
  completedSubtaskCount?: number;
  truncatedFields?: string[];
  status: keyof typeof states;
  agent: string;
  sessionId: string;
  updatedAt: string;
  actor: { kind: string };
};
type Activity = {
  enabled: boolean;
  events: {
    id: string;
    agent: string;
    sessionId: string;
    kind: string;
    occurredAt: string;
    tool?: string;
  }[];
  warnings: { tool: string; message: string; eventIds: string[] }[];
};
type Page = { items: Task[]; nextCursor?: string };

const editable = { status: "Status", ...fields };
type Field = keyof typeof editable;
function EditTask({
  projects,
  projectId,
  task: original,
  onClose,
}: {
  projects: Project[];
  projectId: string;
  task?: Task;
  onClose: (saved?: Task) => void;
}) {
  const [task, setTask] = useState(original);
  const [draft, setDraft] = useState<Partial<Record<Field, string>>>(
    original ?? {},
  );
  const [conflicts, setConflicts] = useState<Field[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const request = useRef({ data: "", id: "" });
  const dialog = useRef<HTMLFormElement>(null);
  useEffect(() => {
    if (task !== original)
      dialog.current
        ?.querySelector(".work-conflicts")
        ?.scrollIntoView({ block: "center" });
  }, [task, original]);
  async function save(form: HTMLFormElement) {
    if (busy || conflicts.length) return;
    setError("");
    const submitted = new FormData(form);
    const body = {
      ...Object.fromEntries(submitted),
      ...(task
        ? {
            id: task.id,
            projectId: task.projectId,
            expectedVersion: task.version,
          }
        : {}),
    };
    const data = JSON.stringify(body);
    if (request.current.data !== data)
      request.current = { data, id: crypto.randomUUID() };
    setBusy(true);
    try {
      onClose(
        await api<Task>(
          "/work",
          post({ ...body, requestId: request.current.id }),
        ),
      );
    } catch (e) {
      if (e instanceof Error && "status" in e && e.status === 409) {
        // A definitive rejection allows a new request ID on the next explicit save.
        request.current = { data: "", id: "" };
        if (!task) {
          setError(e.message);
          return;
        }
        try {
          const query = new URLSearchParams({
            projectId: task.projectId,
            id: task.id,
          });
          const [latest] = (await api<Page>(`/work?${query}`)).items;
          if (!latest || latest.version <= task.version) {
            setError(e.message);
            return;
          }
          const overlaps: Field[] = [];
          const merged = { ...draft };
          for (const key of Object.keys(editable) as Field[]) {
            const mine = String(submitted.get(key) ?? "");
            merged[key] = mine;
            const value = latest[key] ?? "";
            if (mine === value) continue;
            const before = task[key] ?? "";
            if (mine === before) merged[key] = value;
            else if (before !== value) overlaps.push(key);
          }
          setDraft(merged);
          setTask(latest);
          setConflicts(overlaps);
        } catch {
          setError(
            "Could not load the latest version. Your draft is still here. Try saving again.",
          );
        }
      } else setError(e instanceof Error ? e.message : "Could not save work.");
    } finally {
      setBusy(false);
    }
  }
  return (
    <Dialog
      title={task ? "Update task" : "New task"}
      busy={busy}
      onClose={onClose}
    >
      <form
        ref={dialog}
        onSubmit={(e) => {
          e.preventDefault();
          void save(e.currentTarget);
        }}
      >
        <fieldset className="work-fields" disabled={busy}>
          {!task && (
            <pl-select
              placeholder="Select a project"
              required
              name="projectId"
              value={projectId}
            >
              <span slot="label">Project</span>

              {projects.map((p) => (
                <pl-option key={p.id} value={p.id}>
                  {p.name}
                </pl-option>
              ))}
            </pl-select>
          )}
          <pl-select
            name="status"
            value={draft.status ?? "todo"}
            onpl-change={(e) =>
              setDraft((prev) => ({ ...prev, status: e.detail.value }))
            }
          >
            <span slot="label">Status</span>
            {Object.entries(states).map(([v, label]) => (
              <pl-option key={v} value={v}>
                {label}
              </pl-option>
            ))}
          </pl-select>
          {Object.entries(fields).map(([name, label]) => {
            const value = draft[name as keyof typeof fields] ?? "";
            return ["title", "owner", "branch"].includes(name) ? (
              <pl-input
                key={name}
                ref={(field) => {
                  if (name === "title") field?.setAttribute("autofocus", "");
                }}
                required={name === "title"}
                id={`task-${name}`}
                name={name}
                value={value}
                onpl-input={(e) =>
                  setDraft((prev) => ({ ...prev, [name]: e.detail.value }))
                }
              >
                {label}
              </pl-input>
            ) : (
              <pl-textarea
                key={name}
                rows="2"
                id={`task-${name}`}
                name={name}
                value={value}
                onpl-input={(e) =>
                  setDraft((prev) => ({ ...prev, [name]: e.detail.value }))
                }
              >
                {label}
              </pl-textarea>
            );
          })}
          {task && task !== original && (
            <section className="work-conflicts" role="alert">
              <strong>Another edit was saved (v{task.version})</strong>
              <p>
                We kept your draft and updated untouched fields.{" "}
                {conflicts.length
                  ? "Resolve each difference before saving."
                  : "Review the combined changes before saving."}
              </p>
              {conflicts.map((key) => (
                <div key={key}>
                  <b>{editable[key]}</b>
                  <p>
                    Latest ·{" "}
                    {key === "status"
                      ? states[task.status]
                      : task[key] || "(empty)"}
                  </p>
                  <p>
                    Draft ·{" "}
                    {key === "status"
                      ? states[draft.status as Task["status"]]
                      : draft[key] || "(empty)"}
                  </p>
                  <div className="work-tools">
                    <pl-button
                      type="button"
                      onClick={() => {
                        setDraft({ ...draft, [key]: task[key] ?? "" });
                        setConflicts(conflicts.filter((k) => k !== key));
                      }}
                    >
                      Use latest
                    </pl-button>
                    <pl-button
                      type="button"
                      onClick={() =>
                        setConflicts(conflicts.filter((k) => k !== key))
                      }
                    >
                      Keep draft
                    </pl-button>
                  </div>
                </div>
              ))}
            </section>
          )}
          {error && (
            <p role="alert" className="error">
              {error}
            </p>
          )}
          <div className="action-row">
            <pl-button type="button" onClick={() => onClose()}>
              Cancel
            </pl-button>
            <pl-button
              variant="primary"
              type="submit"
              disabled={conflicts.length > 0}
            >
              {busy ? "Saving…" : "Save task"}
            </pl-button>
          </div>
        </fieldset>
      </form>
    </Dialog>
  );
}

function Subtasks({
  parent,
  onSaved,
  render,
}: {
  parent: Task;
  onSaved: (task: Task) => void;
  render: (task: Task) => React.ReactNode;
}) {
  const [open, setOpen] = useState(false);
  const [page, setPage] = useState<Page>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [loading, setLoading] = useState(false);
  const [limit, setLimit] = useState(30);
  const request = useRef({ title: "", id: "" });
  const total = parent.subtaskCount ?? 0;
  const done = parent.completedSubtaskCount ?? 0;
  useEffect(() => {
    if (!open) {
      setPage(undefined);
      return;
    }
    let current = true;
    async function load() {
      setLoading(true);
      try {
        const query = new URLSearchParams({
          parentId: parent.id,
          projectId: parent.projectId,
          limit: "30",
        });
        const items: Task[] = [];
        let nextCursor: string | undefined;
        do {
          const result = await api<Page>(`/work?${query}`);
          if (!current) return;
          items.push(...result.items);
          nextCursor = result.nextCursor;
          if (nextCursor) query.set("cursor", nextCursor);
        } while (nextCursor && items.length < limit);
        setPage({ items, nextCursor });
        setError("");
      } catch {
        if (current) setError("Could not load subtasks. Refresh to retry.");
      } finally {
        if (current) setLoading(false);
      }
    }
    void load();
    return () => {
      current = false;
    };
  }, [parent, open, limit]);
  const [saveError, setSaveError] = useState("");
  async function add(form: HTMLFormElement) {
    const title = String(new FormData(form).get("title") ?? "").trim();
    if (busy) return;
    if (!title) {
      setSaveError("Enter a subtask title.");
      return;
    }
    if (request.current.title !== title)
      request.current = { title, id: crypto.randomUUID() };
    setBusy(true);
    setSaveError("");
    try {
      const saved = await api<Task>(
        "/work",
        post({
          projectId: parent.projectId,
          parentId: parent.id,
          title,
          requestId: request.current.id,
        }),
      );
      request.current = { title: "", id: "" };
      form.reset();
      onSaved(saved);
    } catch (e) {
      setSaveError(
        e instanceof Error ? e.message : "Could not create subtask.",
      );
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="subtasks">
      <pl-button
        type="button"
        variant="ghost"
        role="button"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      >
        {total ? `${done}/${total} subtasks` : open ? "Cancel" : "Add subtask"}
      </pl-button>
      {open && (
        <div className="subtasks-body">
          <form
            className="work-tools"
            onSubmit={(e) => {
              e.preventDefault();
              void add(e.currentTarget);
            }}
          >
            <pl-input name="title" required disabled={busy}>
              Subtask title
            </pl-input>
            <pl-button disabled={busy} type="submit">
              {busy ? "Adding…" : "Add"}
            </pl-button>
          </form>
          {saveError && (
            <p role="alert" className="error">
              {saveError}
            </p>
          )}
          {error && (
            <p role="alert" className="error">
              {error}
            </p>
          )}
          {!page && loading && <p role="status">Loading subtasks…</p>}
          {page?.items.map(render)}
          {page?.nextCursor && (
            <pl-button
              disabled={loading}
              type="button"
              onClick={() => setLimit((n) => n + 30)}
            >
              More subtasks
            </pl-button>
          )}
        </div>
      )}
    </div>
  );
}

export function Work({
  projects,
  projectId,
  onProject,
  onMemory,
}: {
  projects: Project[];
  projectId: string;
  onProject: (id: string) => void;
  onMemory: (id: string) => void;
}) {
  const [savedTask, setSavedTask] = useState<Task>();
  const [filter, setFilter] = useState("open");
  const [activity, setActivity] = useState<Activity>();
  const [activityError, setActivityError] = useState(false);
  const [page, setPage] = useState<Page>();
  const [edit, setEdit] = useState<Task | "new">();
  const [error, setError] = useState("");
  const [refresh, setRefresh] = useState(0);
  const [cursors, setCursors] = useState<string[]>([]);
  const cursor = cursors.at(-1);
  // biome-ignore lint/correctness/useExhaustiveDependencies: refresh explicitly invalidates this page after a save or manual reload.
  useEffect(() => {
    let current = true;
    const params = new URLSearchParams({ limit: "30" });
    if (projectId) params.set("projectId", projectId);
    if (filter === "open") params.set("roots", "true");
    if (filter === "history") params.set("history", "true");
    else params.set("status", filter);
    if (cursor) params.set("cursor", cursor);
    let timer: number;
    async function load() {
      if (projectId)
        void api<Activity>(
          `/activity?projectId=${encodeURIComponent(projectId)}`,
        )
          .then((a) => {
            if (current) {
              setActivity(a);
              setActivityError(false);
            }
          })
          .catch(() => {
            if (current) {
              setActivity(undefined);
              setActivityError(true);
            }
          });
      try {
        const data = await api<Page>(`/work?${params}`);
        if (current) {
          setPage(data);
          setError("");
        }
      } catch (e) {
        if (current)
          setError(e instanceof Error ? e.message : "Could not load work.");
      } finally {
        if (current && !cursor) timer = window.setTimeout(load, 30000);
      }
    }
    setError("");
    void load();
    return () => {
      current = false;
      window.clearTimeout(timer);
    };
  }, [projectId, filter, cursor, refresh]);
  const [toggling, setToggling] = useState<string>();
  const [toggleError, setToggleError] = useState("");
  function onSaved(saved: Task) {
    setCursors([]);
    setSavedTask(saved);
    setToggleError("");
    setRefresh((n) => n + 1);
  }
  async function toggle(t: Task) {
    if (toggling) return;
    setSavedTask(undefined);
    setToggleError("");
    setToggling(t.id);
    try {
      const saved = await api<Task>(
        "/work",
        post({
          id: t.id,
          projectId: t.projectId,
          expectedVersion: t.version,
          status: t.status === "done" ? "todo" : "done",
          requestId: crypto.randomUUID(),
        }),
      );
      onSaved(saved);
    } catch (e) {
      if (e instanceof Error && "status" in e && e.status === 409) {
        setToggleError(
          "This task changed. Review the latest status before trying again.",
        );
        setCursors([]);
        setRefresh((n) => n + 1);
      } else
        setToggleError(
          e instanceof Error ? e.message : "Could not update task.",
        );
    } finally {
      setToggling(undefined);
    }
  }
  function renderTask(t: Task, nested = false): React.ReactNode {
    return (
      <article
        className={nested ? "work-child" : "work-item"}
        key={filter === "history" ? `${t.id}-${t.version}` : t.id}
      >
        <div className="work-tools">
          {filter !== "history" && (
            <pl-checkbox
              size="lg"
              aria-label={`${t.status === "done" ? "Reopen" : "Complete"} ${t.title}`}
              checked={t.status === "done"}
              disabled={toggling !== undefined}
              onpl-change={(e) => {
                (
                  e.currentTarget as HTMLElementTagNameMap["pl-checkbox"]
                ).checked = t.status === "done";
                void toggle(t);
              }}
            />
          )}
          {t.parentId && !nested && <small>Subtask</small>}
          <strong data-status={t.status}>{states[t.status]}</strong>
          <span>{t.owner || "Unassigned"}</span>
          <small>{t.branch}</small>
          {filter !== "history" && (
            <pl-button
              type="button"
              onClick={() => {
                setSavedTask(undefined);
                setEdit(t);
              }}
            >
              Update
            </pl-button>
          )}
        </div>
        <h2 className="work-title" data-status={t.status}>
          {t.title}
        </h2>
        {(["blocker", "nextAction", "progress", "verification"] as const).map(
          (k) =>
            t[k] && (
              <p key={k}>
                <b>{fields[k]}</b> {t[k]}
              </p>
            ),
        )}
        <footer className="work-tools">
          <pl-button type="button" onClick={() => onMemory(t.projectId)}>
            {projects.find((p) => p.id === t.projectId)?.name ?? "Project"}{" "}
            memory
          </pl-button>
          <small>
            {t.agent || t.actor.kind} · v{t.version} ·{" "}
            {new Date(t.updatedAt).toLocaleString("en")}
          </small>
        </footer>

        {!nested && !t.parentId && filter === "open" && (
          <Subtasks
            parent={t}
            onSaved={onSaved}
            render={(child) => renderTask(child, true)}
          />
        )}
      </article>
    );
  }
  const next = page?.nextCursor;
  return (
    <section className="work">
      <header className="page-heading">
        <div>
          <h1>Work</h1>
          <p>Assignments, blockers and handoffs across sessions</p>
        </div>
        <pl-button
          type="button"
          variant="primary"
          disabled={!projects.length}
          onClick={() => {
            setSavedTask(undefined);
            setEdit("new");
          }}
        >
          New task
        </pl-button>
      </header>
      <div className="work-tools">
        <pl-select
          label="Project"
          value={projectId}
          onpl-change={(e) => onProject(e.detail.value)}
        >
          <pl-option value="">All projects</pl-option>
          {projects.map((p) => (
            <pl-option key={p.id} value={p.id}>
              {p.name}
            </pl-option>
          ))}
        </pl-select>
        <pl-select
          label="Show work"
          value={filter}
          onpl-change={(e) => {
            setCursors([]);
            setSavedTask(undefined);
            setPage(undefined);
            setFilter(e.detail.value);
          }}
        >
          <pl-option value="open">Open work</pl-option>
          {Object.entries(states).map(([v, label]) => (
            <pl-option key={v} value={v}>
              {label}
            </pl-option>
          ))}
          <pl-option value="history">Activity history</pl-option>
        </pl-select>
        <pl-button type="button" onClick={() => setRefresh((n) => n + 1)}>
          Refresh
        </pl-button>
      </div>
      {error && (
        <p className="error" role="alert">
          {error}
          {page ? " Showing previous results." : ""}
        </p>
      )}
      {toggleError && (
        <p role="alert" className="error">
          {toggleError}
        </p>
      )}
      {savedTask && (
        <p role="status" className="notice">
          Saved · {savedTask.title} · {states[savedTask.status]}
        </p>
      )}
      {activityError && (
        <p role="alert">
          Agent activity unavailable. Work is shown separately.
        </p>
      )}
      {activity?.enabled === false && (
        <p className="quiet">
          Agent activity is off. Enable it in Project settings.
        </p>
      )}
      {activity?.enabled && (
        <>
          {activity.warnings.map((w) => (
            <pl-collapsible key={w.tool} className="notice">
              <span slot="trigger">{w.message}</span>
              <small>Evidence · {w.eventIds.join(", ")}</small>
            </pl-collapsible>
          ))}
          <pl-collapsible className="work-events">
            <span slot="trigger">
              Recent agent activity ({activity.events.length})
            </span>
            {activity.events.map((e) => (
              <p key={e.id}>
                <b>{e.agent}</b> · {e.kind.replaceAll("_", " ")} {e.tool} ·{" "}
                {new Date(e.occurredAt).toLocaleString("en")}
                <br />
                <small>
                  Session {e.sessionId} · {e.id}
                </small>
              </p>
            ))}
          </pl-collapsible>
        </>
      )}
      {!page && !error && <p role="status">Loading work…</p>}
      {page?.items.length === 0 && (
        <div className="empty">
          <h2>No matching work</h2>
          <p>
            {projects.length
              ? "Create a task or choose another view."
              : "Create a project to start tracking work."}
          </p>
        </div>
      )}
      {page?.items.map((t) => renderTask(t))}
      <div className="work-tools">
        {cursor && (
          <pl-button
            type="button"
            onClick={() => {
              setPage(undefined);
              setCursors((c) => c.slice(0, -1));
            }}
          >
            Previous
          </pl-button>
        )}
        {next && (
          <pl-button
            type="button"
            onClick={() => {
              setPage(undefined);
              setCursors((c) => [...c, next]);
            }}
          >
            Next
          </pl-button>
        )}
      </div>
      {edit && (
        <EditTask
          projects={projects}
          projectId={projectId}
          task={edit === "new" ? undefined : edit}
          onClose={(saved) => {
            setEdit(undefined);
            if (saved) onSaved(saved);
          }}
        />
      )}
    </section>
  );
}

type BriefRecord = {
  id: string;
  title: string;
  type: string;
  authority: string;
  applicability: string;
  preview: string;
};
type Guidance = {
  records: BriefRecord[];
  sections: { currentState?: string };
  truncation: { recordsOmitted: number };
};
export function Overview({
  projectId,
  onWork,
  onInspect,
}: {
  projectId?: string;
  onWork: () => void;
  onInspect: (id: string) => void;
}) {
  const [work, setWork] = useState<Page>();
  const [guidance, setGuidance] = useState<Guidance>();
  const [error, setError] = useState("");
  useEffect(() => {
    let current = true;
    let loading = false;
    const query = new URLSearchParams({
      status: "open",
      limit: "4",
      compact: "true",
    });
    if (projectId) query.set("projectId", projectId);
    async function load() {
      if (loading) return;
      loading = true;
      try {
        const open = await api<Page>(`/work?${query}`);
        if (!current) return;
        setWork(open);
        if (projectId) {
          const result = await api<Guidance>(
            `/projects/${encodedId(projectId)}/context?version=2&maxChars=8192`,
          );
          if (!current) return;
          setGuidance(result);
        }
        setError("");
      } catch {
        if (current)
          setError(
            "Overview unavailable. Open work or search memory for the latest information.",
          );
      } finally {
        loading = false;
      }
    }
    void load();
    window.addEventListener("focus", load);
    return () => {
      current = false;
      window.removeEventListener("focus", load);
    };
  }, [projectId]);
  const guidanceItems = guidance?.records
    .filter(
      (r) =>
        r.applicability === "current" &&
        ["decision", "adr", "business_decision", "constraint"].includes(r.type),
    )
    .slice(0, 3);
  const state = guidance?.records.find(
    (r) => r.id === guidance.sections.currentState,
  );
  if (error) return <p className="quiet">{error}</p>;
  if (!work || (!work.items.length && !state && !guidanceItems?.length))
    return null;
  return (
    <section aria-label="Overview" className="overview">
      {work.items.length > 0 && (
        <div>
          <h2 className="overview-title">Open work</h2>
          {work.items.map((t) => (
            <button
              type="button"
              className="brief-row"
              key={t.id}
              onClick={onWork}
            >
              <small data-status={t.status}>
                {states[t.status]} · {t.owner || "Unassigned"}
              </small>
              <strong>
                {t.title}
                {t.truncatedFields?.includes("title") ? "…" : ""}
              </strong>
              {(t.blocker || t.nextAction) && (
                <span className="brief-preview">
                  {t.blocker || t.nextAction}
                </span>
              )}
            </button>
          ))}

          <pl-button type="button" variant="ghost" onClick={onWork}>
            {work.nextCursor ? "View all work" : "Manage work"}
          </pl-button>
        </div>
      )}
      {(state || Boolean(guidanceItems?.length)) && (
        <div>
          <h2 className="overview-title">Current guidance</h2>
          {state && (
            <button
              type="button"
              className="brief-row"
              onClick={() => onInspect(state.id)}
            >
              <small>Latest project update · {state.authority}</small>
              <strong>{state.title}</strong>
              <span className="brief-preview">{state.preview}</span>
            </button>
          )}
          {guidanceItems?.map((r) => (
            <button
              type="button"
              key={r.id}
              className="brief-row"
              onClick={() => onInspect(r.id)}
            >
              <small>
                {r.type === "constraint" ? "Constraint" : "Decision"} ·{" "}
                {r.authority}
              </small>
              <strong>{r.title}</strong>
            </button>
          ))}

          {Boolean(guidance?.truncation.recordsOmitted) && (
            <small>Showing a selection. Search the full history below.</small>
          )}
        </div>
      )}
    </section>
  );
}
