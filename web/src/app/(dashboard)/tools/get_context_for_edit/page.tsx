"use client";

import { Suspense, useState } from "react";
import { api, type ContextForEditResult } from "@/lib/api";
import ToolPanel, { ResultSection, SummaryBar, NodeCard, SearchableInput, SubmitButton } from "@/components/ToolPanel";

function ImpactBadge({ label, count, color }: { label: string; count: number; color: string }) {
  if (count === 0) return null;
  return (
    <span className="text-xs px-2 py-0.5 rounded font-medium" style={{ background: color, color: "#fff" }}>
      {count} {label}
    </span>
  );
}

function Inner() {
  const [symbol, setSymbol] = useState("");
  const [result, setResult] = useState<ContextForEditResult | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function run() {
    setLoading(true);
    setError(null);
    try {
      setResult(await api.getContextForEdit(symbol));
    } catch (e) {
      setError((e as Error).message);
    }
    setLoading(false);
  }

  return (
    <ToolPanel title="Context for Edit" description="Get full context for editing a symbol: callers, callees, siblings, and impact.">
      <div className="flex gap-3 items-end">
        <div className="flex-1">
          <SearchableInput label="Symbol" value={symbol} onChange={setSymbol} placeholder="Start typing to search..." />
        </div>
        <SubmitButton onClick={run} disabled={!symbol || loading} />
      </div>

      {error && <div className="mt-4 text-sm" style={{ color: "var(--red)" }}>{error}</div>}

      {result && result.target && (
        <SummaryBar>
          <span className="font-medium">{result.callers?.length || 0} callers</span>
          <span>·</span>
          <span>{result.callees?.length || 0} callees</span>
          <span>·</span>
          <span>impact: {result.impact_summary?.high || 0}H/{result.impact_summary?.medium || 0}M/{result.impact_summary?.low || 0}L</span>
        </SummaryBar>
      )}

      <ResultSection loading={loading} empty={result !== null && !result.target}>
        {result && (
          <>
            <NodeCard
              name={result.target.qualified_name || result.target.name}
              kind={result.target.kind}
              filePath={result.target.file_path}
              lineStart={result.target.line_start}
              lineEnd={result.target.line_end}
              params={result.target.params}
              returnType={result.target.return_type}
              language={result.target.language}
            />

            <div className="p-3 rounded-lg border text-sm" style={{ background: "var(--bg-card)", borderColor: "var(--border)" }}>
              <div className="text-xs mb-1" style={{ color: "var(--text-muted)" }}>Signature</div>
              <code style={{ color: "var(--text)" }}>{result.signature}</code>
            </div>

            {result.docstring && (
              <div className="p-3 rounded-lg border text-sm" style={{ background: "var(--bg-card)", borderColor: "var(--border)" }}>
                <div className="text-xs mb-1" style={{ color: "var(--text-muted)" }}>Docstring</div>
                <pre className="whitespace-pre-wrap" style={{ color: "var(--text)" }}>{result.docstring}</pre>
              </div>
            )}

            {result.impact_summary && (result.impact_summary.high > 0 || result.impact_summary.medium > 0 || result.impact_summary.low > 0) && (
              <div className="p-3 rounded-lg border" style={{ background: "var(--bg-card)", borderColor: "var(--border)" }}>
                <div className="text-xs mb-2" style={{ color: "var(--text-muted)" }}>Impact Summary</div>
                <div className="flex gap-2">
                  <ImpactBadge label="high" count={result.impact_summary.high} color="#ef4444" />
                  <ImpactBadge label="medium" count={result.impact_summary.medium} color="#f59e0b" />
                  <ImpactBadge label="low" count={result.impact_summary.low} color="#6b7280" />
                </div>
              </div>
            )}

            {result.callers && result.callers.length > 0 && (
              <div>
                <h3 className="text-sm font-medium mb-2" style={{ color: "var(--text-muted)" }}>
                  Callers ({result.callers.length})
                </h3>
                <div className="space-y-1">
                  {result.callers.map((n) => (
                    <NodeCard key={n.id} name={n.qualified_name || n.name} kind={n.kind} filePath={n.file_path} lineStart={n.line_start} lineEnd={n.line_end} params={n.params} returnType={n.return_type} language={n.language} />
                  ))}
                </div>
              </div>
            )}

            {result.callees && result.callees.length > 0 && (
              <div>
                <h3 className="text-sm font-medium mb-2" style={{ color: "var(--text-muted)" }}>
                  Callees ({result.callees.length})
                </h3>
                <div className="space-y-1">
                  {result.callees.map((n) => (
                    <NodeCard key={n.id} name={n.qualified_name || n.name} kind={n.kind} filePath={n.file_path} lineStart={n.line_start} lineEnd={n.line_end} params={n.params} returnType={n.return_type} language={n.language} />
                  ))}
                </div>
              </div>
            )}

            {result.parent && (
              <div>
                <h3 className="text-sm font-medium mb-2" style={{ color: "var(--text-muted)" }}>Parent</h3>
                <NodeCard name={result.parent.qualified_name || result.parent.name} kind={result.parent.kind} filePath={result.parent.file_path} lineStart={result.parent.line_start} lineEnd={result.parent.line_end} params={result.parent.params} returnType={result.parent.return_type} language={result.parent.language} />
              </div>
            )}

            {result.siblings && result.siblings.length > 0 && (
              <div>
                <h3 className="text-sm font-medium mb-2" style={{ color: "var(--text-muted)" }}>
                  Siblings ({result.siblings.length})
                </h3>
                <div className="space-y-1">
                  {result.siblings.map((n) => (
                    <NodeCard key={n.id} name={n.qualified_name || n.name} kind={n.kind} filePath={n.file_path} lineStart={n.line_start} lineEnd={n.line_end} params={n.params} returnType={n.return_type} language={n.language} />
                  ))}
                </div>
              </div>
            )}

            {result.file_symbols && result.file_symbols.length > 0 && (
              <div>
                <h3 className="text-sm font-medium mb-2" style={{ color: "var(--text-muted)" }}>
                  File Symbols ({result.file_symbols.length})
                </h3>
                <div className="space-y-1">
                  {result.file_symbols.map((n) => (
                    <NodeCard key={n.id} name={n.qualified_name || n.name} kind={n.kind} filePath={n.file_path} lineStart={n.line_start} lineEnd={n.line_end} params={n.params} returnType={n.return_type} language={n.language} />
                  ))}
                </div>
              </div>
            )}
          </>
        )}
      </ResultSection>
    </ToolPanel>
  );
}

export default function ContextForEditPage() {
  return <Suspense><Inner /></Suspense>;
}
