import { useRef } from "react";
import { label, type Project, types } from "../lib/api";
import { type DashboardSearch, filterNames } from "../lib/dashboard";

export function MemoryFilters({
  search,
  projects,
  onApply,
}: {
  search: DashboardSearch;
  projects: Project[];
  onApply: (search: DashboardSearch) => void;
}) {
  const filters = useRef<HTMLFormElement>(null);
  const active = filterNames.filter((name) => search[name]);
  return (
    <>
      <form
        ref={filters}
        className="filters"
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
            name="q"
            placeholder="Search decisions, findings, questions…"
            value={search.q ?? ""}
          >
            Search your memory
          </pl-input>
          <pl-button type="submit" variant="primary">
            Search
          </pl-button>
        </div>
        <div className="filter-row">
          <pl-select
            name="projectId"
            value={search.projectId ?? " "}
            onpl-change={() => filters.current?.requestSubmit()}
          >
            <span slot="label">Project</span>
            <pl-option value=" ">All projects</pl-option>
            {projects.map((p) => (
              <pl-option key={p.id} value={p.id}>
                {p.name}
              </pl-option>
            ))}
          </pl-select>
          <pl-select
            name="type"
            value={search.type ?? " "}
            onpl-change={() => filters.current?.requestSubmit()}
          >
            <span slot="label">Record type</span>
            <pl-option value=" ">All types</pl-option>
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
              <pl-select name="status" value={search.status ?? " "}>
                <span slot="label">Lifecycle</span>
                <pl-option value=" ">All statuses</pl-option>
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
              <pl-select name="authority" value={search.authority ?? " "}>
                <span slot="label">Record authority</span>
                <pl-option value=" ">All authorities</pl-option>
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
    </>
  );
}
