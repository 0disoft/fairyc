module tests::sdk_generated_rules;
import sdk_file_rules as rules;
import sdk_scopes as sdk;
import pointer_types as pointers;
import std::bytes as bytes;

@test fn void generated_foreign_contracts_preserve_ids_and_types(){
    assert(rules::rule(b"fy_std_text_scan_utf8_v0")==75);
    assert(rules::rule(b"fy_std_text_scan_utf8_v0_extra")==0);
    assert(rules::module_id(75)==7 && rules::module_id(76)==0 && rules::module_id(0)==0);
    assert(rules::parameter_count(75)==3 && sdk::scalar_result(75)==4);
    assert(sdk::parameter(75,0)==pointers::make(3,false));
    assert(sdk::parameter(75,1)==5 && sdk::parameter(75,2)==pointers::make(5,true));
    assert(sdk::parameter(75,3)==0 && sdk::parameter_count(1)==0);
    assert(rules::valid(74) && !rules::valid(75));
    assert(sdk::effects(24)==1 && sdk::effects(73)==2 && sdk::effects(74)==0);
    assert(rules::parameter_record(56,1)==12 && rules::parameter_mutable(56,1));
    assert(rules::parameter_record(33,1)==13 && !rules::parameter_mutable(33,1));
    assert(sdk::view_parameter(16,0) && sdk::scalar_result(8)==pointers::make(7,true));
    assert(bytes::equal(rules::function_name(71),b"arena_drop_raw"));
    assert(bytes::equal(rules::result_name(2),b"raw_process_args_result"));
    assert(rules::declaration(b"arena_drop_raw(x); unsafe extern C fn u32 arena_drop_raw(ptr mut void x);",71)==43);
}
