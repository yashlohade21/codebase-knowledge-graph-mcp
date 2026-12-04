#!/usr/bin/env node
"use strict";

const fs = require("fs");
const path = require("path");
const https = require("https");
const { execSync } = require("child_process");

const REPO = "yashlohade21/codebase-knowledge-graph-mcp";
const BIN_NAME = "codegraph-server";

function getPlatformSuffix() {
  const platform = process.platform;
  const arch = process.arch;

  const map = {
    "linux-x64": "linux-amd64",
    "linux-arm64": "linux-arm64",
    "darwin-x64": "darwin-amd64",
    "darwin-arm64": "darwin-arm64",
    "win32-x64": "windows-amd64.exe",
  };

  const key = `${platform}-${arch}`;
  const suffix = map[key];
  if (!suffix) {
    console.error(
      `Unsupported platform: ${platform}-${arch}. ` +
        `Supported: ${Object.keys(map).join(", ")}`
    );
    process.exit(1);
  }
  return suffix;
}

function getVersion() {
  const pkg = require("./package.json");
  return pkg.version;
}

function followRedirects(url, maxRedirects = 5) {
  return new Promise((resolve, reject) => {
    if (maxRedirects <= 0) return reject(new Error("Too many redirects"));

    https
      .get(url, { headers: { "User-Agent": "codegraph-server-npm" } }, (res) => {
        if (res.statusCode >= 300 && res.statusCode < 400 && res.headers.location) {
          return resolve(followRedirects(res.headers.location, maxRedirects - 1));
        }
        if (res.statusCode !== 200) {
          return reject(new Error(`HTTP ${res.statusCode} for ${url}`));
        }
        resolve(res);
      })
      .on("error", reject);
  });
}

async function download(url, dest) {
  const res = await followRedirects(url);
  return new Promise((resolve, reject) => {
    const file = fs.createWriteStream(dest);
    res.pipe(file);
    file.on("finish", () => {
      file.close(resolve);
    });
    file.on("error", (err) => {
      fs.unlink(dest, () => {});
      reject(err);
    });
  });
}

async function main() {
  const suffix = getPlatformSuffix();
  const version = getVersion();
  const binDir = path.join(__dirname, "bin");
  const ext = process.platform === "win32" ? ".exe" : "";
  const binPath = path.join(binDir, BIN_NAME + ext);

  // Skip if binary already exists and is executable
  if (fs.existsSync(binPath)) {
    try {
      execSync(`"${binPath}" --help`, { stdio: "ignore", timeout: 5000 });
      console.log(`${BIN_NAME} already installed.`);
      return;
    } catch {
      // Binary exists but doesn't work, re-download
    }
  }

  fs.mkdirSync(binDir, { recursive: true });

  const assetName = `${BIN_NAME}-${suffix}`;
  const url = `https://github.com/${REPO}/releases/download/v${version}/${assetName}`;

  console.log(`Downloading ${BIN_NAME} v${version} for ${suffix}...`);
  console.log(`  ${url}`);

  try {
    await download(url, binPath);
    fs.chmodSync(binPath, 0o755);
    console.log(`Installed ${BIN_NAME} to ${binPath}`);
  } catch (err) {
    console.error(`Failed to download ${BIN_NAME}: ${err.message}`);
    console.error(
      `\nYou can manually download it from:\n` +
        `  https://github.com/${REPO}/releases/tag/v${version}\n` +
        `\nThen place the binary at: ${binPath}`
    );
    process.exit(1);
  }
}

main();
