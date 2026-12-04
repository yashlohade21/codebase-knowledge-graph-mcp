"use client";

import { Suspense, useState } from "react";
import { api, type FunctionSignatureResult } from "@/lib/api";
import ToolPanel, { ResultSection, SummaryBar, NodeCard, SearchableInput, SubmitButton } from "@/components/ToolPanel";

function Inner() {
  const [symbol, setSymbol] = useState("");
  const [result, setResult] = useState<FunctionSignatureResult | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function run() {
    setLoading(true);
    setError(null);
    try {
      setResult(await api.getFunctionSignature(symbol));
    } catch (e) {
      setError((e as Error).message);
    }
    setLoading(false);
  }

  return (
    <ToolPanel title="Function Signature" description="Look up a function's signature, docstring, parent, and children.">
      <div className="flex gap-3 items-end">
        <div className="flex-1">
          <SearchableInput label="Symbol" value={symbol} onChange={setSymbol} placeholder="Start typing to search..." />
        </div>
        <SubmitButton onClick={run} disabled={!symbol || loading} />
      </div>

      {error && <div className="mt-4 text-sm" style={{ color: "var(--red)" }}>{error}</div>}

      <ResultSection loading={loading} empty={result !== null && !result.node}>
        {result && (() => {
          const n = result.node;
          const sig = n.params ? `${n.name}(${n.params})` : n.name;
          const display = n.return_type ? `${sig} → ${n.return_type}` : sig;
          return (
            <SummaryBar>
              <code className="font-medium" style={{ color: "var(--text)" }}>{display}</code>
              <span>·</span>
              <span>{n.file_path}:{n.line_start}{n.line_end > n.line_start ? `-${n.line_end}` : ""}</span>
              <span>·</span>
              <span>{n.language} {n.kind}</span>
            </SummaryBar>
          );
        })()}
        {result && (
          <>
            <NodeCard
              name={result.node.qualified_name || result.node.name}
              kind={result.node.kind}
              filePath={result.node.file_path}
              lineStart={result.node.line_start}
              lineEnd={result.node.line_end}
              params={result.node.params}
              returnType={result.node.return_type}
              language={result.node.language}
            />

            {result.docstring && (
              <div className="p-3 rounded-lg border text-sm" style={{ background: "var(--bg-card)", borderColor: "var(--border)" }}>
                <div className="text-xs mb-1" style={{ color: "var(--text-muted)" }}>Docstring</div>
                <pre className="whitespace-pre-wrap" style={{ color: "var(--text)" }}>{result.docstring}</pre>
              </div>
            )}

            {result.parent && (
              <div>
                <h3 className="text-sm font-medium mb-2" style={{ color: "var(--text-muted)" }}>Parent</h3>
                <NodeCard
                  name={result.parent.qualified_name || result.parent.name}
                  kind={result.parent.kind}
                  filePath={result.parent.file_path}
                  lineStart={result.parent.line_start}
                  lineEnd={result.parent.line_end}
                  params={result.parent.params}
                  returnType={result.parent.return_type}
                  language={result.parent.language}
                />
              </div>
            )}

            {result.children && result.children.length > 0 && (
              <div>
                <h3 className="text-sm font-medium mb-2" style={{ color: "var(--text-muted)" }}>
                  Children ({result.children.length})
                </h3>
                <div className="space-y-1">
                  {result.children.map((c) => (
                    <NodeCard
                      key={c.id}
                      name={c.qualified_name || c.name}
                      kind={c.kind}
                      filePath={c.file_path}
                      lineStart={c.line_start}
                      lineEnd={c.line_end}
                      params={c.params}
                      returnType={c.return_type}
                      language={c.language}
                    />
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

export default function FunctionSignaturePage() {
  return <Suspense><Inner /></Suspense>;
}
