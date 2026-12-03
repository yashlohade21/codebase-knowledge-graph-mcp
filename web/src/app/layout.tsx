import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "CodeGraph - Knowledge Graph Explorer",
  description: "Explore your codebase as an interactive knowledge graph",
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <body>{children}</body>
    </html>
  );
}
