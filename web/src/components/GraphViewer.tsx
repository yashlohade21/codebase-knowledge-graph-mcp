"use client";

import { useEffect, useState, useCallback, useRef, useMemo } from "react";
import dynamic from "next/dynamic";
import { Search, ZoomIn, Layers, Network } from "lucide-react";
import { api, type Node, type Edge } from "@/lib/api";
import {
  toForceGraphData,
  toFileGraphData,
  filterNodes,
  getMostConnected,
  getNodeColor,
  type GraphNode,
  type ForceGraphData,
  type FileGraphData,
} from "@/lib/graphUtils";
import NodeDetails from "./NodeDetails";

const ForceGraph2D = dynamic(() => import("react-force-graph-2d"), { ssr: false });

const KIND_OPTIONS = ["function", "class", "method", "module"];
const DEFAULT_LIMIT = 100;
const FILE_VIEW_THRESHOLD = 150;

interface Props {
  width?: number;
  height?: number;
  mini?: boolean;
}

export default function GraphViewer({ width, height, mini = false }: Props) {
  const [rawNodes, setRawNodes] = useState<Node[]>([]);
  const [rawEdges, setRawEdges] = useState<Edge[]>([]);
  const [selected, setSelected] = useState<GraphNode | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loaded, setLoaded] = useState(false);
  const containerRef = useRef<HTMLDivElement>(null);
  const graphRef = useRef<{ zoomToFit: (ms?: number) => void } | null>(null);
  const [dims, setDims] = useState({ w: width || 800, h: height || 600 });

  // Filters
  const [kindFilters, setKindFilters] = useState<Set<string>>(new Set());
  const [fileFilter, setFileFilter] = useState("");
  const [searchQuery, setSearchQuery] = useState("");
  const [nodeLimit, setNodeLimit] = useState(DEFAULT_LIMIT);
  const [viewMode, setViewMode] = useState<"node" | "file">("node");

  useEffect(() => {
    api.getGraph()
      .then(({ nodes, edges }) => {
        setRawNodes(nodes);
        setRawEdges(edges);
        setLoaded(true);
        // Auto-switch to file view for large projects
        if (nodes.length > FILE_VIEW_THRESHOLD) {
          setViewMode("file");
        }
      })
      .catch((e) => setError(e.message));
  }, []);

  useEffect(() => {
    if (width && height) {
      setDims({ w: width, h: height });
      return;
    }
    function resize() {
      if (containerRef.current) {
        setDims({
          w: containerRef.current.clientWidth,
          h: containerRef.current.clientHeight,
        });
      }
    }
    resize();
    window.addEventListener("resize", resize);
    return () => window.removeEventListener("resize", resize);
  }, [width, height]);

  // Compute filtered + limited node data
  const nodeGraphData: ForceGraphData | null = useMemo(() => {
    if (!loaded) return null;
    let { nodes, edges } = filterNodes(rawNodes, rawEdges, kindFilters, fileFilter);
    ({ nodes, edges } = getMostConnected(nodes, edges, nodeLimit));
    return toForceGraphData(nodes, edges);
  }, [loaded, rawNodes, rawEdges, kindFilters, fileFilter, nodeLimit]);

  // Compute file-level data
  const fileGraphData: FileGraphData | null = useMemo(() => {
    if (!loaded) return null;
    const { nodes, edges } = filterNodes(rawNodes, rawEdges, kindFilters, fileFilter);
    return toFileGraphData(nodes, edges);
  }, [loaded, rawNodes, rawEdges, kindFilters, fileFilter]);

  const activeData = viewMode === "file" ? fileGraphData : nodeGraphData;

  // For file view, convert to ForceGraphData format
  const forceData: ForceGraphData | null = useMemo(() => {
    if (viewMode === "node") return nodeGraphData;
    if (!fileGraphData) return null;
    return {
      nodes: fileGraphData.nodes.map((f) => ({
        id: f.id,
        name: f.name.split("/").pop() || f.name,
        kind: "file",
        language: "",
        filePath: f.name,
        qualifiedName: f.name,
        color: "#6366f1",
        val: Math.max(3, Math.sqrt(f.nodeCount) * 3),
      })),
      links: fileGraphData.links.map((l) => ({
        source: l.source,
        target: l.target,
        kind: "dependency",
        color: `rgba(100,100,255,${Math.min(1, l.weight / 5)})`,
        dashed: false,
      })),
    };
  }, [viewMode, nodeGraphData, fileGraphData]);

  // Search highlight
  const highlightNodeId = useMemo(() => {
    if (!searchQuery || !forceData) return null;
    const q = searchQuery.toLowerCase();
    const match = forceData.nodes.find(
      (n) => n.name.toLowerCase().includes(q) || n.qualifiedName.toLowerCase().includes(q)
    );
    return match?.id ?? null;
  }, [searchQuery, forceData]);

  // Zoom to highlighted node
  useEffect(() => {
    if (highlightNodeId && graphRef.current) {
      const node = forceData?.nodes.find((n) => n.id === highlightNodeId);
      if (node) {
        // Force graph's zoomToFit doesn't target single nodes, but we trigger a re-render
      }
    }
  }, [highlightNodeId, forceData]);

  const toggleKind = (kind: string) => {
    setKindFilters((prev) => {
      const next = new Set(prev);
      if (next.has(kind)) next.delete(kind);
      else next.add(kind);
      return next;
    });
  };

  const handleNodeClick = useCallback((node: GraphNode) => {
    if (!mini) setSelected(node);
  }, [mini]);

  const nodeCanvasObject = useCallback(
    (node: GraphNode & { x?: number; y?: number }, ctx: CanvasRenderingContext2D) => {
      const x = node.x ?? 0;
      const y = node.y ?? 0;
      const r = mini ? 2 : Math.sqrt(node.val) * 2;
      const isHighlighted = highlightNodeId === node.id;

      if (isHighlighted) {
        ctx.beginPath();
        ctx.arc(x, y, r + 4, 0, 2 * Math.PI);
        ctx.fillStyle = "rgba(255,255,0,0.3)";
        ctx.fill();
      }

      ctx.beginPath();
      ctx.arc(x, y, r, 0, 2 * Math.PI);
      ctx.fillStyle = isHighlighted ? "#fbbf24" : node.color;
      ctx.fill();

      if (!mini && r > 2) {
        ctx.font = `${Math.max(2, r * 0.8)}px sans-serif`;
        ctx.textAlign = "center";
        ctx.textBaseline = "top";
        ctx.fillStyle = "rgba(255,255,255,0.7)";
        ctx.fillText(node.name, x, y + r + 1);
      }
    },
    [mini, highlightNodeId]
  );

  const totalNodes = rawNodes.length;
  const shownNodes = forceData?.nodes.length ?? 0;

  if (error) {
    return (
      <div className="flex items-center justify-center h-full text-sm" style={{ color: "var(--text-muted)" }}>
        Failed to load graph: {error}
      </div>
    );
  }

  if (!loaded) {
    return (
      <div className="flex items-center justify-center h-full text-sm" style={{ color: "var(--text-muted)" }}>
        Loading graph...
      </div>
    );
  }

  return (
    <div ref={containerRef} className="relative w-full h-full">
      {/* Filter Bar */}
      {!mini && (
        <div
          className="absolute top-3 left-3 right-3 z-10 flex flex-wrap items-center gap-2 px-3 py-2 rounded-lg text-xs"
          style={{ background: "var(--bg-card)", border: "1px solid var(--border)", backdropFilter: "blur(8px)" }}
        >
          {/* Kind checkboxes */}
          {KIND_OPTIONS.map((kind) => (
            <label key={kind} className="flex items-center gap-1 cursor-pointer select-none">
              <input
                type="checkbox"
                checked={kindFilters.size === 0 || kindFilters.has(kind)}
                onChange={() => toggleKind(kind)}
                className="w-3 h-3 rounded"
              />
              <span className="w-2 h-2 rounded-full" style={{ background: getNodeColor(kind) }} />
              <span className="capitalize">{kind}</span>
            </label>
          ))}

          <span style={{ color: "var(--border)" }}>|</span>

          {/* File path filter */}
          <input
            type="text"
            value={fileFilter}
            onChange={(e) => setFileFilter(e.target.value)}
            placeholder="Filter by file..."
            className="bg-transparent outline-none text-xs px-2 py-1 rounded border"
            style={{ borderColor: "var(--border)", color: "var(--text)", width: "140px" }}
          />

          {/* Search box */}
          <div className="flex items-center gap-1 px-2 py-1 rounded border" style={{ borderColor: "var(--border)" }}>
            <Search size={12} style={{ color: "var(--text-muted)" }} />
            <input
              type="text"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              placeholder="Find node..."
              className="bg-transparent outline-none text-xs"
              style={{ color: "var(--text)", width: "100px" }}
            />
          </div>

          <span style={{ color: "var(--border)" }}>|</span>

          {/* View toggle */}
          <button
            onClick={() => setViewMode(viewMode === "node" ? "file" : "node")}
            className="flex items-center gap-1 px-2 py-1 rounded"
            style={{
              background: viewMode === "file" ? "var(--accent)" : "transparent",
              color: viewMode === "file" ? "white" : "var(--text-muted)",
              border: "1px solid var(--border)",
            }}
            title={viewMode === "file" ? "Switch to node view" : "Switch to file view"}
          >
            {viewMode === "file" ? <Layers size={12} /> : <Network size={12} />}
            {viewMode === "file" ? "Files" : "Nodes"}
          </button>

          {/* Node limit slider (only in node mode) */}
          {viewMode === "node" && (
            <div className="flex items-center gap-1">
              <input
                type="range"
                min={20}
                max={Math.max(totalNodes, 20)}
                value={Math.min(nodeLimit, totalNodes)}
                onChange={(e) => setNodeLimit(parseInt(e.target.value))}
                className="w-20 h-1"
              />
              <span style={{ color: "var(--text-muted)" }}>{Math.min(nodeLimit, totalNodes)}</span>
            </div>
          )}

          {/* Zoom to fit */}
          <button
            onClick={() => graphRef.current?.zoomToFit(400)}
            className="p-1 rounded"
            style={{ color: "var(--text-muted)", border: "1px solid var(--border)" }}
            title="Zoom to fit"
          >
            <ZoomIn size={12} />
          </button>
        </div>
      )}

      {forceData && (
        <ForceGraph2D
          ref={graphRef as never}
          graphData={forceData as never}
          width={dims.w}
          height={dims.h}
          nodeCanvasObject={nodeCanvasObject as never}
          nodePointerAreaPaint={((node: GraphNode & { x?: number; y?: number }, color: string, ctx: CanvasRenderingContext2D) => {
            const r = Math.sqrt(node.val) * 2 + 2;
            ctx.beginPath();
            ctx.arc(node.x ?? 0, node.y ?? 0, r, 0, 2 * Math.PI);
            ctx.fillStyle = color;
            ctx.fill();
          }) as never}
          onNodeClick={handleNodeClick as never}
          linkColor={((link: { color?: string }) => link.color || "#555") as never}
          linkWidth={viewMode === "file" ? 1.5 : 0.5}
          linkDirectionalArrowLength={mini ? 0 : 3}
          linkDirectionalArrowRelPos={1}
          backgroundColor="transparent"
          cooldownTicks={mini ? 50 : 100}
          enableZoomInteraction={!mini}
          enablePanInteraction={!mini}
          enableNodeDrag={!mini}
        />
      )}

      {!mini && <NodeDetails node={selected} onClose={() => setSelected(null)} />}

      {/* Bottom bar: legend + node count */}
      {!mini && (
        <div
          className="absolute bottom-4 left-4 right-4 flex items-center justify-between px-3 py-2 rounded-lg text-xs"
          style={{ background: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          <div className="flex gap-3">
            {viewMode === "node" ? (
              [
                { label: "Function", color: "#3b82f6" },
                { label: "Class", color: "#22c55e" },
                { label: "Method", color: "#a855f7" },
                { label: "Module", color: "#f97316" },
              ].map(({ label, color }) => (
                <span key={label} className="flex items-center gap-1">
                  <span className="w-2 h-2 rounded-full" style={{ background: color }} />
                  {label}
                </span>
              ))
            ) : (
              <span className="flex items-center gap-1">
                <span className="w-2 h-2 rounded-full" style={{ background: "#6366f1" }} />
                File (size = symbol count)
              </span>
            )}
          </div>
          <span style={{ color: "var(--text-muted)" }}>
            Showing {shownNodes} / {totalNodes} {viewMode === "file" ? "files" : "nodes"}
          </span>
        </div>
      )}
    </div>
  );
}
