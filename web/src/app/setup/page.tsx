"use client";

import { useState, useEffect, useRef } from "react";
import { useRouter } from "next/navigation";
import { api } from "@/lib/api";
import type { IndexStatus } from "@/lib/api";

const LANGUAGES = [
  { id: "python", label: "Python", ext: ".py" },
  { id: "typescript", label: "TypeScript", ext: ".ts/.tsx" },
  { id: "javascript", label: "JavaScript", ext: ".js/.jsx" },
  { id: "go", label: "Go", ext: ".go" },
  { id: "java", label: "Java", ext: ".java" },
  { id: "c", label: "C", ext: ".c/.h" },
  { id: "cpp", label: "C++", ext: ".cpp/.hpp/.cc" },
  { id: "rust", label: "Rust", ext: ".rs" },
  { id: "ruby", label: "Ruby", ext: ".rb" },
  { id: "csharp", label: "C#", ext: ".cs" },
  { id: "php", label: "PHP", ext: ".php" },
  { id: "swift", label: "Swift", ext: ".swift" },
  { id: "kotlin", label: "Kotlin", ext: ".kt/.kts" },
  { id: "scala", label: "Scala", ext: ".scala" },
  { id: "lua", label: "Lua", ext: ".lua" },
];

export default function SetupPage() {
  const router = useRouter();
  const [path, setPath] = useState("/codebase");
  const [languages, setLanguages] = useState<string[]>(LANGUAGES.map((l) => l.id));
  const [status, setStatus] = useState<IndexStatus | null>(null);
  const [error, setError] = useState("");
  const outputRef = useRef<HTMLDivElement>(null);
  const pollRef = useRef<ReturnType<typeof setInterval> | null>(null);

  function toggleLang(id: string) {
    setLanguages((prev) =>
      prev.includes(id) ? prev.filter((l) => l !== id) : [...prev, id]
    );
  }

  async function startIndexing() {
    setError("");
    try {
      await api.startIndex(path, languages);
      startPolling();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to start indexing");
    }
  }

  function startPolling() {
    if (pollRef.current) return;
    pollRef.current = setInterval(async () => {
      try {
        const s = await api.getIndexStatus();
        setStatus(s);
        if (s.state === "done" || s.state === "failed") {
          stopPolling();
        }
      } catch {
        // ignore poll errors
      }
    }, 1000);
  }

  function stopPolling() {
    if (pollRef.current) {
      clearInterval(pollRef.current);
      pollRef.current = null;
    }
  }

  async function cancelIndexing() {
    try {
      await api.cancelIndex();
    } catch {
      // ignore
    }
  }

  // Check if already running on mount
  useEffect(() => {
    api.getIndexStatus().then((s) => {
      if (s.state === "running") {
        setStatus(s);
        startPolling();
      }
    }).catch(() => {});
    return () => stopPolling();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // Auto-scroll output
  useEffect(() => {
    if (outputRef.current) {
      outputRef.current.scrollTop = outputRef.current.scrollHeight;
    }
  }, [status?.output]);

  const isRunning = status?.state === "running";
  const isDone = status?.state === "done";
  const isFailed = status?.state === "failed";

  return (
    <div className="min-h-screen flex items-center justify-center p-6" style={{ background: "var(--bg-main)" }}>
      <div className="w-full max-w-2xl space-y-6">
        <div className="text-center space-y-2">
          <h1 className="text-3xl font-bold">
            <span style={{ color: "var(--accent)" }}>Code</span>Graph Setup
          </h1>
          <p style={{ color: "var(--text-muted)" }}>
            Index your codebase to build the knowledge graph
          </p>
        </div>

        <div
          className="rounded-lg border p-6 space-y-5"
          style={{ background: "var(--bg-card)", borderColor: "var(--border)" }}
        >
          {/* Path input */}
          <div>
            <label className="block text-sm font-medium mb-1.5">Codebase Path</label>
            <input
              type="text"
              value={path}
              onChange={(e) => setPath(e.target.value)}
              disabled={isRunning}
              className="w-full px-3 py-2 rounded-md border text-sm font-mono"
              style={{
                background: "var(--bg-main)",
                borderColor: "var(--border)",
                color: "var(--text-main)",
              }}
              placeholder="/codebase"
            />
            <p className="text-xs mt-1" style={{ color: "var(--text-muted)" }}>
              Path inside the container. Mount your code with CODEBASE_PATH env var.
            </p>
          </div>

          {/* Language selection */}
          <div>
            <label className="block text-sm font-medium mb-1.5">Languages</label>
            <div className="flex flex-wrap gap-2">
              {LANGUAGES.map((lang) => (
                <label
                  key={lang.id}
                  className="flex items-center gap-2 px-3 py-2 rounded-md border cursor-pointer text-sm"
                  style={{
                    borderColor: languages.includes(lang.id) ? "var(--accent)" : "var(--border)",
                    background: languages.includes(lang.id) ? "var(--accent-muted, rgba(59,130,246,0.1))" : "transparent",
                  }}
                >
                  <input
                    type="checkbox"
                    checked={languages.includes(lang.id)}
                    onChange={() => toggleLang(lang.id)}
                    disabled={isRunning}
                    className="accent-blue-500"
                  />
                  {lang.label}
                  <span className="text-xs" style={{ color: "var(--text-muted)" }}>
                    ({lang.ext})
                  </span>
                </label>
              ))}
            </div>
          </div>

          {/* Action buttons */}
          <div className="flex gap-3">
            {!isRunning && !isDone && (
              <button
                onClick={startIndexing}
                disabled={!path || languages.length === 0}
                className="px-4 py-2 rounded-md text-sm font-medium text-white transition-colors"
                style={{
                  background: !path || languages.length === 0 ? "#555" : "var(--accent)",
                  cursor: !path || languages.length === 0 ? "not-allowed" : "pointer",
                }}
              >
                Start Indexing
              </button>
            )}
            {isRunning && (
              <button
                onClick={cancelIndexing}
                className="px-4 py-2 rounded-md text-sm font-medium border transition-colors"
                style={{ borderColor: "var(--border)", color: "var(--text-muted)" }}
              >
                Cancel
              </button>
            )}
            {isDone && (
              <button
                onClick={() => router.push("/")}
                className="px-4 py-2 rounded-md text-sm font-medium text-white transition-colors"
                style={{ background: "var(--accent)" }}
              >
                Go to Dashboard
              </button>
            )}
            {isFailed && (
              <button
                onClick={startIndexing}
                className="px-4 py-2 rounded-md text-sm font-medium text-white transition-colors"
                style={{ background: "var(--accent)" }}
              >
                Retry
              </button>
            )}
          </div>

          {error && (
            <p className="text-sm text-red-400">{error}</p>
          )}

          {/* Progress output */}
          {status && status.state !== "idle" && (
            <div className="space-y-2">
              <div className="flex items-center gap-2">
                <div
                  className="w-2 h-2 rounded-full"
                  style={{
                    background: isRunning ? "#22c55e" : isDone ? "#3b82f6" : "#ef4444",
                    animation: isRunning ? "pulse 1.5s infinite" : "none",
                  }}
                />
                <span className="text-sm font-medium">
                  {isRunning && "Indexing..."}
                  {isDone && "Indexing complete"}
                  {isFailed && `Failed: ${status.error}`}
                </span>
              </div>
              <div
                ref={outputRef}
                className="rounded-md border p-3 font-mono text-xs overflow-auto"
                style={{
                  background: "#0d1117",
                  borderColor: "var(--border)",
                  maxHeight: 300,
                  color: "#c9d1d9",
                }}
              >
                {status.output.map((line, i) => (
                  <div key={i} className="whitespace-pre-wrap">{line}</div>
                ))}
                {isRunning && (
                  <div className="animate-pulse" style={{ color: "var(--text-muted)" }}>
                    ...
                  </div>
                )}
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
