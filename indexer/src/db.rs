use anyhow::Result;
use tokio_postgres::{Client, NoTls};

pub async fn connect(url: &str) -> Result<Client> {
    let (client, connection) = tokio_postgres::connect(url, NoTls).await?;
    tokio::spawn(async move {
        if let Err(e) = connection.await {
            eprintln!("Database connection error: {}", e);
        }
    });
    Ok(client)
}

pub async fn run_migrations(client: &Client) -> Result<()> {
    // Create tables if they don't exist
    client
        .batch_execute(include_str!("../../migrations/001_initial_schema.sql"))
        .await
        .or_else(|e| {
            let msg = e.to_string();
            // Ignore "already exists" errors
            if msg.contains("already exists") {
                Ok(())
            } else {
                Err(e)
            }
        })?;
    Ok(())
}
