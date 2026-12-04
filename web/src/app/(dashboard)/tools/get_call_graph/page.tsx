"use client";

import { Suspense, useState, useCallback, useMemo } from "react";
import { useSearchParams } from "next/navigation";
import dynamic from "next/dynamic";
import { ChevronRight, ChevronDown } from "lucide-react";
import { api, type CallGraphEntry, type Node } from "@/lib/api";
import ToolPanel, { ResultSection, SummaryBar, SearchableInput, InputField, SubmitButton } from "@/components/ToolPanel";
import { getNodeColor } from "@/lib/graphUtils";

const ForceGraph2D = dynamic(() => import("react-force-graph-2d"), { ssr: false });

interface TreeNode {
  entry: CallGraphEntry;
  children: TreeNode[];
}

function buildTree(entries: CallGraphEntry[]): TreeNode[] {
  if (entries.length === 0) return [];
  const roots: TreeNode[] = [];
  const stack: { node: TreeNode; depth: number }[] = [];

  for (const entry of entries) {
    const treeNode: TreeNode = { entry, children: [] };
    // Pop stack until we find parent depth
    while (stack.length > 0 && stack[stack.length - 1].depth >= entry.depth) {
      stack.pop();
    }
    if (stack.length === 0) {
      roots.push(treeNode);
    } else {
      stack[stack.length - 1].node.children.push(treeNode);
    }
    stack.push({ node: treeNode, depth: entry.depth });
  }
  return roots;
}

function TreeItem({ node, defaultExpanded = true }: { node: TreeNode; defaultExpanded?: boolean }) {
  const [expanded, setExpanded] = useState(defaultExpanded);
  const n = node.entry.node;
  const sig = n.params ? `${n.name}(${n.params})` : n.name;
  const display = n.return_type ? `${sig} → ${n.return_type}` : sig;
  const hasChildren = node.children.length > 0;

  return (
    <div>
      <div
        className="flex items-center gap-1 py-1 px-1 rounded hover:bg-white/5 cursor-pointer group"
        onClick={() => hasChildren && setExpanded(!expanded)}
      >
        <span className="w-4 h-4 flex items-center justify-center shrink-0" style={{ color: "var(--text-muted)" }}>
          {hasChildren ? (expanded ? <ChevronDown size={14} /> : <ChevronRight size={14} />) : null}
        </span>
        <span className="w-2 h-2 rounded-full shrink-0" style={{ background: getNodeColor(n.kind) }} />
        <code className="text-sm font-medium truncate">{display}</code>
        <span className="text-xs ml-2 shrink-0" style={{ color: "var(--text-muted)" }}>
          {n.file_path}:{n.line_start}
        </span>
        <span className="text-xs px-1.5 py-0.5 rounded ml-1 shrink-0" style={{ background: "var(--border)", color: "var(--text-muted)" }}>
          {n.kind}
        </span>
      </div>
      {expanded && hasChildren && (
        <div className="ml-6 border-l" style={{ borderColor: "var(--border)" }}>
          {node.children.map((child, i) => (
            <TreeItem key={`${child.entry.node.id}-${i}`} node={child} defaultExpanded={node.entry.depth < 2} />
          ))}
        </div>
      )}
    </div>
  );
}

function CallGraphInner() {
  const searchParams = useSearchParams();
  const [fn, setFn] = useState(searchParams.get("function") || "");
  const [depth, setDepth] = useState("3");
  const [results, setResults] = useState<CallGraphEntry[] | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [viewMode, setViewMode] = useState<"tree" | "graph">("tree");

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

  const tree = useMemo(() => (results ? buildTree(results) : []), [results]);

  // Build mini force-graph data for the call chain
  const graphData = useMemo(() => {
    if (!results || results.length === 0) return null;
    const nodeMap = new Map<number, Node>();
    for (const e of results) nodeMap.set(e.node.id, e.node);
    const nodes = [...nodeMap.values()].map((n) => ({
      id: String(n.id),
      name: n.name,
      kind: n.kind,
      color: getNodeColor(n.kind),
      val: 4,
    }));
    // Build edges from depth relationships
    const links: { source: string; target: string }[] = [];
    const depthStack: CallGraphEntry[] = [];
    for (const entry of results) {
      while (depthStack.length > 0 && depthStack[depthStack.length - 1].depth >= entry.depth) {
        depthStack.pop();
      }
      if (depthStack.length > 0) {
        links.push({
          source: String(depthStack[depthStack.length - 1].node.id),
          target: String(entry.node.id),
        });
      }
      depthStack.push(entry);
    }
    return { nodes, links };
  }, [results]);

  const nodeCanvasObject = useCallback(
    (node: { x?: number; y?: number; name?: string; color?: string; val?: number }, ctx: CanvasRenderingContext2D) => {
      const x = node.x ?? 0;
      const y = node.y ?? 0;
      const r = 5;
      ctx.beginPath();
      ctx.arc(x, y, r, 0, 2 * Math.PI);
      ctx.fillStyle = node.color || "#3b82f6";
      ctx.fill();
      ctx.font = "4px sans-serif";
      ctx.textAlign = "center";
      ctx.textBaseline = "top";
      ctx.fillStyle = "rgba(255,255,255,0.8)";
      ctx.fillText(node.name || "", x, y + r + 2);
    },
    []
  );

  return (
    <ToolPanel title="Call Graph" description="Get the call graph for a function. Shows all functions called recursively.">
      <div className="flex gap-3 items-end">
        <div className="flex-1">
          <SearchableInput label="Function" value={fn} onChange={setFn} placeholder="Start typing to search..." />
        </div>
        <div className="w-24"><InputField label="Depth" value={depth} onChange={setDepth} type="number" /></div>
        <SubmitButton onClick={run} disabled={!fn || loading} />
      </div>

      {error && <div className="mt-4 text-sm" style={{ color: "var(--red)" }}>{error}</div>}

      {results !== null && results.length > 0 && (
        <SummaryBar>
          <span className="font-medium">{results.length} nodes in call tree</span>
          <span>·</span>
          <span>{new Set(results.map((r) => r.node.file_path)).size} files</span>
          <span>·</span>
          <span>max depth {Math.max(...results.map((r) => r.depth))}</span>
        </SummaryBar>
      )}

      {results !== null && results.length > 0 && (
        <div className="mt-4 flex gap-1">
          <button
            onClick={() => setViewMode("tree")}
            className="px-3 py-1 rounded text-xs font-medium"
            style={{
              background: viewMode === "tree" ? "var(--accent)" : "transparent",
              color: viewMode === "tree" ? "white" : "var(--text-muted)",
              border: "1px solid var(--border)",
            }}
          >
            Tree View
          </button>
          <button
            onClick={() => setViewMode("graph")}
            className="px-3 py-1 rounded text-xs font-medium"
            style={{
              background: viewMode === "graph" ? "var(--accent)" : "transparent",
              color: viewMode === "graph" ? "white" : "var(--text-muted)",
              border: "1px solid var(--border)",
            }}
          >
            Graph View
          </button>
        </div>
      )}

      <ResultSection loading={loading} empty={results !== null && results.length === 0}>
        {viewMode === "tree" && tree.length > 0 && (
          <div className="font-mono">
            {tree.map((node, i) => (
              <TreeItem key={`${node.entry.node.id}-${i}`} node={node} />
            ))}
          </div>
        )}
        {viewMode === "graph" && graphData && (
          <div className="rounded-lg border overflow-hidden" style={{ background: "var(--bg-card)", borderColor: "var(--border)", height: 400 }}>
            <ForceGraph2D
              graphData={graphData as never}
              width={700}
              height={400}
              nodeCanvasObject={nodeCanvasObject as never}
              linkColor={() => "#555"}
              linkWidth={1}
              linkDirectionalArrowLength={4}
              linkDirectionalArrowRelPos={1}
              backgroundColor="transparent"
              cooldownTicks={80}
            />
          </div>
        )}
      </ResultSection>
    </ToolPanel>
  );
}

export default function CallGraphPage() {
  return <Suspense><CallGraphInner /></Suspense>;
}
