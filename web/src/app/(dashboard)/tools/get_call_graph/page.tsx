"use client";

import { Suspense, useState } from "react";
import { useSearchParams } from "next/navigation";
import { api, type CallGraphEntry } from "@/lib/api";
import ToolPanel, { ResultSection, NodeCard, InputField, SubmitButton } from "@/components/ToolPanel";

function CallGraphInner() {
  const searchParams = useSearchParams();
  const [fn, setFn] = useState(searchParams.get("function") || "");
  const [depth, setDepth] = useState("3");
  const [results, setResults] = useState<CallGraphEntry[] | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function run() {
    setLoading(true);
    setError(null);
    try {
      const data = await api.getCallGraph(fn, parseInt(depth) || 3);
      setResults(data);
    } catch (e) {
      setError((e as Error).message);
    }
    setLoading(false);
  }

  return (
    <ToolPanel title="Call Graph" description="Get the call graph for a function. Shows all functions called recursively.">
      <div className="flex gap-3 items-end">
        <div className="flex-1"><InputField label="Function" value={fn} onChange={setFn} placeholder="e.g. UserService.create_user" /></div>
        <div className="w-24"><InputField label="Depth" value={depth} onChange={setDepth} type="number" /></div>
        <SubmitButton onClick={run} disabled={!fn || loading} />
      </div>

      {error && <div className="mt-4 text-sm" style={{ color: "var(--red)" }}>{error}</div>}

      <ResultSection loading={loading} empty={results !== null && results.length === 0}>
        {results?.map((entry) => (
          <NodeCard
            key={`${entry.node.id}-${entry.depth}`}
            name={entry.node.qualified_name || entry.node.name}
            kind={entry.node.kind}
            filePath={entry.node.file_path}
            lineStart={entry.node.line_start}
            extra={
              <span className="text-xs px-2 py-1 rounded" style={{ background: "var(--border)", color: "var(--text-muted)" }}>
                depth {entry.depth}
              </span>
            }
          />
        ))}
      </ResultSection>
    </ToolPanel>
  );
}

export default function CallGraphPage() {
  return <Suspense><CallGraphInner /></Suspense>;
}
