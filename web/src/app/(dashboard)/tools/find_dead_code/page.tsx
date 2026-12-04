"use client";

import { useState, useEffect, useMemo, useRef } from "react";
import { ChevronRight, ChevronDown, AlertTriangle, ShieldCheck, Shield } from "lucide-react";
import { api, type Node, type DeadCodeResult } from "@/lib/api";
import ToolPanel, { ResultSection, SummaryBar, NodeCard, InputField, SubmitButton } from "@/components/ToolPanel";

function FileGroup({ filePath, nodes, defaultExpanded = true }: { filePath: string; nodes: Node[]; defaultExpanded?: boolean }) {
  const [expanded, setExpanded] = useState(defaultExpanded);
  return (
    <div className="rounded-lg border overflow-hidden" style={{ borderColor: "var(--border)" }}>
      <button
        onClick={() => setExpanded(!expanded)}
        className="w-full text-left px-3 py-2 flex items-center gap-2 text-sm font-medium hover:bg-white/5"
        style={{ background: "var(--bg-card)" }}
      >
        {expanded ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
        <span style={{ color: "var(--text-muted)" }}>{filePath}</span>
        <span className="text-xs px-1.5 py-0.5 rounded ml-auto" style={{ background: "var(--border)", color: "var(--text-muted)" }}>
          {nodes.length}
        </span>
      </button>
      {expanded && (
        <div className="space-y-1 p-2">
          {nodes.map((n) => (
            <NodeCard
              key={n.id}
              name={n.qualified_name || n.name}
              kind={n.kind}
              filePath={n.file_path}
              lineStart={n.line_start}
              lineEnd={n.line_end}
              params={n.params}
              returnType={n.return_type}
              language={n.language}
            />
          ))}
        </div>
      )}
    </div>
  );
}

export default function DeadCodePage() {
  const [scope, setScope] = useState("");
  const [results, setResults] = useState<DeadCodeResult | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const autoRan = useRef(false);

  async function run(scopeOverride?: string) {
    setLoading(true);
    setError(null);
    try {
      setResults(await api.findDeadCode(scopeOverride ?? scope));
    } catch (e) {
      setError((e as Error).message);
    }
    setLoading(false);
  }

  // Auto-run on page load
  useEffect(() => {
    if (!autoRan.current) {
      autoRan.current = true;
      run("");
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const nodes = results?.nodes ?? [];

  const grouped = useMemo(() => {
    if (!nodes.length) return [];
    const map = new Map<string, Node[]>();
    for (const n of nodes) {
      const arr = map.get(n.file_path) || [];
      arr.push(n);
      map.set(n.file_path, arr);
    }
    return [...map.entries()].sort((a, b) => a[0].localeCompare(b[0]));
  }, [nodes]);

  const hasWarnings = results && (results.dynamic_call_sites > 0 || results.entry_points_excluded > 0);
  const highConfidence = results && results.dynamic_call_sites === 0 && results.entry_points_excluded === 0;

  return (
    <ToolPanel title="Dead Code" description="Find functions and methods with zero callers.">
      <div className="flex gap-3 items-end">
        <div className="flex-1"><InputField label="Scope (optional)" value={scope} onChange={setScope} placeholder="e.g. services/" /></div>
        <SubmitButton onClick={() => run()} disabled={loading} label={loading ? "Loading..." : "Run"} />
      </div>

      {error && <div className="mt-4 text-sm" style={{ color: "var(--red)" }}>{error}</div>}

      {results && nodes.length > 0 && (
        <SummaryBar>
          <span className="font-medium">Found {nodes.length} potentially dead functions</span>
          <span>·</span>
          <span>across {grouped.length} files</span>
          {results.entry_points_excluded > 0 && (
            <>
              <span>·</span>
              <span className="flex items-center gap-1">
                <Shield size={12} />
                {results.entry_points_excluded} entry points excluded
              </span>
            </>
          )}
          {results.dynamic_call_sites > 0 && (
            <>
              <span>·</span>
              <span className="flex items-center gap-1" style={{ color: "#f59e0b" }}>
                <AlertTriangle size={12} />
                {results.dynamic_call_sites} dynamic call sites
              </span>
            </>
          )}
          {highConfidence && nodes.length > 0 && (
            <>
              <span>·</span>
              <span className="flex items-center gap-1" style={{ color: "#22c55e" }}>
                <ShieldCheck size={12} />
                high confidence
              </span>
            </>
          )}
        </SummaryBar>
      )}

      {results?.caveats && results.caveats.length > 0 && (
        <div className="mt-3 space-y-1.5">
          {results.caveats.map((caveat, i) => (
            <div key={i} className="flex items-start gap-2 text-xs px-3 py-2 rounded-lg"
              style={{ background: "rgba(245, 158, 11, 0.1)", border: "1px solid rgba(245, 158, 11, 0.3)", color: "#f59e0b" }}>
              <AlertTriangle size={12} className="mt-0.5 shrink-0" />
              {caveat}
            </div>
          ))}
        </div>
      )}

      <ResultSection loading={loading} empty={results !== null && nodes.length === 0}>
        {grouped.map(([filePath, fileNodes]) => (
          <FileGroup key={filePath} filePath={filePath} nodes={fileNodes} />
        ))}
      </ResultSection>
    </ToolPanel>
  );
}
