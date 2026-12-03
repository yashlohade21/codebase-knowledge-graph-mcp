use crate::parser::{EdgeRecord, NodeRecord, ParseResult};
use anyhow::Result;
use tree_sitter::{Node, Parser};

pub fn extract(source: &str, file_path: &str) -> Result<ParseResult> {
    let mut parser = Parser::new();
    let is_tsx = file_path.ends_with(".tsx");
    let language = if is_tsx {
        tree_sitter_typescript::LANGUAGE_TSX
    } else {
        tree_sitter_typescript::LANGUAGE_TYPESCRIPT
    };
    parser.set_language(&language.into())?;

    let tree = parser
        .parse(source, None)
        .ok_or_else(|| anyhow::anyhow!("Failed to parse TypeScript file: {}", file_path))?;

    let mut nodes = Vec::new();
    let mut edges = Vec::new();
    let module_name = file_path_to_module(file_path);

    // Add module node
    nodes.push(NodeRecord {
        kind: "module".into(),
        name: module_name.clone(),
        qualified_name: module_name.clone(),
        file_path: file_path.into(),
        language: "typescript".into(),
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
        "function_declaration" => {
            if let Some(name_node) = node.child_by_field_name("name") {
                let name = node_text(name_node, source);
                let qualified_name = format!("{}.{}", current_scope, name);
                let params = extract_params(node, source);
                let return_type = extract_return_type(node, source);

                nodes.push(NodeRecord {
                    kind: "function".into(),
                    name: name.clone(),
                    qualified_name: qualified_name.clone(),
                    file_path: file_path.into(),
                    language: "typescript".into(),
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
                return;
            }
        }

        // const foo = (...) => { ... }  or  const foo = function(...) { ... }
        "lexical_declaration" => {
            let cursor = &mut node.walk();
            for child in node.children(cursor) {
                if child.kind() == "variable_declarator" {
                    if let Some(name_node) = child.child_by_field_name("name") {
                        if let Some(value) = child.child_by_field_name("value") {
                            if value.kind() == "arrow_function" || value.kind() == "function_expression" {
                                let name = node_text(name_node, source);
                                let qualified_name = format!("{}.{}", current_scope, name);
                                let params = extract_params(value, source);
                                let return_type = extract_return_type(value, source);

                                nodes.push(NodeRecord {
                                    kind: "function".into(),
                                    name: name.clone(),
                                    qualified_name: qualified_name.clone(),
                                    file_path: file_path.into(),
                                    language: "typescript".into(),
                                    line_start: node.start_position().row as i32 + 1,
                                    line_end: node.end_position().row as i32 + 1,
                                    params: Some(params),
                                    return_type,
                                    parent_qualified_name: Some(current_scope.to_string()),
                                });

                                if let Some(body) = value.child_by_field_name("body") {
                                    visit_node(body, source, file_path, module_name, Some(&qualified_name), nodes, edges);
                                }
                                return;
                            }
                        }
                    }
                }
            }
        }

        "class_declaration" => {
            if let Some(name_node) = node.child_by_field_name("name") {
                let name = node_text(name_node, source);
                let qualified_name = format!("{}.{}", current_scope, name);

                nodes.push(NodeRecord {
                    kind: "class".into(),
                    name: name.clone(),
                    qualified_name: qualified_name.clone(),
                    file_path: file_path.into(),
                    language: "typescript".into(),
                    line_start: node.start_position().row as i32 + 1,
                    line_end: node.end_position().row as i32 + 1,
                    params: None,
                    return_type: None,
                    parent_qualified_name: Some(current_scope.to_string()),
                });

                // Heritage clause (extends/implements)
                extract_heritage(node, source, file_path, &qualified_name, edges);

                // Visit body for methods
                if let Some(body) = node.child_by_field_name("body") {
                    visit_node(body, source, file_path, module_name, Some(&qualified_name), nodes, edges);
                }
                return;
            }
        }

        "method_definition" => {
            if let Some(name_node) = node.child_by_field_name("name") {
                let name = node_text(name_node, source);
                let qualified_name = format!("{}.{}", current_scope, name);
                let params = extract_params(node, source);
                let return_type = extract_return_type(node, source);

                nodes.push(NodeRecord {
                    kind: "method".into(),
                    name: name.clone(),
                    qualified_name: qualified_name.clone(),
                    file_path: file_path.into(),
                    language: "typescript".into(),
                    line_start: node.start_position().row as i32 + 1,
                    line_end: node.end_position().row as i32 + 1,
                    params: Some(params),
                    return_type,
                    parent_qualified_name: Some(current_scope.to_string()),
                });

                if let Some(body) = node.child_by_field_name("body") {
                    visit_node(body, source, file_path, module_name, Some(&qualified_name), nodes, edges);
                }
                return;
            }
        }

        "call_expression" => {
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
            extract_imports(node, source, file_path, current_scope, edges);
        }

        "export_statement" => {
            // Check if it exports a declaration
            let cursor = &mut node.walk();
            for child in node.children(cursor) {
                match child.kind() {
                    "function_declaration" | "class_declaration" | "lexical_declaration" => {
                        visit_node(child, source, file_path, module_name, scope, nodes, edges);
                        return;
                    }
                    _ => {}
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
            "member_expression" => {
                if let Some(prop) = func.child_by_field_name("property") {
                    node_text(prop, source)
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

fn extract_imports(
    node: Node,
    source: &str,
    file_path: &str,
    scope: &str,
    edges: &mut Vec<EdgeRecord>,
) {
    // import { Foo, Bar } from './module'
    // import Foo from './module'
    let cursor = &mut node.walk();
    for child in node.children(cursor) {
        match child.kind() {
            "import_clause" => {
                let inner_cursor = &mut child.walk();
                for import_child in child.children(inner_cursor) {
                    match import_child.kind() {
                        "identifier" => {
                            // Default import
                            let name = node_text(import_child, source);
                            edges.push(EdgeRecord {
                                kind: "imports".into(),
                                source_qualified_name: scope.to_string(),
                                target_name: name,
                                file_path: file_path.into(),
                                line: node.start_position().row as i32 + 1,
                            });
                        }
                        "named_imports" => {
                            let spec_cursor = &mut import_child.walk();
                            for spec in import_child.children(spec_cursor) {
                                if spec.kind() == "import_specifier" {
                                    if let Some(name_node) = spec.child_by_field_name("name") {
                                        let name = node_text(name_node, source);
                                        edges.push(EdgeRecord {
                                            kind: "imports".into(),
                                            source_qualified_name: scope.to_string(),
                                            target_name: name,
                                            file_path: file_path.into(),
                                            line: node.start_position().row as i32 + 1,
                                        });
                                    }
                                }
                            }
                        }
                        _ => {}
                    }
                }
            }
            _ => {}
        }
    }
}

fn extract_heritage(
    node: Node,
    source: &str,
    file_path: &str,
    class_qn: &str,
    edges: &mut Vec<EdgeRecord>,
) {
    let cursor = &mut node.walk();
    for child in node.children(cursor) {
        if child.kind() == "class_heritage" {
            let inner = &mut child.walk();
            for heritage_child in child.children(inner) {
                if heritage_child.kind() == "extends_clause" || heritage_child.kind() == "implements_clause" {
                    let ext = &mut heritage_child.walk();
                    for type_node in heritage_child.children(ext) {
                        if type_node.kind() == "identifier" || type_node.kind() == "type_identifier" {
                            let name = node_text(type_node, source);
                            if name != "extends" && name != "implements" {
                                edges.push(EdgeRecord {
                                    kind: "inherits".into(),
                                    source_qualified_name: class_qn.to_string(),
                                    target_name: name,
                                    file_path: file_path.into(),
                                    line: type_node.start_position().row as i32 + 1,
                                });
                            }
                        }
                    }
                }
            }
        }
    }
}

fn extract_params(node: Node, source: &str) -> String {
    if let Some(params) = node.child_by_field_name("parameters") {
        let mut param_names = Vec::new();
        let cursor = &mut params.walk();
        for child in params.children(cursor) {
            match child.kind() {
                "required_parameter" | "optional_parameter" => {
                    if let Some(pat) = child.child_by_field_name("pattern") {
                        param_names.push(node_text(pat, source));
                    }
                }
                "identifier" => {
                    param_names.push(node_text(child, source));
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
        .map(|rt| {
            // Skip the ": " prefix if present
            let text = node_text(rt, source);
            text.trim_start_matches(':').trim().to_string()
        })
}

fn node_text(node: Node, source: &str) -> String {
    source[node.byte_range()].to_string()
}

fn file_path_to_module(file_path: &str) -> String {
    file_path
        .trim_end_matches(".ts")
        .trim_end_matches(".tsx")
        .replace('/', ".")
        .replace('\\', ".")
}

fn is_builtin(name: &str) -> bool {
    matches!(
        name,
        "console" | "log" | "warn" | "error" | "setTimeout" | "setInterval"
            | "clearTimeout" | "clearInterval" | "parseInt" | "parseFloat"
            | "JSON" | "stringify" | "parse" | "Array" | "Object" | "String"
            | "Number" | "Boolean" | "Promise" | "require" | "then" | "catch"
            | "finally" | "map" | "filter" | "reduce" | "forEach" | "find"
            | "some" | "every" | "includes" | "push" | "pop" | "shift"
    )
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn test_parse_function_declaration() {
        let source = r#"
function greet(name: string): string {
    return `Hello ${name}`;
}
"#;
        let result = extract(source, "test.ts").unwrap();
        let func = result.nodes.iter().find(|n| n.name == "greet").unwrap();
        assert_eq!(func.kind, "function");
        assert_eq!(func.qualified_name, "test.greet");
    }

    #[test]
    fn test_parse_arrow_function() {
        let source = r#"
const add = (a: number, b: number): number => {
    return a + b;
};
"#;
        let result = extract(source, "utils.ts").unwrap();
        let func = result.nodes.iter().find(|n| n.name == "add").unwrap();
        assert_eq!(func.kind, "function");
    }

    #[test]
    fn test_parse_class() {
        let source = r#"
class UserService extends BaseService {
    constructor(private db: Database) {
        super();
    }

    async getUser(id: string): Promise<User> {
        return this.db.find(id);
    }
}
"#;
        let result = extract(source, "services/userService.ts").unwrap();
        let class = result.nodes.iter().find(|n| n.name == "UserService").unwrap();
        assert_eq!(class.kind, "class");
        let method = result.nodes.iter().find(|n| n.name == "getUser").unwrap();
        assert_eq!(method.kind, "method");
        assert!(result.edges.iter().any(|e| e.kind == "inherits" && e.target_name == "BaseService"));
    }

    #[test]
    fn test_parse_imports() {
        let source = r#"
import { User, Role } from './models/User';
import EmailService from './services/email';
"#;
        let result = extract(source, "index.ts").unwrap();
        let imports: Vec<_> = result.edges.iter().filter(|e| e.kind == "imports").collect();
        assert!(imports.iter().any(|e| e.target_name == "User"));
        assert!(imports.iter().any(|e| e.target_name == "Role"));
        assert!(imports.iter().any(|e| e.target_name == "EmailService"));
    }

    #[test]
    fn test_parse_calls() {
        let source = r#"
function process() {
    const data = fetchData();
    sendNotification(data);
}
"#;
        let result = extract(source, "handler.ts").unwrap();
        let calls: Vec<_> = result.edges.iter().filter(|e| e.kind == "calls").collect();
        assert!(calls.iter().any(|e| e.target_name == "fetchData"));
        assert!(calls.iter().any(|e| e.target_name == "sendNotification"));
    }
}
