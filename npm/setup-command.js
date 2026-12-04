#!/usr/bin/env node
"use strict";

const fs = require("fs");
const path = require("path");
const os = require("os");

const COMMAND_CONTENT = `---
description: Codegraph — understand your codebase structure, trace functions, find dead code, check impact
---

You are the codegraph assistant. You have 10 MCP tools from the codegraph server. The user's request is:

$ARGUMENTS

If no request was given, run a full codebase health check by running these in parallel:
- \`find_dead_code(scope="")\`
- \`get_dependency_cycles(scope="")\`
- \`get_critical_files(top_n=10)\`
Then summarize the findings as a health report.

Otherwise, interpret what the user wants and pick the right tools. Run multiple tools in parallel when possible for speed.

## Intent routing

Match the user's intent to the best tool combination:

**Vague / broad requests** ("analyze this", "what's wrong", "health check", "overview"):
→ Run in parallel: \`find_dead_code(scope="")\`, \`get_dependency_cycles(scope="")\`, \`get_critical_files(top_n=10)\`
→ Summarize as a health report with actionable findings

**Function-specific questions** ("what does X do", "tell me about X", "explain X"):
→ Run in parallel: \`get_function_signature(function=X)\`, \`get_call_graph(function=X, depth=2)\`, \`get_callers(function=X)\`
→ Show signature, what it calls, who calls it

**Before editing** ("I want to change X", "refactor X", "edit X", "context for X"):
→ \`get_context_for_edit(function=X)\` — returns everything needed in one call

**Impact check** ("what breaks if I change X", "impact of X", "is it safe to change X"):
→ Run in parallel: \`get_change_impact(function=X, change_type="signature")\`, \`get_callers(function=X)\`
→ Show severity breakdown and recommendation

**Dead code** ("dead code", "unused", "what can I delete", "cleanup"):
→ \`find_dead_code(scope=<path if given, else "">)\`
→ Group by file, show caveats about dynamic dispatch and entry points

**Dependencies** ("what does this file import", "deps of X", "module X"):
→ \`get_module_dependencies(file_path=X)\`

**Cycles** ("circular", "cycles", "circular imports"):
→ \`get_dependency_cycles(scope=<path if given, else "">)\`

**Critical files** ("important files", "critical", "most connected"):
→ \`get_critical_files(top_n=<number if given, else 10>)\`

**Search** ("find X", "where is X", "search X"):
→ \`search_symbols(query=X, kind=<if mentioned>)\`

**Trace** ("trace X", "call chain", "call graph of X"):
→ Run in parallel: \`get_call_graph(function=X, depth=3)\`, \`get_callers(function=X)\`
→ Format as indented tree

## Rules

- Always run independent tool calls in parallel — never sequentially when they don't depend on each other
- Extract function names, file paths, and scope from the user's natural language
- If the request is ambiguous between two intents, pick the broader one
- Keep output concise — lead with findings, not methodology
- If no results found, suggest the user may need to index first or check the function name
`;

const MCP_ENTRY = process.platform === "win32"
  ? { command: "cmd", args: ["/c", "npx", "-y", "codegraph-server"] }
  : { command: "npx", args: ["-y", "codegraph-server"] };

// Each tool has its own config format and location
const TOOLS = [
  {
    name: "Claude Code",
    type: "command",
    detect: () => path.join(os.homedir(), ".claude"),
    path: () => path.join(os.homedir(), ".claude", "commands", "codegraph.md"),
  },
  {
    name: "Claude Desktop",
    type: "mcp",
    key: "mcpServers",
    detect: () => getClaudeDesktopDir(),
    path: () => path.join(getClaudeDesktopDir(), "claude_desktop_config.json"),
  },
  {
    name: "Cursor",
    type: "mcp",
    key: "mcpServers",
    detect: () => path.join(os.homedir(), ".cursor"),
    path: () => path.join(os.homedir(), ".cursor", "mcp.json"),
  },
];

function getClaudeDesktopDir() {
  const home = os.homedir();
  if (process.platform === "win32") {
    return path.join(process.env.APPDATA || path.join(home, "AppData", "Roaming"), "Claude");
  }
  if (process.platform === "darwin") {
    return path.join(home, "Library", "Application Support", "Claude");
  }
  return path.join(home, ".config", "claude");
}

function ensureDir(filePath) {
  fs.mkdirSync(path.dirname(filePath), { recursive: true });
}

function isToolInstalled(tool) {
  try {
    const detectDir = tool.detect();
    return fs.existsSync(detectDir);
  } catch {
    return false;
  }
}

function installCommand(filePath) {
  try {
    ensureDir(filePath);
    fs.writeFileSync(filePath, COMMAND_CONTENT, "utf8");
    return "installed";
  } catch {
    return "failed";
  }
}

function upsertMcpConfig(filePath, wrapKey) {
  try {
    ensureDir(filePath);
    let config = {};
    if (fs.existsSync(filePath)) {
      const raw = fs.readFileSync(filePath, "utf8").trim();
      if (raw) config = JSON.parse(raw);
    }
    if (!config[wrapKey]) config[wrapKey] = {};
    if (config[wrapKey].codegraph) return "exists";
    config[wrapKey].codegraph = MCP_ENTRY;
    fs.writeFileSync(filePath, JSON.stringify(config, null, 2) + "\n", "utf8");
    return "added";
  } catch {
    return "failed";
  }
}

function main() {
  console.log("\n  codegraph setup\n");

  let anyInstalled = false;

  for (const tool of TOOLS) {
    const installed = isToolInstalled(tool);

    if (!installed) {
      console.log(`  \x1b[90m- ${tool.name}: not detected, skipped\x1b[0m`);
      console.log(`    (looked for ${tool.detect()})\n`);
      continue;
    }

    const filePath = tool.path();
    const status = tool.type === "command"
      ? installCommand(filePath)
      : upsertMcpConfig(filePath, tool.key);

    const icon =
      status === "installed" || status === "added"
        ? "\x1b[32m+\x1b[0m"
        : status === "exists"
        ? "\x1b[33m=\x1b[0m"
        : "\x1b[31mx\x1b[0m";
    const label =
      status === "installed" ? "installed"
      : status === "added" ? "configured"
      : status === "exists" ? "already configured"
      : "failed";

    console.log(`  ${icon} ${tool.name}: ${label}`);
    console.log(`    ${filePath}\n`);
    anyInstalled = true;
  }

  if (!anyInstalled) {
    console.log("  No supported tools detected. Install one of:");
    console.log("    - Claude Code (claude.ai/code)");
    console.log("    - Claude Desktop");
    console.log("    - Cursor");
    console.log("");
    return;
  }

  console.log("  Usage:\n");
  console.log("    /codegraph                              Full health check");
  console.log("    /codegraph what breaks if I change X    Impact analysis");
  console.log("    /codegraph find dead code in src/       Dead code scan");
  console.log("    /codegraph trace resolveEdges           Call chain trace");
  console.log("    /codegraph what does X import           Dependencies\n");
}

main();
