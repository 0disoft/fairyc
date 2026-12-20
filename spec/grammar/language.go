// Package grammar provides the compiler's bundled language reference.
package grammar

import _ "embed"

//go:embed language-22.ebnf
var Language22 string

// Language23 retains the name-first productions and tightens FFI semantics.
var Language23 = "(* Language 23 adds @ffi_release(local_consumer) on acquiring foreign declarations. See docs/language/0030-public-boundaries.md. *)\n" + Language22
