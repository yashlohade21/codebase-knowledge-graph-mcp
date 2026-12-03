"use client";

import { useState, useEffect, useRef } from "react";
import { Search } from "lucide-react";
import { api, type SearchResult } from "@/lib/api";
import { getNodeColor } from "@/lib/graphUtils";

interface Props {
  onSelect?: (result: SearchResult) => void;
  placeholder?: string;
}

export default function SearchBar({ onSelect, placeholder = "Search symbols..." }: Props) {
  const [query, setQuery] = useState("");
  const [results, setResults] = useState<SearchResult[]>([]);
  const [open, setOpen] = useState(false);
  const timerRef = useRef<ReturnType<typeof setTimeout>>(undefined);
  const containerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (query.length < 2) {
      setResults([]);
      return;
    }
    clearTimeout(timerRef.current);
    timerRef.current = setTimeout(() => {
      api.searchSymbols(query).then(setResults).catch(() => setResults([]));
    }, 300);
    return () => clearTimeout(timerRef.current);
  }, [query]);

  useEffect(() => {
    function handleClick(e: MouseEvent) {
      if (containerRef.current && !containerRef.current.contains(e.target as HTMLElement)) {
        setOpen(false);
      }
    }
    document.addEventListener("mousedown", handleClick);
    return () => document.removeEventListener("mousedown", handleClick);
  }, []);

  return (
    <div ref={containerRef} className="relative">
      <div className="flex items-center gap-2 px-3 py-2 rounded-lg border"
        style={{ background: "var(--bg-card)", borderColor: "var(--border)" }}>
        <Search size={16} style={{ color: "var(--text-muted)" }} />
        <input
          type="text"
          value={query}
          onChange={(e) => { setQuery(e.target.value); setOpen(true); }}
          onFocus={() => setOpen(true)}
          placeholder={placeholder}
          className="bg-transparent outline-none text-sm flex-1"
          style={{ color: "var(--text)" }}
        />
      </div>
      {open && results.length > 0 && (
        <div
          className="absolute top-full left-0 right-0 mt-1 rounded-lg border overflow-hidden z-50 max-h-64 overflow-y-auto"
          style={{ background: "var(--bg-card)", borderColor: "var(--border)" }}
        >
          {results.map((r) => {
            const sig = r.node.params ? `${r.node.name}(${r.node.params})` : r.node.name;
            const display = r.node.return_type ? `${sig} → ${r.node.return_type}` : sig;
            return (
              <button
                key={r.node.id}
                onClick={() => {
                  onSelect?.(r);
                  setOpen(false);
                  setQuery(r.node.qualified_name || r.node.name);
                }}
                className="w-full text-left px-3 py-2 text-sm hover:bg-white/5 flex items-center gap-2"
              >
                <span
                  className="w-2 h-2 rounded-full shrink-0"
                  style={{ background: getNodeColor(r.node.kind) }}
                />
                <code className="font-medium truncate">{display}</code>
                <span className="text-xs shrink-0 ml-auto" style={{ color: "var(--text-muted)" }}>
                  {r.node.file_path}:{r.node.line_start} · {r.node.kind}
                </span>
              </button>
            );
          })}
        </div>
      )}
    </div>
  );
}
