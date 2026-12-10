module project_check_text;
import project_check as check;
import project_check_status as status;
import project_workspace_lock as loader;
import project_module_visibility as visibility;
import project_instance_graph as instances;
import project_workspace_graph as graph;
import project_workspace_input as workspace;
import project_workspace_catalog as catalog;
import project_package_input as packages;
import project_compiler_input as input;
import project_diagnostic_codes as diagnostics;
import generic_signature_diagnostics as signatures;
import syntax as syntax;
import module_signatures as metadata;
import module_unit_checked_bodies as checked;
import module_unit_origin_diagnostics as origins;
import project_check_source as frontend;
import std::vec as v;
import std::bytes as bytes;
import std::text as text;

pub fn bool append(ref mut bytes::Buffer out,ref u8[] value){return bytes::len(out)<=1048576 && value.len<=1048576-bytes::len(out) && bytes::append(out,value).is_ok;}
pub fn bool number(ref mut bytes::Buffer out,usize n){return bytes::len(out)<=1048544 && bytes::append_usize(out,n).is_ok;}
fn bool word(ref mut bytes::Buffer out,ref str value){return append(out,text::as_bytes(value));}
fn bool range(ref mut bytes::Buffer out,usize start,usize end){return append(out,b" [bytes ") && number(out,start) && append(out,b"..") && number(out,end) && append(out,b"]\n");}
fn bool repair_range(ref mut bytes::Buffer out,usize start,usize end,ref u8[] repair){return append(out,b" [bytes ") && number(out,start) && append(out,b"..") && number(out,end) && append(out,b", repair=") && append(out,repair) && append(out,b"]\n");}
// Source failure recovery uses the retained bytes only; it never rereads disk.
pub fn bool code_text(ref mut bytes::Buffer out,u32 code){return append(out,b"E") && (if(code<10){append(out,b"000")}else if(code<100){append(out,b"00")}else if(code<1000){append(out,b"0")}else{true}) && number(out,code as usize);}
fn ref u8[] code_summary(u32 code){if(code==1){return b"invalid UTF-8 or unsupported identifier syntax";}if(code==2){return b"module declaration does not match the source-root-relative file path";}if(code==3){return b"invalid Stage 0 import";}if(code==4){return b"invalid numeric literal";}if(code==5){return b"invalid string escape or unterminated string";}if(code==6){return b"C-string contains an interior NUL";}if(code==9){return b"comparison operators require explicit grouping";}if(code==10){return b"frontend resource budget exhausted";}return b"unexpected token";}
fn bool frontend_line(ref mut bytes::Buffer out,ref u8[] package,ref u8[] file,ref u8[] source,frontend::SourceDiagnostic d){if(!prefix(out,package,file,source,d.start) || !code_text(out,d.code) || !append(out,b": ")){return false;}
    if(d.code==7){if(!append(out,b"expected \"") || !append(out,syntax::expected_text(d.expected)) || !append(out,b"\"")){return false;}}
    else if(!append(out,code_summary(d.code))){return false;}
    return repair_range(out,d.start,d.end,if(d.code==7){b"insert"}else if(d.code==8){b"skip"}else if(d.exit_repair){b"exit"}else{b"none"});
}
fn bool source_diagnostics(ref packages::Error e,ref u8[] package,ref mut bytes::Buffer out){
    let diagnostics=switch(frontend::collect(e)){case .ok(p):{p}case .err(_):{return false;}};
    let usize count=v::len<frontend::SourceDiagnostic>(ref diagnostics);
    var usize at=0;
    while(at<count){
        let d=*v::at<frontend::SourceDiagnostic>(ref diagnostics,at);
        if(!frontend_line(out,package,packages::error_path(e),packages::error_input(e),d)){return false;}
        at+=1;
    }
    return count!=0;
}
pub fn bool lock_label(ref mut bytes::Buffer out,u32 state){return append(out,if(state==1){b"unchanged"}else if(state==2){b"updated"}else{b"verified"});}
pub fn bool success(check::Stats s,ref mut bytes::Buffer out){return append(out,b"check ok: ") && number(out,s.instances) && append(out,b" instance(s), ") && number(out,s.files) && append(out,b" source file(s), ") && number(out,s.functions) && append(out,b" MIR function(s), lock ") && lock_label(out,s.lock) && append(out,b"\n");}
fn bool path(ref mut bytes::Buffer out,ref u8[] package,ref u8[] file){return (bytes::equal(package,b".") || package.len==0 || append(out,package) && append(out,b"/")) && append(out,file);}
pub fn ref u8[] package_path(ref loader::Loaded loaded,usize owner){let g=visibility::workspace_graph(loader::workspace(loaded));if(graph::is_sdk(g,owner)){return b"@sdk/stdlib";}let local=graph::local_graph(g);return catalog::path(workspace::local_catalog(instances::input(local)),graph::node(g,owner).package_index);}
fn bool location(ref mut bytes::Buffer out,ref u8[] package,ref u8[] file,ref u8[] source,usize start){if(start>source.len){return false;}var usize line=1;var usize column=1;var usize at=0;while(at<start){if(source[at]==10){line+=1;column=1;}else{column+=1;}at+=1;}return path(out,package,file) && append(out,b":") && number(out,line) && append(out,b":") && number(out,column);}
pub fn bool prefix(ref mut bytes::Buffer out,ref u8[] package,ref u8[] file,ref u8[] source,usize start){return location(out,package,file,source,start) && append(out,b": ");}
fn bool related(ref mut bytes::Buffer out,ref u8[] role,ref u8[] package,ref u8[] file,ref u8[] source,usize start,usize end){return start<=end && end<=source.len && append(out,b"  ") && append(out,role) && append(out,b": ") && location(out,package,file,source,start) && range(out,start,end);}
fn usize result_error_type(ref syntax::Parsed parsed,usize root){if(root==0){return 0;}let t=syntax::type_at(parsed,root);if(t.kind!=6 || syntax::type_argument_count(parsed,root)!=2){return 0;}let name=syntax::type_at(parsed,t.left);if(!bytes::equal(syntax::source_view(parsed)[name.start..name.end],b"Result")){return 0;}return syntax::type_argument(parsed,root,1);}
fn bool result_type_note(ref syntax::Parsed parsed,usize root,ref u8[] role,ref u8[] package,ref u8[] file,ref mut bytes::Buffer out){let id=result_error_type(parsed,root);if(id==0){return true;}let t=syntax::type_at(parsed,id);return related(out,role,package,file,syntax::source_view(parsed),t.start,t.end);}
fn bool propagation_notes(ref syntax::Parsed parsed,u32 code,usize start,usize end,ref u8[] package,ref u8[] file,ref mut bytes::Buffer out){
    var usize i=1;var usize operand=0;while(i<=syntax::expression_count(parsed)){let e=syntax::expression_at(parsed,i);if(e.kind==30 && e.end==end && e.end-1==start){operand=e.left;break;}i+=1;}if(operand==0){return true;}
    let source=syntax::source_view(parsed);let e=syntax::expression_at(parsed,operand);if(code==4102){return related(out,b"result-expression",package,file,source,e.start,e.end);}
    var usize owner=0;i=1;while(i<syntax::declaration_count(parsed)){let d=syntax::declaration_at(parsed,i);if(d.kind==3 && d.start<=start && end<=d.end){owner=i;break;}i+=1;}if(owner==0){return true;}let d=syntax::declaration_at(parsed,owner);
    var usize depth=0;while(depth<64 && syntax::expression_at(parsed,operand).kind==3){operand=syntax::expression_at(parsed,operand).left;depth+=1;}let value=syntax::expression_at(parsed,operand);var usize actual=0;
    if(value.kind==2){let name=syntax::expression_text(parsed,operand);i=0;while(i<syntax::entry_count(parsed)){let entry=syntax::entry_at(parsed,i);if(d.start<=entry.start && entry.end<=start && bytes::equal(source[entry.name_start..entry.name_end],name)){actual=entry.type_root;}i+=1;}}
    else if(value.kind==6 && value.left!=0 && syntax::expression_at(parsed,value.left).kind==2){let name=syntax::expression_text(parsed,value.left);i=1;while(i<syntax::declaration_count(parsed)){let function=syntax::declaration_at(parsed,i);if(function.kind==3 && bytes::equal(source[function.name_start..function.name_end],name)){actual=function.result_type;break;}i+=1;}}
    if(!result_type_note(parsed,actual,b"actual-error",package,file,out)){return false;}if(result_error_type(parsed,d.result_type)!=0){return result_type_note(parsed,d.result_type,b"expected-error",package,file,out);}let enclosing=syntax::type_at(parsed,d.result_type);return related(out,b"enclosing-return",package,file,source,enclosing.start,enclosing.end);
}
fn bool attribute_note(ref syntax::Parsed parsed,usize index,ref u8[] name,ref u8[] role,ref u8[] package,ref u8[] file,ref mut bytes::Buffer out){let d=syntax::declaration_at(parsed,index);let source=syntax::source_view(parsed);var usize i=0;while(i<d.attribute_count){let a=syntax::attribute_at(parsed,d.attribute_start+i);if(bytes::equal(source[a.name_start..a.name_end],name)){return related(out,role,package,file,source,a.start,a.end);}i+=1;}return true;}
fn bool declaration_note(ref syntax::Parsed parsed,usize index,ref u8[] package,ref u8[] file,bool effect,ref mut bytes::Buffer out){let d=syntax::declaration_at(parsed,index);let source=syntax::source_view(parsed);if(effect){var usize at=0;while(at<d.attribute_count){let a=syntax::attribute_at(parsed,d.attribute_start+at);if(bytes::equal(source[a.name_start..a.name_end],b"effects")){return related(out,b"effect-declaration",package,file,source,a.start,a.end);}at+=1;}}return related(out,if(effect){b"effect-declaration"}else{b"declaration"},package,file,source,d.name_start,d.name_end);}
fn bool referenced_declaration(ref check::Error e,bool effect,ref mut bytes::Buffer out){let p=check::compiler_error(e);let sources=check::compiler_input(e);let original=input::origin(sources,p.module_index);let source=syntax::source_view(input::source(sources,p.module_index));var usize end=p.start;while(end<p.end && source[end]!=60 && source[end]!=40){end+=1;}while(end>p.start && source[end-1]<=32){end-=1;}let spelling=source[p.start..end];var usize split=0;while(split<spelling.len && spelling[split]!=58){split+=1;}let loaded=check::compiler_workspace(e);
    if(split==spelling.len){let parsed=input::source(sources,p.module_index);var usize index=1;while(index<syntax::declaration_count(parsed)){let d=syntax::declaration_at(parsed,index);if(bytes::equal(source[d.name_start..d.name_end],spelling)){return if(p.code==4202){attribute_note(parsed,index,b"must_use",b"must-use-declaration",package_path(loaded,original.owner),input::file(sources,p.module_index),out)}else{declaration_note(parsed,index,package_path(loaded,original.owner),input::file(sources,p.module_index),effect,out)};}index+=1;}return true;}if(split+2>=spelling.len){return true;}let resolved=loader::workspace(loaded);let g=visibility::workspace_graph(resolved);var usize at=0;
    while(at<visibility::lookup_count(resolved)){let l=visibility::lookup(resolved,at);if(l.owner==original.owner && l.source_module==original.module_index){let d=syntax::declaration_at(input::source(sources,p.module_index),l.declaration);if(bytes::equal(source[d.name_start..d.name_end],spelling[..split])){let parsed=graph::module_parser(g,l.provider,l.provider_module);let bytes=syntax::source_view(parsed);var usize index=1;while(index<syntax::declaration_count(parsed)){let declaration=syntax::declaration_at(parsed,index);if(bytes::equal(bytes[declaration.name_start..declaration.name_end],spelling[split+2..])){return if(p.code==4202){attribute_note(parsed,index,b"must_use",b"must-use-declaration",package_path(loaded,l.provider),graph::module_file(g,l.provider,l.provider_module),out)}else{declaration_note(parsed,index,package_path(loaded,l.provider),graph::module_file(g,l.provider,l.provider_module),effect,out)};}index+=1;}}}at+=1;}return true;
}
// Error-only reanalysis uses the same scoped metadata and typed origin owner.
// Publish only if its first visible diagnostic agrees with the retained error.
fn bool origin_summary(u32 code,ref mut bytes::Buffer out){if(code==2101){return append(out,b"Access conflicts with an active shared or mutable loan.");}if(code==2102){return append(out,b"Returned borrow originates from a local value.");}if(code==2103){return append(out,b"Returned borrow has multiple possible input origins.");}if(code==2105){return append(out,b"Borrow outlives or moves its owner.");}return append(out,diagnostics::summary(code));}
fn ref u8[] origin_role(u32 role){if(role==1){return b"origin";}if(role==2){return b"candidate-origin";}if(role==3){return b"allocation";}if(role==4){return b"loan";}if(role==5){return b"last-use";}if(role==6){return b"owner";}if(role==7){return b"declaration";}if(role==8){return b"move";}if(role==9){return b"loop-header";}if(role==10){return b"field";}if(role==11){return b"ability-declaration";}return b"effect-declaration";}
fn bool origin_lines(ref check::Error e,ref mut bytes::Buffer out){let p=check::compiler_error(e);let sources=check::compiler_input(e);let declarations=switch(input::declarations(sources)){case .ok(p):{p}case .err(_):{return false;}};let program=switch(metadata::build_catalog(input::sources(sources),declarations)){case .ok(p):{p}case .err(_):{return false;}};let report=switch(checked::origin_report(input::sources(sources),ref program,0,input::count(sources))){case .ok(p):{p}case .err(_):{return false;}};
    var usize i=0;var bool matched=false;var bytes::Buffer result=bytes::empty();let loaded=check::compiler_workspace(e);let u32[12] order=[11,3,2,7,12,10,5,4,9,8,1,6];
    while(i<origins::count(ref report)){if(origins::visible_at(ref report,i)){let d=origins::at(ref report,i);if(!matched){if(d.code!=p.code || d.module_index!=p.module_index || d.start!=p.start || d.end!=p.end){return false;}matched=true;}if(d.module_index>=input::count(sources)){return false;}let source=syntax::source_view(input::source(sources,d.module_index));let package=package_path(loaded,input::origin(sources,d.module_index).owner);if(!prefix(ref mut result,package,input::file(sources,d.module_index),source,d.start) || !code_text(ref mut result,d.code) || !append(ref mut result,b": ") || !origin_summary(d.code,ref mut result) || !range(ref mut result,d.start,d.end)){return false;}
        var usize role=0;while(role<12){var usize j=0;while(j<d.related_count){let r=origins::related_at(ref report,d,j);if(r.role==order[role]){if(r.module_index>=input::count(sources)){return false;}if(!related(ref mut result,origin_role(r.role),package_path(loaded,input::origin(sources,r.module_index).owner),input::file(sources,r.module_index),syntax::source_view(input::source(sources,r.module_index)),r.start,r.end)){return false;}}j+=1;}role+=1;}
    }i+=1;}return matched && append(out,bytes::view(ref result));
}
fn bool control_lines(ref syntax::Parsed parsed,ref u8[] package,ref u8[] file,ref mut bytes::Buffer out){var usize i=1;var usize count=0;while(i<=syntax::statement_count(parsed)){let s=syntax::statement_at(parsed,i);if(s.kind==9 || s.kind==10){var bool enclosed=false;var usize j=1;while(j<=syntax::statement_count(parsed)){let loop=syntax::statement_at(parsed,j);if((loop.kind==8 || loop.kind==14 || loop.kind==18) && loop.first!=0){let block=syntax::statement_at(parsed,loop.first);if(block.start<=s.start && s.end<=block.end){enclosed=true;break;}}j+=1;}if(!enclosed){if(!prefix(out,package,file,syntax::source_view(parsed),s.start) || !append(out,b"E1012: break and continue require an enclosing loop") || !range(out,s.start,s.end)){return false;}count+=1;}}i+=1;}return count!=0;}

fn bool compilation(ref check::Error e,ref mut bytes::Buffer out){let p=check::compiler_error(e);let sources=check::compiler_input(e);if(p.module_index>=input::count(sources)){return append(out,b"fairyc: internal compiler invariant failed\n");}let parsed=input::source(sources,p.module_index);let source=syntax::source_view(parsed);let package=package_path(check::compiler_workspace(e),input::origin(sources,p.module_index).owner);
    if(p.phase==5 && p.stage==6 && p.code==4505){
        if(check::report_count(e)!=1){return false;}let reports=check::signature_reports(e);if(signatures::count(reports)==0){return false;}var usize i=0;
        while(i<signatures::count(reports)){let d=signatures::at(reports,i);if(d.module_index>=input::count(sources) || d.start>d.end || d.end>syntax::source_view(input::source(sources,d.module_index)).len){return false;}
            if(!append(out,b"fairyc: semantic subset does not support type ") || !append(out,signatures::name(reports,i)) || !append(out,b" at ") || !append(out,input::file(sources,d.module_index)) || !range(out,d.start,d.end)){return false;}i+=1;
        }return true;
    }
    // Private subset reason, matching the reference without inventing an E-code.
    if(p.code==4506){return append(out,b"fairyc: semantic subset does not support match scrutinee outside the implemented Result, Option, and restricted enum subset at ") && append(out,input::file(sources,p.module_index)) && range(out,p.start,p.end);}
    if(p.phase==5 && p.stage==3 && p.code==4504){return append(out,b"fairyc: semantic subset does not support call target that is not a function at ") && append(out,input::file(sources,p.module_index)) && range(out,p.start,p.end);}
    if(p.phase==2 && p.code==5){return append(out,b"fairyc: semantic subset does not support type ") && append(out,source[p.start..p.end]) && append(out,b" at ") && append(out,input::file(sources,p.module_index)) && range(out,p.start,p.end);}
    if((p.code==2101 || p.code==2102 || p.code==2103 || p.code==2105 || p.code==3101) && origin_lines(e,out)){return true;}
    if(p.code==1012){return control_lines(parsed,package,input::file(sources,p.module_index),out);}
    if(!prefix(out,package,input::file(sources,p.module_index),source,p.start)){return false;}
    if(p.code==6){if(!append(out,b"E0103: item is not visible from this module")){return false;}}
    else if(p.code==2101){if(!append(out,b"E2101: Access conflicts with an active shared or mutable loan.")){return false;}}
    else if(p.code==2102){if(!append(out,b"E2102: Returned borrow originates from a local value.")){return false;}}
    else if(p.code==2103){if(!append(out,b"E2103: Returned borrow has multiple possible input origins.")){return false;}}
    else if(p.code==2105){if(!append(out,b"E2105: Borrow outlives or moves its owner.")){return false;}}
    else if(p.code==3101){if(!append(out,b"E3101: Region-derived value escapes its lexical region")){return false;}}
    else if(p.code==1012){if(!append(out,b"E1012: break and continue require an enclosing loop")){return false;}}
    else if(p.code==1101){if(!append(out,b"E1101: resource is used after ownership was moved")){return false;}}
    else if(p.code==1102){if(!append(out,b"E1102: Operation would create or execute a second cleanup obligation.")){return false;}}
    else if(p.code==1103){if(!append(out,b"E1103: moving a field out of a resource is not supported")){return false;}}
    else if(p.code==1104 || p.code==1105){if(!append(out,if(p.code==1104){b"E1104: branch join leaves resource ownership path-dependent"}else{b"E1105: loop body changes the resource state required by the next iteration"})){return false;}}
    else if(p.code==1006 || p.code==1009){var bool returned=p.code==1009;var usize at=1;while(at<=syntax::statement_count(parsed)){let s=syntax::statement_at(parsed,at);if(s.kind==3 && s.expression!=0){let value=syntax::expression_at(parsed,s.expression);returned=returned || value.start==p.start && value.end==p.end;}at+=1;}if(!append(out,if(returned){b"E1009: return value does not match the declared result type"}else{b"E1006: incompatible expected and actual types"})){return false;}}
    else{let code=diagnostics::code(p.phase,p.stage,p.code);if(code!=0){if(!code_text(out,code) || !append(out,b": ") || !append(out,diagnostics::summary(code))){return false;}}else if(!append(out,b"source is outside the supported compiler subset")){return false;}}
    if(!range(out,p.start,p.end)){return false;}let file=input::file(sources,p.module_index);
    if(p.code==3102 && p.field_end>p.field_start){if(p.field_module>=input::count(sources)){return false;}return related(out,b"type",package_path(check::compiler_workspace(e),input::origin(sources,p.field_module).owner),input::file(sources,p.field_module),syntax::source_view(input::source(sources,p.field_module)),p.field_start,p.field_end);}
    if(p.code==7102 && p.field_end>p.field_start){if(p.field_module>=input::count(sources)){return false;}return related(out,b"effect-declaration",package_path(check::compiler_workspace(e),input::origin(sources,p.field_module).owner),input::file(sources,p.field_module),syntax::source_view(input::source(sources,p.field_module)),p.field_start,p.field_end);}
    if(p.code==4202 || p.code==5101){return referenced_declaration(e,false,out);}
    if(p.code==4201 || p.code==5106 || p.code==7101){var usize i=1;while(i<syntax::declaration_count(parsed)){let d=syntax::declaration_at(parsed,i);if(d.start<=p.start && p.end<=d.end){if(p.code==4201){let t=syntax::type_at(parsed,d.result_type);return related(out,b"result-type",package,file,source,t.start,t.end);}return declaration_note(parsed,i,package,file,false,out);}i+=1;}}
    if(diagnostics::code(p.phase,p.stage,p.code)==102){var usize i=1;while(i<syntax::declaration_count(parsed)){let d=syntax::declaration_at(parsed,i);if(d.name_start<p.start && bytes::equal(source[d.name_start..d.name_end],source[p.start..p.end])){return related(out,b"previous-declaration",package,file,source,d.name_start,d.name_end);}i+=1;}}
    if(p.code==1006){var usize i=0;while(i<syntax::entry_count(parsed)){let entry=syntax::entry_at(parsed,i);if(entry.expression!=0 && entry.type_root!=0){let value=syntax::expression_at(parsed,entry.expression);if(value.start==p.start && value.end==p.end){let t=syntax::type_at(parsed,entry.type_root);return related(out,b"expected-type",package,file,source,t.start,t.end);}}i+=1;}}
    if(p.code==4102 || p.code==4103){return propagation_notes(parsed,p.code,p.start,p.end,package,file,out);}
    if(p.code==3103){var usize at=0;while(at<syntax::field_count(parsed)){let field=syntax::field_at(parsed,at);if(field.type_root!=0){let t=syntax::type_at(parsed,field.type_root);if(t.start==p.start && t.end==p.end){return related(out,b"capability",package,file,source,field.name_start,field.name_end);}}at+=1;}}
    if(p.code==6 || p.phase==3 && p.stage==4 && p.code==103){return referenced_declaration(e,false,out);}
    if(p.phase==3 && p.stage==3 && p.code==7102){return referenced_declaration(e,true,out);}
    if(p.phase==2 && p.code==5102){var usize at=1;while(at<syntax::declaration_count(parsed)){let d=syntax::declaration_at(parsed,at);if(d.kind==9 && d.start<=p.start && p.end<=d.end){return declaration_note(parsed,at,package,file,false,out);}at+=1;}}
    if(p.code==1006 || p.code==1009){var usize at=1;while(at<=syntax::statement_count(parsed)){let s=syntax::statement_at(parsed,at);if(s.expression!=0){let value=syntax::expression_at(parsed,s.expression);if(value.start==p.start && value.end==p.end){if(s.kind==3){var usize index=1;while(index<syntax::declaration_count(parsed)){let d=syntax::declaration_at(parsed,index);if(d.kind==3 && d.start<=p.start && p.end<=d.end){let t=syntax::type_at(parsed,d.result_type);return related(out,b"expected-type",package,file,source,t.start,t.end);}index+=1;}}else if(s.kind==4 && s.target!=0){let target=syntax::expression_at(parsed,s.target);return related(out,b"expected-type",package,file,source,target.start,target.end);}}}at+=1;}}
    if(p.code==1103 && p.field_end>p.field_start){if(p.field_module>=input::count(sources) || !related(out,b"field",package_path(check::compiler_workspace(e),input::origin(sources,p.field_module).owner),input::file(sources,p.field_module),syntax::source_view(input::source(sources,p.field_module)),p.field_start,p.field_end)){return false;}}
    if(p.declaration_end>p.declaration_start && !related(out,if(p.code==1103){b"owner"}else{b"declaration"},package,file,source,p.declaration_start,p.declaration_end)){return false;}
    if(p.header_end>p.header_start && !related(out,b"loop-header",package,file,source,p.header_start,p.header_end)){return false;}
    if(p.move_end>p.move_start && !related(out,b"move",package,file,source,p.move_start,p.move_end)){return false;}return true;
}
fn bool package_input(ref packages::Error e,ref u8[] package,ref mut bytes::Buffer out){if(status::package_input(e)==3){return source_diagnostics(e,package,out);}return append(out,b"fairyc: package workspace failure: ") && path(out,package,packages::error_path(e)) && append(out,b": invalid package input\n");}
fn bool loaded(ref loader::Error e,ref mut bytes::Buffer out){let load_phase=loader::phase(e);if(load_phase==2){let p=loader::policy_error(e);if(p.stage==4){return append(out,b"fairyc: package workspace failure: lockfile is stale for the current workspace\n");}if(p.stage==3){return append(out,b"fairyc: package workspace failure: locked workspace requires a valid fairy.lock: ") && append(out,if(p.read_stage==2){b"lockfile is not a valid lock document\n"}else{b"lockfile is not a bounded regular file\n"});}return append(out,b"fairyc: package workspace failure: lockfile could not be published\n");}if(load_phase==3){return append(out,b"fairyc: internal compiler processing failed\n");}
    let visible=loader::input_error(e);let visible_phase=visibility::load_phase(visible);if(visible_phase==2){let failure=visibility::visibility_error(visible);return append(out,b"fairyc: package workspace failure: ") && word(out,visibility::reason(visibility::error(failure).code)) && append(out,b"\n");}if(visible_phase==3){return append(out,b"fairyc: internal compiler processing failed\n");}if(visible_phase==4){return append(out,b"fairyc: package workspace failure: invalid bundled standard library\n");}
    let local=visibility::input_error(visible);let local_phase=instances::load_phase(local);if(local_phase==2){return append(out,b"fairyc: package workspace failure: ") && word(out,instances::reason(instances::error(instances::graph_error(local)).code)) && append(out,b"\n");}if(local_phase==3){return append(out,b"fairyc: internal compiler processing failed\n");}
    let w=instances::input_error(local);if(!workspace::has_catalog_error(w)){if(workspace::error(w).code==3){return append(out,b"fairyc: package workspace failure: workspace ") && append(out,workspace::error_package(w)) && append(out,b":") && append(out,workspace::error_context(w)) && append(out,b" invalid-standard-library: module namespace is reserved by the SDK\n");}return append(out,b"fairyc: package workspace failure: ") && word(out,workspace::reason(workspace::error(w).code)) && append(out,b"\n");}
    let c=workspace::nested_catalog_error(w);if(catalog::has_input_error(c)){return package_input(catalog::input_error(c),catalog::error_path(c),out);}return append(out,b"fairyc: package workspace failure: ") && word(out,catalog::reason(catalog::error(c).code)) && append(out,b"\n");
}
pub fn bool error(ref check::Error e,ref mut bytes::Buffer out){if(status::error(e)==4){return append(out,b"fairyc: internal compiler invariant failed\n");}let phase=check::phase(e);if(phase==1){return loaded(check::load_error(e),out);}if(phase==3){return compilation(e,out);}return append(out,b"fairyc: internal compiler processing failed\n");}
