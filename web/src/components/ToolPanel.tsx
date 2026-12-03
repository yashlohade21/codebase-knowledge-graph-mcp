"use client";

import { ReactNode } from "react";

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

export function NodeCard({ name, kind, filePath, lineStart, extra }: {
  name: string;
  kind: string;
  filePath: string;
  lineStart: number;
  extra?: ReactNode;
}) {
  return (
    <div className="p-3 rounded-lg border flex items-center justify-between"
      style={{ background: "var(--bg-card)", borderColor: "var(--border)" }}>
      <div>
        <div className="flex items-center gap-2">
          <span className="font-medium text-sm">{name}</span>
          <span className="text-xs px-1.5 py-0.5 rounded" style={{ background: "var(--border)", color: "var(--text-muted)" }}>
            {kind}
          </span>
        </div>
        <div className="text-xs mt-1" style={{ color: "var(--text-muted)" }}>
          {filePath}:{lineStart}
        </div>
      </div>
      {extra}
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
