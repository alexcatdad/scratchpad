import { useEffect, useState } from "react";
import type { Project } from "../lib/api";
import "./project-nav.css";

function useProjectIds(key: string) {
  const [ids, setIds] = useState<string[]>(() => {
    try {
      const parsed = JSON.parse(localStorage.getItem(key) ?? "[]");
      if (Array.isArray(parsed))
        return parsed.filter((id) => typeof id === "string");
    } catch {
      // Storage may be disabled in a private window.
    }
    return [];
  });
  useEffect(() => {
    try {
      localStorage.setItem(key, JSON.stringify(ids));
    } catch {
      // In-memory navigation still works.
    }
  }, [key, ids]);
  return [ids, setIds] as const;
}

export function ProjectNav({
  projects,
  selected,
  onSelect,
}: {
  projects: Project[];
  selected?: string;
  onSelect: (id: string) => void;
}) {
  const [query, setQuery] = useState("");
  const [pins, setPins] = useProjectIds("scratchpad.pinnedProjects");
  const [recent, setRecent] = useProjectIds("scratchpad.recentProjects");
  useEffect(() => {
    if (selected && projects.some((p) => p.id === selected)) {
      setRecent((ids) =>
        ids[0] === selected
          ? ids
          : [selected, ...ids.filter((id) => id !== selected)].slice(0, 5),
      );
    }
  }, [selected, projects, setRecent]);

  const counts = new Map<string, number>();
  for (const project of projects) {
    const key = project.name.trim().toLowerCase();
    counts.set(key, (counts.get(key) ?? 0) + 1);
  }
  const needle = query.trim().toLowerCase();
  const matches = projects.filter(
    (p) =>
      p.name.toLowerCase().includes(needle) ||
      p.id.toLowerCase().includes(needle),
  );
  const group = (id: string) =>
    pins.includes(id) ? 0 : recent.includes(id) ? 1 : 2;
  matches.sort(
    (a, b) =>
      group(a.id) - group(b.id) ||
      (group(a.id) === 1
        ? recent.indexOf(a.id) - recent.indexOf(b.id)
        : a.name.localeCompare(b.name)),
  );
  function choose(id: string) {
    setQuery("");
    onSelect(id);
  }

  return (
    <nav className="sidebar-projects project-nav" aria-label="Projects">
      <h2>
        Projects <small>{projects.length}</small>
      </h2>
      <pl-input
        type="search"
        size="sm"
        label="Find a project"
        placeholder="Find a project"
        value={query}
        onpl-input={(e) => setQuery(e.detail.value)}
        onKeyDown={(e) => {
          if (e.key === "Escape") setQuery("");
          if (e.key === "Enter" && !e.nativeEvent.isComposing && matches[0])
            choose(matches[0].id);
        }}
      />
      {!matches.length && <small role="status">No matching projects</small>}
      {matches.map(({ id, name, kind }, i) => {
        const pinned = pins.includes(id);
        const duplicate = (counts.get(name.trim().toLowerCase()) ?? 0) > 1;
        const suffix = duplicate
          ? `${kind === "external" ? "External" : "Internal"} · ${id.slice(-6)}`
          : "";
        const label = suffix ? `${name} · ${suffix}` : name;
        const section = group(id);
        return (
          <div className="project-entry" key={id}>
            {!needle &&
              (i === 0 || section !== group(matches[i - 1].id)) &&
              (section !== 2 || i > 0) && (
                <h3>{["Pinned", "Recent", "Other projects"][section]}</h3>
              )}
            <pl-sidebar-item
              title={duplicate ? `${name} · ${id}` : name}
              selected={selected === id}
              onClick={() => choose(id)}
            >
              <div className="project-name-line">
                {name}
                {suffix && <small>{suffix}</small>}
              </div>
            </pl-sidebar-item>
            <pl-button
              size="sm"
              icon
              variant="ghost"
              className={pinned ? "is-pinned" : undefined}
              aria-label={`${pinned ? "Unpin" : "Pin"} ${label}`}
              onClick={() =>
                setPins(pinned ? pins.filter((p) => p !== id) : [id, ...pins])
              }
            >
              <svg
                aria-hidden="true"
                width="15"
                height="15"
                viewBox="0 0 24 24"
                fill={pinned ? "currentColor" : "none"}
                stroke="currentColor"
                strokeWidth="1.7"
                strokeLinejoin="round"
                strokeLinecap="round"
              >
                <path d="m15 3 6 6-2 2-1-1-5 5v4l-8-8h4l5-5-1-1zM9 15l-6 6" />
              </svg>
            </pl-button>
          </div>
        );
      })}
    </nav>
  );
}
