"use client";

import { useEffect, useState, useCallback, useRef } from "react";
import dynamic from "next/dynamic";
import { api } from "@/lib/api";
import { toForceGraphData, type GraphNode, type ForceGraphData } from "@/lib/graphUtils";
import NodeDetails from "./NodeDetails";

const ForceGraph2D = dynamic(() => import("react-force-graph-2d"), { ssr: false });

interface Props {
  width?: number;
  height?: number;
  mini?: boolean;
}

export default function GraphViewer({ width, height, mini = false }: Props) {
  const [data, setData] = useState<ForceGraphData | null>(null);
  const [selected, setSelected] = useState<GraphNode | null>(null);
  const [error, setError] = useState<string | null>(null);
  const containerRef = useRef<HTMLDivElement>(null);
  const [dims, setDims] = useState({ w: width || 800, h: height || 600 });

  useEffect(() => {
    api.getGraph()
      .then(({ nodes, edges }) => setData(toForceGraphData(nodes, edges)))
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

  const handleNodeClick = useCallback((node: GraphNode) => {
    if (!mini) setSelected(node);
  }, [mini]);

  const nodeCanvasObject = useCallback(
    (node: GraphNode & { x?: number; y?: number }, ctx: CanvasRenderingContext2D) => {
      const x = node.x ?? 0;
      const y = node.y ?? 0;
      const r = mini ? 2 : Math.sqrt(node.val) * 2;

      ctx.beginPath();
      ctx.arc(x, y, r, 0, 2 * Math.PI);
      ctx.fillStyle = node.color;
      ctx.fill();

      if (!mini && r > 2) {
        ctx.font = `${Math.max(2, r * 0.8)}px sans-serif`;
        ctx.textAlign = "center";
        ctx.textBaseline = "top";
        ctx.fillStyle = "rgba(255,255,255,0.7)";
        ctx.fillText(node.name, x, y + r + 1);
      }
    },
    [mini]
  );

  if (error) {
    return (
      <div className="flex items-center justify-center h-full text-sm" style={{ color: "var(--text-muted)" }}>
        Failed to load graph: {error}
      </div>
    );
  }

  if (!data) {
    return (
      <div className="flex items-center justify-center h-full text-sm" style={{ color: "var(--text-muted)" }}>
        Loading graph...
      </div>
    );
  }

  return (
    <div ref={containerRef} className="relative w-full h-full">
      <ForceGraph2D
        graphData={data as never}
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
        linkWidth={0.5}
        linkDirectionalArrowLength={mini ? 0 : 3}
        linkDirectionalArrowRelPos={1}
        backgroundColor="transparent"
        cooldownTicks={mini ? 50 : 100}
        enableZoomInteraction={!mini}
        enablePanInteraction={!mini}
        enableNodeDrag={!mini}
      />
      {!mini && <NodeDetails node={selected} onClose={() => setSelected(null)} />}

      {!mini && data.nodes.length > 0 && (
        <div
          className="absolute bottom-4 left-4 flex gap-3 px-3 py-2 rounded-lg text-xs"
          style={{ background: "var(--bg-card)", border: "1px solid var(--border)" }}
        >
          {[
            { label: "Function", color: "#3b82f6" },
            { label: "Class", color: "#22c55e" },
            { label: "Method", color: "#a855f7" },
            { label: "Module", color: "#f97316" },
          ].map(({ label, color }) => (
            <span key={label} className="flex items-center gap-1">
              <span className="w-2 h-2 rounded-full" style={{ background: color }} />
              {label}
            </span>
          ))}
        </div>
      )}
    </div>
  );
}
