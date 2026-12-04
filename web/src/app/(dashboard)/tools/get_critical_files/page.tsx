"use client";

import { useState } from "react";
import { api, type CriticalFile } from "@/lib/api";
import ToolPanel, { ResultSection, SummaryBar, InputField, SubmitButton } from "@/components/ToolPanel";

export default function CriticalFilesPage() {
  const [topN, setTopN] = useState("10");
  const [results, setResults] = useState<CriticalFile[] | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function run() {
    setLoading(true);
    setError(null);
    try {
      setResults(await api.getCriticalFiles(parseInt(topN) || 10));
    } catch (e) {
      setError((e as Error).message);
    }
    setLoading(false);
  }

  return (
    <ToolPanel title="Critical Files" description="Rank files by importance using PageRank on the dependency graph.">
      <div className="flex gap-3 items-end">
        <div className="w-32"><InputField label="Top N" value={topN} onChange={setTopN} type="number" /></div>
        <SubmitButton onClick={run} disabled={loading} />
      </div>

      {error && <div className="mt-4 text-sm" style={{ color: "var(--red)" }}>{error}</div>}

      {results && results.length > 0 && (
        <SummaryBar>
          <span className="font-medium">Showing top {results.length} files by PageRank</span>
          {results[0] && (
            <>
              <span>·</span>
              <span>highest: {results[0].file_path} ({results[0].score.toFixed(4)})</span>
            </>
          )}
        </SummaryBar>
      )}

      <ResultSection loading={loading} empty={results !== null && results.length === 0}>
        {results?.map((file, i) => (
          <div
            key={file.file_path}
            className="p-3 rounded-lg border flex items-center justify-between"
            style={{ background: "var(--bg-card)", borderColor: "var(--border)" }}
          >
            <div className="flex items-center gap-3">
              <span className="text-lg font-bold w-8 text-center" style={{ color: "var(--accent)" }}>
                {i + 1}
              </span>
              <div>
                <div className="text-sm font-medium">{file.file_path}</div>
                <div className="text-xs mt-0.5" style={{ color: "var(--text-muted)" }}>
                  {file.in_degree} incoming dependencies
                </div>
              </div>
            </div>
            <span className="text-sm font-mono" style={{ color: "var(--orange)" }}>
              {file.score.toFixed(4)}
            </span>
          </div>
        ))}
      </ResultSection>
    </ToolPanel>
  );
}
