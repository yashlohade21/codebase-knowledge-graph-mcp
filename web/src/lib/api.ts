const API_BASE =
  typeof window !== "undefined" && window.location.port === "3000"
    ? "http://localhost:8080/api"
    : "/api";

export interface Node {
  id: number;
  kind: string;
  name: string;
  qualified_name: string;
  file_path: string;
  language: string;
  line_start: number;
  line_end: number;
  params?: string;
  return_type?: string;
  docstring?: string;
}

export interface Edge {
  id: number;
  kind: string;
  source_id: number;
  target_id: number;
}

export interface CallGraphEntry {
  node: Node;
  depth: number;
}

export interface ImpactEntry {
  node: Node;
  severity: "high" | "medium" | "low";
  path: string;
}

export interface CycleEntry {
  nodes: Node[];
}

export interface DeadCodeResult {
  nodes: Node[];
  entry_points_excluded: number;
  dynamic_call_sites: number;
  caveats?: string[];
}

export interface CriticalFile {
  file_path: string;
  score: number;
  in_degree: number;
}

export interface SearchResult {
  node: Node;
  similarity: number;
}

export interface Stats {
  nodes_by_kind: Record<string, number>;
  edges_by_kind: Record<string, number>;
  language_breakdown: Record<string, number>;
  total_nodes: number;
  total_edges: number;
  file_count: number;
  directory_roots: string[];
  last_indexed_at?: string;
}

export interface GraphData {
  nodes: Node[];
  edges: Edge[];
}

export interface FunctionSignatureResult {
  node: Node;
  docstring: string;
  parent: Node | null;
  children: Node[];
}

export interface ModuleDependenciesResult {
  file_path: string;
  imports: Node[];
  imported_by: Node[];
  symbols: Node[];
}

export interface ImpactSummary {
  high: number;
  medium: number;
  low: number;
}

export interface ContextForEditResult {
  target: Node;
  signature: string;
  docstring: string;
  callers: Node[];
  callees: Node[];
  parent: Node | null;
  siblings: Node[];
  impact_summary: ImpactSummary;
  file_symbols: Node[];
}

async function fetchJSON<T>(url: string, options?: RequestInit): Promise<T> {
  const res = await fetch(`${API_BASE}${url}`, options);
  if (!res.ok) {
    const text = await res.text();
    throw new Error(text || res.statusText);
  }
  return res.json();
}

export interface IndexStatus {
  state: "idle" | "running" | "done" | "failed";
  output: string[];
  started_at?: string;
  ended_at?: string;
  error?: string;
}

export const api = {
  getStats: () => fetchJSON<Stats>("/stats"),

  getGraph: () => fetchJSON<GraphData>("/graph"),

  callTool: <T>(name: string, args: Record<string, unknown>) =>
    fetchJSON<T>(`/tools/${name}`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(args),
    }),

  getCallGraph: (fn: string, depth: number) =>
    api.callTool<CallGraphEntry[]>("get_call_graph", { function: fn, depth }),

  getCallers: (fn: string) =>
    api.callTool<Node[]>("get_callers", { function: fn }),

  getChangeImpact: (fn: string, changeType: string) =>
    api.callTool<ImpactEntry[]>("get_change_impact", {
      function: fn,
      change_type: changeType,
    }),

  findDeadCode: (scope: string) =>
    api.callTool<DeadCodeResult>("find_dead_code", { scope }),

  getDependencyCycles: (scope: string) =>
    api.callTool<CycleEntry[]>("get_dependency_cycles", { scope }),

  getCriticalFiles: (topN: number) =>
    api.callTool<CriticalFile[]>("get_critical_files", { top_n: topN }),

  searchSymbols: (query: string, kind?: string) =>
    api.callTool<SearchResult[]>("search_symbols", { query, kind: kind || "" }),

  getFunctionSignature: (symbol: string) =>
    api.callTool<FunctionSignatureResult>("get_function_signature", { function: symbol }),

  getModuleDependencies: (filePath: string) =>
    api.callTool<ModuleDependenciesResult>("get_module_dependencies", { file_path: filePath }),

  getContextForEdit: (symbol: string) =>
    api.callTool<ContextForEditResult>("get_context_for_edit", { function: symbol }),

  startIndex: (path: string, languages: string[]) =>
    fetchJSON<{ status: string }>("/index", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ path, languages }),
    }),

  getIndexStatus: () => fetchJSON<IndexStatus>("/index/status"),

  cancelIndex: () =>
    fetchJSON<{ status: string }>("/index/cancel", { method: "POST" }),
};
