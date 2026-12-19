module sdk_file_rules;
import std::bytes as bytes;
import pointer_types as pointers;

// Closed transport of the source-authenticated bundled file SDK. These facts
// never grant authority to an unverified source or a caller-supplied type ID.
fn ref u8[] item(ref u8[] pool,usize index){
    var usize start=0;var usize i=0;
    while(i<index){while(start<pool.len && pool[start]!=0){start+=1;}if(start==pool.len){return pool[..0];}start+=1;i+=1;}
    var usize end=start;while(end<pool.len && pool[end]!=0){end+=1;}return pool[start..end];
}
// BEGIN generated SDK contracts
// Regenerate with fairyc-candidate-sdk-embed --write. Rule IDs start at one.
pub fn usize rule(ref u8[] symbol){
    if(bytes::equal(symbol,b"fy_std_process_arg_count_v0")){return 1;}
    if(bytes::equal(symbol,b"fy_std_process_arg_v0")){return 2;}
    if(bytes::equal(symbol,b"fy_private_vector_initialize_v0")){return 3;}
    if(bytes::equal(symbol,b"fy_private_vector_release_empty_v0")){return 4;}
    if(bytes::equal(symbol,b"fy_private_vector_reserve_v0")){return 5;}
    if(bytes::equal(symbol,b"fy_private_vector_prepare_push_v0")){return 6;}
    if(bytes::equal(symbol,b"fy_private_vector_commit_push_v0")){return 7;}
    if(bytes::equal(symbol,b"fy_private_vector_pop_slot_v0")){return 8;}
    if(bytes::equal(symbol,b"fy_std_buffer_initialize_v0")){return 9;}
    if(bytes::equal(symbol,b"fy_std_buffer_reserve_v0")){return 10;}
    if(bytes::equal(symbol,b"fy_std_buffer_append_v0")){return 11;}
    if(bytes::equal(symbol,b"fy_std_buffer_resize_zeroed_v0")){return 12;}
    if(bytes::equal(symbol,b"fy_std_buffer_truncate_v0")){return 13;}
    if(bytes::equal(symbol,b"fy_std_buffer_clear_v0")){return 14;}
    if(bytes::equal(symbol,b"fy_std_buffer_drop_v0")){return 15;}
    if(bytes::equal(symbol,b"fy_std_string_copy_storage_v0")){return 16;}
    if(bytes::equal(symbol,b"fy_std_text_utf8_valid_v0")){return 17;}
    if(bytes::equal(symbol,b"fy_std_string_append_storage_v0")){return 18;}
    if(bytes::equal(symbol,b"fy_std_string_drop_storage_v0")){return 19;}
    if(bytes::equal(symbol,b"fy_std_string_from_buffer_storage_v0")){return 20;}
    if(bytes::equal(symbol,b"fy_std_string_into_buffer_storage_v0")){return 21;}
    if(bytes::equal(symbol,b"fy_std_cstring_from_text_storage_v0")){return 22;}
    if(bytes::equal(symbol,b"fy_std_cstring_drop_storage_v0")){return 23;}
    if(bytes::equal(symbol,b"fy_std_stdout_write_all_v0")){return 24;}
    if(bytes::equal(symbol,b"fy_std_stdout_write_i32_v0")){return 25;}
    if(bytes::equal(symbol,b"fy_std_stdout_write_u32_v0")){return 26;}
    if(bytes::equal(symbol,b"fy_std_stdout_write_usize_v0")){return 27;}
    if(bytes::equal(symbol,b"fy_std_stderr_write_all_v0")){return 28;}
    if(bytes::equal(symbol,b"fy_std_stderr_write_i32_v0")){return 29;}
    if(bytes::equal(symbol,b"fy_std_stderr_write_u32_v0")){return 30;}
    if(bytes::equal(symbol,b"fy_std_stderr_write_usize_v0")){return 31;}
    if(bytes::equal(symbol,b"fy_std_stdin_read_v0")){return 32;}
    if(bytes::equal(symbol,b"fy_std_file_open_v0")){return 33;}
    if(bytes::equal(symbol,b"fy_std_file_open_utf8_v0")){return 34;}
    if(bytes::equal(symbol,b"fy_std_file_remove_v0")){return 35;}
    if(bytes::equal(symbol,b"fy_std_windows_directory_create_v0")){return 36;}
    if(bytes::equal(symbol,b"fy_std_windows_directory_ensure_v0")){return 37;}
    if(bytes::equal(symbol,b"fy_std_windows_directory_remove_v0")){return 38;}
    if(bytes::equal(symbol,b"fy_std_windows_dir_remove_all_v0")){return 39;}
    if(bytes::equal(symbol,b"fy_std_windows_directory_rename_v0")){return 40;}
    if(bytes::equal(symbol,b"fy_std_windows_file_rename_v0")){return 41;}
    if(bytes::equal(symbol,b"fy_std_file_replace_v0")){return 42;}
    if(bytes::equal(symbol,b"fy_std_windows_file_hard_link_v0")){return 43;}
    if(bytes::equal(symbol,b"fy_std_windows_file_copy_bytes_v0")){return 44;}
    if(bytes::equal(symbol,b"fy_std_file_read_v0")){return 45;}
    if(bytes::equal(symbol,b"fy_std_file_read_exact_v0")){return 46;}
    if(bytes::equal(symbol,b"fy_std_file_read_append_v0")){return 47;}
    if(bytes::equal(symbol,b"fy_std_file_position_v0")){return 48;}
    if(bytes::equal(symbol,b"fy_std_file_size_v0")){return 49;}
    if(bytes::equal(symbol,b"fy_std_windows_file_kind_v0")){return 50;}
    if(bytes::equal(symbol,b"fy_std_windows_file_read_only_v0")){return 51;}
    if(bytes::equal(symbol,b"fy_std_windows_file_set_readonly_v0")){return 52;}
    if(bytes::equal(symbol,b"fy_std_windows_file_link_count_v0")){return 53;}
    if(bytes::equal(symbol,b"fy_std_windows_file_alloc_size_v0")){return 54;}
    if(bytes::equal(symbol,b"fy_std_windows_file_path_kind_v0")){return 55;}
    if(bytes::equal(symbol,b"fy_std_windows_file_id_v0")){return 56;}
    if(bytes::equal(symbol,b"fy_std_windows_file_set_len_v0")){return 57;}
    if(bytes::equal(symbol,b"fy_std_file_seek_start_v0")){return 58;}
    if(bytes::equal(symbol,b"fy_std_file_seek_current_v0")){return 59;}
    if(bytes::equal(symbol,b"fy_std_file_seek_end_v0")){return 60;}
    if(bytes::equal(symbol,b"fy_std_file_write_v0")){return 61;}
    if(bytes::equal(symbol,b"fy_std_file_write_all_v0")){return 62;}
    if(bytes::equal(symbol,b"fy_std_file_sync_v0")){return 63;}
    if(bytes::equal(symbol,b"fy_std_file_close_v0")){return 64;}
    if(bytes::equal(symbol,b"fy_std_file_drop_v0")){return 65;}
    if(bytes::equal(symbol,b"fy_std_windows_read_dir_open_v0")){return 66;}
    if(bytes::equal(symbol,b"fy_std_windows_read_dir_next_v0")){return 67;}
    if(bytes::equal(symbol,b"fy_std_windows_read_dir_close_v0")){return 68;}
    if(bytes::equal(symbol,b"fy_std_windows_read_dir_drop_v0")){return 69;}
    if(bytes::equal(symbol,b"fy_std_arena_initialize_v0")){return 70;}
    if(bytes::equal(symbol,b"fy_std_arena_drop_v0")){return 71;}
    if(bytes::equal(symbol,b"fy_std_file_replace_utf8_v0")){return 72;}
    if(bytes::equal(symbol,b"fy_std_file_remove_utf8_v0")){return 73;}
    if(bytes::equal(symbol,b"fy_std_file_classify_os_error_v0")){return 74;}
    if(bytes::equal(symbol,b"fy_std_text_scan_utf8_v0")){return 75;}
    return 0;
}
pub fn usize module_id(usize code){let data=b"\x06\x06\x08\x08\x08\x08\x08\x08\x02\x02\x02\x02\x02\x02\x02\x07\x07\x07\x07\x07\x07\x07\x07\x04\x04\x04\x04\x04\x04\x04\x04\x04\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x03\x01\x01\x03\x03\x03\x07";return if(code>0 && code<=data.len){data[code-1] as usize}else{0};}
pub fn usize parameter_count(usize code){let data=b"\x00\x03\x03\x01\x02\x03\x03\x02\x02\x02\x03\x02\x02\x01\x01\x02\x02\x02\x01\x02\x02\x02\x01\x02\x01\x01\x01\x02\x01\x01\x01\x02\x03\x04\x01\x01\x01\x01\x01\x02\x02\x02\x02\x02\x03\x03\x03\x01\x01\x01\x01\x02\x01\x01\x01\x02\x02\x02\x02\x02\x03\x03\x01\x01\x01\x03\x03\x01\x01\x01\x01\x04\x02\x01\x03";return if(code>0 && code<=data.len){data[code-1] as usize}else{0};}
pub fn usize result_record(usize code){let data=b"\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x06\x06\x06\x06\x06\x06\x06\x06\x06\x06\x06\x06\x06\x06\x0b\x07\x08\t\n\n\x08\x08\t\x06\x08\x07\x07\x07\x06\x06\x06\x06\x00\x06\x0e\x06\x00\x00\x00\x06\x06\x00\x00";return if(code>0 && code<=data.len){data[code-1] as usize}else{0};}
pub fn u32 effects(usize code){let data=b"\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x01\x01\x01\x01\x01\x01\x01\x01\x01\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x02\x00\x00\x02\x02\x00\x00";return if(code>0 && code<=data.len){data[code-1] as u32}else{0};}
pub fn bool valid(usize code){return module_id(code)==3;}
pub fn ref u8[] function_name(usize code){return item(b"process_arg_count_raw\0process_arg_raw\0initialize_raw\0release_raw\0reserve_raw\0prepare_raw\0commit_raw\0pop_slot_raw\0buffer_initialize_raw\0buffer_reserve_raw\0buffer_append_raw\0buffer_resize_zeroed_raw\0buffer_truncate_raw\0buffer_clear_raw\0buffer_drop_raw\0string_copy_storage_raw\0utf8_valid_raw\0string_append_storage_raw\0string_drop_storage_raw\0string_from_buffer_storage_raw\0string_into_buffer_storage_raw\0cstring_from_text_storage_raw\0cstring_drop_storage_raw\0stdout_write_all_raw\0stdout_write_i32_raw\0stdout_write_u32_raw\0stdout_write_usize_raw\0stderr_write_all_raw\0stderr_write_i32_raw\0stderr_write_u32_raw\0stderr_write_usize_raw\0stdin_read_raw\0file_open_raw\0file_open_utf8_raw\0file_remove_raw\0directory_create_raw\0directory_create_all_raw\0directory_remove_raw\0directory_remove_all_raw\0directory_rename_raw\0file_rename_raw\0file_replace_raw\0file_hard_link_raw\0file_copy_bytes_raw\0file_read_raw\0file_read_exact_raw\0file_read_append_raw\0file_position_raw\0file_size_raw\0file_kind_raw\0file_read_only_raw\0file_set_read_only_raw\0file_hard_link_count_raw\0file_allocated_size_raw\0file_path_kind_raw\0file_id_raw\0file_set_len_raw\0file_seek_start_raw\0file_seek_current_raw\0file_seek_end_raw\0file_write_raw\0file_write_all_raw\0file_sync_raw\0file_close_raw\0file_drop_raw\0read_dir_open_raw\0read_dir_next_raw\0read_dir_close_raw\0read_dir_drop_raw\0arena_initialize_raw\0arena_drop_raw\0file_replace_utf8_raw\0file_remove_utf8_raw\0classify_os_error_raw\0scan_utf8_raw\0",if(code>0){code-1}else{75});}
pub fn ref u8[] result_name(usize code){return item(b"usize\0raw_process_args_result\0u32\0u32\0u32\0u32\0u32\0ptr mut void\0u32\0u32\0u32\0u32\0u32\0u32\0u32\0raw_text_result\0u32\0raw_text_result\0raw_text_result\0raw_text_result\0raw_text_result\0raw_text_result\0raw_text_result\0raw_console_write_result\0raw_console_write_result\0raw_console_write_result\0raw_console_write_result\0raw_console_write_result\0raw_console_write_result\0raw_console_write_result\0raw_console_write_result\0raw_console_read_result\0raw_file_result\0raw_file_result\0raw_file_result\0raw_file_result\0raw_file_result\0raw_file_result\0raw_file_result\0raw_file_result\0raw_file_result\0raw_file_result\0raw_file_result\0raw_file_result\0raw_file_result\0raw_file_result\0raw_file_buffer_result\0raw_file_position_result\0raw_file_size_result\0raw_file_kind_result\0raw_file_attribute_result\0raw_file_attribute_result\0raw_file_size_result\0raw_file_size_result\0raw_file_kind_result\0raw_file_result\0raw_file_size_result\0raw_file_position_result\0raw_file_position_result\0raw_file_position_result\0raw_file_result\0raw_file_result\0raw_file_result\0raw_file_result\0u32\0raw_file_result\0raw_directory_entry_result\0raw_file_result\0u32\0u32\0u32\0raw_file_result\0raw_file_result\0u32\0u32\0",if(code>0){code-1}else{75});}
pub fn ref u8[] record_name(usize code){return item(b"raw_file_result\0raw_file_position_result\0raw_file_size_result\0raw_file_kind_result\0raw_file_attribute_result\0raw_file_buffer_result\0raw_file_id\0raw_open_options\0raw_directory_entry_result\0",if(code>=6 && code<=14){code-6}else{9});}
pub fn u32 scalar_result(usize code){
    if(code==1){return 5;}
    if(code==3){return 4;}
    if(code==4){return 4;}
    if(code==5){return 4;}
    if(code==6){return 4;}
    if(code==7){return 4;}
    if(code==8){return pointers::make(7,true);}
    if(code==9){return 4;}
    if(code==10){return 4;}
    if(code==11){return 4;}
    if(code==12){return 4;}
    if(code==13){return 4;}
    if(code==14){return 4;}
    if(code==15){return 4;}
    if(code==17){return 4;}
    if(code==65){return 4;}
    if(code==69){return 4;}
    if(code==70){return 4;}
    if(code==71){return 4;}
    if(code==74){return 4;}
    if(code==75){return 4;}
    return 0;
}
pub fn u32 parameter(usize code,usize index){
    if(code==2){if(index==0){return 5;}if(index==1){return pointers::make(3,true);}if(index==2){return 5;}return 0;}
    if(code==3){if(index==0){return pointers::make(7,true);}if(index==1){return 5;}if(index==2){return 5;}return 0;}
    if(code==4){if(index==0){return pointers::make(7,true);}return 0;}
    if(code==5){if(index==0){return pointers::make(7,true);}if(index==1){return 5;}return 0;}
    if(code==6){if(index==0){return pointers::make(7,true);}if(index==1){return 5;}if(index==2){return pointers::make(7,true);}return 0;}
    if(code==7){if(index==0){return pointers::make(7,true);}if(index==1){return pointers::make(7,true);}if(index==2){return 5;}return 0;}
    if(code==8){if(index==0){return pointers::make(7,true);}if(index==1){return 5;}return 0;}
    if(code==9){if(index==0){return 5;}if(index==1){return pointers::make(7,true);}return 0;}
    if(code==10){if(index==0){return pointers::make(7,true);}if(index==1){return 5;}return 0;}
    if(code==11){if(index==0){return pointers::make(7,true);}if(index==1){return pointers::make(3,false);}if(index==2){return 5;}return 0;}
    if(code==12){if(index==0){return pointers::make(7,true);}if(index==1){return 5;}return 0;}
    if(code==13){if(index==0){return pointers::make(7,true);}if(index==1){return 5;}return 0;}
    if(code==14){if(index==0){return pointers::make(7,true);}return 0;}
    if(code==15){if(index==0){return pointers::make(7,true);}return 0;}
    if(code==16){if(index==0){return 0;}if(index==1){return pointers::make(7,true);}return 0;}
    if(code==17){if(index==0){return pointers::make(3,false);}if(index==1){return 5;}return 0;}
    if(code==18){if(index==0){return pointers::make(7,true);}if(index==1){return 0;}return 0;}
    if(code==19){if(index==0){return pointers::make(7,true);}return 0;}
    if(code==20){if(index==0){return pointers::make(7,true);}if(index==1){return pointers::make(7,true);}return 0;}
    if(code==21){if(index==0){return pointers::make(7,true);}if(index==1){return pointers::make(7,true);}return 0;}
    if(code==22){if(index==0){return 0;}if(index==1){return pointers::make(7,true);}return 0;}
    if(code==23){if(index==0){return pointers::make(7,true);}return 0;}
    if(code==24){if(index==0){return pointers::make(3,false);}if(index==1){return 5;}return 0;}
    if(code==25){if(index==0){return 1;}return 0;}
    if(code==26){if(index==0){return 4;}return 0;}
    if(code==27){if(index==0){return 5;}return 0;}
    if(code==28){if(index==0){return pointers::make(3,false);}if(index==1){return 5;}return 0;}
    if(code==29){if(index==0){return 1;}return 0;}
    if(code==30){if(index==0){return 4;}return 0;}
    if(code==31){if(index==0){return 5;}return 0;}
    if(code==32){if(index==0){return pointers::make(3,true);}if(index==1){return 5;}return 0;}
    if(code==33){if(index==0){return pointers::make(3,false);}if(index==1){return 0;}if(index==2){return pointers::make(7,true);}return 0;}
    if(code==34){if(index==0){return pointers::make(3,false);}if(index==1){return 5;}if(index==2){return 0;}if(index==3){return pointers::make(7,true);}return 0;}
    if(code==35){if(index==0){return pointers::make(3,false);}return 0;}
    if(code==36){if(index==0){return pointers::make(3,false);}return 0;}
    if(code==37){if(index==0){return pointers::make(3,false);}return 0;}
    if(code==38){if(index==0){return pointers::make(3,false);}return 0;}
    if(code==39){if(index==0){return pointers::make(3,false);}return 0;}
    if(code==40){if(index==0){return pointers::make(3,false);}if(index==1){return pointers::make(3,false);}return 0;}
    if(code==41){if(index==0){return pointers::make(3,false);}if(index==1){return pointers::make(3,false);}return 0;}
    if(code==42){if(index==0){return pointers::make(3,false);}if(index==1){return pointers::make(3,false);}return 0;}
    if(code==43){if(index==0){return pointers::make(3,false);}if(index==1){return pointers::make(3,false);}return 0;}
    if(code==44){if(index==0){return pointers::make(3,false);}if(index==1){return pointers::make(3,false);}return 0;}
    if(code==45){if(index==0){return pointers::make(7,true);}if(index==1){return pointers::make(3,true);}if(index==2){return 5;}return 0;}
    if(code==46){if(index==0){return pointers::make(7,true);}if(index==1){return pointers::make(3,true);}if(index==2){return 5;}return 0;}
    if(code==47){if(index==0){return pointers::make(7,true);}if(index==1){return pointers::make(7,true);}if(index==2){return 5;}return 0;}
    if(code==48){if(index==0){return pointers::make(7,true);}return 0;}
    if(code==49){if(index==0){return pointers::make(7,false);}return 0;}
    if(code==50){if(index==0){return pointers::make(7,false);}return 0;}
    if(code==51){if(index==0){return pointers::make(7,false);}return 0;}
    if(code==52){if(index==0){return pointers::make(7,true);}if(index==1){return 4;}return 0;}
    if(code==53){if(index==0){return pointers::make(7,false);}return 0;}
    if(code==54){if(index==0){return pointers::make(7,false);}return 0;}
    if(code==55){if(index==0){return pointers::make(3,false);}return 0;}
    if(code==56){if(index==0){return pointers::make(7,false);}if(index==1){return 0;}return 0;}
    if(code==57){if(index==0){return pointers::make(7,true);}if(index==1){return 5;}return 0;}
    if(code==58){if(index==0){return pointers::make(7,true);}if(index==1){return 5;}return 0;}
    if(code==59){if(index==0){return pointers::make(7,true);}if(index==1){return 1;}return 0;}
    if(code==60){if(index==0){return pointers::make(7,true);}if(index==1){return 1;}return 0;}
    if(code==61){if(index==0){return pointers::make(7,true);}if(index==1){return pointers::make(3,false);}if(index==2){return 5;}return 0;}
    if(code==62){if(index==0){return pointers::make(7,true);}if(index==1){return pointers::make(3,false);}if(index==2){return 5;}return 0;}
    if(code==63){if(index==0){return pointers::make(7,true);}return 0;}
    if(code==64){if(index==0){return pointers::make(7,true);}return 0;}
    if(code==65){if(index==0){return pointers::make(7,true);}return 0;}
    if(code==66){if(index==0){return pointers::make(3,false);}if(index==1){return 5;}if(index==2){return pointers::make(7,true);}return 0;}
    if(code==67){if(index==0){return pointers::make(7,true);}if(index==1){return pointers::make(3,true);}if(index==2){return 5;}return 0;}
    if(code==68){if(index==0){return pointers::make(7,true);}return 0;}
    if(code==69){if(index==0){return pointers::make(7,true);}return 0;}
    if(code==70){if(index==0){return pointers::make(7,true);}return 0;}
    if(code==71){if(index==0){return pointers::make(7,true);}return 0;}
    if(code==72){if(index==0){return pointers::make(3,false);}if(index==1){return 5;}if(index==2){return pointers::make(3,false);}if(index==3){return 5;}return 0;}
    if(code==73){if(index==0){return pointers::make(3,false);}if(index==1){return 5;}return 0;}
    if(code==74){if(index==0){return 4;}return 0;}
    if(code==75){if(index==0){return pointers::make(3,false);}if(index==1){return 5;}if(index==2){return pointers::make(5,true);}return 0;}
    return 0;
}
pub fn usize parameter_record(usize code,usize index){
    if(code==33 && index==1){return 13;}
    if(code==34 && index==2){return 13;}
    if(code==56 && index==1){return 12;}
    return 0;
}
pub fn bool parameter_mutable(usize code,usize index){
    if(code==56 && index==1){return true;}
    return false;
}
pub fn bool view_parameter(usize code,usize index){
    if(code==16 && index==0){return true;}
    if(code==18 && index==1){return true;}
    if(code==22 && index==0){return true;}
    return false;
}
// END generated SDK contracts
pub fn usize field_count(usize record){let usize index=if(record>=6 && record<=14){record-6}else{9};return if(index==0){3} else if(index==1){3} else if(index==2){3} else if(index==3){3} else if(index==4){3} else if(index==5){4} else if(index==6){6} else if(index==7){6} else if(index==8){6}else{0};}
pub fn u32 field_type(usize record,usize index){
    if(record==6){return if(index==0){4} else if(index==1){4} else if(index==2){5}else{0};}
    if(record==7){return if(index==0){4} else if(index==1){4} else if(index==2){5}else{0};}
    if(record==8){return if(index==0){4} else if(index==1){4} else if(index==2){5}else{0};}
    if(record==9){return if(index==0){4} else if(index==1){4} else if(index==2){4}else{0};}
    if(record==10){return if(index==0){4} else if(index==1){4} else if(index==2){4}else{0};}
    if(record==11){return if(index==0){4} else if(index==1){4} else if(index==2){4} else if(index==3){5}else{0};}
    if(record==12){return if(index==0){4} else if(index==1){4} else if(index==2){4} else if(index==3){4} else if(index==4){4} else if(index==5){4}else{0};}
    if(record==13){return if(index==0){3} else if(index==1){3} else if(index==2){3} else if(index==3){3} else if(index==4){3} else if(index==5){3}else{0};}
    if(record==14){return if(index==0){4} else if(index==1){4} else if(index==2){5} else if(index==3){4} else if(index==4){5} else if(index==5){4}else{0};}
    return 0;
}
// Locate the extern declaration rather than an earlier cleanup call.
pub fn usize declaration(ref u8[] raw,usize code){
    let prefix=b"unsafe extern C fn ";let result=result_name(code);let name=function_name(code);if(result.len==0 || name.len==0){return 0;}
    var usize i=0;while(i<=raw.len && prefix.len+result.len+1+name.len<raw.len-i){
        let usize type=i+prefix.len;let usize start=type+result.len+1;
        if(bytes::equal(raw[i..type],prefix) && bytes::equal(raw[type..type+result.len],result) && raw[type+result.len]==32 && bytes::equal(raw[start..start+name.len],name) && raw[start+name.len]==40){return start+1;}
        i+=1;
    }return 0;
}
