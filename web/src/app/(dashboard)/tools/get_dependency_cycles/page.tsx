"use client";

import { useState } from "react";
import { api, type CycleEntry } from "@/lib/api";
import ToolPanel, { ResultSection, InputField, SubmitButton } from "@/components/ToolPanel";
import { getNodeColor } from "@/lib/graphUtils";

export default function CyclesPage() {
  const [scope, setScope] = useState("");
  const [results, setResults] = useState<CycleEntry[] | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function run() {
    setLoading(true);
    setError(null);
    try {
      setResults(await api.getDependencyCycles(scope));
    } catch (e) {
      setError((e as Error).message);
    }
    setLoading(false);
  }

  return (
    <ToolPanel title="Dependency Cycles" description="Find circular dependencies using Tarjan's algorithm.">
      <div className="flex gap-3 items-end">
        <div className="flex-1"><InputField label="Scope (optional)" value={scope} onChange={setScope} placeholder="e.g. services/" /></div>
        <SubmitButton onClick={run} disabled={loading} />
      </div>

      {error && <div className="mt-4 text-sm" style={{ color: "var(--red)" }}>{error}</div>}

      <ResultSection loading={loading} empty={results !== null && results.length === 0}>
        {results?.map((cycle, i) => (
          <div key={i} className="p-3 rounded-lg border" style={{ background: "var(--bg-card)", borderColor: "var(--border)" }}>
            <div className="text-xs font-medium mb-2" style={{ color: "var(--text-muted)" }}>
              Cycle {i + 1} ({cycle.nodes.length} nodes)
            </div>
            <div className="flex flex-wrap gap-2">
              {cycle.nodes.map((n, j) => (
                <span key={n.id} className="flex items-center gap-1 text-sm">
                  <span className="w-2 h-2 rounded-full" style={{ background: getNodeColor(n.kind) }} />
                  {n.qualified_name || n.name}
                  {j < cycle.nodes.length - 1 && <span style={{ color: "var(--text-muted)" }}>&rarr;</span>}
                </span>
              ))}
            </div>
          </div>
        ))}
      </ResultSection>
    </ToolPanel>
  );
}
