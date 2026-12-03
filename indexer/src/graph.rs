use crate::parser::{EdgeRecord, NodeRecord};
use anyhow::Result;
use tokio_postgres::Client;

pub async fn is_file_unchanged(client: &Client, file_path: &str, hash: &str) -> Result<bool> {
    let row = client
        .query_opt(
            "SELECT file_hash FROM file_index_state WHERE file_path = $1",
            &[&file_path],
        )
        .await?;
    match row {
        Some(row) => {
            let stored_hash: String = row.get(0);
            Ok(stored_hash == hash)
        }
        None => Ok(false),
    }
}

pub async fn delete_file_data(client: &Client, file_path: &str) -> Result<()> {
    // Delete edges first (foreign key), then nodes
    client
        .execute("DELETE FROM edges WHERE file_path = $1", &[&file_path])
        .await?;
    client
        .execute("DELETE FROM nodes WHERE file_path = $1", &[&file_path])
        .await?;
    client
        .execute(
            "DELETE FROM file_index_state WHERE file_path = $1",
            &[&file_path],
        )
        .await?;
    Ok(())
}

pub async fn insert_nodes(client: &Client, nodes: &[NodeRecord]) -> Result<()> {
    for node in nodes {
        // Insert node, get its ID
        client
            .execute(
                "INSERT INTO nodes (kind, name, qualified_name, file_path, language, line_start, line_end, params, return_type)
                 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
                 ON CONFLICT (qualified_name, file_path) DO UPDATE SET
                    kind = EXCLUDED.kind,
                    line_start = EXCLUDED.line_start,
                    line_end = EXCLUDED.line_end,
                    params = EXCLUDED.params,
                    return_type = EXCLUDED.return_type",
                &[
                    &node.kind,
                    &node.name,
                    &node.qualified_name,
                    &node.file_path,
                    &node.language,
                    &node.line_start,
                    &node.line_end,
                    &node.params,
                    &node.return_type,
                ],
            )
            .await?;
    }

    // Set parent_id for nodes that have a parent
    for node in nodes {
        if let Some(ref parent_qn) = node.parent_qualified_name {
            client
                .execute(
                    "UPDATE nodes SET parent_id = p.id
                     FROM nodes p
                     WHERE nodes.qualified_name = $1
                       AND nodes.file_path = $2
                       AND p.qualified_name = $3
                       AND p.file_path = $2",
                    &[&node.qualified_name, &node.file_path, parent_qn],
                )
                .await?;
        }
    }
    Ok(())
}

pub async fn insert_edges(client: &Client, edges: &[EdgeRecord]) -> Result<()> {
    for edge in edges {
        // Look up source node
        let source_row = client
            .query_opt(
                "SELECT id FROM nodes WHERE qualified_name = $1 AND file_path = $2",
                &[&edge.source_qualified_name, &edge.file_path],
            )
            .await?;

        let source_id: i64 = match source_row {
            Some(row) => row.get(0),
            None => {
                // Source might be in a different file (module-level), try by qualified_name only
                let row = client
                    .query_opt(
                        "SELECT id FROM nodes WHERE qualified_name = $1 LIMIT 1",
                        &[&edge.source_qualified_name],
                    )
                    .await?;
                match row {
                    Some(r) => r.get(0),
                    None => continue, // Skip edge if source not found
                }
            }
        };

        // Try to resolve target immediately
        let target_row = client
            .query_opt(
                "SELECT id FROM nodes WHERE name = $1 LIMIT 1",
                &[&edge.target_name],
            )
            .await?;

        let target_id: Option<i64> = target_row.map(|r| r.get(0));

        client
            .execute(
                "INSERT INTO edges (kind, source_id, target_id, target_name, file_path, line)
                 VALUES ($1, $2, $3, $4, $5, $6)",
                &[
                    &edge.kind,
                    &source_id,
                    &target_id,
                    &edge.target_name,
                    &edge.file_path,
                    &edge.line,
                ],
            )
            .await?;
    }
    Ok(())
}

pub async fn resolve_edges(client: &Client) -> Result<u64> {
    // Phase 1: Exact name match
    let resolved = client
        .execute(
            "UPDATE edges SET target_id = n.id, target_name = NULL
             FROM nodes n
             WHERE edges.target_id IS NULL
               AND edges.target_name IS NOT NULL
               AND edges.target_name = n.name",
            &[],
        )
        .await?;

    // Phase 2: Qualified name match (for imports like module.function)
    let resolved2 = client
        .execute(
            "UPDATE edges SET target_id = n.id, target_name = NULL
             FROM nodes n
             WHERE edges.target_id IS NULL
               AND edges.target_name IS NOT NULL
               AND n.qualified_name LIKE '%.' || edges.target_name",
            &[],
        )
        .await?;

    Ok(resolved + resolved2)
}

pub async fn update_file_state(client: &Client, file_path: &str, hash: &str) -> Result<()> {
    client
        .execute(
            "INSERT INTO file_index_state (file_path, file_hash)
             VALUES ($1, $2)
             ON CONFLICT (file_path) DO UPDATE SET file_hash = $2, indexed_at = NOW()",
            &[&file_path, &hash],
        )
        .await?;
    Ok(())
}
