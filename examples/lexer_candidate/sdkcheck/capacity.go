package main

import (
	"fmt"
	"strings"
)

func (s *session) wide() {
	manifest := func(name string, paths ...string) string {
		var list []string
		for _, p := range paths {
			list = append(list, relative(p))
		}
		return s.write(name+".txt", strings.Join(list, "\n")+"\n")
	}
	functions := func(n int, prefix string) string {
		var b strings.Builder
		for j := range n {
			fmt.Fprintf(&b, "%sfn i32 value%d(){return %d;}", prefix, j, j)
		}
		return b.String()
	}
	const main = "module main;import last as last;fn i32 main(){return last::run();}"
	padding := []string{s.write("main.fy", main)}
	for i := range 8 {
		body := fmt.Sprintf("module padding%d;", i) + functions(17, "pub ") + "fn void wide(){" + strings.Repeat("discard 1+2;", 200) + "}"
		padding = append(padding, s.write(fmt.Sprintf("padding-%d.fy", i), body))
	}
	tail := s.write("last.fy", "module last;unsafe extern C fn i32 fixture_value();fn void touch(ref mut u8[] data){if(data.len>0){data[0]=7;}}pub fn i32 run(){var u8[1] data=[0];let ref mut u8[] parent=ref mut data;touch(parent[..1]);assert(parent[0]==7);return unsafe{fixture_value()};}")
	ok := manifest("accepted", append(padding, tail)...)
	missing := manifest("missing-unsafe", append(padding, s.write("missing.fy", "module last;unsafe extern C fn i32 fixture_value();pub fn i32 run(){return fixture_value();}"))...)
	conflict := manifest("borrow-conflict", append(padding, s.write("conflict.fy", "module last;fn ref mut u8[] child(ref mut u8[] data){return data[..1];}pub fn i32 run(){var u8[1] data=[0];let ref mut u8[] parent=ref mut data;let ref mut u8[] held=child(parent);parent[0]=1;held[0]=2;return 7;}"))...)
	large := []string{s.write("overflow-main.fy", main)}
	for i := range 6 {
		large = append(large, s.write(fmt.Sprintf("overflow-%d.fy", i), fmt.Sprintf("module overflow%d;fn void wide(){", i)+strings.Repeat("discard 1+2;", 1000)+"}"))
	}
	overflow := manifest("overflow", append(large, tail)...)
	single := s.write("single.fy", "module main;"+functions(129, "")+"fn i32 main(){return 7;}")
	foreign := s.write("foreign.c", "#include <stdint.h>\nint32_t fixture_value(void){return 7;}\n")
	for i, image := range s.images {
		s.emit(image, ok, fmt.Sprintf("wide-%d", i), foreign, fixture{Value: 7})
		s.reject(image, "--c-modules-file", missing, "code 5101")
		s.reject(image, "--c-modules-file", conflict, "code 2101")
		s.reject(image, "--c-modules-file", overflow, "phase 2 code 10")
		s.reject(image, "--c-file", single, "name-check limit")
	}
}
