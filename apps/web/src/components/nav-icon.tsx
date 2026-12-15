const paths: Record<string, string> = {
  decision: "M12 2 22 12 12 22 2 12Z M8 12l3 3 5-6",
  business_decision: "M3 7h18v13H3z M9 7V4h6v3 M3 11l9 3 9-3 M12 13v3",
  adr: "M5 3h10l4 4v14H5Z M9 13l2 2 4-5",
  finding: "M17 10a7 7 0 1 1-14 0 7 7 0 1 1 14 0 M15 15l6 6",
  project_state: "M3 12h5l3-8 4 16 2-8h4",
  failure: "M12 3 2 21h20Z M12 9v5 M12 17v.3",
  constraint: "M5 10h14v11H5Z M8 10V7a4 4 0 0 1 8 0v3 M12 14v3",
  qa: "M21 11a9 9 0 1 0-16 6l-1 5 5-2a9 9 0 0 0 12-9 M9 9a3 3 0 1 1 4 3l-1 1 M12 16v.2",
  Work: "M9 5h12 M9 12h12 M9 19h12 M2 5l1 1 3-3 M2 12l1 1 3-3 M2 19h3",
  Memory:
    "M14 3H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9z M14 3v6h6 M8 13h8 M8 17h6",
  Projects:
    "M3 7V5a2 2 0 0 1 2-2h5l2 4h7a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z",
  Insights: "M5 20v-6 M12 20V4 M19 20V9",
  Settings:
    "M10 2h4l.5 3.1 2 .9 2.6-1.7 2 3.4-2.2 2.1v2.3l2.2 2.1-2 3.4-2.6-1.7-2 .9L14 22h-4l-.5-3.1-2-.9-2.6 1.7-2-3.4 2.2-2.1V9.9L2.4 7.8l2-3.4L7 6.1l2-.9z M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8",
  Documentation: "M5 3h14v18H5z M9 7h6 M9 11h6 M9 15h4",
  "Sign out": "M9 4H4v16h5 M13 8l4 4-4 4 M8 12h13",
};

export function NavIcon({ name }: { name: string }) {
  return (
    <svg
      className="nav-icon"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.5"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d={paths[name]} />
    </svg>
  );
}
