package main

import (
	"fmt"
	"os"

	"github.com/0disoft/fairyc/internal/languageserver"
	"github.com/0disoft/fairyc/internal/releaseidentity"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version":
			fmt.Println("fairyc-lsp 0.1.0")
			return
		case "--release-version":
			if len(os.Args) != 2 {
				fmt.Fprintln(os.Stderr, "fairyc-lsp: --release-version does not accept arguments")
				os.Exit(2)
			}
			if _, err := fmt.Fprintln(os.Stdout, releaseidentity.Version); err != nil {
				fmt.Fprintln(os.Stderr, "fairyc-lsp: write output failed")
				os.Exit(4)
			}
			return
		case "--help", "-h":
			fmt.Println("fairyc-lsp: local stdio Language Server Protocol preview (diagnostics, definition, hover, references, completion, formatting)")
			fmt.Println("Use --release-version to print the distribution tag.")
			return
		default:
			fmt.Fprintln(os.Stderr, "fairyc-lsp accepts no server arguments")
			os.Exit(2)
		}
	}
	os.Exit(languageserver.Serve(os.Stdin, os.Stdout, os.Stderr))
}
