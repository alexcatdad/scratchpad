import { useCallback, useEffect, useRef, useState } from "react";
import { api, label, type MemoryRecord, type Project, post } from "../lib/api";
import { encodedId } from "../lib/opaque-id";

import { RecordContent } from "./record-content";

type Job = {
  id: string;
  version: number;
  type: string;
  status: string;
  attempts: number;
  lastError?: string;
  warnings?: { code: string; kind: string; count: number }[];
  createdAt: string;
  runAfter?: string;
};
type Suggestion = {
  id: string;
  title?: string;
  kind: string;
  status?: string;
  version: number;
  sourceRecordIds: string[];
  projectId?: string;
  content: Record<string, unknown>;
  generator?: { provider?: string; model?: string };
  createdAt: string;
};
type SemanticResult = { record: MemoryRecord; score: number };

function readable(value: unknown): string {
  if (typeof value === "string") return value;
  if (Array.isArray(value))
    return value.map(readable).filter(Boolean).join("\n");
  if (value && typeof value === "object")
    return Object.entries(value)
      .map(([name, item]) => `${label(name)}: ${readable(item)}`)
      .join("\n");
  return value == null ? "" : String(value);
}
function download(suggestion: Suggestion) {
  const markdown = String(suggestion.content.markdown ?? "");
  const url = URL.createObjectURL(
    new Blob([markdown], { type: "text/markdown;charset=utf-8" }),
  );
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = `scratchpad-${suggestion.kind}-${suggestion.id}.md`;
  anchor.click();
  URL.revokeObjectURL(url);
}

export function Insights({
  initialQuery = "",
  projects,
  projectId,
  onProjectChange,
  section,
  onSectionChange,
  onSettings,
  onInspect,
}: {
  initialQuery?: string;
  projects: Project[];
  projectId: string;
  onProjectChange: (id: string) => void;
  section?: string;
  onSectionChange: (section: string) => void;
  onSettings: () => void;
  onInspect: (id: string) => void;
}) {
  const sections = [
    ["review", "Suggestions"],
    ["search", "Meaning search"],
    ["documents", "Documents"],
    ["jobs", "Background jobs"],
  ] as const;
  const selected = sections.some(([key]) => key === section)
    ? section
    : "review";
  const [showAllJobs, setShowAllJobs] = useState(false);
  const [aiEnabled, setAiEnabled] = useState(false);
  const [suggestions, setSuggestions] = useState<Suggestion[]>([]);
  const [suggestionCursor, setSuggestionCursor] = useState("");
  const [nextSuggestionCursor, setNextSuggestionCursor] = useState<string>();
  const [jobs, setJobs] = useState<Job[]>([]);
  const [jobCursor, setJobCursor] = useState("");
  const [nextJobCursor, setNextJobCursor] = useState<string>();
  const [jobsLoading, setJobsLoading] = useState(false);
  const [hasActiveJobs, setHasActiveJobs] = useState(false);
  const [results, setResults] = useState<SemanticResult[]>([]);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const [exportKind, setExportKind] = useState("handoff");
  const requestSequence = useRef(0);
  const participating = projects.filter(
    (project) =>
      project.settings.aiProcessing &&
      (projectId
        ? project.id === projectId
        : project.settings.crossProjectAnalysis),
  );
  const refresh = useCallback(async () => {
    const sequence = ++requestSequence.current;
    const params = new URLSearchParams(
      projectId ? { projectId } : { crossProject: "true" },
    );
    params.set("limit", "100");
    if (suggestionCursor) params.set("cursor", suggestionCursor);
    const jobParams = new URLSearchParams({ limit: "100" });
    if (jobCursor) jobParams.set("cursor", jobCursor);
    setJobsLoading(true);
    try {
      const [artifacts, queued, config] = await Promise.all([
        api<{
          suggestions: Suggestion[];
          nextCursor?: string;
          hasMore?: boolean;
        }>(`/suggestions?${params}`),
        api<{ jobs: Job[]; nextCursor?: string; hasActive?: boolean }>(
          `/ai/jobs?${jobParams}`,
        ),
        api<{ enabled: boolean }>("/ai/settings"),
      ]);
      if (sequence !== requestSequence.current) return;
      setAiEnabled(config.enabled);
      setSuggestions(artifacts.suggestions);
      setNextSuggestionCursor(
        artifacts.hasMore === true ? artifacts.nextCursor : undefined,
      );
      setJobs(queued.jobs);
      setNextJobCursor(queued.nextCursor);
      setHasActiveJobs(
        queued.hasActive ??
          queued.jobs.some((job) => ["queued", "running"].includes(job.status)),
      );
    } finally {
      if (sequence === requestSequence.current) setJobsLoading(false);
    }
  }, [projectId, jobCursor, suggestionCursor]);
  useEffect(() => {
    void refresh().catch((reason: Error) => setError(reason.message));
    return () => {
      requestSequence.current++;
    };
  }, [refresh]);
  useEffect(() => {
    if (!hasActiveJobs) return;
    const timer = setInterval(
      () => void refresh().catch((reason: Error) => setError(reason.message)),
      4000,
    );
    return () => clearInterval(timer);
  }, [hasActiveJobs, refresh]);
  async function perform(work: () => Promise<void>) {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await work();
    } catch (reason) {
      setError(
        reason instanceof Error ? reason.message : "Could not process memory.",
      );
    } finally {
      setBusy(false);
    }
  }
  const scope = projectId
    ? { projectId }
    : {
        projectIds: participating.map((project) => project.id),
        crossProject: true,
      };
  async function enqueue(type: string) {
    await api("/ai/jobs", post({ type, ...scope }));
    setNotice(
      `${type === "embed" ? "Embedding" : "Analysis"} job queued. You can keep browsing while it runs.`,
    );
    await refresh();
  }
  return (
    <section>
      <header className="page-heading">
        <div>
          <h1>Insights</h1>
          <p>
            Find connections, review suggestions, and prepare your next handoff.
          </p>
        </div>
        <pl-button
          type="button"
          disabled={busy}
          onClick={() => void perform(refresh)}
        >
          Refresh insights
        </pl-button>
      </header>
      {error && (
        <p role="alert" className="error">
          {error}
        </p>
      )}
      {notice && <p role="status">{notice}</p>}
      <nav className="section-nav" aria-label="Insights sections">
        {sections.map(([key, name]) => (
          <pl-button
            type="button"
            key={key}
            variant={selected === key ? "primary" : "ghost"}
            size="sm"
            aria-current={selected === key ? "page" : undefined}
            onClick={() => {
              setNotice("");
              onSectionChange(key);
            }}
          >
            {name}
          </pl-button>
        ))}
      </nav>
      {!aiEnabled && (
        <p className="notice">
          AI is disabled. Browsing and exact search still work.{" "}
          <pl-button type="button" onClick={onSettings}>
            Configure AI provider
          </pl-button>
        </p>
      )}
      <section className="insight-scope">
        <pl-select
          value={projectId}
          onpl-change={(event) => {
            setNotice("");
            setError("");
            onProjectChange(event.detail.value);
          }}
        >
          <span slot="label">Insight project</span>
          <pl-option value="">Across participating projects</pl-option>
          {projects.map((project) => (
            <pl-option key={project.id} value={project.id}>
              {project.name}
            </pl-option>
          ))}
        </pl-select>
        <p className="quiet">
          {projectId
            ? "This project must allow AI processing in its project settings."
            : "Only projects allowing both AI processing and cross-project analysis participate."}{" "}
          {participating.length} participating{" "}
          {participating.length === 1 ? "project" : "projects"}.
        </p>
        <div className="action-row" hidden={selected !== "review"}>
          <pl-button
            type="button"
            disabled={busy || !aiEnabled || !participating.length}
            onClick={() => void perform(() => enqueue("analyze"))}
          >
            Analyze memory
          </pl-button>
        </div>
      </section>
      <section className="settings-section" hidden={selected !== "search"}>
        <h2>Search by meaning</h2>
        <p>
          Semantic results are derived matches. Your exact search in Memory
          remains available without AI.
        </p>
        <form
          onSubmit={(event) => {
            event.preventDefault();
            const query = String(
              new FormData(event.currentTarget).get("query"),
            );
            void perform(async () => {
              const result = await api<{
                results: SemanticResult[];
                indexRequired?: boolean;
                indexCoverage?: string;
              }>("/search/semantic", post({ ...scope, query, limit: 20 }));
              setResults(result.results);
              setNotice(
                result.indexRequired
                  ? "Build embeddings for this scope with the current model before searching by meaning."
                  : `Found ${result.results.length} semantic matches.${result.indexCoverage === "incomplete" ? " Some records have no current embedding and were excluded." : ""}`,
              );
            });
          }}
        >
          <pl-input
            name="query"
            value={initialQuery}
            placeholder="Why was a project paused?"
            required
            maxlength="10000"
          >
            Meaning to search for
          </pl-input>
          <pl-button
            type="submit"
            disabled={busy || !aiEnabled || !participating.length}
          >
            Search by meaning
          </pl-button>
        </form>
        <pl-collapsible>
          <span slot="trigger">Search index</span>
          <p>
            Build or refresh the index after changing the embedding model. This
            sends eligible records to your configured provider.
          </p>
          <pl-button
            type="button"
            disabled={busy || !aiEnabled || !participating.length}
            onClick={() => void perform(() => enqueue("embed"))}
          >
            Build embeddings
          </pl-button>
        </pl-collapsible>
        {results.map(({ record, score }) => (
          <article className="insight-card" key={record.id}>
            <pl-button type="button" onClick={() => onInspect(record.id)}>
              {record.title}
            </pl-button>
            <small>
              {
                projects.find((project) => project.id === record.projectId)
                  ?.name
              }{" "}
              · Similarity {score.toFixed(3)}
            </small>
            <RecordContent value={record.content} />
          </article>
        ))}
      </section>
      <section className="settings-section" hidden={selected !== "documents"}>
        <h2>Prepare a document</h2>
        <p>
          Generated documents stay private here. Download one when you choose to
          share it, and review its sources first.
        </p>
        <div className="action-row">
          <pl-select
            value={exportKind}
            onpl-change={(event) => setExportKind(event.detail.value)}
          >
            <span slot="label">Document kind</span>
            <pl-option value="handoff">Project handoff</pl-option>
            <pl-option value="architecture">Architecture summary</pl-option>
            <pl-option value="decisions">Decision report</pl-option>
            <pl-option value="client_history">Client-facing history</pl-option>
            <pl-option value="adr">ADR export</pl-option>
          </pl-select>
          <pl-button
            type="button"
            disabled={busy || !aiEnabled || !projectId || !participating.length}
            onClick={() =>
              void perform(async () => {
                await api(
                  "/summaries/export",
                  post({ projectId, format: exportKind }),
                );
                setNotice(
                  "Document generation queued. Review the generated document below when it completes.",
                );
                await refresh();
              })
            }
          >
            Generate document
          </pl-button>
        </div>
        {!projectId && <small>Select one project to prepare a document.</small>}
      </section>
      <section
        aria-label="AI suggestions"
        hidden={selected !== "review" && selected !== "documents"}
      >
        <h2>Suggestions and documents</h2>
        <p className="quiet">
          AI output is derived knowledge. Accepting suggestions adds audited
          curation and preserves every original capture.
        </p>
        {!suggestions.length && (
          <p>
            No derived artifacts for this scope yet. Enable AI for a project and
            run analysis to get started.
          </p>
        )}
        {(suggestionCursor || nextSuggestionCursor) && (
          <nav className="action-row" aria-label="Suggestion pages">
            {suggestionCursor && (
              <pl-button
                type="button"
                disabled={busy || jobsLoading}
                onClick={() => setSuggestionCursor("")}
              >
                Latest suggestions
              </pl-button>
            )}
            {nextSuggestionCursor && (
              <pl-button
                type="button"
                disabled={busy || jobsLoading}
                onClick={() => setSuggestionCursor(nextSuggestionCursor)}
              >
                Older suggestions
              </pl-button>
            )}
          </nav>
        )}
        {suggestions
          .filter(
            (suggestion) =>
              selected !== "documents" || suggestion.kind === "export",
          )
          .map((suggestion) => (
            <article className="insight-card" key={suggestion.id}>
              <div className="action-row">
                <pl-badge>{label(suggestion.kind)}</pl-badge>
                <span>{label(suggestion.status ?? "suggested")}</span>
              </div>
              <h3>
                {String(
                  suggestion.title ??
                    suggestion.content.title ??
                    label(suggestion.kind),
                )}
              </h3>
              <RecordContent value={readable(suggestion.content)} />
              <small>
                Generated {new Date(suggestion.createdAt).toLocaleString("en")}{" "}
                · {suggestion.generator?.model ?? "Derived analysis"}
              </small>
              <div className="source-links">
                {suggestion.sourceRecordIds.map((id) => (
                  <pl-button
                    type="button"
                    key={id}
                    onClick={() => onInspect(id)}
                  >
                    Source {id.slice(-8)}
                  </pl-button>
                ))}
              </div>
              <div className="action-row">
                {(!suggestion.status ||
                  ["suggested", "pending"].includes(suggestion.status)) &&
                  ["accept", "reject"].map((action) => (
                    <pl-button
                      key={action}
                      type="button"
                      disabled={busy}
                      onClick={() =>
                        void perform(async () => {
                          await api(
                            `/suggestions/${encodedId(suggestion.id)}/${action}`,
                            post({ expectedVersion: suggestion.version }),
                          );
                          await refresh();
                          setNotice(
                            action === "accept"
                              ? "Suggestion accepted with an audit entry."
                              : "Suggestion rejected.",
                          );
                        })
                      }
                    >
                      {action === "accept"
                        ? "Accept suggestion"
                        : "Reject suggestion"}
                    </pl-button>
                  ))}
                {typeof suggestion.content.markdown === "string" && (
                  <pl-button type="button" onClick={() => download(suggestion)}>
                    Download Markdown
                  </pl-button>
                )}
              </div>
            </article>
          ))}
      </section>
      <section
        className="settings-section"
        hidden={selected !== "jobs"}
        aria-busy={jobsLoading}
      >
        <h2>Background jobs</h2>
        <p>
          {jobs.filter((job) => job.status === "failed").length} failed ·{" "}
          {
            jobs.filter((job) => ["queued", "running"].includes(job.status))
              .length
          }{" "}
          active · {jobs.length} recent jobs across projects.
        </p>
        {jobs.some((job) => job.status === "failed") && (
          <p className="notice">
            Check the saved provider connection and project permissions before
            retrying.{" "}
            <pl-button type="button" onClick={onSettings}>
              Check AI settings
            </pl-button>
          </p>
        )}
        {!jobs.length && (
          <p>{jobCursor ? "No jobs on this page." : "No jobs queued yet."}</p>
        )}
        {(jobCursor || nextJobCursor) && (
          <nav className="action-row" aria-label="Job pages">
            {jobCursor && (
              <pl-button
                type="button"
                disabled={busy || jobsLoading}
                onClick={() => setJobCursor("")}
              >
                Latest jobs
              </pl-button>
            )}
            {nextJobCursor && (
              <pl-button
                type="button"
                disabled={busy || jobsLoading}
                onClick={() => setJobCursor(nextJobCursor)}
              >
                Older jobs
              </pl-button>
            )}
          </nav>
        )}
        <ul className="job-list">
          {(showAllJobs ? jobs : jobs.slice(0, 10)).map((job) => (
            <li key={job.id}>
              <strong>{label(job.type)}</strong>
              <small>{new Date(job.createdAt).toLocaleString("en")}</small>
              <span>
                {label(job.status)} · Attempt {job.attempts}
              </span>
              {job.lastError && <p className="error">{job.lastError}</p>}
              {job.warnings?.map((warning) => (
                <p key={`${warning.code}-${warning.kind}`}>
                  Skipped {warning.count} {label(warning.kind).toLowerCase()}
                  {warning.count === 1 ? " suggestion" : " suggestions"}:
                  insufficient supporting evidence.
                </p>
              ))}
              {job.status === "failed" && (
                <pl-button
                  type="button"
                  disabled={busy}
                  onClick={() =>
                    void perform(async () => {
                      await api(
                        `/ai/jobs/${encodedId(job.id)}/retry`,
                        post({ expectedVersion: job.version }),
                      );
                      await refresh();
                      setNotice("Failed job queued for another attempt.");
                    })
                  }
                >
                  Retry job
                </pl-button>
              )}
              {job.status === "queued" && job.runAfter && (
                <small>
                  Eligible after {new Date(job.runAfter).toLocaleString("en")}
                </small>
              )}
            </li>
          ))}
        </ul>
        {jobs.length > 10 && (
          <pl-button type="button" onClick={() => setShowAllJobs(!showAllJobs)}>
            {showAllJobs ? "Show recent jobs" : `Show all ${jobs.length} jobs`}
          </pl-button>
        )}
      </section>
    </section>
  );
}
