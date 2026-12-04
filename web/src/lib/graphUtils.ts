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
  lineStart: number;
  lineEnd: number;
  params: string;
  returnType: string;
  docstring: string;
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
    lineStart: n.line_start,
    lineEnd: n.line_end,
    params: n.params || "",
    returnType: n.return_type || "",
    docstring: n.docstring || "",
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

/** Filter nodes by kind set and file path pattern */
export function filterNodes(
  nodes: Node[],
  edges: Edge[],
  kinds: Set<string>,
  filePattern: string
): { nodes: Node[]; edges: Edge[] } {
  const pattern = filePattern.toLowerCase();
  const filtered = nodes.filter(
    (n) =>
      (kinds.size === 0 || kinds.has(n.kind)) &&
      (!pattern || n.file_path.toLowerCase().includes(pattern))
  );
  const idSet = new Set(filtered.map((n) => n.id));
  const filteredEdges = edges.filter(
    (e) => idSet.has(e.source_id) && idSet.has(e.target_id)
  );
  return { nodes: filtered, edges: filteredEdges };
}

/** Get the top N most-connected nodes */
export function getMostConnected(
  nodes: Node[],
  edges: Edge[],
  limit: number
): { nodes: Node[]; edges: Edge[] } {
  const degree = new Map<number, number>();
  for (const n of nodes) degree.set(n.id, 0);
  for (const e of edges) {
    degree.set(e.source_id, (degree.get(e.source_id) || 0) + 1);
    degree.set(e.target_id, (degree.get(e.target_id) || 0) + 1);
  }
  const sorted = [...nodes].sort(
    (a, b) => (degree.get(b.id) || 0) - (degree.get(a.id) || 0)
  );
  const top = sorted.slice(0, limit);
  const idSet = new Set(top.map((n) => n.id));
  return {
    nodes: top,
    edges: edges.filter((e) => idSet.has(e.source_id) && idSet.has(e.target_id)),
  };
}

/** Aggregate nodes into file-level view */
export interface FileNode {
  id: string;
  name: string; // file path
  nodeCount: number;
}

export interface FileLink {
  source: string;
  target: string;
  weight: number;
}

export interface FileGraphData {
  nodes: FileNode[];
  links: FileLink[];
}

export function toFileGraphData(nodes: Node[], edges: Edge[]): FileGraphData {
  // Map node id -> file_path
  const nodeToFile = new Map<number, string>();
  const fileCounts = new Map<string, number>();
  for (const n of nodes) {
    nodeToFile.set(n.id, n.file_path);
    fileCounts.set(n.file_path, (fileCounts.get(n.file_path) || 0) + 1);
  }

  // Count inter-file edges
  const edgeMap = new Map<string, number>();
  for (const e of edges) {
    const sf = nodeToFile.get(e.source_id);
    const tf = nodeToFile.get(e.target_id);
    if (sf && tf && sf !== tf) {
      const key = `${sf}|||${tf}`;
      edgeMap.set(key, (edgeMap.get(key) || 0) + 1);
    }
  }

  const fileNodes: FileNode[] = [...fileCounts.entries()].map(([fp, count]) => ({
    id: fp,
    name: fp,
    nodeCount: count,
  }));

  const fileLinks: FileLink[] = [...edgeMap.entries()].map(([key, weight]) => {
    const [source, target] = key.split("|||");
    return { source, target, weight };
  });

  return { nodes: fileNodes, links: fileLinks };
}
