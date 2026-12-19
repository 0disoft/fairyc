module project_atlas_source;
import project_atlas_facts as facts;
import project_atlas_instances as instances;
import project_atlas_produce as produce;
import project_atlas_schema as schema;
import project_compiler_source_mode as mode;
import project_atlas_current as current;
import project_atlas_join as join;
import project_atlas_impact as impact;
import project_atlas_impact_json as output;
import project_atlas_options as options;
import project_workspace_lock as loader;
import project_lock_document as locks;
import project_coordinate_graph as coordinates;
import project_module_visibility as visibility;
import project_workspace_graph as graph;
import project_source_set as sources;
import project_compiler_input as input;
import project_compiler_core as compiler;
import project_cache_environment as environment;
import project_compiler_image_hash as image;
import module_project_identified_ir as identified;
import module_unit_body_ir_model as ir;
import std::vec as v;
import std::bytes as bytes;

pub struct Problem{u32 stage;u32 code;}
fn Problem fail(u32 stage,u32 code){return Problem{.stage,.code};}
// A source load publishes only the joined, current-admitted partitions. All
// consumers share the same Complete selection and authenticated SDK history;
// source maps inspected by a caller are exactly those used by query below.
// Meter deltas observe existing charges without changing either budget.
pub struct AnalysisWork{usize declarations;usize symbol_sort;usize partition_join;}
pub fn AnalysisWork analysis_work(ref Loaded p){return p.analysis;}
pub resource Loaded{AnalysisWork analysis;join::Graph graph;usize selected;usize work;cleanup{}}
pub fn ref join::Graph admitted_graph(ref Loaded p){return ref p.graph;}
// Always freshly resolve and verify the existing lock. No cache/map file or Go
// child supplies current facts. All successful data comes from this Complete.
@effects(filesystem,environment) pub fn Result<Loaded,Problem> load(ref u8[] root,ref options::Options o){var sources::Budget budget=sources::Budget{.files=0,.bytes=0};var usize meter=0;
 let loaded=switch(loader::load(root,true,ref mut budget,ref mut meter)){case .ok(p):{p}case .err(_):{return .err(fail(1,0));}};let workspace=loader::workspace(ref loaded);let graph=visibility::workspace_graph(workspace);if(graph::node_count(graph)>options::packages(o)){return .err(fail(4,3));}let has_sdk=graph::has_sdk(graph);
 let lock=switch(locks::project(workspace,ref mut meter)){case .ok(p):{p}case .err(e):{return .err(fail(1,e.code));}};let table=switch(coordinates::collect(graph,ref mut meter)){case .ok(p):{p}case .err(e):{return .err(fail(2,e.code));}};let projected=switch(input::project(workspace,ref mut meter)){case .ok(p):{p}case .err(e):{return .err(fail(2,e.code));}};let aggregates=switch(mode::aggregates(ref projected,ref mut meter)){case .ok(p):{p}case .err(code):{return .err(fail(2,code));}};var usize source_work=0;var usize link_work=0;let complete=switch(if(aggregates){compiler::build_complete_aggregate_sources(input::sources(ref projected),input::owners(ref projected),input::bindings(ref projected),ref table,ref mut source_work,ref mut link_work)}else{compiler::build_complete(ref projected,ref table,ref mut source_work,ref mut link_work)}){case .ok(p):{p}case .err(e):{return .err(fail(2,e.code));}};let program=identified::ir_program(compiler::checked_program(ref complete));var usize image_work=0;let build=switch(environment::compiler_current(ref mut image_work)){case .ok(p):{p}case .err(_):{return .err(fail(3,0));}};
 let metadata=switch(if(aggregates){schema::prepare_aggregates(ref projected,ref table,ref complete,ref mut meter)}else{schema::prepare(ref projected,ref table,ref complete,ref mut meter)}){case .ok(p):{p}case .err(code):{return .err(fail(2,code));}};var type_rows=switch(schema::type_rows(ref metadata,ref mut meter)){case .ok(p):{p}case .err(code):{return .err(fail(2,code));}};
 let observed=switch(if(aggregates){instances::collect_aggregates(ref projected,ref table,compiler::checked_program(ref complete),ref metadata,ref mut meter)}else{instances::collect(ref projected,ref table,compiler::checked_program(ref complete),ref metadata,ref mut meter)}){case .ok(p):{p}case .err(code):{return .err(fail(2,code));}};
 var usize declarations=0;var usize symbol_sort=0;
 var v::Vec<produce::Package> packages=v::empty<produce::Package>();var usize owner=0;var usize total_calls=0;var usize total_external=0;var usize selected=graph::node_count(graph);var usize matches=0;
 while(owner<graph::node_count(graph)){let f=switch(facts::collect(graph,ref lock,ref table,compiler::public_interfaces(ref complete),program,image::value(ref build),owner,ref mut meter)){case .ok(p):{p}case .err(code):{return .err(fail(2,code));}};let p=switch(produce::package_version(f,ref projected,ref table,ref complete,ref metadata,ref mut type_rows,ref observed,owner,3,ref mut meter)){case .ok(p):{p}case .err(code):{return .err(fail(2,code));}};declarations+=produce::declaration_work(ref p);if(bytes::equal(produce::uid(ref p),options::uid(o))){matches+=1;selected=owner;}total_calls+=produce::call_count(ref p);total_external+=produce::external_count(ref p);if(total_calls-total_external>options::calls(o)){return .err(fail(4,3));}if(!v::push<produce::Package>(ref mut packages,p).is_ok){return .err(fail(3,2));}owner+=1;}
 // SDK map admission re-reads the full authenticated declaration inventory.
 // Share one additional bounded ledger across admission/join/explore/render;
 // ordinary workspaces continue their original combined source/query ledger.
 var usize query_work=if(has_sdk){0}else{meter};
 if(matches!=1){return .err(fail(4,9));}var v::Vec<current::Ready> admitted=v::empty<current::Ready>();owner=0;while(owner<v::len<produce::Package>(ref packages)){let ready=switch(produce::ready_measured(v::at<produce::Package>(ref packages,owner),total_calls-total_external,total_external,ref mut query_work,ref mut symbol_sort)){case .ok(p):{p}case .err(code):{return .err(fail(3,code));}};if(!v::push<current::Ready>(ref mut admitted,ready).is_ok){return .err(fail(3,2));}owner+=1;}
 let join_start=query_work;
 let joined=switch(join::join(admitted,options::packages(o),options::calls(o),ref mut query_work)){case .ok(p):{p}case .err(code):{return .err(fail(4,code));}};let analysis=AnalysisWork{.declarations,.symbol_sort,.partition_join=query_work-join_start};
 return .ok(Loaded{.analysis,.graph=joined,.selected,.work=query_work});
}
@effects(filesystem,environment) pub fn Result<bytes::Buffer,Problem> query(ref u8[] root,ref options::Options o){
 let loaded=load(root,o)?;let joined=admitted_graph(ref loaded);var usize query_work=loaded.work;
 let result=switch(impact::explore(joined,join::instance(joined,loaded.selected),options::symbol(o),options::depth(o),options::symbols(o),ref mut query_work)){case .ok(p):{p}case .err(code):{return .err(fail(4,code));}};return switch(output::render(joined,ref result,options::output(o),ref mut query_work)){case .ok(p):{.ok(p)}case .err(code):{.err(fail(4,code))}};
}
