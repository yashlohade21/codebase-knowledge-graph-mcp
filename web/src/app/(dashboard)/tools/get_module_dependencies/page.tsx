"use client";

import { Suspense, useState } from "react";
import { api, type ModuleDependenciesResult } from "@/lib/api";
import ToolPanel, { ResultSection, SummaryBar, NodeCard, InputField, SubmitButton } from "@/components/ToolPanel";

function Inner() {
  const [filePath, setFilePath] = useState("");
  const [result, setResult] = useState<ModuleDependenciesResult | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function run() {
    setLoading(true);
    setError(null);
    try {
      setResult(await api.getModuleDependencies(filePath));
    } catch (e) {
      setError((e as Error).message);
    }
    setLoading(false);
  }

  return (
    <ToolPanel title="Module Dependencies" description="View imports, imported-by, and symbols for a file.">
      <div className="flex gap-3 items-end">
        <div className="flex-1">
          <InputField label="File Path" value={filePath} onChange={setFilePath} placeholder="e.g. src/utils/helpers.ts" />
        </div>
        <SubmitButton onClick={run} disabled={!filePath || loading} />
      </div>

      {error && <div className="mt-4 text-sm" style={{ color: "var(--red)" }}>{error}</div>}

      {result && (result.symbols?.length > 0 || result.imports?.length > 0 || result.imported_by?.length > 0) && (
        <SummaryBar>
          <span className="font-medium">{result.symbols?.length || 0} symbols</span>
          <span>·</span>
          <span>{result.imports?.length || 0} imports</span>
          <span>·</span>
          <span>{result.imported_by?.length || 0} imported by</span>
        </SummaryBar>
      )}

      <ResultSection loading={loading} empty={result !== null && !result.symbols?.length && !result.imports?.length && !result.imported_by?.length}>
        {result && (
          <>
            {result.imports && result.imports.length > 0 && (
              <div>
                <h3 className="text-sm font-medium mb-2" style={{ color: "var(--text-muted)" }}>
                  Imports ({result.imports.length})
                </h3>
                <div className="space-y-1">
                  {result.imports.map((n) => (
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
              </div>
            )}

            {result.imported_by && result.imported_by.length > 0 && (
              <div>
                <h3 className="text-sm font-medium mb-2" style={{ color: "var(--text-muted)" }}>
                  Imported By ({result.imported_by.length})
                </h3>
                <div className="space-y-1">
                  {result.imported_by.map((n) => (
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
              </div>
            )}

            {result.symbols && result.symbols.length > 0 && (
              <div>
                <h3 className="text-sm font-medium mb-2" style={{ color: "var(--text-muted)" }}>
                  Symbols ({result.symbols.length})
                </h3>
                <div className="space-y-1">
                  {result.symbols.map((n) => (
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
              </div>
            )}
          </>
        )}
      </ResultSection>
    </ToolPanel>
  );
}

export default function ModuleDependenciesPage() {
  return <Suspense><Inner /></Suspense>;
}
