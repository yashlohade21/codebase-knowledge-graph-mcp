import type { Node, Edge } from "./api";

export interface GraphNode {
  id: string;
  name: string;
  kind: string;
  language: string;
  filePath: string;
  qualifiedName: string;
  color: string;
  val: number; // node size
}

export interface GraphLink {
  source: string;
  target: string;
  kind: string;
  color: string;
  dashed: boolean;
}

export interface ForceGraphData {
  nodes: GraphNode[];
  links: GraphLink[];
}

const NODE_COLORS: Record<string, string> = {
  function: "#3b82f6",   // blue
  class: "#22c55e",      // green
  method: "#a855f7",     // purple
  module: "#f97316",     // orange
  variable: "#eab308",   // yellow
};

const NODE_SIZES: Record<string, number> = {
  class: 8,
  module: 6,
  function: 4,
  method: 3,
  variable: 2,
};

const EDGE_COLORS: Record<string, string> = {
  calls: "#3b82f6",
  imports: "#f97316",
  inherits: "#22c55e",
  contains: "#555555",
};

export function getNodeColor(kind: string): string {
  return NODE_COLORS[kind] || "#888888";
}

export function getEdgeColor(kind: string): string {
  return EDGE_COLORS[kind] || "#555555";
}

export function isEdgeDashed(kind: string): boolean {
  return kind === "imports" || kind === "inherits";
}

export function toForceGraphData(nodes: Node[], edges: Edge[]): ForceGraphData {
  const nodeMap = new Set(nodes.map((n) => n.id));

  const graphNodes: GraphNode[] = nodes.map((n) => ({
    id: String(n.id),
    name: n.name,
    kind: n.kind,
    language: n.language,
    filePath: n.file_path,
    qualifiedName: n.qualified_name,
    color: getNodeColor(n.kind),
    val: NODE_SIZES[n.kind] || 3,
  }));

  const graphLinks: GraphLink[] = edges
    .filter((e) => nodeMap.has(e.source_id) && nodeMap.has(e.target_id))
    .map((e) => ({
      source: String(e.source_id),
      target: String(e.target_id),
      kind: e.kind,
      color: getEdgeColor(e.kind),
      dashed: isEdgeDashed(e.kind),
    }));

  return { nodes: graphNodes, links: graphLinks };
}
