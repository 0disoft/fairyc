module project_check_source;
import project_package_input as packages;
import scanner as scanner;
import syntax as syntax;
import std::bytes as bytes;
import std::vec as v;

pub struct SourceDiagnostic{u32 code;usize start;usize end;u32 expected;bool exit_repair;}
fn SourceDiagnostic parser_diagnostic(ref syntax::Parsed parsed,usize at){let p=syntax::problem_at(parsed,at);var usize start=p.start;if(p.expected==8){var usize previous=p.token;while(previous>0){previous-=1;let t=syntax::token_info(parsed,previous);if(t.kind!=2){start=t.end;break;}}}return SourceDiagnostic{.code=if(p.expected!=0){7}else{8},.start,.end=if(p.expected!=0){start}else{p.end},.expected=p.expected,.exit_repair=false};}
pub fn Result<v::Vec<SourceDiagnostic>,bool> collect(ref packages::Error e){let source=packages::error_input(e);let owned=switch(bytes::copy(source)){case .ok(value):{value}case .err(_):{return .err(false);}};
    let tokens=switch(scanner::collect(owned,false,8388608,1048576,256,16777216)){case .ok(value):{value}case .err(_):{return .err(false);}};
    let parsed=switch(syntax::parse_diagnostics(tokens,512)){case .ok(value):{value}case .err(_):{return .err(false);}};let stream=syntax::source_stream(ref parsed);var usize lexical=0;var usize grammar=0;var v::Vec<SourceDiagnostic> out=v::empty<SourceDiagnostic>();
    while(lexical<scanner::diagnostic_count(stream) || grammar<syntax::problem_count(ref parsed)){
        var bool use_lexer=grammar==syntax::problem_count(ref parsed);if(lexical==scanner::diagnostic_count(stream)){use_lexer=false;}else if(!use_lexer){let l=scanner::diagnostic_info(stream,lexical);let r=parser_diagnostic(ref parsed,grammar);use_lexer=l.start<r.start || l.start==r.start && (l.end<r.end || l.end==r.end && l.code<r.code);}
        let d=if(use_lexer){let l=scanner::diagnostic_info(stream,lexical);SourceDiagnostic{.code=l.code,.start=l.start,.end=l.end,.expected=0,.exit_repair=l.exit_repair}}else{parser_diagnostic(ref parsed,grammar)};
        if(!v::push<SourceDiagnostic>(ref mut out,d).is_ok){return .err(false);}if(use_lexer){lexical+=1;}else{grammar+=1;}
    }return .ok(out);
}
