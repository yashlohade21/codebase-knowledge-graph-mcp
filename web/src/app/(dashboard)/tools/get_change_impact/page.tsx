"use client";

import { Suspense, useState } from "react";
import { useSearchParams } from "next/navigation";
import { api, type ImpactEntry } from "@/lib/api";
import ToolPanel, { ResultSection, NodeCard, InputField, SelectField, SubmitButton } from "@/components/ToolPanel";

const SEVERITY_COLORS: Record<string, string> = {
  high: "var(--red)",
  medium: "var(--yellow)",
  low: "var(--green)",
};

function ChangeImpactInner() {
  const searchParams = useSearchParams();
  const [fn, setFn] = useState(searchParams.get("function") || "");
  const [changeType, setChangeType] = useState("behavior");
  const [results, setResults] = useState<ImpactEntry[] | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function run() {
    setLoading(true);
    setError(null);
    try {
      setResults(await api.getChangeImpact(fn, changeType));
    } catch (e) {
      setError((e as Error).message);
    }
    setLoading(false);
  }

  return (
    <ToolPanel title="Change Impact" description="Analyze the blast radius of changing a function.">
      <div className="flex gap-3 items-end">
        <div className="flex-1"><InputField label="Function" value={fn} onChange={setFn} placeholder="e.g. create_user" /></div>
        <div className="w-40">
          <SelectField
            label="Change Type"
            value={changeType}
            onChange={setChangeType}
            options={[
              { value: "behavior", label: "Behavior" },
              { value: "signature", label: "Signature" },
              { value: "removal", label: "Removal" },
            ]}
          />
        </div>
        <SubmitButton onClick={run} disabled={!fn || loading} />
      </div>

      {error && <div className="mt-4 text-sm" style={{ color: "var(--red)" }}>{error}</div>}

      <ResultSection loading={loading} empty={results !== null && results.length === 0}>
        {results?.map((entry) => (
          <NodeCard
            key={entry.node.id}
            name={entry.node.qualified_name || entry.node.name}
            kind={entry.node.kind}
            filePath={entry.node.file_path}
            lineStart={entry.node.line_start}
            extra={
              <div className="flex flex-col items-end gap-1">
                <span
                  className="text-xs font-medium px-2 py-0.5 rounded uppercase"
                  style={{ color: SEVERITY_COLORS[entry.severity], border: `1px solid ${SEVERITY_COLORS[entry.severity]}` }}
                >
                  {entry.severity}
                </span>
                <span className="text-xs" style={{ color: "var(--text-muted)" }}>{entry.path}</span>
              </div>
            }
          />
        ))}
      </ResultSection>
    </ToolPanel>
  );
}

export default function ChangeImpactPage() {
  return <Suspense><ChangeImpactInner /></Suspense>;
}
