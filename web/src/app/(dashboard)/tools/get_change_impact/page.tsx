"use client";

import { Suspense, useState, useMemo } from "react";
import { useSearchParams } from "next/navigation";
import { ChevronRight, ChevronDown } from "lucide-react";
import { api, type ImpactEntry } from "@/lib/api";
import ToolPanel, { ResultSection, SummaryBar, NodeCard, SearchableInput, SelectField, SubmitButton } from "@/components/ToolPanel";

const SEVERITY_CONFIG: Record<string, { color: string; bg: string; label: string }> = {
  high: { color: "var(--red)", bg: "rgba(239,68,68,0.08)", label: "HIGH" },
  medium: { color: "var(--yellow)", bg: "rgba(234,179,8,0.08)", label: "MEDIUM" },
  low: { color: "var(--green)", bg: "rgba(34,197,94,0.08)", label: "LOW" },
};

function SeverityGroup({ severity, entries, defaultExpanded = true }: {
  severity: string;
  entries: ImpactEntry[];
  defaultExpanded?: boolean;
}) {
  const [expanded, setExpanded] = useState(defaultExpanded);
  const config = SEVERITY_CONFIG[severity] || SEVERITY_CONFIG.low;

  return (
    <div className="rounded-lg border overflow-hidden" style={{ borderColor: "var(--border)" }}>
      <button
        onClick={() => setExpanded(!expanded)}
        className="w-full text-left px-3 py-2 flex items-center gap-2 text-sm font-medium hover:bg-white/5"
        style={{ background: config.bg }}
      >
        {expanded ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
        <span className="font-bold text-xs uppercase" style={{ color: config.color }}>{config.label}</span>
        <span className="text-xs px-1.5 py-0.5 rounded" style={{ background: "var(--border)", color: "var(--text-muted)" }}>
          {entries.length}
        </span>
      </button>
      {expanded && (
        <div className="space-y-1 p-2">
          {entries.map((entry) => (
            <div key={entry.node.id} style={{ background: config.bg, borderRadius: "8px" }}>
              <NodeCard
                name={entry.node.qualified_name || entry.node.name}
                kind={entry.node.kind}
                filePath={entry.node.file_path}
                lineStart={entry.node.line_start}
                lineEnd={entry.node.line_end}
                params={entry.node.params}
                returnType={entry.node.return_type}
                language={entry.node.language}
                extra={
                  <div className="flex flex-col items-end gap-1 shrink-0">
                    <span
                      className="text-xs font-bold px-2 py-0.5 rounded uppercase"
                      style={{ color: config.color, border: `1px solid ${config.color}` }}
                    >
                      {entry.severity}
                    </span>
                    {entry.path && (
                      <code className="text-xs" style={{ color: "var(--text-muted)" }}>
                        {entry.path.split(" -> ").join(" → ")}
                      </code>
                    )}
                  </div>
                }
              />
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

function ChangeImpactInner() {
  const searchParams = useSearchParams();
  const [fn, setFn] = useState(searchParams.get("function") || "");
  const [changeType, setChangeType] = useState("behavior");
  const [results, setResults] = useState<ImpactEntry[] | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function run() {
    setLoading(true);
    setError(null);
    try {
      setResults(await api.getChangeImpact(fn, changeType));
    } catch (e) {
      setError((e as Error).message);
    }
    setLoading(false);
  }

  const grouped = useMemo(() => {
    if (!results) return { high: [], medium: [], low: [] };
    const groups: Record<string, ImpactEntry[]> = { high: [], medium: [], low: [] };
    for (const entry of results) {
      (groups[entry.severity] || groups.low).push(entry);
    }
    return groups;
  }, [results]);

  const summary = useMemo(() => {
    if (!results) return null;
    return {
      high: grouped.high.length,
      medium: grouped.medium.length,
      low: grouped.low.length,
    };
  }, [results, grouped]);

  return (
    <ToolPanel title="Change Impact" description="Analyze the blast radius of changing a function.">
      <div className="flex gap-3 items-end">
        <div className="flex-1">
          <SearchableInput label="Function" value={fn} onChange={setFn} placeholder="Start typing to search..." />
        </div>
        <div className="w-40">
          <SelectField
            label="Change Type"
            value={changeType}
            onChange={setChangeType}
            options={[
              { value: "behavior", label: "Behavior" },
              { value: "signature", label: "Signature" },
              { value: "removal", label: "Removal" },
            ]}
          />
        </div>
        <SubmitButton onClick={run} disabled={!fn || loading} />
      </div>

      {error && <div className="mt-4 text-sm" style={{ color: "var(--red)" }}>{error}</div>}

      {summary && results && (
        <SummaryBar>
          <span className="font-medium">{results.length} affected nodes</span>
          <span>·</span>
          <span className="px-2 py-0.5 rounded font-medium" style={{ background: "rgba(239,68,68,0.15)", color: "var(--red)" }}>
            {summary.high} high
          </span>
          <span className="px-2 py-0.5 rounded font-medium" style={{ background: "rgba(234,179,8,0.15)", color: "var(--yellow)" }}>
            {summary.medium} medium
          </span>
          <span className="px-2 py-0.5 rounded font-medium" style={{ background: "rgba(34,197,94,0.15)", color: "var(--green)" }}>
            {summary.low} low
          </span>
        </SummaryBar>
      )}

      <ResultSection loading={loading} empty={results !== null && results.length === 0}>
        {(["high", "medium", "low"] as const).map((severity) =>
          grouped[severity].length > 0 ? (
            <SeverityGroup key={severity} severity={severity} entries={grouped[severity]} defaultExpanded={severity === "high"} />
          ) : null
        )}
      </ResultSection>
    </ToolPanel>
  );
}

export default function ChangeImpactPage() {
  return <Suspense><ChangeImpactInner /></Suspense>;
}
