"use client";

import { Suspense, useState } from "react";
import { useSearchParams } from "next/navigation";
import { api, type Node } from "@/lib/api";
import ToolPanel, { ResultSection, NodeCard, InputField, SubmitButton } from "@/components/ToolPanel";

function CallersInner() {
  const searchParams = useSearchParams();
  const [fn, setFn] = useState(searchParams.get("function") || "");
  const [results, setResults] = useState<Node[] | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function run() {
    setLoading(true);
    setError(null);
    try {
      setResults(await api.getCallers(fn));
    } catch (e) {
      setError((e as Error).message);
    }
    setLoading(false);
  }

  return (
    <ToolPanel title="Find Callers" description="Find all functions that call the given function.">
      <div className="flex gap-3 items-end">
        <div className="flex-1"><InputField label="Function" value={fn} onChange={setFn} placeholder="e.g. create_user" /></div>
        <SubmitButton onClick={run} disabled={!fn || loading} />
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

export default function CallersPage() {
  return <Suspense><CallersInner /></Suspense>;
}
