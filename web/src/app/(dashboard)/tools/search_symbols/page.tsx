"use client";

import { useState } from "react";
import { api, type SearchResult } from "@/lib/api";
import ToolPanel, { ResultSection, SummaryBar, NodeCard, InputField, SelectField, SubmitButton } from "@/components/ToolPanel";

export default function SearchPage() {
  const [query, setQuery] = useState("");
  const [kind, setKind] = useState("");
  const [results, setResults] = useState<SearchResult[] | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function run() {
    setLoading(true);
    setError(null);
    try {
      setResults(await api.searchSymbols(query, kind));
    } catch (e) {
      setError((e as Error).message);
    }
    setLoading(false);
  }

  return (
    <ToolPanel title="Search Symbols" description="Fuzzy search for symbols by name.">
      <div className="flex gap-3 items-end">
        <div className="flex-1"><InputField label="Query" value={query} onChange={setQuery} placeholder="e.g. user" /></div>
        <div className="w-40">
          <SelectField
            label="Kind (optional)"
            value={kind}
            onChange={setKind}
            options={[
              { value: "", label: "All" },
              { value: "function", label: "Function" },
              { value: "class", label: "Class" },
              { value: "method", label: "Method" },
              { value: "module", label: "Module" },
            ]}
          />
        </div>
        <SubmitButton onClick={run} disabled={!query || loading} />
      </div>

      {error && <div className="mt-4 text-sm" style={{ color: "var(--red)" }}>{error}</div>}

      {results && results.length > 0 && (() => {
        const kindCounts: Record<string, number> = {};
        results.forEach((r) => { kindCounts[r.node.kind] = (kindCounts[r.node.kind] || 0) + 1; });
        const breakdown = Object.entries(kindCounts).map(([k, v]) => `${v} ${k}s`).join(", ");
        return (
          <SummaryBar>
            <span className="font-medium">{results.length} results</span>
            {breakdown && <><span>·</span><span>{breakdown}</span></>}
          </SummaryBar>
        );
      })()}

      <ResultSection loading={loading} empty={results !== null && results.length === 0}>
        {results?.map((r) => (
          <NodeCard
            key={r.node.id}
            name={r.node.qualified_name || r.node.name}
            kind={r.node.kind}
            filePath={r.node.file_path}
            lineStart={r.node.line_start}
            extra={
              <span className="text-xs font-mono" style={{ color: "var(--green)" }}>
                {(r.similarity * 100).toFixed(0)}%
              </span>
            }
          />
        ))}
      </ResultSection>
    </ToolPanel>
  );
}
