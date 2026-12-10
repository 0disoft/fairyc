module project_check_json;
import project_check as check;
import project_check_text as output;
import project_check_source as frontend;
import project_workspace_lock as loader;
import project_module_visibility as visibility;
import project_instance_graph as instances;
import project_workspace_input as workspace;
import project_workspace_catalog as catalog;
import project_workspace_graph as graph;
import project_manifest as manifest;
import project_package_input as packages;
import project_compiler_input as input;
import project_lock_policy as locks;
import project_path as paths;
import project_json_string as json;
import syntax as syntax;
import std::bytes as bytes;
import std::vec as v;

fn bool header(ref mut bytes::Buffer out, bool ok, u32 lock) {
    return output::append(out, b"{\"schemaVersion\":\"fairyc.check-report/v1\",\"status\":") &&
        output::append(out, if (ok) { b"\"ok\"" } else { b"\"failed\"" }) &&
        output::append(out, b",\"lock\":") &&
        (if (lock == 0) { output::append(out, b"null") }
         else { output::append(out, b"\"") && output::lock_label(out, lock) && output::append(out, b"\"") });
}

pub fn bool success(check::Stats s, ref mut bytes::Buffer out) {
    return header(out, true, s.lock) &&
        output::append(out, b",\"summary\":{\"instances\":") && output::number(out, s.instances) &&
        output::append(out, b",\"sourceFiles\":") && output::number(out, s.files) &&
        output::append(out, b",\"mirFunctions\":") && output::number(out, s.functions) &&
        output::append(out, b"},\"diagnostics\":[]}\n");
}

fn bool failure_header(ref mut bytes::Buffer out, u32 lock) {
    return header(out, false, lock) && output::append(out, b",\"summary\":null,\"diagnostics\":[{\"code\":\"");
}

fn bool failure_end(ref mut bytes::Buffer out) {
    return output::append(out, b"}]}\n");
}

fn bool location(ref mut bytes::Buffer out, ref u8[] package, ref u8[] source_dir, ref u8[] file, usize size, usize start, usize end) {
    if (start > end || end > size || !paths::source_relative(file) || !paths::source_relative(source_dir) ||
        (package.len != 0 && !bytes::equal(package, b".") && !paths::source_relative(package))) {
        return output::append(out, b"null");
    }
    var bytes::Buffer path = bytes::empty();
    if (package.len != 0 && !bytes::equal(package, b".")) {
        if (!output::append(ref mut path, package) || !output::append(ref mut path, b"/")) { return false; }
    }
    if (!output::append(ref mut path, source_dir) || !output::append(ref mut path, b"/") ||
        !output::append(ref mut path, file)) { return false; }
    var usize work = 0;
    let quoted = switch (json::quote(bytes::view(ref path), ref mut work)) {
        case .ok(p) : { p }
        case .err(_) : { return false; }
    };
    return output::append(out, b"{\"path\":") && output::append(out, bytes::view(ref quoted)) &&
        output::append(out, b",\"startByte\":") && output::number(out, start) &&
        output::append(out, b",\"endByte\":") && output::number(out, end) && output::append(out, b"}");
}

// Only called when the existing status router has identified a nested source error.
fn bool source_failure(ref loader::Error e, ref mut bytes::Buffer out) {
    let local = instances::input_error(visibility::input_error(loader::input_error(e)));
    let nested = workspace::nested_catalog_error(local);
    let failure = catalog::input_error(nested);
    let diagnostics = switch (frontend::collect(failure)) {
        case .ok(p) : { p }
        case .err(_) : { return false; }
    };
    if (v::len<frontend::SourceDiagnostic>(ref diagnostics) != 1) { return false; }
    let report = *v::at<frontend::SourceDiagnostic>(ref diagnostics, 0);
    if (report.code != 7 || report.expected != 8) { return false; }
    return failure_header(out, 0) && output::code_text(out, report.code) &&
        output::append(out, b"\",\"location\":") &&
        location(out, catalog::error_path(nested), packages::error_source_dir(failure), packages::error_path(failure),
            packages::error_input(failure).len, report.start, report.end) && failure_end(out);
}

fn bool semantic_failure(ref check::Error e, ref mut bytes::Buffer out) {
    let problem = check::compiler_error(e);
    let sources = check::compiler_input(e);
    if ((problem.code != 1006 && problem.code != 1009) || problem.module_index >= input::count(sources)) {
        return false;
    }
    let parsed = input::source(sources, problem.module_index);
    var usize index = 1;
    var bool return_mismatch = false;
    while (index <= syntax::statement_count(parsed)) {
        let statement = syntax::statement_at(parsed, index);
        if (statement.kind == 3) {
            if (statement.expression != 0) {
                let value = syntax::expression_at(parsed, statement.expression);
                return_mismatch = value.start == problem.start && value.end == problem.end;
            } else {
                return_mismatch = problem.code == 1009 && statement.start == problem.start && statement.end == problem.end;
            }
            if (return_mismatch) { break; }
        }
        index += 1;
    }
    if (!return_mismatch) { return false; }
    index = 1;
    while (index < syntax::declaration_count(parsed)) {
        let declaration = syntax::declaration_at(parsed, index);
        if (declaration.kind == 3 && declaration.result_type != 0 &&
            declaration.start <= problem.start && problem.end <= declaration.end) {
            let expected = syntax::type_at(parsed, declaration.result_type);
            let loaded = check::compiler_workspace(e);
            let owner = input::origin(sources, problem.module_index).owner;
            let g = visibility::workspace_graph(loader::workspace(loaded));
            if (graph::is_sdk(g, owner)) { return false; }
            let packages = workspace::local_catalog(instances::input(graph::local_graph(g)));
            let package_index = graph::node(g, owner).package_index;
            let package = catalog::path(packages, package_index);
            let source_dir = manifest::package_value(catalog::package(packages, package_index), b"source");
            let file = input::file(sources, problem.module_index);
            let usize size = syntax::source_view(parsed).len;
            return failure_header(out, locks::state_code(loader::state(loaded))) &&
                output::append(out, b"E1009\",\"location\":") &&
                location(out, package, source_dir, file, size, problem.start, problem.end) &&
                output::append(out, b",\"related\":[{\"role\":\"expected-type\",\"location\":") &&
                location(out, package, source_dir, file, size, expected.start, expected.end) &&
                output::append(out, b"}]") && failure_end(out);
        }
        index += 1;
    }
    return false;
}

pub fn bool failure(ref check::Error e, i32 status, ref mut bytes::Buffer out) {
    if (status == 7 && check::phase(e) == 1) {
        let code = if (loader::phase(check::load_error(e)) == 2) { b"lock-failure" } else { b"workspace-failure" };
        return failure_header(out, 0) && output::append(out, code) &&
            output::append(out, b"\",\"location\":null") && failure_end(out);
    }
    if (status == 3 && check::phase(e) == 1) { return source_failure(check::load_error(e), out); }
    if (status == 3 && check::phase(e) == 3) { return semantic_failure(e, out); }
    return false;
}
