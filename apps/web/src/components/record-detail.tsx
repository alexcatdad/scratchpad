import { useEffect, useRef, useState } from "react";
import { api, label, type MemoryRecord, post } from "../lib/api";
import { encodedId } from "../lib/opaque-id";

import { RecordContent, safeReference } from "./record-content";

type Snapshot = Record<string, unknown>;
type Relationship = {
  id: string;
  fromRecordId: string;
  toRecordId: string;
  type: string;
  authority: string;
  status: string;
  note?: string;
  version: number;
};
export type Detail = {
  record: MemoryRecord;
  metadata: {
    displayTitle?: string;
    tags?: string[];
    curatedSummary?: string;
    archived?: boolean;
    version: number;
  };
  revisions: {
    id: string;
    createdAt: string;
    reason?: string;
    previous?: Snapshot;
    next?: Snapshot;
    actor?: Snapshot;
  }[];
  evidence: {
    id: string;
    kind: string;
    reference: string;
    description?: string;
  }[];
  relationships: Relationship[];
  audit: {
    id: string;
    action: string;
    createdAt: string;
    actor?: Snapshot;
    previous?: unknown;
    next?: unknown;
  }[];
};
const relationshipTypes = [
  "related_to",
  "supports",
  "contradicts",
  "refines",
  "replaces",
  "partially_replaces",
  "depends_on",
  "implements",
  "caused_by",
  "answers",
];
function Json({ value }: { value: unknown }) {
  return <pre className="audit-json">{JSON.stringify(value, null, 2)}</pre>;
}
export function RecordDetail({
  detail,
  projectName,
  onChanged,
  onNavigate,
}: {
  detail: Detail;
  projectName?: string;
  onChanged: () => void;
  onNavigate: (id: string) => void;
}) {
  const { record, metadata } = detail;
  const heading = useRef<HTMLHeadingElement>(null);
  const [copied, setCopied] = useState(false);
  useEffect(() => {
    heading.current?.focus({ preventScroll: true });
  }, []);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [matches, setMatches] = useState<MemoryRecord[]>([]);
  const [target, setTarget] = useState("");
  async function perform(work: () => Promise<unknown>) {
    setError("");
    setBusy(true);
    try {
      await work();
      onChanged();
    } catch (reason) {
      setError(
        reason instanceof Error ? reason.message : "Could not save change.",
      );
    } finally {
      setBusy(false);
    }
  }
  return (
    <aside className="detail" aria-label="Record detail">
      <div className="record-heading">
        <pl-badge>{label(record.type)}</pl-badge>
        <pl-button
          size="sm"
          variant="ghost"
          type="button"
          onClick={() => {
            void navigator.clipboard
              .writeText(window.location.href)
              .then(() => setCopied(true))
              .catch(() =>
                setError(
                  "Could not copy. Copy the address from your browser instead.",
                ),
              );
          }}
        >
          {copied ? "Link copied" : "Copy link"}
        </pl-button>
      </div>
      <h2 ref={heading} tabIndex={-1}>
        {metadata.displayTitle || record.title}
      </h2>
      <p className="quiet">
        {projectName ?? "Project"} ·{" "}
        {new Date(record.recordedAt).toLocaleString(undefined, {
          dateStyle: "medium",
          timeStyle: "short",
        })}
      </p>
      <div className="action-row">
        {metadata.tags?.map((tag) => (
          <pl-badge key={tag}>#{tag}</pl-badge>
        ))}
      </div>
      {metadata.archived && <p>Archived from project context.</p>}
      {metadata.curatedSummary && (
        <section>
          <h3>Curated summary</h3>
          <RecordContent value={metadata.curatedSummary} />
          <small>Added after the original capture.</small>
        </section>
      )}
      {Object.entries(record.payload).map(([key, value]) =>
        key === "legacyOriginal" ? (
          <pl-collapsible key={key}>
            <span slot="trigger">Original imported entry</span>
            <Json value={value} />
          </pl-collapsible>
        ) : (
          <section key={key}>
            <h3>{label(key.replace(/([a-z])([A-Z])/g, "$1 $2"))}</h3>
            <RecordContent value={value} />
          </section>
        ),
      )}
      <dl className="provenance">
        <dt>Authority</dt>
        <dd>{label(record.authority)}</dd>
        <dt>Confidence</dt>
        <dd>{label(record.confidence)}</dd>
      </dl>
      {record.confidenceReason && <p>{record.confidenceReason}</p>}
      <pl-collapsible>
        <span slot="trigger">Capture provenance</span>
        <p>Captured {new Date(record.recordedAt).toLocaleString("en")}</p>
        {record.happenedAt && <p>Occurred {record.happenedAt}</p>}
        {record.provenance && (
          <>
            <h3>Source provenance</h3>
            <Json value={record.provenance} />
          </>
        )}
        <h3>Recorded by</h3>
        <Json value={record.actor ?? {}} />
        {record.gitContext && (
          <>
            <h3>Git context</h3>
            <Json value={record.gitContext} />
          </>
        )}
        <small className="break-word">{record.id}</small>
      </pl-collapsible>
      <section>
        {detail.relationships.length > 0 && (
          <h3>Decision chain and relationships</h3>
        )}
        {detail.relationships.length
          ? detail.relationships.map((link) => (
              <div className="relationship" key={link.id}>
                <p>
                  {link.fromRecordId === record.id
                    ? "This record"
                    : "Another record"}{" "}
                  {label(link.type).toLowerCase()}{" "}
                  {link.toRecordId === record.id
                    ? "this record"
                    : "another record"}{" "}
                  · {label(link.status)} · {label(link.authority)}
                </p>
                {link.note && <p>{link.note}</p>}
                <pl-button
                  type="button"
                  onClick={() =>
                    onNavigate(
                      link.fromRecordId === record.id
                        ? link.toRecordId
                        : link.fromRecordId,
                    )
                  }
                >
                  Open related record
                </pl-button>
                {link.status === "suggested" && (
                  <div className="action-row">
                    {["accept", "reject"].map((action) => (
                      <pl-button
                        key={action}
                        type="button"
                        disabled={busy}
                        onClick={() =>
                          void perform(() =>
                            api(
                              `/relationships/${encodedId(link.id)}/${action}`,
                              {
                                ...post({}),
                                headers: { "If-Match": String(link.version) },
                              },
                            ),
                          )
                        }
                      >
                        {label(action)} relationship
                      </pl-button>
                    ))}
                  </div>
                )}
              </div>
            ))
          : null}
        <pl-collapsible>
          <span slot="trigger">Link another record</span>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              const form = new FormData(e.currentTarget);
              setError("");
              void api<{ records: MemoryRecord[] }>(
                `/records?q=${encodeURIComponent(String(form.get("query")))}&limit=20`,
              )
                .then((data) =>
                  setMatches(data.records.filter((r) => r.id !== record.id)),
                )
                .catch((reason: Error) => setError(reason.message));
            }}
          >
            <pl-input name="query" required>
              Find related record
            </pl-input>
            <pl-button type="submit">Find records</pl-button>
          </form>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              const form = new FormData(e.currentTarget);
              void perform(() =>
                api(
                  "/relationships",
                  post({
                    fromRecordId: record.id,
                    toRecordId: target,
                    type: form.get("type"),
                    authority: "explicit",
                    note: form.get("note"),
                  }),
                ),
              );
            }}
          >
            <pl-select
              placeholder="Choose a record"
              required
              value={target}
              onpl-change={(e) => setTarget(e.detail.value)}
            >
              <span slot="label">Related record</span>

              {matches.map((r) => (
                <pl-option key={r.id} value={r.id}>
                  {r.title}
                </pl-option>
              ))}
            </pl-select>
            <pl-select name="type" value={relationshipTypes[0]}>
              <span slot="label">Relationship type</span>
              {relationshipTypes.map((type) => (
                <pl-option key={type} value={type}>
                  {label(type)}
                </pl-option>
              ))}
            </pl-select>
            <pl-textarea name="note">Relationship note</pl-textarea>
            <pl-button disabled={busy || !target} type="submit">
              Add relationship
            </pl-button>
          </form>
        </pl-collapsible>
      </section>
      <section>
        {detail.revisions.length > 0 && <h3>History</h3>}
        {detail.revisions.map((revision) => (
          <pl-collapsible key={revision.id}>
            <span slot="trigger">
              {new Date(revision.createdAt).toLocaleString("en")} ·{" "}
              {revision.reason || "Metadata updated"}
            </span>
            <h3>Before</h3>
            <Json value={revision.previous} />
            <h3>After</h3>
            <Json value={revision.next} />
            <h3>Changed by</h3>
            <Json value={revision.actor} />
          </pl-collapsible>
        ))}
        <pl-collapsible>
          <span slot="trigger">Edit display title</span>
          <form
            key={`${record.id}-${metadata.version}`}
            onSubmit={(e) => {
              e.preventDefault();
              const form = new FormData(e.currentTarget);
              void perform(() =>
                api(`/records/${encodedId(record.id)}/revisions`, {
                  ...post({
                    changes: {
                      displayTitle: form.get("displayTitle"),
                      tags: String(form.get("tags") ?? "")
                        .split(",")
                        .map((s) => s.trim())
                        .filter(Boolean),
                      curatedSummary: form.get("curatedSummary"),
                      archived: form.get("archived") === "on",
                    },
                    reason: form.get("reason"),
                  }),
                  headers: { "If-Match": String(metadata.version) },
                }),
              );
            }}
          >
            <pl-input
              name="displayTitle"
              value={metadata.displayTitle || record.title}
              maxlength="500"
              required
            >
              Display title
            </pl-input>
            <pl-input name="tags" value={metadata.tags?.join(", ")}>
              Tags, separated by commas
            </pl-input>
            <pl-textarea name="curatedSummary" value={metadata.curatedSummary}>
              Curated summary
            </pl-textarea>
            <pl-input name="reason">Reason for change</pl-input>
            <pl-checkbox name="archived" checked={metadata.archived}>
              Archive from project context
            </pl-checkbox>
            <pl-button type="submit" disabled={busy}>
              Save title
            </pl-button>
          </form>
          <small>Original capture remains unchanged.</small>
        </pl-collapsible>
      </section>
      <section>
        {detail.evidence.length > 0 && <h3>Evidence</h3>}
        {detail.evidence.length
          ? detail.evidence.map((e) => (
              <p key={e.id}>
                {e.description ?? e.kind}:{" "}
                <span className="break-word">
                  {safeReference(e.reference) ? (
                    <a
                      href={safeReference(e.reference)}
                      target="_blank"
                      rel="noreferrer"
                    >
                      {e.reference}
                    </a>
                  ) : (
                    e.reference
                  )}
                </span>
              </p>
            ))
          : null}
        <pl-collapsible>
          <span slot="trigger">Add evidence</span>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              const form = new FormData(e.currentTarget);
              void perform(() =>
                api(
                  `/records/${encodedId(record.id)}/evidence`,
                  post(Object.fromEntries(form)),
                ),
              );
            }}
          >
            <pl-select name="kind" value="url">
              <span slot="label">Evidence kind</span>
              {[
                "url",
                "git_commit",
                "pull_request",
                "issue",
                "file",
                "conversation",
                "test",
                "deployment",
                "other",
              ].map((kind) => (
                <pl-option key={kind} value={kind}>
                  {label(kind)}
                </pl-option>
              ))}
            </pl-select>
            <pl-input name="reference" required maxlength="4000">
              Reference
            </pl-input>
            <pl-input name="description">Description</pl-input>
            <pl-button type="submit" disabled={busy}>
              Save evidence
            </pl-button>
          </form>
        </pl-collapsible>
      </section>
      <pl-collapsible>
        <span slot="trigger">Original capture</span>
        <Json value={record} />
      </pl-collapsible>
      <pl-collapsible>
        <span slot="trigger">Audit trail ({detail.audit.length})</span>
        {detail.audit.map((event) => (
          <pl-collapsible key={event.id}>
            <span slot="trigger">
              {label(event.action)} ·{" "}
              {new Date(event.createdAt).toLocaleString("en")}
            </span>
            <Json
              value={{
                actor: event.actor,
                previous: event.previous,
                next: event.next,
              }}
            />
          </pl-collapsible>
        ))}
      </pl-collapsible>
      {error && (
        <p role="alert" className="error">
          {error}
        </p>
      )}
    </aside>
  );
}
