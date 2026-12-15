import "./memory-filters.css";
import { useRef } from "react";
import { label, type Project, types } from "../lib/api";
import { type DashboardSearch, filterNames } from "../lib/dashboard";

export function MemoryFilters({
  search,
  projects,
  onApply,
  onSemantic,
}: {
  onSemantic: (query: string) => void;
  search: DashboardSearch;
  projects: Project[];
  onApply: (search: DashboardSearch) => void;
}) {
  const filters = useRef<HTMLFormElement>(null);
  // pl-select updates its form value after emitting pl-change.
  function submitSelection() {
    queueMicrotask(() => filters.current?.requestSubmit());
  }
  const active = filterNames.filter((name) => search[name]);
  return (
    <search aria-label="Memory">
      <form
        ref={filters}
        className="filters memory-search"
        onSubmit={(event) => {
          event.preventDefault();
          const form = new FormData(event.currentTarget);
          const next: DashboardSearch = {};
          for (const name of filterNames)
            next[name] = String(form.get(name) ?? "").trim() || undefined;
          onApply(next);
        }}
      >
        <div className="search-row">
          <pl-input
            className="search-field"
            label="Search your memory"
            name="q"
            placeholder="Search memory…"
            value={search.q ?? ""}
          />
          <pl-button type="submit" variant="primary">
            Search
          </pl-button>
          <pl-button
            type="button"
            aria-label="Search by meaning (AI)"
            title="Search by meaning (AI)"
            onClick={() => {
              if (filters.current)
                onSemantic(
                  String(new FormData(filters.current).get("q") ?? ""),
                );
            }}
          >
            <svg
              aria-hidden="true"
              width="15"
              height="15"
              viewBox="0 0 24 24"
              fill="currentColor"
            >
              <path d="M10 3c1.4 7 2.8 8.4 10 10-7.2 1.6-8.6 3-10 10-1.6-7-3-8.4-10-10C7 11.4 8.4 10 10 3ZM19 0c.6 3.6 1.4 4.4 5 5-3.6.6-4.4 1.4-5 5-.6-3.6-1.4-4.4-5-5 3.6-.6 4.4-1.4 5-5Z" />
            </svg>{" "}
            AI<span className="ai-label"> search</span>
          </pl-button>
        </div>
        <div className="filter-row">
          <pl-select
            name="projectId"
            value={search.projectId ?? ""}
            onpl-change={submitSelection}
          >
            <span slot="label">Project</span>
            <pl-option value="">All projects</pl-option>
            {projects.map((p) => (
              <pl-option key={p.id} value={p.id}>
                {p.name}
              </pl-option>
            ))}
          </pl-select>
          <pl-select
            name="type"
            value={search.type ?? ""}
            onpl-change={submitSelection}
          >
            <span slot="label">Record type</span>
            <pl-option value="">All types</pl-option>
            {types.map((type) => (
              <pl-option key={type} value={type}>
                {label(type)}
              </pl-option>
            ))}
          </pl-select>
          <pl-collapsible
            className="advanced-filters"
            open={
              active.some(
                (name) => !["q", "projectId", "type"].includes(name),
              ) || undefined
            }
          >
            <span slot="trigger">More filters</span>
            <div className="form-grid">
              <pl-input name="tag" value={search.tag ?? ""}>
                Tag
              </pl-input>
              <pl-input name="branch" value={search.branch ?? ""}>
                Git branch
              </pl-input>
              <pl-date-picker name="from" value={search.from ?? ""}>
                From date (UTC)
              </pl-date-picker>
              <pl-date-picker name="to" value={search.to ?? ""}>
                Through date (UTC)
              </pl-date-picker>
              <pl-select name="status" value={search.status ?? ""}>
                <span slot="label">Lifecycle</span>
                <pl-option value="">All statuses</pl-option>
                {[
                  "active",
                  "superseded",
                  "partially_superseded",
                  "archived",
                ].map((value) => (
                  <pl-option key={value} value={value}>
                    {label(value)}
                  </pl-option>
                ))}
              </pl-select>
              <pl-select name="authority" value={search.authority ?? ""}>
                <span slot="label">Record authority</span>
                <pl-option value="">All authorities</pl-option>
                {[
                  "explicit",
                  "observed",
                  "inferred",
                  "derived",
                  "suggested",
                ].map((value) => (
                  <pl-option key={value} value={value}>
                    {label(value)}
                  </pl-option>
                ))}
              </pl-select>
            </div>
            <pl-button type="submit">Apply filters</pl-button>
          </pl-collapsible>
        </div>
      </form>
      {active.length > 0 && (
        <section className="active-filters" aria-label="Active filters">
          {active.map((name) => (
            <pl-button
              type="button"
              size="sm"
              variant="tinted"
              key={name}
              aria-label={`Remove ${name === "projectId" ? "project" : name} filter`}
              onClick={() => onApply({ ...search, [name]: undefined })}
            >
              {name === "projectId"
                ? (projects.find((p) => p.id === search[name])?.name ??
                  "Project")
                : `${name === "q" ? "Search" : label(name)}: ${search[name]}`}{" "}
              ×
            </pl-button>
          ))}
          <pl-button type="button" variant="ghost" onClick={() => onApply({})}>
            Clear filters
          </pl-button>
        </section>
      )}
    </search>
  );
}
