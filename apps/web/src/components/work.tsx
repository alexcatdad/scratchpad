import { useEffect, useState } from "react";
import { api, type Project } from "../lib/api";
import { encodedId } from "../lib/opaque-id";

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

function Subtasks({
  parent,
  render,
}: {
  parent: Task;
  render: (task: Task) => React.ReactNode;
}) {
  const [open, setOpen] = useState(false);
  const [page, setPage] = useState<Page>();
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const [limit, setLimit] = useState(30);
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
  return (
    <div className="subtasks">
      <pl-button
        type="button"
        variant="ghost"
        role="button"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      >
        {`${done}/${total} subtasks`}
      </pl-button>
      {open && (
        <div className="subtasks-body">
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
  const [filter, setFilter] = useState("open");
  const [activity, setActivity] = useState<Activity>();
  const [activityError, setActivityError] = useState(false);
  const [page, setPage] = useState<Page>();
  const [error, setError] = useState("");
  const [refresh, setRefresh] = useState(0);
  const [cursors, setCursors] = useState<string[]>([]);
  const cursor = cursors.at(-1);
  // biome-ignore lint/correctness/useExhaustiveDependencies: refresh explicitly invalidates this page on manual reload.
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
  function renderTask(t: Task, nested = false): React.ReactNode {
    return (
      <article
        className={nested ? "work-child" : "work-item"}
        key={filter === "history" ? `${t.id}-${t.version}` : t.id}
      >
        <div className="work-tools">
          <pl-checkbox
            size="lg"
            aria-label={t.title}
            checked={t.status === "done"}
            disabled
          />
          {t.parentId && !nested && <small>Subtask</small>}
          <strong data-status={t.status}>{states[t.status]}</strong>
          <span>{t.owner || "Unassigned"}</span>
          <small>{t.branch}</small>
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

        {!nested && (t.subtaskCount ?? 0) > 0 && filter === "open" && (
          <Subtasks parent={t} render={(child) => renderTask(child, true)} />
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
          <p>Agents update tasks and subtasks here.</p>
        </div>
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
              ? "Try another view or check back when an agent adds work."
              : "No projects are tracking work yet."}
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
            {work.nextCursor ? "View all work" : "View work"}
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
