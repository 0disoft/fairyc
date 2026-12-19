module sdk_scopes;
import sdk_authority as sdk;
import sdk_file_rules as files;
import candidate_limits as limits;
import syntax as syntax;
import pointer_types as pointers;
import type_state as scalar;
import std::bytes as bytes;
import std::vec as v;

// Exact source units, owned independently of Parsed. These records grant no
// authority until the consumer rehashes the retained bytes against bundled pins.
pub struct Scope {usize sdk_id;usize start;usize end;}
pub fn ref u8[] name(usize id){
    let ref u8[] pool=b"std::alloc\0std::bytes\0std::fs\0std::io\0std::num\0std::process\0std::text\0std::vec\0";
    if(id==0 || id>8){return pool[..0];}var usize start=0;var usize at=1;
    while(at<id){while(pool[start]!=0){start+=1;}start+=1;at+=1;}
    var usize end=start;while(pool[end]!=0){end+=1;}return pool[start..end];
}
pub fn bool authentic(ref u8[] source,Scope s){return s.sdk_id>=1 && s.sdk_id<=8 && s.start<=s.end && s.end<=source.len && s.end-s.start<=limits::source_bytes() && sdk::authentic(name(s.sdk_id),source[s.start..s.end]);}
fn Scope scope(ref syntax::Parsed p,syntax::Declaration d){let bool single=syntax::module_count(p)==1;return Scope{.sdk_id=sdk::module_id(syntax::source_view(p)[d.name_start..d.name_end]),.start=if(single){0}else{d.start},.end=if(single){syntax::source_view(p).len}else{d.end}};}
pub fn Result<v::Vec<Scope>,u32> collect(ref syntax::Parsed p){
    var v::Vec<Scope> result=v::empty<Scope>();var usize i=0;
    while(i<syntax::declaration_count(p)){let d=syntax::declaration_at(p,i);if(d.kind==1){let s=scope(p,d);
        if(s.sdk_id!=0){if(!authentic(syntax::source_view(p),s)){return .err(6801);}if(v::len<Scope>(ref result)>=8 || !v::push<Scope>(ref mut result,s).is_ok){return .err(2);}}
    }i+=1;}return .ok(result);
}
pub fn bool valid(ref u8[] source,ref v::Vec<Scope> scopes){
    if(v::len<Scope>(scopes)>8){return false;}var usize i=0;
    while(i<v::len<Scope>(scopes)){let s=*v::at<Scope>(scopes,i);if(!authentic(source,s)){return false;}
        var usize j=0;while(j<i){let old=*v::at<Scope>(scopes,j);if(old.sdk_id==s.sdk_id || !(old.end<=s.start || s.end<=old.start)){return false;}j+=1;}i+=1;
    }return true;
}
fn usize first(ref u8[] source,ref u8[] needle){var usize i=0;while(i<=source.len && needle.len<=source.len-i){if(bytes::equal(source[i..i+needle.len],needle)){return i+1;}i+=1;}return 0;}
pub fn usize foreign_rule(ref u8[] source,Scope s,usize start,usize end,usize link_start,usize link_end){
    if((s.sdk_id!=1 && s.sdk_id!=2 && s.sdk_id!=3 && s.sdk_id!=4 && s.sdk_id!=6 && s.sdk_id!=7 && s.sdk_id!=8) || !authentic(source,s) || start<s.start || end> s.end || start>=end || link_start<s.start || link_end>s.end || link_start>=link_end){return 0;}
    let code=files::rule(source[link_start..link_end]);
    if(code==0 || files::module_id(code)!=s.sdk_id){return 0;}
    let raw=source[s.start..s.end];
    let declaration=files::declaration(raw,code);
    let name=files::function_name(code);
    let link=first(raw,source[link_start..link_end]);
    return if(declaration!=0 && link!=0 && start==s.start+declaration-1 && end-start==name.len && link_start==s.start+link-1){code}else{0};
}
pub fn usize foreign_owned(ref u8[] source,ref v::Vec<Scope> scopes,usize start,usize end,usize link_start,usize link_end){
    var usize i=0;while(i<v::len<Scope>(scopes)){let usize code=foreign_rule(source,*v::at<Scope>(scopes,i),start,end,link_start,link_end);if(code!=0){return code;}i+=1;}return 0;
}
pub fn bool record_owned(ref u8[] source,ref v::Vec<Scope> scopes,usize start,usize end,usize record){
    if(record>=6 && record<=14){let spelling=files::record_name(record);var usize i=0;while(i<v::len<Scope>(scopes)){let s=*v::at<Scope>(scopes,i);if(s.sdk_id==3 && authentic(source,s)){let usize at=first(source[s.start..s.end],spelling);if(at!=0 && start==s.start+at-1 && end-start==spelling.len){return true;}}i+=1;}return false;}
    let ref u8[] spelling=if(record==1){b"raw_process_args_result"}else if(record==2){b"raw_text_result"}else if(record==3){b"raw_text_view"}else if(record==4){b"raw_console_write_result"}else if(record==5){b"raw_console_read_result"}else{b""};if(spelling.len==0){return false;}
    var usize i=0;while(i<v::len<Scope>(scopes)){let s=*v::at<Scope>(scopes,i);if(s.sdk_id==if(record==1){6}else if(record<=3){7}else{4} && authentic(source,s)){let usize at=first(source[s.start..s.end],spelling);if(at!=0 && start==s.start+at-1 && end-start==spelling.len){return true;}}i+=1;}return false;
}
pub fn bool result_owned(ref u8[] source,ref v::Vec<Scope> scopes,usize start,usize end){return record_owned(source,scopes,start,end,1);}
pub fn usize parameter_count(usize code){return files::parameter_count(code);}
pub fn u32 parameter(usize code,usize index){return files::parameter(code,index);}
pub fn bool view_parameter(usize code,usize index){return files::view_parameter(code,index);}
pub fn u32 effects(usize code){return files::effects(code);}
pub fn u32 scalar_result(usize code){return files::scalar_result(code);}
pub fn bool parsed_foreign(ref syntax::Parsed p,usize index,usize link_start,usize link_end){
    let d=syntax::declaration_at(p,index);var Scope owner=Scope{.sdk_id=0,.start=0,.end=0};var usize i=0;
    while(i<syntax::declaration_count(p)){let unit=syntax::declaration_at(p,i);if(unit.kind==1 && unit.start<=d.start){owner=scope(p,unit);}i+=1;}
    let usize code=foreign_rule(syntax::source_view(p),owner,d.name_start,d.name_end,link_start,link_end);
    if(code==0){return false;}
    if(files::valid(code)){
        if(!bytes::equal(syntax::type_text(p,d.result_type),files::result_name(code))){return false;}
        var usize count=0;var usize e=d.entry_start;while(e<d.entry_start+d.entry_count){let entry=syntax::entry_at(p,e);if(entry.kind==1){let usize record=files::parameter_record(code,count);let n=syntax::type_at(p,entry.type_root);if(record!=0){if(n.kind!=if(files::parameter_mutable(code,count)){12}else{11} || syntax::type_at(p,n.left).kind!=1 || !bytes::equal(syntax::type_text(p,n.left),files::record_name(record))){return false;}}else{let u32 type=if(n.kind==1){scalar::primitive(p,entry.type_root)}else{pointers::resolve(p,entry.type_root)};if(type!=files::parameter(code,count)){return false;}}count+=1;}e+=1;}return count==files::parameter_count(code);
    }
    let n=syntax::type_at(p,d.result_type);
    if(code==2 || code>=16 && code<=32 && code!=17){if(n.kind!=1 || !bytes::equal(syntax::type_text(p,d.result_type),if(code==2){b"raw_process_args_result"}else if(code<=23){b"raw_text_result"}else if(code<=31){b"raw_console_write_result"}else{b"raw_console_read_result"})){return false;}}
    else{let u32 type=if(n.kind==1){scalar::primitive(p,d.result_type)}else{pointers::resolve(p,d.result_type)};if(type!=scalar_result(code)){return false;}}
    var usize count=0;i=d.entry_start;while(i<d.entry_start+d.entry_count){let e=syntax::entry_at(p,i);if(e.kind==1){let u32 type=if(syntax::type_at(p,e.type_root).kind==1){scalar::primitive(p,e.type_root)}else{pointers::resolve(p,e.type_root)};if(view_parameter(code,count)){let t=syntax::type_at(p,e.type_root);if(t.kind!=11 || syntax::type_at(p,t.left).kind!=1 || !bytes::equal(syntax::type_text(p,t.left),b"raw_text_view")){return false;}}else if(type!=parameter(code,count)){return false;}count+=1;}i+=1;}
    return count==parameter_count(code);
}
fn ref u8[] storage_name(u32 code){let ref u8[] pool=b"storage_size\0storage_alignment\0storage_take\0storage_put\0storage_element_address\0storage_borrow\0storage_borrow_mut\0";let u32 name_code=if(code==8 || code==9){code-2}else{code};if(name_code==0 || name_code>7){return pool[..0];}var usize start=0;var u32 i=1;while(i<name_code){while(pool[start]!=0){start+=1;}start+=1;i+=1;}var usize end=start;while(pool[end]!=0){end+=1;}return pool[start..end];}
fn bool storage_span(ref u8[] source,Scope s,usize start,usize end,u32 code){
    let name=storage_name(code);return name.len!=0 && s.sdk_id==8 && authentic(source,s) && start>=s.start && start<end && end<=s.end && name.len<end-start && bytes::equal(source[start..start+name.len],name) && source[start+name.len]==60;
}
pub fn bool storage_owned(ref u8[] source,ref v::Vec<Scope> scopes,usize start,usize end,u32 code){var usize i=0;while(i<v::len<Scope>(scopes)){if(storage_span(source,*v::at<Scope>(scopes,i),start,end,code)){return true;}i+=1;}return false;}
pub fn bool parsed_storage(ref syntax::Parsed p,usize start,usize end,u32 code){var usize i=0;while(i<syntax::declaration_count(p)){let d=syntax::declaration_at(p,i);if(d.kind==1 && storage_span(syntax::source_view(p),scope(p,d),start,end,code)){return true;}i+=1;}return false;}
