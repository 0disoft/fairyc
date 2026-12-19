package candidatesdk

import (
	"fmt"
	"slices"

	"github.com/0disoft/fairyc/internal/ast"
	"github.com/0disoft/fairyc/internal/backend"
	"github.com/0disoft/fairyc/internal/cbackend"
	"github.com/0disoft/fairyc/internal/cstdlibcontract"
	"github.com/0disoft/fairyc/internal/sdkstdlib"
	"github.com/0disoft/fairyc/internal/target"
)

// ForeignContract describes declarations, not proof of execution on a target.
type ForeignContract struct {
	Rule       int         `json:"rule,omitempty"`
	Module     string      `json:"module"`
	Function   string      `json:"function"`
	Symbol     string      `json:"symbol"`
	Parameters []string    `json:"parameters"`
	Result     string      `json:"result"`
	Effects    []string    `json:"effects"`
	Targets    []target.ID `json:"targets"`
}

func ForeignContracts(module *ast.Module) []ForeignContract {
	ids := backend.Targets()
	result := make([]ForeignContract, 0, len(module.ForeignFunctions))
	for _, fn := range module.ForeignFunctions {
		c := ForeignContract{Module: module.Path, Function: fn.Name, Symbol: fn.Name, Result: fn.ResultType.Text, Parameters: []string{}, Effects: []string{}, Targets: []target.ID{}}
		for _, attr := range fn.Attributes {
			if attr.Name == "link_name" && len(attr.Arguments) == 1 {
				c.Symbol = attr.Arguments[0].Cooked
			}
			if attr.Name == "effects" {
				for _, arg := range attr.Arguments {
					c.Effects = append(c.Effects, arg.Raw)
				}
			}
		}
		for _, p := range fn.Parameters {
			c.Parameters = append(c.Parameters, p.Type.Text)
		}
		for _, id := range ids {
			if cstdlibcontract.AdmittedForTarget(c.Symbol, id) || cbackend.AdmitsSDKVectorRuntimeSymbol(c.Symbol, id) {
				c.Targets = append(c.Targets, id)
			}
		}
		slices.Sort(c.Targets)
		result = append(result, c)
	}
	return result
}

// Rule numbers are persistent IDs used by the Fairy interpreter and emitters.
// Append new symbols. Never renumber a retained entry.
var ruleSymbols = [...]string{
	"fy_std_process_arg_count_v0",
	"fy_std_process_arg_v0",
	"fy_private_vector_initialize_v0",
	"fy_private_vector_release_empty_v0",
	"fy_private_vector_reserve_v0",
	"fy_private_vector_prepare_push_v0",
	"fy_private_vector_commit_push_v0",
	"fy_private_vector_pop_slot_v0",
	"fy_std_buffer_initialize_v0",
	"fy_std_buffer_reserve_v0",
	"fy_std_buffer_append_v0",
	"fy_std_buffer_resize_zeroed_v0",
	"fy_std_buffer_truncate_v0",
	"fy_std_buffer_clear_v0",
	"fy_std_buffer_drop_v0",
	"fy_std_string_copy_storage_v0",
	"fy_std_text_utf8_valid_v0",
	"fy_std_string_append_storage_v0",
	"fy_std_string_drop_storage_v0",
	"fy_std_string_from_buffer_storage_v0",
	"fy_std_string_into_buffer_storage_v0",
	"fy_std_cstring_from_text_storage_v0",
	"fy_std_cstring_drop_storage_v0",
	"fy_std_stdout_write_all_v0",
	"fy_std_stdout_write_i32_v0",
	"fy_std_stdout_write_u32_v0",
	"fy_std_stdout_write_usize_v0",
	"fy_std_stderr_write_all_v0",
	"fy_std_stderr_write_i32_v0",
	"fy_std_stderr_write_u32_v0",
	"fy_std_stderr_write_usize_v0",
	"fy_std_stdin_read_v0",
	"fy_std_file_open_v0",
	"fy_std_file_open_utf8_v0",
	"fy_std_file_remove_v0",
	"fy_std_windows_directory_create_v0",
	"fy_std_windows_directory_ensure_v0",
	"fy_std_windows_directory_remove_v0",
	"fy_std_windows_dir_remove_all_v0",
	"fy_std_windows_directory_rename_v0",
	"fy_std_windows_file_rename_v0",
	"fy_std_file_replace_v0",
	"fy_std_windows_file_hard_link_v0",
	"fy_std_windows_file_copy_bytes_v0",
	"fy_std_file_read_v0",
	"fy_std_file_read_exact_v0",
	"fy_std_file_read_append_v0",
	"fy_std_file_position_v0",
	"fy_std_file_size_v0",
	"fy_std_windows_file_kind_v0",
	"fy_std_windows_file_read_only_v0",
	"fy_std_windows_file_set_readonly_v0",
	"fy_std_windows_file_link_count_v0",
	"fy_std_windows_file_alloc_size_v0",
	"fy_std_windows_file_path_kind_v0",
	"fy_std_windows_file_id_v0",
	"fy_std_windows_file_set_len_v0",
	"fy_std_file_seek_start_v0",
	"fy_std_file_seek_current_v0",
	"fy_std_file_seek_end_v0",
	"fy_std_file_write_v0",
	"fy_std_file_write_all_v0",
	"fy_std_file_sync_v0",
	"fy_std_file_close_v0",
	"fy_std_file_drop_v0",
	"fy_std_windows_read_dir_open_v0",
	"fy_std_windows_read_dir_next_v0",
	"fy_std_windows_read_dir_close_v0",
	"fy_std_windows_read_dir_drop_v0",
	"fy_std_arena_initialize_v0",
	"fy_std_arena_drop_v0",
	"fy_std_file_replace_utf8_v0",
	"fy_std_file_remove_utf8_v0",
	"fy_std_file_classify_os_error_v0",
	"fy_std_text_scan_utf8_v0",
}

func Contracts(version string) ([]ForeignContract, error) {
	def, err := sdkstdlib.LoadVersion(version, true)
	if err != nil {
		return nil, err
	}
	entries := make([]ForeignContract, len(ruleSymbols))
	for _, source := range def.Sources {
		for _, c := range ForeignContracts(source.Module) {
			i := slices.Index(ruleSymbols[:], c.Symbol)
			if i < 0 || entries[i].Rule != 0 {
				return nil, fmt.Errorf("unassigned or duplicate SDK rule for %s", c.Symbol)
			}
			c.Rule = i + 1
			entries[i] = c
		}
	}
	return slices.DeleteFunc(entries, func(c ForeignContract) bool { return c.Rule == 0 }), nil
}
