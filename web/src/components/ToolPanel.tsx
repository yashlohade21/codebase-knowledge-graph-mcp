"use client";

import { ReactNode, useState, useEffect, useRef } from "react";
import { Search } from "lucide-react";
import { api, type SearchResult } from "@/lib/api";
import { getNodeColor } from "@/lib/graphUtils";

interface Props {
  title: string;
  description: string;
  children: ReactNode;
}

export default function ToolPanel({ title, description, children }: Props) {
  return (
    <div className="p-6 max-w-4xl">
      <h2 className="text-2xl font-bold mb-1">{title}</h2>
      <p className="text-sm mb-6" style={{ color: "var(--text-muted)" }}>{description}</p>
      {children}
    </div>
  );
}

export function SummaryBar({ children }: { children: ReactNode }) {
  return (
    <div
      className="mt-4 px-3 py-2 rounded-lg text-xs flex items-center gap-2 flex-wrap"
      style={{ background: "var(--bg-card)", border: "1px solid var(--border)", color: "var(--text-muted)" }}
    >
      {children}
    </div>
  );
}

export function ResultSection({ children, loading, empty }: {
  children: ReactNode;
  loading?: boolean;
  empty?: boolean;
}) {
  if (loading) {
    return (
      <div className="mt-6 flex items-center gap-2 text-sm" style={{ color: "var(--text-muted)" }}>
        <div className="w-4 h-4 border-2 border-t-transparent rounded-full animate-spin" style={{ borderColor: "var(--accent)", borderTopColor: "transparent" }} />
        Loading...
      </div>
    );
  }
  if (empty) {
    return <div className="mt-6 text-sm" style={{ color: "var(--text-muted)" }}>No results found.</div>;
  }
  return <div className="mt-6 space-y-2">{children}</div>;
}

export function NodeCard({ name, kind, filePath, lineStart, lineEnd, params, returnType, language, extra }: {
  name: string;
  kind: string;
  filePath: string;
  lineStart: number;
  lineEnd?: number;
  params?: string;
  returnType?: string;
  language?: string;
  extra?: ReactNode;
}) {
  const signature = params ? `${name}(${params})` : name;
  const displaySig = returnType ? `${signature} → ${returnType}` : signature;
  const lineRange = lineEnd && lineEnd > lineStart ? `${lineStart}-${lineEnd}` : `${lineStart}`;

  return (
    <div className="p-3 rounded-lg border flex items-center justify-between"
      style={{ background: "var(--bg-card)", borderColor: "var(--border)" }}>
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-2 flex-wrap">
          <code className="font-medium text-sm truncate" style={{ color: "var(--text)" }}>{displaySig}</code>
          <span className="text-xs px-1.5 py-0.5 rounded shrink-0" style={{ background: "var(--border)", color: "var(--text-muted)" }}>
            {kind}
          </span>
          {language && (
            <span className="text-xs px-1.5 py-0.5 rounded shrink-0" style={{ background: "rgba(99,102,241,0.15)", color: "#818cf8" }}>
              {language}
            </span>
          )}
        </div>
        <div className="text-xs mt-1" style={{ color: "var(--text-muted)" }}>
          {filePath}:{lineRange}
        </div>
      </div>
      {extra}
    </div>
  );
}

export function SearchableInput({ label, value, onChange, placeholder, kind }: {
  label: string;
  value: string;
  onChange: (v: string) => void;
  placeholder?: string;
  kind?: string;
}) {
  const [results, setResults] = useState<SearchResult[]>([]);
  const [open, setOpen] = useState(false);
  const timerRef = useRef<ReturnType<typeof setTimeout>>(undefined);
  const containerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (value.length < 2) {
      setResults([]);
      return;
    }
    clearTimeout(timerRef.current);
    timerRef.current = setTimeout(() => {
      api.searchSymbols(value, kind).then(setResults).catch(() => setResults([]));
    }, 250);
    return () => clearTimeout(timerRef.current);
  }, [value, kind]);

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
      <label className="block text-xs mb-1" style={{ color: "var(--text-muted)" }}>{label}</label>
      <div className="flex items-center gap-2 px-3 py-2 rounded-lg border"
        style={{ borderColor: "var(--border)" }}>
        <Search size={14} style={{ color: "var(--text-muted)" }} />
        <input
          type="text"
          value={value}
          onChange={(e) => { onChange(e.target.value); setOpen(true); }}
          onFocus={() => { if (results.length > 0) setOpen(true); }}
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
                  onChange(r.node.qualified_name || r.node.name);
                  setOpen(false);
                }}
                className="w-full text-left px-3 py-2 text-sm hover:bg-white/5 flex items-center gap-2"
              >
                <span className="w-2 h-2 rounded-full shrink-0" style={{ background: getNodeColor(r.node.kind) }} />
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

export function InputField({ label, value, onChange, placeholder, type = "text" }: {
  label: string;
  value: string;
  onChange: (v: string) => void;
  placeholder?: string;
  type?: string;
}) {
  return (
    <div>
      <label className="block text-xs mb-1" style={{ color: "var(--text-muted)" }}>{label}</label>
      <input
        type={type}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={placeholder}
        className="w-full px-3 py-2 rounded-lg border text-sm bg-transparent outline-none focus:border-blue-500"
        style={{ borderColor: "var(--border)", color: "var(--text)" }}
      />
    </div>
  );
}

export function SelectField({ label, value, onChange, options }: {
  label: string;
  value: string;
  onChange: (v: string) => void;
  options: { value: string; label: string }[];
}) {
  return (
    <div>
      <label className="block text-xs mb-1" style={{ color: "var(--text-muted)" }}>{label}</label>
      <select
        value={value}
        onChange={(e) => onChange(e.target.value)}
        className="w-full px-3 py-2 rounded-lg border text-sm outline-none"
        style={{ background: "var(--bg-card)", borderColor: "var(--border)", color: "var(--text)" }}
      >
        {options.map((o) => (
          <option key={o.value} value={o.value}>{o.label}</option>
        ))}
      </select>
    </div>
  );
}

export function SubmitButton({ onClick, disabled, label = "Run" }: {
  onClick: () => void;
  disabled?: boolean;
  label?: string;
}) {
  return (
    <button
      onClick={onClick}
      disabled={disabled}
      className="px-4 py-2 rounded-lg text-sm font-medium text-white disabled:opacity-50"
      style={{ background: "var(--accent)" }}
    >
      {label}
    </button>
  );
}
