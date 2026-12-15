import { createRoute } from "@tanstack/react-router";
import { useCallback, useEffect, useRef, useState } from "react";
import { AuthScreen } from "../components/auth";
import { Capture } from "../components/capture";
import { Insights } from "../components/insights";
import { Mark } from "../components/mark";
import { MemoryFilters } from "../components/memory-filters";
import { NavIcon } from "../components/nav-icon";
import { Projects } from "../components/projects";
import { type Detail, RecordDetail } from "../components/record-detail";
import { Settings } from "../components/settings";
import { Overview, Work } from "../components/work";
import {
  type About,
  api,
  githubSignInError,
  label,
  type MemoryRecord,
  type Project,
  post,
} from "../lib/api";
import {
  type DashboardSearch,
  dashboardSearch,
  filterNames,
  recordParams,
  recordPreview,
  type View,
  views,
} from "../lib/dashboard";
import { encodedId } from "../lib/opaque-id";
import { Route as rootRoute } from "./__root";
export const Route = createRoute({
  getParentRoute: () => rootRoute,
  path: "/",
  component: Dashboard,
  validateSearch: dashboardSearch,
});
function Dashboard() {
  const search = Route.useSearch();
  const navigate = Route.useNavigate();
  const tab = search.view ?? "Memory";
  const recordId = search.recordId;
  const authenticationError = githubSignInError(search.authError);
  const [status, setStatus] = useState<{
    initialized: boolean;
    authenticated: boolean;
    githubConfigured: boolean;
  } | null>(null);
  const [projects, setProjects] = useState<Project[]>([]);
  const [about, setAbout] = useState<About | null>(null);
  const [records, setRecords] = useState<MemoryRecord[]>([]);
  const [detail, setDetail] = useState<Detail | null>(null);
  const [detailError, setDetailError] = useState("");
  const [menuOpen, setMenuOpen] = useState(false);
  const [capture, setCapture] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [loading, setLoading] = useState(false);
  const [cursor, setCursor] = useState<string | null>(null);
  const recordRequest = useRef(0);
  const detailRequest = useRef(0);
  const resultScroll = useRef(0);
  const lastRow = useRef<HTMLButtonElement | null>(null);
  const hadDetail = useRef(false);
  const params = recordParams(search).toString();
  const authenticate = useCallback(
    async () => setStatus(await api("/auth/status")),
    [],
  );
  const loadProjects = useCallback(async () => {
    setProjects((await api<{ projects: Project[] }>("/projects")).projects);
  }, []);
  const loadRecords = useCallback(
    async (next?: string) => {
      const request = ++recordRequest.current;
      setLoading(true);
      setError("");
      try {
        const query = new URLSearchParams(params);
        if (next) query.set("cursor", next);
        const data = await api<{
          records: MemoryRecord[];
          nextCursor: string | null;
        }>(`/records?${query}`);
        if (request !== recordRequest.current) return;
        setRecords((previous) =>
          next ? [...previous, ...data.records] : data.records,
        );
        setCursor(data.nextCursor);
      } catch (reason) {
        if (request === recordRequest.current)
          setError(
            reason instanceof Error
              ? reason.message
              : "Could not load records.",
          );
      } finally {
        if (request === recordRequest.current) setLoading(false);
      }
    },
    [params],
  );
  const loadDetail = useCallback(async () => {
    const request = ++detailRequest.current;
    if (!recordId) {
      setDetail(null);
      return;
    }
    setDetailError("");
    try {
      const data = await api<Detail>(`/records/${encodedId(recordId)}`);
      if (request === detailRequest.current) setDetail(data);
    } catch (reason) {
      if (request === detailRequest.current)
        setDetailError(
          reason instanceof Error ? reason.message : "Could not open record.",
        );
    }
  }, [recordId]);
  const update = (patch: DashboardSearch) =>
    void navigate({
      search: (previous) => ({ ...previous, ...patch }),
      resetScroll: false,
    });
  const changeTab = (view: View) => {
    setNotice("");
    update({ view, recordId: undefined, section: undefined });
    window.scrollTo(0, 0);
  };
  const inspect = (id: string) => {
    if (!recordId) resultScroll.current = window.scrollY;
    update({ recordId: id });
  };
  const applyFilters = (next: DashboardSearch) => {
    const cleared = Object.fromEntries(
      filterNames.map((name) => [name, undefined]),
    );
    update({ ...cleared, ...next, view: "Memory", recordId: undefined });
    resultScroll.current = 0;
  };
  useEffect(() => {
    void authenticate().catch((e: Error) => setError(e.message));
  }, [authenticate]);
  useEffect(() => {
    if (status?.authenticated)
      void loadProjects().catch((e: Error) => setError(e.message));
  }, [status?.authenticated, loadProjects]);
  useEffect(() => {
    // Older servers have no /about; the version is informational only.
    if (status?.authenticated)
      void api<About>("/about")
        .then(setAbout)
        .catch(() => setAbout(null));
  }, [status?.authenticated]);
  useEffect(() => {
    if (status?.authenticated) {
      setRecords([]);
      void loadRecords();
    }
    return () => {
      recordRequest.current++;
    };
  }, [status?.authenticated, loadRecords]);
  useEffect(() => {
    setDetail(null);
    if (status?.authenticated) void loadDetail();
    return () => {
      detailRequest.current++;
    };
  }, [status?.authenticated, loadDetail]);
  useEffect(() => {
    if (recordId) {
      hadDetail.current = true;
      window.scrollTo(0, 0);
    } else if (hadDetail.current) {
      hadDetail.current = false;
      window.scrollTo(0, resultScroll.current);
      lastRow.current?.focus({ preventScroll: true });
    }
  }, [recordId]);

  if (!status)
    return (
      <main className="auth-page">
        <div>
          <h1>Scratchpad</h1>
          <p role="status">{error || "Opening your memory…"}</p>
          {error && (
            <pl-button
              type="button"
              onClick={() =>
                void authenticate().catch((e: Error) => setError(e.message))
              }
            >
              Retry
            </pl-button>
          )}
        </div>
      </main>
    );
  if (!status.authenticated)
    return (
      <AuthScreen
        initialized={status.initialized}
        githubConfigured={status.githubConfigured}
        initialError={authenticationError}
        onAuthenticated={() => void authenticate()}
      />
    );
  const selectedProject = projects.find((p) => p.id === search.projectId);
  return (
    <div className="app-shell">
      <a className="skip-link" href="#main-content">
        Skip to content
      </a>
      <aside className="sidebar" data-expanded={menuOpen}>
        <a href="/" className="wordmark">
          <Mark />
          Scratchpad
        </a>
        <pl-button
          className="mobile-menu"
          size="sm"
          aria-label={
            menuOpen
              ? "Done, hide additional navigation"
              : "More navigation options"
          }
          onClick={() => setMenuOpen(!menuOpen)}
        >
          {menuOpen ? "Done" : "More"}
        </pl-button>
        <nav className="destinations" aria-label="Main navigation">
          {views.map((name) => (
            <pl-sidebar-item
              key={name}
              selected={tab === name}
              onClick={() => {
                setMenuOpen(false);
                changeTab(name);
              }}
            >
              <span slot="icon">
                <NavIcon name={name} />
              </span>
              {name}
            </pl-sidebar-item>
          ))}
        </nav>
        {projects.length > 0 && (
          <nav className="sidebar-projects" aria-label="Projects">
            <h2>Projects</h2>
            {projects.map((project) => (
              <pl-sidebar-item
                key={project.id}
                selected={
                  (tab === "Work" || tab === "Memory") &&
                  search.projectId === project.id
                }
                onClick={() => {
                  setMenuOpen(false);
                  tab === "Work"
                    ? update({ projectId: project.id })
                    : applyFilters({ projectId: project.id });
                }}
              >
                <span slot="icon" aria-hidden="true">
                  #
                </span>
                {project.name}
              </pl-sidebar-item>
            ))}
          </nav>
        )}
        <div className="sidebar-bottom">
          {about && (
            <span className="server-version">
              Server {about.version}
              {about.commit ? ` · ${about.commit}` : ""}
            </span>
          )}
          <pl-sidebar-item href="https://alexcatdad.github.io/scratchpad/">
            <span slot="icon">
              <NavIcon name="Documentation" />
            </span>
            Documentation
          </pl-sidebar-item>
          <pl-sidebar-item
            action
            onClick={() =>
              void api("/auth/logout", post({}))
                .then(authenticate)
                .catch((e: Error) => setError(e.message))
            }
          >
            <span slot="icon">
              <NavIcon name="Sign out" />
            </span>
            Sign out
          </pl-sidebar-item>
        </div>
      </aside>
      <main className="main-pane" id="main-content">
        {authenticationError && (
          <p role="alert" className="error">
            {authenticationError}
          </p>
        )}
        {notice && (
          <p role="status" className="notice">
            {notice}
          </p>
        )}
        {recordId ? (
          <>
            <div className="reader-toolbar">
              <pl-button
                type="button"
                onClick={() => update({ recordId: undefined })}
              >
                <span aria-hidden="true">← </span>Back to{" "}
                {tab === "Memory" ? "results" : tab.toLowerCase()}
              </pl-button>
              <pl-button
                variant="primary"
                type="button"
                onClick={() => setCapture(true)}
              >
                New record
              </pl-button>
            </div>
            {detailError ? (
              <div role="alert" className="error">
                <p>{detailError}</p>
                <pl-button type="button" onClick={() => void loadDetail()}>
                  Retry opening record
                </pl-button>
              </div>
            ) : detail ? (
              <RecordDetail
                key={detail.record.id}
                detail={detail}
                projectName={
                  projects.find((p) => p.id === detail.record.projectId)?.name
                }
                onNavigate={inspect}
                onChanged={() => {
                  void loadDetail();
                  void loadRecords();
                }}
              />
            ) : (
              <p role="status">Opening record…</p>
            )}
          </>
        ) : null}
        <div hidden={Boolean(recordId)}>
          {tab === "Work" ? (
            <Work
              key={search.projectId ?? ""}
              projects={projects}
              projectId={search.projectId ?? ""}
              onProject={(id) => update({ projectId: id || undefined })}
              onMemory={(projectId) => applyFilters({ projectId })}
            />
          ) : tab === "Projects" ? (
            <Projects
              projects={projects}
              onChanged={() => void loadProjects()}
              onInspect={inspect}
              onOpen={(id) => applyFilters({ projectId: id })}
            />
          ) : tab === "Insights" ? (
            <Insights
              key={search.projectId ?? ""}
              projects={projects}
              projectId={search.projectId ?? ""}
              onProjectChange={(projectId) =>
                update({ projectId: projectId || undefined })
              }
              section={search.section}
              onSectionChange={(section) => update({ section })}
              onSettings={() => update({ view: "Settings", section: "ai" })}
              onInspect={inspect}
            />
          ) : tab === "Settings" ? (
            <Settings
              projects={projects}
              section={search.section}
              onSectionChange={(section) => update({ section })}
              onImported={() => {
                void loadProjects();
                void loadRecords();
              }}
            />
          ) : (
            <>
              <header className="page-heading">
                <div>
                  <h1>Project memory</h1>
                  <p>
                    {selectedProject
                      ? selectedProject.name
                      : "Decisions, findings, and the reasons behind your work."}
                  </p>
                </div>
                <pl-button
                  variant="primary"
                  type="button"
                  onClick={() =>
                    projects.length ? setCapture(true) : changeTab("Projects")
                  }
                >
                  New record
                </pl-button>
              </header>
              {!recordId &&
                !loading &&
                !filterNames.some((n) => n !== "projectId" && search[n]) && (
                  <Overview
                    key={search.projectId ?? ""}
                    projectId={search.projectId}
                    onWork={() => changeTab("Work")}
                    onInspect={inspect}
                  />
                )}
              <MemoryFilters
                key={`${params}:${projects.map((project) => project.id).join(",")}`}
                projects={projects}
                search={search}
                onApply={applyFilters}
              />
              <div className="results-toolbar">
                <span role="status">
                  {loading
                    ? "Loading records…"
                    : `${records.length}${cursor ? "+" : ""} records${selectedProject ? ` in ${selectedProject.name}` : ""}`}
                </span>
                <pl-button
                  type="button"
                  variant="ghost"
                  onClick={() =>
                    update({ view: "Insights", section: "search" })
                  }
                >
                  Search by meaning (AI)
                </pl-button>
              </div>
              {error && (
                <div role="alert" className="error">
                  <p>{error}</p>
                  <pl-button
                    type="button"
                    onClick={() => {
                      void loadProjects().catch((e: Error) =>
                        setError(e.message),
                      );
                      void loadRecords();
                    }}
                  >
                    Retry
                  </pl-button>
                </div>
              )}
              <section
                className="records"
                aria-label="Records"
                aria-busy={loading}
              >
                {records.map((record) => (
                  <button
                    key={record.id}
                    type="button"
                    className="memory-row"
                    onClick={(event) => {
                      lastRow.current = event.currentTarget;
                      inspect(record.id);
                    }}
                  >
                    <span className="record-meta">
                      <pl-badge>{label(record.type)}</pl-badge>
                      <span className="project-name">
                        {projects.find((p) => p.id === record.projectId)
                          ?.name ?? "Project"}
                      </span>
                      <span>{label(record.authority)}</span>
                      <span className="record-date">
                        {new Date(record.recordedAt).toLocaleDateString("en", {
                          month: "short",
                          day: "numeric",
                          year: "numeric",
                        })}
                      </span>
                    </span>
                    <strong>
                      {record.metadata?.displayTitle || record.title}
                    </strong>
                    <small>{recordPreview(record)}</small>
                    {record.metadata?.tags?.length ? (
                      <span className="record-tags">
                        {record.metadata.tags.map((tag) => (
                          <span key={tag}>#{tag}</span>
                        ))}
                      </span>
                    ) : null}
                  </button>
                ))}
                {!records.length && !loading && !error && (
                  <div className="empty">
                    <h2>
                      {filterNames.some((name) => search[name])
                        ? "No matching records."
                        : "Your next session starts here."}
                    </h2>
                    <p>
                      {filterNames.some((name) => search[name])
                        ? "Try another search, or clear your filters to see all records."
                        : "Capture a decision, finding, or question worth remembering."}
                    </p>
                    {filterNames.some((name) => search[name]) && (
                      <pl-button type="button" onClick={() => applyFilters({})}>
                        Show all records
                      </pl-button>
                    )}
                  </div>
                )}
                {cursor && (
                  <pl-button
                    className="load-more"
                    type="button"
                    disabled={loading}
                    onClick={() => void loadRecords(cursor)}
                  >
                    {loading ? "Loading…" : "Load more"}
                  </pl-button>
                )}
              </section>
            </>
          )}
        </div>
        {capture && (
          <Capture
            projects={projects}
            initialProjectId={detail?.record.projectId ?? search.projectId}
            onClose={() => setCapture(false)}
            onSaved={(projectId) => {
              setCapture(false);
              setNotice("Record saved.");
              void loadRecords();
              applyFilters({ projectId });
            }}
          />
        )}
      </main>
    </div>
  );
}
