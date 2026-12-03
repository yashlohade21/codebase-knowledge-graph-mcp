"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import StatsCards from "@/components/StatsCards";
import GraphViewer from "@/components/GraphViewer";
import SearchBar from "@/components/SearchBar";
import { api } from "@/lib/api";
import type { SearchResult } from "@/lib/api";

export default function Dashboard() {
  const router = useRouter();
  const [checking, setChecking] = useState(true);

  useEffect(() => {
    api.getStats().then((stats) => {
      if (stats.total_nodes === 0) {
        router.replace("/setup");
      } else {
        setChecking(false);
      }
    }).catch(() => {
      setChecking(false);
    });
  }, [router]);

  function handleSearchSelect(result: SearchResult) {
    router.push(`/tools/get_call_graph?function=${encodeURIComponent(result.node.qualified_name)}`);
  }

  if (checking) {
    return (
      <div className="flex items-center justify-center min-h-screen">
        <p style={{ color: "var(--text-muted)" }}>Loading...</p>
      </div>
    );
  }

  return (
    <div className="p-6 space-y-6">
      <div className="flex items-center justify-between">
        <h2 className="text-2xl font-bold">Dashboard</h2>
        <div className="w-80">
          <SearchBar onSelect={handleSearchSelect} />
        </div>
      </div>

      <StatsCards />

      <div>
        <h3 className="text-lg font-semibold mb-3">Graph Preview</h3>
        <div
          className="rounded-lg border overflow-hidden"
          style={{ background: "var(--bg-card)", borderColor: "var(--border)", height: 400 }}
        >
          <GraphViewer height={400} mini />
        </div>
      </div>
    </div>
  );
}
