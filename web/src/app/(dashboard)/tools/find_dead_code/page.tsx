"use client";

import { useState } from "react";
import { api, type Node } from "@/lib/api";
import ToolPanel, { ResultSection, NodeCard, InputField, SubmitButton } from "@/components/ToolPanel";

export default function DeadCodePage() {
  const [scope, setScope] = useState("");
  const [results, setResults] = useState<Node[] | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function run() {
    setLoading(true);
    setError(null);
    try {
      setResults(await api.findDeadCode(scope));
    } catch (e) {
      setError((e as Error).message);
    }
    setLoading(false);
  }

  return (
    <ToolPanel title="Dead Code" description="Find functions and methods with zero callers.">
      <div className="flex gap-3 items-end">
        <div className="flex-1"><InputField label="Scope (optional)" value={scope} onChange={setScope} placeholder="e.g. services/" /></div>
        <SubmitButton onClick={run} disabled={loading} />
      </div>

      {error && <div className="mt-4 text-sm" style={{ color: "var(--red)" }}>{error}</div>}

      <ResultSection loading={loading} empty={results !== null && results.length === 0}>
        {results?.map((n) => (
          <NodeCard key={n.id} name={n.qualified_name || n.name} kind={n.kind} filePath={n.file_path} lineStart={n.line_start} />
        ))}
      </ResultSection>
    </ToolPanel>
  );
}
