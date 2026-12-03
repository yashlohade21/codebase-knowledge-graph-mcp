use crate::parser::{EdgeRecord, NodeRecord, ParseResult};
use anyhow::Result;
use tree_sitter::{Node, Parser};

pub fn extract(source: &str, file_path: &str) -> Result<ParseResult> {
    let mut parser = Parser::new();
    let language = tree_sitter_python::LANGUAGE;
    parser.set_language(&language.into())?;

    let tree = parser
        .parse(source, None)
        .ok_or_else(|| anyhow::anyhow!("Failed to parse Python file: {}", file_path))?;

    let mut nodes = Vec::new();
    let mut edges = Vec::new();
    let module_name = file_path_to_module(file_path);

    // Add module node
    nodes.push(NodeRecord {
        kind: "module".into(),
        name: module_name.clone(),
        qualified_name: module_name.clone(),
        file_path: file_path.into(),
        language: "python".into(),
        line_start: 0,
        line_end: source.lines().count() as i32,
        params: None,
        return_type: None,
        parent_qualified_name: None,
    });

    visit_node(
        tree.root_node(),
        source,
        file_path,
        &module_name,
        None,
        &mut nodes,
        &mut edges,
    );

    Ok(ParseResult { nodes, edges })
}

fn visit_node(
    node: Node,
    source: &str,
    file_path: &str,
    module_name: &str,
    scope: Option<&str>,
    nodes: &mut Vec<NodeRecord>,
    edges: &mut Vec<EdgeRecord>,
) {
    let current_scope = scope.unwrap_or(module_name);

    match node.kind() {
        "function_definition" => {
            if let Some(name_node) = node.child_by_field_name("name") {
                let name = node_text(name_node, source);
                let qualified_name = format!("{}.{}", current_scope, name);
                let params = extract_params(node, source);
                let return_type = extract_return_type(node, source);

                nodes.push(NodeRecord {
                    kind: if scope.is_some() && !current_scope.contains('.') {
                        // This heuristic isn't perfect; we refine in class_definition
                        "function".into()
                    } else if scope.is_some() {
                        "method".into()
                    } else {
                        "function".into()
                    },
                    name: name.clone(),
                    qualified_name: qualified_name.clone(),
                    file_path: file_path.into(),
                    language: "python".into(),
                    line_start: node.start_position().row as i32 + 1,
                    line_end: node.end_position().row as i32 + 1,
                    params: Some(params),
                    return_type,
                    parent_qualified_name: Some(current_scope.to_string()),
                });

                // Visit body for calls
                if let Some(body) = node.child_by_field_name("body") {
                    visit_node(body, source, file_path, module_name, Some(&qualified_name), nodes, edges);
                }
                return; // Don't recurse into children again
            }
        }

        "class_definition" => {
            if let Some(name_node) = node.child_by_field_name("name") {
                let name = node_text(name_node, source);
                let qualified_name = format!("{}.{}", current_scope, name);

                nodes.push(NodeRecord {
                    kind: "class".into(),
                    name: name.clone(),
                    qualified_name: qualified_name.clone(),
                    file_path: file_path.into(),
                    language: "python".into(),
                    line_start: node.start_position().row as i32 + 1,
                    line_end: node.end_position().row as i32 + 1,
                    params: None,
                    return_type: None,
                    parent_qualified_name: Some(current_scope.to_string()),
                });

                // Extract inheritance
                if let Some(args) = node.child_by_field_name("superclasses") {
                    for i in 0..args.named_child_count() {
                        if let Some(base) = args.named_child(i) {
                            let base_name = node_text(base, source);
                            edges.push(EdgeRecord {
                                kind: "inherits".into(),
                                source_qualified_name: qualified_name.clone(),
                                target_name: base_name,
                                file_path: file_path.into(),
                                line: base.start_position().row as i32 + 1,
                            });
                        }
                    }
                }

                // Visit body for methods
                if let Some(body) = node.child_by_field_name("body") {
                    visit_node(body, source, file_path, module_name, Some(&qualified_name), nodes, edges);
                }
                return;
            }
        }

        "call" => {
            let callee = extract_call_name(node, source);
            if !callee.is_empty() && !is_builtin(&callee) {
                edges.push(EdgeRecord {
                    kind: "calls".into(),
                    source_qualified_name: current_scope.to_string(),
                    target_name: callee,
                    file_path: file_path.into(),
                    line: node.start_position().row as i32 + 1,
                });
            }
        }

        "import_statement" => {
            // import foo, bar
            for i in 0..node.named_child_count() {
                if let Some(child) = node.named_child(i) {
                    if child.kind() == "dotted_name" || child.kind() == "aliased_import" {
                        let import_name = if child.kind() == "aliased_import" {
                            child
                                .child_by_field_name("name")
                                .map(|n| node_text(n, source))
                                .unwrap_or_default()
                        } else {
                            node_text(child, source)
                        };
                        if !import_name.is_empty() {
                            edges.push(EdgeRecord {
                                kind: "imports".into(),
                                source_qualified_name: current_scope.to_string(),
                                target_name: import_name,
                                file_path: file_path.into(),
                                line: node.start_position().row as i32 + 1,
                            });
                        }
                    }
                }
            }
        }

        "import_from_statement" => {
            // from foo import bar, baz
            for i in 0..node.named_child_count() {
                if let Some(child) = node.named_child(i) {
                    if child.kind() == "dotted_name" && i > 0 {
                        let name = node_text(child, source);
                        edges.push(EdgeRecord {
                            kind: "imports".into(),
                            source_qualified_name: current_scope.to_string(),
                            target_name: name,
                            file_path: file_path.into(),
                            line: node.start_position().row as i32 + 1,
                        });
                    } else if child.kind() == "aliased_import" {
                        let name = child
                            .child_by_field_name("name")
                            .map(|n| node_text(n, source))
                            .unwrap_or_default();
                        if !name.is_empty() {
                            edges.push(EdgeRecord {
                                kind: "imports".into(),
                                source_qualified_name: current_scope.to_string(),
                                target_name: name,
                                file_path: file_path.into(),
                                line: node.start_position().row as i32 + 1,
                            });
                        }
                    }
                }
            }
        }

        _ => {}
    }

    // Recurse into children
    let cursor = &mut node.walk();
    for child in node.children(cursor) {
        visit_node(child, source, file_path, module_name, scope, nodes, edges);
    }
}

fn extract_call_name(node: Node, source: &str) -> String {
    if let Some(func) = node.child_by_field_name("function") {
        match func.kind() {
            "identifier" => node_text(func, source),
            "attribute" => {
                // obj.method() -> extract "method"
                if let Some(attr) = func.child_by_field_name("attribute") {
                    node_text(attr, source)
                } else {
                    String::new()
                }
            }
            _ => String::new(),
        }
    } else {
        String::new()
    }
}

fn extract_params(node: Node, source: &str) -> String {
    if let Some(params) = node.child_by_field_name("parameters") {
        let mut param_names = Vec::new();
        let cursor = &mut params.walk();
        for child in params.children(cursor) {
            match child.kind() {
                "identifier" => {
                    let name = node_text(child, source);
                    if name != "self" && name != "cls" {
                        param_names.push(name);
                    }
                }
                "typed_parameter" | "default_parameter" | "typed_default_parameter" => {
                    if let Some(name_node) = child.child_by_field_name("name") {
                        let name = node_text(name_node, source);
                        if name != "self" && name != "cls" {
                            param_names.push(name);
                        }
                    }
                }
                _ => {}
            }
        }
        serde_json::to_string(&param_names).unwrap_or_else(|_| "[]".into())
    } else {
        "[]".into()
    }
}

fn extract_return_type(node: Node, source: &str) -> Option<String> {
    node.child_by_field_name("return_type")
        .map(|rt| node_text(rt, source))
}

fn node_text(node: Node, source: &str) -> String {
    source[node.byte_range()].to_string()
}

fn file_path_to_module(file_path: &str) -> String {
    file_path
        .trim_end_matches(".py")
        .replace('/', ".")
        .replace('\\', ".")
}

fn is_builtin(name: &str) -> bool {
    matches!(
        name,
        "print" | "len" | "range" | "str" | "int" | "float" | "bool"
            | "list" | "dict" | "set" | "tuple" | "type" | "isinstance"
            | "issubclass" | "hasattr" | "getattr" | "setattr" | "super"
            | "property" | "staticmethod" | "classmethod" | "enumerate"
            | "zip" | "map" | "filter" | "sorted" | "reversed" | "any"
            | "all" | "min" | "max" | "sum" | "abs" | "round" | "open"
            | "input" | "repr" | "id" | "hash" | "hex" | "oct" | "bin"
            | "format" | "vars" | "dir" | "help" | "next" | "iter"
    )
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn test_parse_simple_function() {
        let source = r#"
def hello(name: str) -> str:
    return f"Hello {name}"
"#;
        let result = extract(source, "test.py").unwrap();
        // Module + function
        assert!(result.nodes.len() >= 2);
        let func = result.nodes.iter().find(|n| n.name == "hello").unwrap();
        assert_eq!(func.kind, "function");
        assert_eq!(func.qualified_name, "test.hello");
    }

    #[test]
    fn test_parse_class_with_method() {
        let source = r#"
class User:
    def __init__(self, name):
        self.name = name

    def greet(self):
        return f"Hello {self.name}"
"#;
        let result = extract(source, "models/user.py").unwrap();
        let class = result.nodes.iter().find(|n| n.name == "User").unwrap();
        assert_eq!(class.kind, "class");
        let method = result.nodes.iter().find(|n| n.name == "greet").unwrap();
        assert_eq!(method.kind, "method");
    }

    #[test]
    fn test_parse_imports() {
        let source = r#"
import os
from typing import List
from models.user import User
"#;
        let result = extract(source, "main.py").unwrap();
        assert!(result.edges.iter().any(|e| e.kind == "imports" && e.target_name == "os"));
        assert!(result.edges.iter().any(|e| e.kind == "imports" && e.target_name == "User"));
    }

    #[test]
    fn test_parse_calls() {
        let source = r#"
def process():
    result = compute_data()
    send_email(result)
"#;
        let result = extract(source, "service.py").unwrap();
        let calls: Vec<_> = result.edges.iter().filter(|e| e.kind == "calls").collect();
        assert!(calls.iter().any(|e| e.target_name == "compute_data"));
        assert!(calls.iter().any(|e| e.target_name == "send_email"));
    }

    #[test]
    fn test_parse_inheritance() {
        let source = r#"
class Admin(User):
    pass
"#;
        let result = extract(source, "models/admin.py").unwrap();
        let inherits: Vec<_> = result.edges.iter().filter(|e| e.kind == "inherits").collect();
        assert_eq!(inherits.len(), 1);
        assert_eq!(inherits[0].target_name, "User");
    }
}
