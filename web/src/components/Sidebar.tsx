"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import {
  LayoutDashboard,
  Network,
  GitFork,
  PhoneIncoming,
  Bomb,
  Skull,
  RefreshCw,
  Crown,
  Search,
  RotateCcw,
  Code2,
  Package,
  Pencil,
} from "lucide-react";

const NAV_ITEMS = [
  { href: "/", label: "Dashboard", icon: LayoutDashboard },
  { href: "/graph", label: "Graph Explorer", icon: Network },
  { href: "/tools/get_call_graph", label: "Call Graph", icon: GitFork },
  { href: "/tools/get_callers", label: "Callers", icon: PhoneIncoming },
  { href: "/tools/get_change_impact", label: "Change Impact", icon: Bomb },
  { href: "/tools/find_dead_code", label: "Dead Code", icon: Skull },
  { href: "/tools/get_dependency_cycles", label: "Dep Cycles", icon: RefreshCw },
  { href: "/tools/get_critical_files", label: "Critical Files", icon: Crown },
  { href: "/tools/get_function_signature", label: "Fn Signature", icon: Code2 },
  { href: "/tools/get_module_dependencies", label: "Module Deps", icon: Package },
  { href: "/tools/get_context_for_edit", label: "Edit Context", icon: Pencil },
  { href: "/tools/search_symbols", label: "Search", icon: Search },
];

export default function Sidebar() {
  const pathname = usePathname();

  return (
    <aside className="w-56 shrink-0 h-screen sticky top-0 border-r overflow-y-auto flex flex-col"
      style={{ background: "var(--bg-sidebar)", borderColor: "var(--border)" }}>
      <div className="p-4 border-b" style={{ borderColor: "var(--border)" }}>
        <h1 className="text-lg font-bold tracking-tight">
          <span style={{ color: "var(--accent)" }}>Code</span>Graph
        </h1>
        <p className="text-xs mt-0.5" style={{ color: "var(--text-muted)" }}>
          Knowledge Graph Explorer
        </p>
      </div>
      <nav className="p-2 flex flex-col gap-0.5">
        {NAV_ITEMS.map(({ href, label, icon: Icon }) => {
          const active = pathname === href;
          return (
            <Link
              key={href}
              href={href}
              className="flex items-center gap-2.5 px-3 py-2 rounded-md text-sm transition-colors"
              style={{
                background: active ? "var(--accent)" : "transparent",
                color: active ? "#fff" : "var(--text-muted)",
              }}
            >
              <Icon size={16} />
              {label}
            </Link>
          );
        })}
      </nav>
      <div className="mt-auto p-2 border-t" style={{ borderColor: "var(--border)" }}>
        <Link
          href="/setup"
          className="flex items-center gap-2.5 px-3 py-2 rounded-md text-sm transition-colors"
          style={{
            background: pathname === "/setup" ? "var(--accent)" : "transparent",
            color: pathname === "/setup" ? "#fff" : "var(--text-muted)",
          }}
        >
          <RotateCcw size={16} />
          Re-index
        </Link>
      </div>
    </aside>
  );
}
