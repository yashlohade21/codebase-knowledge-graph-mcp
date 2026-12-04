"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { Box, GitFork, FileCode, Languages, Files } from "lucide-react";
import { api, type Stats } from "@/lib/api";

const LANG_COLORS: Record<string, string> = {
  python: "#3572A5",
  javascript: "#f1e05a",
  typescript: "#3178c6",
  go: "#00ADD8",
  rust: "#dea584",
  java: "#b07219",
  ruby: "#701516",
  c: "#555555",
  cpp: "#f34b7d",
  csharp: "#178600",
  php: "#4F5D95",
  swift: "#F05138",
  kotlin: "#A97BFF",
};

function getLangColor(lang: string): string {
  return LANG_COLORS[lang.toLowerCase()] || "#888";
}

export default function StatsCards() {
  const [stats, setStats] = useState<Stats | null>(null);
  const [error, setError] = useState<string | null>(null);
  const router = useRouter();

  useEffect(() => {
    api.getStats().then(setStats).catch((e) => setError(e.message));
  }, []);

  if (error) {
    return (
      <div className="p-4 rounded-lg border text-sm" style={{ borderColor: "var(--red)", color: "var(--red)" }}>
        Failed to load stats: {error}
      </div>
    );
  }

  if (!stats) {
    return (
      <div className="grid grid-cols-5 gap-4">
        {[...Array(5)].map((_, i) => (
          <div key={i} className="h-24 rounded-lg animate-pulse" style={{ background: "var(--bg-card)" }} />
        ))}
      </div>
    );
  }

  const functionCount = (stats.nodes_by_kind["function"] || 0) + (stats.nodes_by_kind["method"] || 0);

  // File count from dedicated query, fallback to module count
  const fileCount = stats.file_count || stats.nodes_by_kind["module"] || 0;

  // Kind breakdown for bar
  const kindEntries = Object.entries(stats.nodes_by_kind).filter(([, v]) => v > 0).sort((a, b) => b[1] - a[1]);
  const kindTotal = kindEntries.reduce((s, [, v]) => s + v, 0);

  // Edge kind breakdown
  const edgeEntries = Object.entries(stats.edges_by_kind || {}).filter(([, v]) => v > 0).sort((a, b) => b[1] - a[1]);
  const edgeTotal = edgeEntries.reduce((s, [, v]) => s + v, 0);

  const EDGE_COLORS: Record<string, string> = {
    calls: "#3b82f6",
    imports: "#f97316",
    inherits: "#22c55e",
    contains: "#555555",
  };

  const KIND_COLORS: Record<string, string> = {
    function: "#3b82f6",
    class: "#22c55e",
    method: "#a855f7",
    module: "#f97316",
    variable: "#eab308",
  };

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-5 gap-4">
        {/* Total Edges */}
        <button
          onClick={() => router.push("/")}
          className="p-4 rounded-lg border text-left hover:border-green-500/50 transition-colors"
          style={{ background: "var(--bg-card)", borderColor: "var(--border)" }}
        >
          <div className="flex items-center gap-2 mb-2">
            <GitFork size={16} style={{ color: "var(--green)" }} />
            <span className="text-xs" style={{ color: "var(--text-muted)" }}>Total Edges</span>
          </div>
          <div className="text-xl font-bold">{stats.total_edges}</div>
          <div className="text-xs mt-1" style={{ color: "var(--text-muted)" }}>calls, imports, inherits</div>
        </button>

        {/* Total Nodes */}
        <button
          onClick={() => router.push("/")}
          className="p-4 rounded-lg border text-left hover:border-blue-500/50 transition-colors"
          style={{ background: "var(--bg-card)", borderColor: "var(--border)" }}
        >
          <div className="flex items-center gap-2 mb-2">
            <Box size={16} style={{ color: "var(--accent)" }} />
            <span className="text-xs" style={{ color: "var(--text-muted)" }}>Total Nodes</span>
          </div>
          <div className="text-xl font-bold">{stats.total_nodes}</div>
          <div className="text-xs mt-1" style={{ color: "var(--text-muted)" }}>functions, classes, methods, modules</div>
        </button>

        {/* Functions - clickable to search */}
        <button
          onClick={() => router.push("/?search=&kind=function")}
          className="p-4 rounded-lg border text-left hover:border-purple-500/50 transition-colors"
          style={{ background: "var(--bg-card)", borderColor: "var(--border)" }}
        >
          <div className="flex items-center gap-2 mb-2">
            <FileCode size={16} style={{ color: "var(--purple)" }} />
            <span className="text-xs" style={{ color: "var(--text-muted)" }}>Functions</span>
          </div>
          <div className="text-xl font-bold">{functionCount}</div>
        </button>

        {/* Languages */}
        <div
          className="p-4 rounded-lg border"
          style={{ background: "var(--bg-card)", borderColor: "var(--border)" }}
        >
          <div className="flex items-center gap-2 mb-2">
            <Languages size={16} style={{ color: "var(--orange)" }} />
            <span className="text-xs" style={{ color: "var(--text-muted)" }}>Languages</span>
          </div>
          <div className="flex flex-wrap gap-1.5">
            {Object.entries(stats.language_breakdown)
              .filter(([k]) => k)
              .sort((a, b) => b[1] - a[1])
              .map(([lang]) => (
                <span
                  key={lang}
                  className="text-xs px-2 py-0.5 rounded-full font-medium"
                  style={{ background: `${getLangColor(lang)}22`, color: getLangColor(lang), border: `1px solid ${getLangColor(lang)}44` }}
                >
                  {lang}
                </span>
              ))}
          </div>
        </div>

        {/* Files Indexed */}
        <div
          className="p-4 rounded-lg border"
          style={{ background: "var(--bg-card)", borderColor: "var(--border)" }}
        >
          <div className="flex items-center gap-2 mb-2">
            <Files size={16} style={{ color: "#6366f1" }} />
            <span className="text-xs" style={{ color: "var(--text-muted)" }}>Files Indexed</span>
          </div>
          <div className="text-xl font-bold">{fileCount}</div>
        </div>
      </div>

      {/* Kind breakdown bar */}
      {kindTotal > 0 && (
        <div className="p-3 rounded-lg border" style={{ background: "var(--bg-card)", borderColor: "var(--border)" }}>
          <div className="flex items-center gap-3 mb-2">
            <span className="text-xs" style={{ color: "var(--text-muted)" }}>Nodes by kind</span>
            <div className="flex gap-2 ml-auto">
              {kindEntries.map(([kind, count]) => (
                <span key={kind} className="flex items-center gap-1 text-xs">
                  <span className="w-2 h-2 rounded-full" style={{ background: KIND_COLORS[kind] || "#888" }} />
                  <span style={{ color: "var(--text-muted)" }}>{kind}</span>
                  <span className="font-medium">{count}</span>
                </span>
              ))}
            </div>
          </div>
          <div className="flex h-2 rounded-full overflow-hidden" style={{ background: "var(--border)" }}>
            {kindEntries.map(([kind, count]) => (
              <div
                key={kind}
                style={{
                  width: `${(count / kindTotal) * 100}%`,
                  background: KIND_COLORS[kind] || "#888",
                }}
              />
            ))}
          </div>
        </div>
      )}

      {/* Edge kind breakdown bar */}
      {edgeTotal > 0 && (
        <div className="p-3 rounded-lg border" style={{ background: "var(--bg-card)", borderColor: "var(--border)" }}>
          <div className="flex items-center gap-3 mb-2">
            <span className="text-xs" style={{ color: "var(--text-muted)" }}>Edges by kind</span>
            <div className="flex gap-2 ml-auto">
              {edgeEntries.map(([kind, count]) => (
                <span key={kind} className="flex items-center gap-1 text-xs">
                  <span className="w-2 h-2 rounded-full" style={{ background: EDGE_COLORS[kind] || "#888" }} />
                  <span style={{ color: "var(--text-muted)" }}>{kind}</span>
                  <span className="font-medium">{count}</span>
                </span>
              ))}
            </div>
          </div>
          <div className="flex h-2 rounded-full overflow-hidden" style={{ background: "var(--border)" }}>
            {edgeEntries.map(([kind, count]) => (
              <div
                key={kind}
                style={{
                  width: `${(count / edgeTotal) * 100}%`,
                  background: EDGE_COLORS[kind] || "#888",
                }}
              />
            ))}
          </div>
        </div>
      )}

      {/* Indexed directories and timestamp */}
      {(stats.directory_roots?.length > 0 || stats.last_indexed_at) && (
        <div className="flex items-center gap-3 flex-wrap text-xs" style={{ color: "var(--text-muted)" }}>
          {stats.directory_roots?.length > 0 && (
            <div className="flex items-center gap-1.5 flex-wrap">
              <span>Indexed:</span>
              {stats.directory_roots.map((dir) => (
                <span
                  key={dir}
                  className="px-2 py-0.5 rounded-full"
                  style={{ background: "var(--bg-card)", border: "1px solid var(--border)" }}
                >
                  {dir}/
                </span>
              ))}
            </div>
          )}
          {stats.last_indexed_at && (
            <span className="ml-auto">
              Last indexed: {new Date(stats.last_indexed_at).toLocaleString()}
            </span>
          )}
        </div>
      )}
    </div>
  );
}
