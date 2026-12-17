module module_public_interface_extract;
import module_public_interface_model as model;
import module_public_interface_write as write;
import module_public_type_text as type_text;
import module_public_type_ids as ids;
import module_unit_interfaces as typed;
import module_types as types;
import module_signatures as signatures;
import module_registry as registry;
import module_state_layout as budget;
import syntax as syntax;
import sdk_authority as sdk;
import std::bytes as bytes;
import std::vec as v;
import module_state_graph_source as authored;

// Ordinary declarations only; templates require a separate identity before cache reuse.
pub resource Projection{model::Descriptor descriptor;bool templates;cleanup{}}
pub fn ref model::Descriptor descriptor(ref Projection p){return ref p.descriptor;}
pub fn bool has_templates(ref Projection p){return p.templates;}
// The sealed graph producer checks every declaration and admits private,
// nongeneric void functions only. Its original module has no public items.
pub fn Result<Projection,u32> extract_state_graph(ref authored::Produced current,ref mut usize work){
    if(!budget::charge(work,1)){return .err(10);}let p=authored::parsed(current);let d=syntax::declaration_at(p,0);
    if(!budget::charge(work,d.name_end-d.name_start+1)){return .err(10);}var path=bytes::empty();let code=registry::normalize(syntax::source_view(p)[d.name_start..d.name_end],ref mut path);if(code!=0){return .err(code);}
    var modules=v::empty<model::Module>();if(!v::push<model::Module>(ref mut modules,model::Module{.path=model::Text{.start=0,.end=bytes::len(ref path)},.items=model::Range{.first=0,.count=0}}).is_ok){return .err(11);}
    return .ok(Projection{.descriptor=model::assemble(path,v::empty<model::Text>(),v::empty<model::Field>(),v::empty<model::Variant>(),v::empty<model::Item>(),modules),.templates=false});
}
fn model::Text blank(){return model::Text{.start=0,.end=0};}
fn model::Range none(){return model::Range{.first=0,.count=0};}
fn Result<model::Text,u32> text(ref mut bytes::Buffer names,ref u8[] value,ref mut usize work){let start=bytes::len(names);let code=write::raw(names,value,work);return if(code!=0){.err(code)}else{.ok(model::Text{.start,.end=bytes::len(names)})};}
fn Result<model::Text,u32> type(ref mut bytes::Buffer names,ref v::Vec<syntax::Parsed> sources,ref signatures::Program metadata,ref v::Vec<types::Type> graph,bool source_current,ref type_text::Coordinates coordinates,ref ids::Table named,usize owner,usize id,ref mut usize work){let value=switch(type_text::render_records_prepared(named,sources,metadata,graph,coordinates,owner,id,source_current,work)){case .ok(b):{b}case .err(code):{return .err(code);}};return text(names,bytes::view(ref value),work);}
fn Result<model::Range,u32> effects(ref mut bytes::Buffer names,ref mut v::Vec<model::Text> lists,u32 bits,bool abilities,ref mut usize work){let first=v::len<model::Text>(lists);let ref u8[] labels=if(abilities){b"drop|store|key|"}else{b"block_context|clock|console|emit|environment|external_call|filesystem|network|process|random|storage_read|storage_write|"};var usize start=0;var usize end=0;var usize i=0;let u32[3] ability_flags=[1,2,4];let u32[12] flags=[128,32,1,256,4,512,2,16,8,64,1024,2048];if(abilities && (bits==0 || bits>7 || (bits&4)!=0 && (bits&2)==0) || !abilities && bits>4095){return .err(9);}while(end<labels.len){if(!budget::charge(work,1)){return .err(10);}if(labels[end]==124){let u32 bit=if(abilities){ability_flags[i]}else{flags[i]};if((bits&bit)!=0){let name=switch(text(names,labels[start..end],work)){case .ok(t):{t}case .err(code):{return .err(code);}};if(v::len<model::Text>(lists)>=32768){return .err(10);}if(!v::push<model::Text>(lists,name).is_ok){return .err(11);}}i+=1;start=end+1;}end+=1;}return .ok(model::Range{.first,.count=v::len<model::Text>(lists)-first});}
fn Result<usize,u32> shape(ref v::Vec<typed::Shape> graph_shapes,usize source,usize declaration,ref mut usize work){var usize i=0;while(i<v::len<typed::Shape>(graph_shapes)){if(!budget::charge(work,1)){return .err(10);}let s=*v::at<typed::Shape>(graph_shapes,i);if(s.module_index==source && s.declaration==declaration){return .ok(i);}i+=1;}return .err(9);}
fn Result<model::Field,u32> field(ref mut bytes::Buffer names,ref v::Vec<syntax::Parsed> sources,ref signatures::Program metadata,ref v::Vec<types::Type> graph,ref v::Vec<typed::Shape> graph_shapes,ref v::Vec<typed::Field> graph_fields,ref bytes::Buffer graph_names,bool source_current,ref type_text::Coordinates coordinates,ref ids::Table named,usize owner,usize id,ref mut usize work){if(!budget::charge(work,1)){return .err(10);}let f=*v::at<typed::Field>(graph_fields,id);let name=switch(text(names,bytes::view(graph_names)[f.name_start..f.name_end],work)){case .ok(t):{t}case .err(code):{return .err(code);}};let value=switch(type(names,sources,metadata,graph,source_current,coordinates,named,owner,f.type,work)){case .ok(t):{t}case .err(code):{return .err(code);}};return .ok(model::Field{.name,.type=value});}
// Only a direct return of the first argument or an authenticated SDK
// projection establishes this origin. A result type alone is insufficient.
fn u32 borrow_origin(ref syntax::Parsed p,syntax::Declaration d,ref u8[] result){
    var usize at=0;
    while(at+7<=result.len && (bytes::equal(result[at..at+7],b"Result<") || bytes::equal(result[at..at+7],b"Option<"))){at+=7;}
    if(at+4>result.len || !bytes::equal(result[at..at+4],b"ref ") || d.body==0 || d.entry_count==0){return 0;}
    let mutable=at+8<=result.len && bytes::equal(result[at..at+8],b"ref mut ");
    let arg=syntax::entry_at(p,d.entry_start);
    if(arg.kind!=1){return 0;}
    let raw=syntax::source_view(p);
    let name=raw[arg.name_start..arg.name_end];
    let body=syntax::statement_at(p,d.body);
    if(body.first!=0 && body.expression==0){
        let link=syntax::statement_at(p,body.first);
        if(link.kind==7 && link.second==0 && link.first!=0){
            let ret=syntax::statement_at(p,link.first);
            if(ret.kind==3 && ret.expression!=0 && bytes::equal(syntax::expression_text(p,ret.expression),name)){
                return if(mutable){2}else{1};
            }
        }
    }
    var usize i=0;
    while(i<d.attribute_count){
        let attr=syntax::attribute_at(p,d.attribute_start+i);
        if(attr.argument_count==1 && bytes::equal(raw[attr.name_start..attr.name_end],b"returns_borrow") && bytes::equal(syntax::attribute_argument_text(p,attr.argument_start),name)){
            let first=syntax::declaration_at(p,0);
            let path=raw[first.name_start..first.name_end];
            if(first.kind==1 && sdk::authentic(path,raw)){
                if(!mutable){return 1;}
                return if(bytes::equal(path,b"std::vec")){3}else{2};
            }
        }
        i+=1;
    }
    return 0;
}
fn Result<model::Item,u32> item(ref mut bytes::Buffer names,ref mut v::Vec<model::Text> lists,ref mut v::Vec<model::Field> fields,ref mut v::Vec<model::Variant> variants,ref v::Vec<syntax::Parsed> sources,ref signatures::Program metadata,ref v::Vec<types::Type> graph,ref v::Vec<typed::Shape> graph_shapes,ref v::Vec<typed::Field> graph_fields,ref bytes::Buffer graph_names,bool source_current,ref type_text::Coordinates coordinates,ref ids::Table named,usize owner,usize source,usize declaration,ref mut usize work){
    let p=v::at<syntax::Parsed>(sources,source);let d=syntax::declaration_at(p,declaration-1);let kind=if(d.kind==4){b"struct"}else if(d.kind==6){b"resource"}else if(d.kind==11){b"enum"}else if(d.kind==9){b"foreign-function"}else{b"function"};
    let kind_name=switch(text(names,kind,work)){case .ok(t):{t}case .err(code):{return .err(code);}};let name=switch(text(names,syntax::source_view(p)[d.name_start..d.name_end],work)){case .ok(t):{t}case .err(code):{return .err(code);}};
    var model::Item result=model::Item{.origin=0,.kind=kind_name,.name,.repr_c=false,.unsafe_call=false,.must_use=false,.abi=blank(),.link=blank(),.owner=blank(),.effects=none(),.abilities=none(),.parameters=none(),.result=blank(),.fields=none(),.variants=none()};
    if(d.kind==3 || d.kind==9){let id=signatures::identity(metadata,source,declaration);if(id==0){return .err(4501);}let s=signatures::at(metadata,id);result.unsafe_call=s.unsafe_call;result.must_use=s.must_use;result.effects=switch(effects(names,lists,s.effects,false,work)){case .ok(r):{r}case .err(code):{return .err(code);}};
        if(d.owner_end!=0){
            if(!budget::charge(work,signatures::type_count(metadata)+1)){return .err(10);}
            let id=signatures::owner_type(metadata,p,source,declaration);if(id==0){return .err(4501);}
            result.owner=switch(type(names,sources,metadata,graph,source_current,coordinates,named,owner,id,work)){case .ok(t):{t}case .err(code):{return .err(code);}};
            var qualified=bytes::empty();var u32 code=write::raw(ref mut qualified,syntax::source_view(p)[d.owner_start..d.owner_end],work);if(code!=0){return .err(code);}
            code=write::raw(ref mut qualified,b"::",work);if(code!=0){return .err(code);}code=write::raw(ref mut qualified,syntax::declaration_name(p,declaration),work);if(code!=0){return .err(code);}
            result.name=switch(text(names,bytes::view(ref qualified),work)){case .ok(t):{t}case .err(code):{return .err(code);}};
        }
        if(d.kind==9){result.abi=switch(text(names,b"C",work)){case .ok(t):{t}case .err(code):{return .err(code);}};result.link=switch(text(names,signatures::linker_name(metadata,id),work)){case .ok(t):{t}case .err(code):{return .err(code);}};}
        let first=v::len<model::Text>(lists);var usize i=0;while(i<s.parameter_count){if(!budget::charge(work,1)){return .err(10);}let value=switch(type(names,sources,metadata,graph,source_current,coordinates,named,owner,signatures::parameter_at(metadata,s.parameter_start+i),work)){case .ok(t):{t}case .err(code):{return .err(code);}};if(v::len<model::Text>(lists)>=32768){return .err(10);}if(!v::push<model::Text>(lists,value).is_ok){return .err(11);}i+=1;}result.parameters=model::Range{.first,.count=v::len<model::Text>(lists)-first};result.result=switch(type(names,sources,metadata,graph,source_current,coordinates,named,owner,s.result,work)){case .ok(t):{t}case .err(code):{return .err(code);}};
        if(d.kind==3){result.origin=borrow_origin(p,d,bytes::view(names)[result.result.start..result.result.end]);}
        return .ok(result);
    }
    let selected=switch(shape(graph_shapes,source,declaration,work)){case .ok(id):{id}case .err(code):{return .err(code);}};let s=*v::at<typed::Shape>(graph_shapes,selected);
    if(d.kind==6){result.effects=switch(effects(names,lists,s.cleanup_effects,false,work)){case .ok(r):{r}case .err(code):{return .err(code);}};result.abilities=switch(effects(names,lists,s.abilities,true,work)){case .ok(r):{r}case .err(code):{return .err(code);}};return .ok(result);}
    if(d.kind==4){result.repr_c=s.repr_c;let first=v::len<model::Field>(fields);var usize i=0;while(i<s.field_count){let f=switch(field(names,sources,metadata,graph,graph_shapes,graph_fields,graph_names,source_current,coordinates,named,owner,s.field_start+i,work)){case .ok(f):{f}case .err(code):{return .err(code);}};if(v::len<model::Field>(fields)>=16384){return .err(10);}if(!v::push<model::Field>(fields,f).is_ok){return .err(11);}i+=1;}result.fields=model::Range{.first,.count=v::len<model::Field>(fields)-first};return .ok(result);}
    let first=v::len<model::Variant>(variants);var usize i=0;while(i<s.field_count){if(!budget::charge(work,1)){return .err(10);}let variant=*v::at<typed::Field>(graph_fields,s.field_start+i);if(variant.kind==2 || variant.kind==3){let name=switch(text(names,bytes::view(graph_names)[variant.name_start..variant.name_end],work)){case .ok(t):{t}case .err(code):{return .err(code);}};let payload=v::len<model::Field>(fields);var usize j=0;while(j<variant.payload_count){let f=switch(field(names,sources,metadata,graph,graph_shapes,graph_fields,graph_names,source_current,coordinates,named,owner,variant.payload_start+j,work)){case .ok(f):{f}case .err(code):{return .err(code);}};if(v::len<model::Field>(fields)>=16384){return .err(10);}if(!v::push<model::Field>(fields,f).is_ok){return .err(11);}j+=1;}if(v::len<model::Variant>(variants)>=16384){return .err(10);}if(!v::push<model::Variant>(variants,model::Variant{.name,.fields=model::Range{.first=payload,.count=variant.payload_count}}).is_ok){return .err(11);}}i+=1;}result.variants=model::Range{.first,.count=v::len<model::Variant>(variants)-first};return .ok(result);
}
fn Result<i32,u32> order(ref bytes::Buffer names,model::Text a,model::Text c,ref mut usize work){let storage=bytes::view(names);if(a.start>a.end || a.end>storage.len || c.start>c.end || c.end>storage.len){return .err(9);}let left=storage[a.start..a.end];let right=storage[c.start..c.end];var usize i=0;while(i<left.len && i<right.len){if(!budget::charge(work,1)){return .err(10);}if(left[i]!=right[i]){return .ok(if(left[i]<right[i]){-1}else{1});}i+=1;}return .ok(if(left.len<right.len){-1}else if(left.len>right.len){1}else{0});}
fn Result<i32,u32> compare(ref bytes::Buffer names,ref v::Vec<model::Item> items,ref v::Vec<model::Module> modules,usize a,usize c,bool module_order,ref mut usize work){if(!budget::charge(work,1)){return .err(10);}if(module_order){return order(names,v::at<model::Module>(modules,a).path,v::at<model::Module>(modules,c).path,work);}let left=*v::at<model::Item>(items,a);let right=*v::at<model::Item>(items,c);let kind=switch(order(names,left.kind,right.kind,work)){case .ok(n):{n}case .err(code):{return .err(code);}};return if(kind!=0){.ok(kind)}else{order(names,left.name,right.name,work)};}
fn void swap(ref mut v::Vec<model::Item> items,ref mut v::Vec<model::Module> modules,usize a,usize c,bool module_order){if(module_order){let left=*v::at<model::Module>(modules,a);let right=*v::at<model::Module>(modules,c);{let slot=v::at_mut<model::Module>(modules,a);*slot=right;}{let slot=v::at_mut<model::Module>(modules,c);*slot=left;}}else{let left=*v::at<model::Item>(items,a);let right=*v::at<model::Item>(items,c);{let slot=v::at_mut<model::Item>(items,a);*slot=right;}{let slot=v::at_mut<model::Item>(items,c);*slot=left;}}}
fn u32 sift(ref mut bytes::Buffer names,ref mut v::Vec<model::Item> items,ref mut v::Vec<model::Module> modules,usize first,usize root,usize count,bool module_order,ref mut usize work){var usize at=root;while(at<count/2){var usize child=at*2+1;if(child+1<count){let next=switch(compare(names,items,modules,first+child,first+child+1,module_order,work)){case .ok(n):{n}case .err(code):{return code;}};if(next<0){child+=1;}}let parent=switch(compare(names,items,modules,first+at,first+child,module_order,work)){case .ok(n):{n}case .err(code):{return code;}};if(parent>=0){return 0;}swap(items,modules,first+at,first+child,module_order);at=child;}return 0;}
fn u32 sort(ref mut bytes::Buffer names,ref mut v::Vec<model::Item> items,ref mut v::Vec<model::Module> modules,usize first,usize count,bool module_order,ref mut usize work){var usize root=count/2;while(root>0){root-=1;let code=sift(names,items,modules,first,root,count,module_order,work);if(code!=0){return code;}}var usize end=count;while(end>1){end-=1;swap(items,modules,first,first+end,module_order);let code=sift(names,items,modules,first,0,end,module_order,work);if(code!=0){return code;}}var usize i=1;while(i<count){let compared=switch(compare(names,items,modules,first+i-1,first+i,module_order,work)){case .ok(n):{n}case .err(code):{return code;}};if(compared>=0){return 9;}i+=1;}return 0;}
fn Result<Projection,u32> extract_scoped(ref v::Vec<syntax::Parsed> sources,ref signatures::Program metadata,ref v::Vec<types::Type> graph,ref v::Vec<typed::Shape> graph_shapes,ref v::Vec<typed::Field> graph_fields,ref bytes::Buffer graph_names,bool source_current,ref type_text::Coordinates coordinates,ref ids::Table named,usize owner,ref mut usize work){
    if(owner>=512 || v::len<syntax::Parsed>(sources)!=signatures::module_count(metadata)){return .err(9);}let coordinate_code=type_text::validate_owner(coordinates,owner,work);if(coordinate_code!=0){return .err(coordinate_code);}var bytes::Buffer names=bytes::empty();var v::Vec<model::Text> lists=v::empty<model::Text>();var v::Vec<model::Field> fields=v::empty<model::Field>();var v::Vec<model::Variant> variants=v::empty<model::Variant>();var v::Vec<model::Item> items=v::empty<model::Item>();var v::Vec<model::Module> modules=v::empty<model::Module>();var bool templates=false;var usize source=0;
    while(source<v::len<syntax::Parsed>(sources)){if(!budget::charge(work,1)){return .err(10);}if(signatures::module_owner(metadata,source)!=owner){source+=1;continue;}let p=v::at<syntax::Parsed>(sources,source);if(!source_current){if(!budget::charge(work,syntax::source_view(p).len+1)){return .err(10);}if(!signatures::source_matches(metadata,source,p)){return .err(12);}}let header=syntax::declaration_at(p,0);if(header.kind!=1){return .err(9);}var bytes::Buffer path=bytes::empty();let code=registry::normalize(syntax::source_view(p)[header.name_start..header.name_end],ref mut path);if(code!=0){return .err(code);}let name=switch(text(ref mut names,bytes::view(ref path),work)){case .ok(t):{t}case .err(code):{return .err(code);}};let first=v::len<model::Item>(ref items);var usize declaration=1;
        while(declaration<syntax::declaration_count(p)){if(!budget::charge(work,1)){return .err(10);}let d=syntax::declaration_at(p,declaration);if(d.public){if(d.generic_parameters!=0){templates=true;}else if(d.kind==3 || d.kind==4 || d.kind==6 || d.kind==9 || d.kind==11){let value=switch(item(ref mut names,ref mut lists,ref mut fields,ref mut variants,sources,metadata,graph,graph_shapes,graph_fields,graph_names,source_current,coordinates,named,owner,source,declaration+1,work)){case .ok(i):{i}case .err(code):{return .err(code);}};if(v::len<model::Item>(ref items)>=16384){return .err(10);}if(!v::push<model::Item>(ref mut items,value).is_ok){return .err(11);}}else{return .err(9);}}declaration+=1;}
        let count=v::len<model::Item>(ref items)-first;let sorted=sort(ref mut names,ref mut items,ref mut modules,first,count,false,work);if(sorted!=0){return .err(sorted);}if(v::len<model::Module>(ref modules)>=512){return .err(10);}if(!v::push<model::Module>(ref mut modules,model::Module{.path=name,.items=model::Range{.first,.count}}).is_ok){return .err(11);}source+=1;
    }if(v::len<model::Module>(ref modules)==0){return .err(9);}let module_count=v::len<model::Module>(ref modules);let sorted=sort(ref mut names,ref mut items,ref mut modules,0,module_count,true,work);if(sorted!=0){return .err(sorted);}return .ok(Projection{.descriptor=model::assemble(names,lists,fields,variants,items,modules),.templates});
}

pub fn Result<Projection,u32> extract(ref v::Vec<syntax::Parsed> sources,ref signatures::Program metadata,ref typed::Interfaces graph,ref type_text::Coordinates coordinates,usize owner,ref mut usize work){let named=ids::empty();return extract_scoped(sources,metadata,typed::type_records(graph),typed::shape_records(graph),typed::field_records(graph),typed::name_records(graph),false,coordinates,ref named,owner,work);}
pub fn Result<Projection,u32> extract_identified(ref ids::Table named,ref v::Vec<syntax::Parsed> sources,ref signatures::Program metadata,ref typed::Interfaces graph,ref type_text::Coordinates coordinates,usize owner,ref mut usize work){let checked=ids::current(named,sources,metadata,graph,work);if(checked!=0){return .err(checked);}return extract_scoped(sources,metadata,typed::type_records(graph),typed::shape_records(graph),typed::field_records(graph),typed::name_records(graph),false,coordinates,named,owner,work);}
// Prepared compiler-private consumers must authenticate source and declaration
// records before selecting source_current. This returns descriptor facts only.
pub fn Result<Projection,u32> extract_records_prepared(ref v::Vec<syntax::Parsed> sources,ref signatures::Program metadata,ref v::Vec<types::Type> graph,ref v::Vec<typed::Shape> shapes,ref v::Vec<typed::Field> fields,ref bytes::Buffer names,ref type_text::Coordinates coordinates,ref ids::Table named,usize owner,bool source_current,ref mut usize work){return extract_scoped(sources,metadata,graph,shapes,fields,names,source_current,coordinates,named,owner,work);}
