"use client";

import { useEffect, useState } from "react";
import { Box, GitFork, FileCode, Languages } from "lucide-react";
import { api, type Stats } from "@/lib/api";

export default function StatsCards() {
  const [stats, setStats] = useState<Stats | null>(null);
  const [error, setError] = useState<string | null>(null);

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
      <div className="grid grid-cols-4 gap-4">
        {[...Array(4)].map((_, i) => (
          <div key={i} className="h-24 rounded-lg animate-pulse" style={{ background: "var(--bg-card)" }} />
        ))}
      </div>
    );
  }

  const functionCount = (stats.nodes_by_kind["function"] || 0) + (stats.nodes_by_kind["method"] || 0);
  const languages = Object.entries(stats.language_breakdown)
    .filter(([k]) => k)
    .map(([k, v]) => `${k}: ${v}`)
    .join(", ");

  const cards = [
    { label: "Total Nodes", value: stats.total_nodes, icon: Box, color: "var(--accent)" },
    { label: "Total Edges", value: stats.total_edges, icon: GitFork, color: "var(--green)" },
    { label: "Functions", value: functionCount, icon: FileCode, color: "var(--purple)" },
    { label: "Languages", value: languages || "none", icon: Languages, color: "var(--orange)" },
  ];

  return (
    <div className="grid grid-cols-4 gap-4">
      {cards.map(({ label, value, icon: Icon, color }) => (
        <div
          key={label}
          className="p-4 rounded-lg border"
          style={{ background: "var(--bg-card)", borderColor: "var(--border)" }}
        >
          <div className="flex items-center gap-2 mb-2">
            <Icon size={16} style={{ color }} />
            <span className="text-xs" style={{ color: "var(--text-muted)" }}>{label}</span>
          </div>
          <div className="text-xl font-bold">{value}</div>
        </div>
      ))}
    </div>
  );
}
