mod db;
mod graph;
mod languages;
mod parser;

use anyhow::Result;
use clap::Parser as ClapParser;
use sha2::{Digest, Sha256};
use std::collections::HashSet;
use std::path::PathBuf;
use walkdir::WalkDir;

#[derive(ClapParser)]
#[command(name = "codegraph-indexer", about = "Index codebase into knowledge graph")]
struct Cli {
    /// Path to the codebase to index
    #[arg(long)]
    path: PathBuf,

    /// PostgreSQL connection URL
    #[arg(long, default_value = "postgresql://codegraph:codegraph@localhost:5432/codegraph")]
    db_url: String,

    /// Languages to index (comma-separated: python,typescript)
    #[arg(long, default_value = "python,typescript")]
    languages: String,
}

#[tokio::main]
async fn main() -> Result<()> {
    let cli = Cli::parse();

    let languages: HashSet<String> = cli.languages.split(',').map(|s| s.trim().to_string()).collect();

    println!("Connecting to database...");
    let client = db::connect(&cli.db_url).await?;
    db::run_migrations(&client).await?;

    println!("Scanning {} ...", cli.path.display());

    let extensions: Vec<(&str, &str)> = vec![
        ("py", "python"),
        ("ts", "typescript"),
        ("tsx", "typescript"),
    ];

    let mut indexed_count = 0u64;
    let mut skipped_count = 0u64;

    for entry in WalkDir::new(&cli.path)
        .into_iter()
        .filter_entry(|e| !is_hidden(e) && !is_ignored(e))
    {
        let entry = entry?;
        if !entry.file_type().is_file() {
            continue;
        }

        let path = entry.path();
        let ext = path.extension().and_then(|e| e.to_str()).unwrap_or("");

        let lang = match extensions.iter().find(|(e, _)| *e == ext) {
            Some((_, lang)) => *lang,
            None => continue,
        };

        if !languages.contains(lang) {
            continue;
        }

        let rel_path = path.strip_prefix(&cli.path)?.to_string_lossy().to_string();
        let source = std::fs::read_to_string(path)?;
        let hash = hex_sha256(&source);

        // Check if file is unchanged
        if graph::is_file_unchanged(&client, &rel_path, &hash).await? {
            skipped_count += 1;
            continue;
        }

        println!("  Indexing: {}", rel_path);

        // Delete old data for this file
        graph::delete_file_data(&client, &rel_path).await?;

        // Parse
        let result = parser::parse(&source, lang, &rel_path)?;

        // Insert nodes and edges
        graph::insert_nodes(&client, &result.nodes).await?;
        graph::insert_edges(&client, &result.edges).await?;
        graph::update_file_state(&client, &rel_path, &hash).await?;

        indexed_count += 1;
    }

    println!("Indexed {} files, skipped {} unchanged", indexed_count, skipped_count);

    // Edge resolution pass
    println!("Resolving edges...");
    let resolved = graph::resolve_edges(&client).await?;
    println!("Resolved {} edges", resolved);

    println!("Done.");
    Ok(())
}

fn hex_sha256(data: &str) -> String {
    let mut hasher = Sha256::new();
    hasher.update(data.as_bytes());
    format!("{:x}", hasher.finalize())
}

fn is_hidden(entry: &walkdir::DirEntry) -> bool {
    entry.file_name().to_str().map(|s| s.starts_with('.')).unwrap_or(false)
}

fn is_ignored(entry: &walkdir::DirEntry) -> bool {
    let name = entry.file_name().to_str().unwrap_or("");
    matches!(name, "node_modules" | "__pycache__" | "target" | "dist" | "build" | ".git" | "venv" | ".venv")
}
