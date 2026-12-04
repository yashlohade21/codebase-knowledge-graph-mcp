"use client";

import { useState, useEffect, useRef } from "react";
import { api, type CycleEntry } from "@/lib/api";
import ToolPanel, { ResultSection, SummaryBar, InputField, SubmitButton } from "@/components/ToolPanel";
import { getNodeColor } from "@/lib/graphUtils";

function CycleRing({ cycle, index }: { cycle: CycleEntry; index: number }) {
  const nodes = cycle.nodes;
  const size = 200;
  const cx = size / 2;
  const cy = size / 2;
  const radius = 70;

  const positions = nodes.map((_, i) => {
    const angle = (2 * Math.PI * i) / nodes.length - Math.PI / 2;
    return {
      x: cx + radius * Math.cos(angle),
      y: cy + radius * Math.sin(angle),
    };
  });

  return (
    <div className="p-4 rounded-lg border" style={{ background: "var(--bg-card)", borderColor: "var(--border)" }}>
      <div className="text-xs font-medium mb-3" style={{ color: "var(--text-muted)" }}>
        Cycle {index + 1} ({nodes.length} nodes)
      </div>
      <div className="flex items-center gap-4">
        <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`}>
          {/* Arrows between nodes */}
          <defs>
            <marker id={`arrow-${index}`} markerWidth="8" markerHeight="6" refX="8" refY="3" orient="auto">
              <polygon points="0 0, 8 3, 0 6" fill="var(--text-muted)" />
            </marker>
          </defs>
          {positions.map((pos, i) => {
            const next = positions[(i + 1) % positions.length];
            const dx = next.x - pos.x;
            const dy = next.y - pos.y;
            const len = Math.sqrt(dx * dx + dy * dy);
            const nodeRadius = 16;
            // Shorten line by node radius at both ends
            const sx = pos.x + (dx / len) * nodeRadius;
            const sy = pos.y + (dy / len) * nodeRadius;
            const ex = next.x - (dx / len) * nodeRadius;
            const ey = next.y - (dy / len) * nodeRadius;
            return (
              <line
                key={`edge-${i}`}
                x1={sx} y1={sy} x2={ex} y2={ey}
                stroke="var(--text-muted)"
                strokeWidth={1.5}
                markerEnd={`url(#arrow-${index})`}
                opacity={0.5}
              />
            );
          })}
          {positions.map((pos, i) => {
            const node = nodes[i];
            return (
              <g key={`node-${node.id}`}>
                <circle cx={pos.x} cy={pos.y} r={14} fill={getNodeColor(node.kind)} opacity={0.9} />
                <text
                  x={pos.x}
                  y={pos.y + 24}
                  textAnchor="middle"
                  fill="var(--text-muted)"
                  fontSize={8}
                  fontFamily="monospace"
                >
                  {node.name.length > 12 ? node.name.slice(0, 11) + "..." : node.name}
                </text>
              </g>
            );
          })}
        </svg>
        <div className="flex-1 space-y-1">
          {nodes.map((n, j) => {
            const sig = n.params ? `${n.name}(${n.params})` : n.name;
            const display = n.return_type ? `${sig} → ${n.return_type}` : sig;
            return (
              <div key={n.id} className="flex items-center gap-2 text-xs">
                <span className="w-2 h-2 rounded-full shrink-0" style={{ background: getNodeColor(n.kind) }} />
                <code className="font-medium">{display}</code>
                <span style={{ color: "var(--text-muted)" }}>{n.file_path}:{n.line_start}</span>
                {j < nodes.length - 1 && <span style={{ color: "var(--text-muted)" }}>→</span>}
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
}

export default function CyclesPage() {
  const [scope, setScope] = useState("");
  const [results, setResults] = useState<CycleEntry[] | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const autoRan = useRef(false);

  async function run(scopeOverride?: string) {
    setLoading(true);
    setError(null);
    try {
      setResults(await api.getDependencyCycles(scopeOverride ?? scope));
    } catch (e) {
      setError((e as Error).message);
    }
    setLoading(false);
  }

  // Auto-run on page load
  useEffect(() => {
    if (!autoRan.current) {
      autoRan.current = true;
      run("");
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  return (
    <ToolPanel title="Dependency Cycles" description="Find circular dependencies using Tarjan's algorithm.">
      <div className="flex gap-3 items-end">
        <div className="flex-1"><InputField label="Scope (optional)" value={scope} onChange={setScope} placeholder="e.g. services/" /></div>
        <SubmitButton onClick={() => run()} disabled={loading} label={loading ? "Loading..." : "Run"} />
      </div>

      {error && <div className="mt-4 text-sm" style={{ color: "var(--red)" }}>{error}</div>}

      {results && results.length > 0 && (
        <SummaryBar>
          <span className="font-medium">Found {results.length} cycle{results.length !== 1 ? "s" : ""}</span>
          <span>·</span>
          <span>involving {results.reduce((s, c) => s + c.nodes.length, 0)} nodes</span>
        </SummaryBar>
      )}

      <ResultSection loading={loading} empty={results !== null && results.length === 0}>
        {results?.map((cycle, i) => (
          <CycleRing key={i} cycle={cycle} index={i} />
        ))}
      </ResultSection>
    </ToolPanel>
  );
}
