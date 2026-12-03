"use client";

import { X } from "lucide-react";
import { getNodeColor } from "@/lib/graphUtils";
import type { GraphNode } from "@/lib/graphUtils";
import Link from "next/link";

interface Props {
  node: GraphNode | null;
  onClose: () => void;
}

export default function NodeDetails({ node, onClose }: Props) {
  if (!node) return null;

  return (
    <div
      className="absolute right-4 top-4 w-72 rounded-lg border p-4 z-10"
      style={{ background: "var(--bg-card)", borderColor: "var(--border)" }}
    >
      <div className="flex items-center justify-between mb-3">
        <div className="flex items-center gap-2">
          <span
            className="w-3 h-3 rounded-full"
            style={{ background: getNodeColor(node.kind) }}
          />
          <span className="font-bold text-sm">{node.name}</span>
        </div>
        <button onClick={onClose} className="p-1 rounded hover:bg-white/10">
          <X size={14} />
        </button>
      </div>

      <dl className="text-xs space-y-2" style={{ color: "var(--text-muted)" }}>
        <div>
          <dt className="font-medium text-white/60">Kind</dt>
          <dd className="capitalize">{node.kind}</dd>
        </div>
        <div>
          <dt className="font-medium text-white/60">Qualified Name</dt>
          <dd className="break-all">{node.qualifiedName}</dd>
        </div>
        <div>
          <dt className="font-medium text-white/60">File</dt>
          <dd className="break-all">{node.filePath}</dd>
        </div>
        <div>
          <dt className="font-medium text-white/60">Language</dt>
          <dd className="capitalize">{node.language}</dd>
        </div>
      </dl>

      <div className="mt-3 pt-3 border-t flex flex-col gap-1" style={{ borderColor: "var(--border)" }}>
        <Link
          href={`/tools/get_call_graph?function=${encodeURIComponent(node.qualifiedName)}`}
          className="text-xs px-2 py-1 rounded hover:bg-white/5"
          style={{ color: "var(--accent)" }}
        >
          View call graph
        </Link>
        <Link
          href={`/tools/get_callers?function=${encodeURIComponent(node.qualifiedName)}`}
          className="text-xs px-2 py-1 rounded hover:bg-white/5"
          style={{ color: "var(--accent)" }}
        >
          Find callers
        </Link>
        <Link
          href={`/tools/get_change_impact?function=${encodeURIComponent(node.qualifiedName)}`}
          className="text-xs px-2 py-1 rounded hover:bg-white/5"
          style={{ color: "var(--accent)" }}
        >
          Analyze impact
        </Link>
      </div>
    </div>
  );
}
