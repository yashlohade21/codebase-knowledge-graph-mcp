use crate::languages::{python, typescript};
use anyhow::{bail, Result};

#[derive(Debug, Clone)]
pub struct NodeRecord {
    pub kind: String,
    pub name: String,
    pub qualified_name: String,
    pub file_path: String,
    pub language: String,
    pub line_start: i32,
    pub line_end: i32,
    pub params: Option<String>,
    pub return_type: Option<String>,
    pub parent_qualified_name: Option<String>,
}

#[derive(Debug, Clone)]
pub struct EdgeRecord {
    pub kind: String,
    pub source_qualified_name: String,
    pub target_name: String,
    pub file_path: String,
    pub line: i32,
}

#[derive(Debug)]
pub struct ParseResult {
    pub nodes: Vec<NodeRecord>,
    pub edges: Vec<EdgeRecord>,
}

pub fn parse(source: &str, language: &str, file_path: &str) -> Result<ParseResult> {
    match language {
        "python" => python::extract(source, file_path),
        "typescript" => typescript::extract(source, file_path),
        _ => bail!("Unsupported language: {}", language),
    }
}
