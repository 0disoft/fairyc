// Package formatter owns deterministic whitespace formatting.
package formatter

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"

	"github.com/0disoft/fairyc/internal/diagnostic"
	"github.com/0disoft/fairyc/internal/frontend"
	"github.com/0disoft/fairyc/internal/lexer"
	"github.com/0disoft/fairyc/internal/source"
	"github.com/0disoft/fairyc/internal/syntax"
)

var ErrMalformedSource = errors.New("formatter input contains source diagnostics")

// GreenToken is an immutable token/trivia value detached from mutable parser arenas.
type GreenToken struct {
	Kind   lexer.Kind
	Trivia lexer.TriviaKind
	Text   string
	Cooked string
}

// GreenNode is an immutable syntax node view. Children returns a defensive copy.
type GreenNode struct {
	kind       syntax.Kind
	text       string
	cooked     string
	tokenStart int
	tokenEnd   int
	children   []uint32
}

func (node GreenNode) Kind() syntax.Kind { return node.kind }
func (node GreenNode) Text() string      { return node.text }
func (node GreenNode) Cooked() string    { return node.cooked }
func (node GreenNode) TokenRange() (int, int) {
	return node.tokenStart, node.tokenEnd
}
func (node GreenNode) Children() []uint32 { return slices.Clone(node.children) }

// GreenTree is a detached immutable snapshot suitable for editor-side identity.
// It deliberately owns no source.File, syntax.Tree, AST, or compiler authority.
type GreenTree struct {
	identity   [sha256.Size]byte
	shape      [sha256.Size]byte
	sourceHash [sha256.Size]byte
	root       uint32
	tokens     []GreenToken
	nodes      []GreenNode
}

func (tree GreenTree) Identity() [sha256.Size]byte       { return tree.identity }
func (tree GreenTree) ShapeIdentity() [sha256.Size]byte  { return tree.shape }
func (tree GreenTree) SourceIdentity() [sha256.Size]byte { return tree.sourceHash }
func (tree GreenTree) Root() uint32                      { return tree.root }
func (tree GreenTree) TokenCount() int                   { return len(tree.tokens) }
func (tree GreenTree) NodeCount() int                    { return len(tree.nodes) }
func (tree GreenTree) Tokens() []GreenToken              { return slices.Clone(tree.tokens) }
func (tree GreenTree) Node(index uint32) (GreenNode, bool) {
	if index >= uint32(len(tree.nodes)) {
		return GreenNode{}, false
	}
	node := tree.nodes[index]
	node.children = slices.Clone(node.children)
	return node, true
}

// Result contains a complete formatting decision. Malformed input is returned
// byte-for-byte unchanged rather than partially rewritten.
type Result struct {
	Bytes       []byte
	Tree        GreenTree
	Malformed   bool
	Diagnostics []diagnostic.Diagnostic
}

// Format performs a bounded full-file parse, formats only lexer-owned whitespace
// trivia, and verifies that the formatted file has the identical parser shape and
// non-trivia token sequence before returning rewritten bytes.
func Format(relativePath string, input []byte, limits source.Limits) (Result, error) {
	return FormatRange(relativePath, input, limits, 0, len(input))
}

// FormatDetached applies the same whitespace rules when the source root is unknown.
func FormatDetached(relativePath string, input []byte, limits source.Limits) (Result, error) {
	return FormatDetachedRange(relativePath, input, limits, 0, len(input))
}

// FormatDetachedRange applies the FormatRange rules without binding the module to a source root.
func FormatDetachedRange(relativePath string, input []byte, limits source.Limits, start, end int) (Result, error) {
	return formatRange(relativePath, input, limits, start, end, frontend.AnalyzeFormattingSyntax, true)
}

// FormatDetachedTextRange performs the same full-file checks as FormatDetachedRange
// for consumers that need only bytes and diagnostics. Tree is left empty.
func FormatDetachedTextRange(relativePath string, input []byte, limits source.Limits, start, end int) (Result, error) {
	return formatRange(relativePath, input, limits, start, end, frontend.AnalyzeFormattingSyntax, false)
}

// FormatRange formats only whitespace within [start, end) and verifies the
// complete resulting file. A nonempty selection ending at EOF can also insert
// a final newline.
func FormatRange(relativePath string, input []byte, limits source.Limits, start, end int) (Result, error) {
	return formatRange(relativePath, input, limits, start, end, frontend.AnalyzeSyntax, true)
}

func formatRange(relativePath string, input []byte, limits source.Limits, start, end int,
	analyze func(source.File, source.Limits) (frontend.SyntaxResult, error), includeTree bool) (Result, error) {
	if start < 0 || end < start || end > len(input) {
		return Result{}, errors.New("invalid formatting byte range")
	}
	before, err := analyze(source.NewFile(relativePath, input), limits)
	if err != nil {
		return Result{}, err
	}
	if !before.Tree.ErrorFree() {
		result := Result{Bytes: slices.Clone(input), Malformed: true, Diagnostics: slices.Clone(before.Tree.Diagnostics)}
		if includeTree {
			result.Tree, err = BuildGreen(before.Tree)
			if err != nil {
				return Result{}, err
			}
		}
		return result, ErrMalformedSource
	}

	formatted := formatTrivia(before.Tree, start, end)
	after, err := analyze(source.NewFile(relativePath, formatted), limits)
	if err != nil {
		return Result{}, err
	}
	if !after.Tree.ErrorFree() {
		return Result{}, errors.New("formatter produced source diagnostics")
	}
	if syntaxShape(before.Tree) != syntaxShape(after.Tree) {
		return Result{}, errors.New("formatter changed parser shape")
	}
	if !equivalentSignificantTokens(before.Tree, after.Tree) {
		return Result{}, errors.New("formatter changed significant tokens")
	}
	if !includeTree {
		return Result{Bytes: formatted}, nil
	}
	formattedGreen, err := BuildGreen(after.Tree)
	if err != nil {
		return Result{}, err
	}
	return Result{Bytes: formatted, Tree: formattedGreen}, nil
}

// BuildGreen detaches one lossless syntax tree into immutable token/node values.
func BuildGreen(tree *syntax.Tree) (GreenTree, error) {
	if tree == nil {
		return GreenTree{}, errors.New("nil syntax tree")
	}
	if tree.Root < 0 || int(tree.Root) >= len(tree.Nodes) {
		return GreenTree{}, errors.New("syntax tree has invalid root")
	}
	green := GreenTree{
		sourceHash: sha256.Sum256(tree.Source),
		root:       uint32(tree.Root),
		tokens:     make([]GreenToken, 0, len(tree.Tokens)),
		nodes:      make([]GreenNode, len(tree.Nodes)),
	}
	for _, token := range tree.Tokens {
		if token.Kind == lexer.EOF {
			continue
		}
		green.tokens = append(green.tokens, GreenToken{
			Kind: token.Kind, Trivia: token.Trivia, Text: token.Text(tree.Source), Cooked: token.Cooked,
		})
	}
	for index, node := range tree.Nodes {
		children := make([]uint32, len(node.Children))
		for childIndex, child := range node.Children {
			if child < 0 || int(child) >= len(tree.Nodes) {
				return GreenTree{}, fmt.Errorf("syntax node %d has invalid child %d", index, child)
			}
			children[childIndex] = uint32(child)
		}
		green.nodes[index] = GreenNode{
			kind: node.Kind, text: node.Text, cooked: node.Cooked,
			tokenStart: node.TokenStart, tokenEnd: node.TokenEnd, children: children,
		}
	}
	green.shape = syntaxShape(tree)
	green.identity = greenIdentity(green)
	return green, nil
}

func formatTrivia(tree *syntax.Tree, start, end int) []byte {
	result := make([]byte, 0, len(tree.Source)+1)
	for _, token := range tree.Tokens {
		if token.Kind == lexer.EOF {
			continue
		}
		tokenStart, tokenEnd := token.Span.StartByte, token.Span.EndByte
		from, to := max(start, tokenStart), min(end, tokenEnd)
		if from < to && token.Kind == lexer.Trivia && token.Trivia == lexer.TriviaWhitespace {
			formatted := canonicalWhitespace(tree.Source[from:to])
			if to == end && atLineEnd(tree.Source[to:]) {
				trimHorizontalSuffix(&formatted)
			}
			result = append(result, tree.Source[tokenStart:from]...)
			result = append(result, formatted...)
			result = append(result, tree.Source[to:tokenEnd]...)
			continue
		}
		result = append(result, tree.Source[tokenStart:tokenEnd]...)
	}
	if start < end && end == len(tree.Source) && len(result) > 0 && result[len(result)-1] != '\n' {
		result = append(result, '\n')
	}
	return result
}

// The selection can end inside trailing whitespace. Look ahead without
// changing the unselected suffix or removing spaces before another token.
func atLineEnd(rest []byte) bool {
	for len(rest) > 0 && (rest[0] == ' ' || rest[0] == '\t') {
		rest = rest[1:]
	}
	return len(rest) == 0 || rest[0] == '\n' || rest[0] == '\r' && len(rest) > 1 && rest[1] == '\n'
}

func canonicalWhitespace(input []byte) []byte {
	output := make([]byte, 0, len(input))
	for index := 0; index < len(input); {
		if input[index] == '\r' && index+1 < len(input) && input[index+1] == '\n' {
			trimHorizontalSuffix(&output)
			output = append(output, '\n')
			index += 2
			continue
		}
		if input[index] == '\n' {
			trimHorizontalSuffix(&output)
			output = append(output, '\n')
			index++
			continue
		}
		output = append(output, input[index])
		index++
	}
	return output
}

func trimHorizontalSuffix(output *[]byte) {
	for len(*output) > 0 {
		last := (*output)[len(*output)-1]
		if last != ' ' && last != '\t' {
			return
		}
		*output = (*output)[:len(*output)-1]
	}
}

func equivalentSignificantTokens(left, right *syntax.Tree) bool {
	leftIndex, rightIndex := 0, 0
	for {
		leftToken, nextLeft := nextSignificantToken(left.Tokens, leftIndex)
		rightToken, nextRight := nextSignificantToken(right.Tokens, rightIndex)
		if leftToken.Kind == lexer.EOF || rightToken.Kind == lexer.EOF {
			return leftToken.Kind == rightToken.Kind
		}
		if leftToken.Kind != rightToken.Kind || leftToken.Cooked != rightToken.Cooked ||
			leftToken.Text(left.Source) != rightToken.Text(right.Source) {
			return false
		}
		leftIndex, rightIndex = nextLeft, nextRight
	}
}

// Return an EOF sentinel only after skipping all trivia and EOF tokens, preserving
// the original comparison's behavior even for a detached or malformed token stream.
func nextSignificantToken(tokens []lexer.Token, index int) (lexer.Token, int) {
	for index < len(tokens) {
		token := tokens[index]
		index++
		if token.Kind == lexer.EOF || token.Kind == lexer.Trivia {
			continue
		}
		return token, index
	}
	return lexer.Token{Kind: lexer.EOF}, index
}

func syntaxShape(tree *syntax.Tree) [sha256.Size]byte {
	hash := sha256.New()
	var scratch [8]byte
	var textScratch [256]byte
	binary.LittleEndian.PutUint64(scratch[:], uint64(tree.Root))
	_, _ = hash.Write(scratch[:])
	for _, node := range tree.Nodes {
		writeString(hash, string(node.Kind), &textScratch)
		writeString(hash, node.Text, &textScratch)
		writeString(hash, node.Cooked, &textScratch)
		binary.LittleEndian.PutUint64(scratch[:], uint64(len(node.Children)))
		_, _ = hash.Write(scratch[:])
		for _, child := range node.Children {
			binary.LittleEndian.PutUint64(scratch[:], uint64(child))
			_, _ = hash.Write(scratch[:])
		}
	}
	var result [sha256.Size]byte
	copy(result[:], hash.Sum(nil))
	return result
}

func greenIdentity(tree GreenTree) [sha256.Size]byte {
	hash := sha256.New()
	var textScratch [256]byte
	_, _ = hash.Write([]byte("fairyc-green-tree/v0\x00"))
	_, _ = hash.Write(tree.sourceHash[:])
	_, _ = hash.Write(tree.shape[:])
	for _, token := range tree.tokens {
		_, _ = hash.Write([]byte{byte(token.Kind), byte(token.Trivia)})
		writeString(hash, token.Text, &textScratch)
		writeString(hash, token.Cooked, &textScratch)
	}
	var result [sha256.Size]byte
	copy(result[:], hash.Sum(nil))
	return result
}

type byteWriter interface{ Write([]byte) (int, error) }

// Each hash pass owns one buffer. Hash writers consume bytes synchronously,
// so length framing and arbitrarily long string bodies can share its storage.
func writeString(writer byteWriter, value string, scratch *[256]byte) {
	binary.LittleEndian.PutUint64(scratch[:8], uint64(len(value)))
	_, _ = writer.Write(scratch[:8])
	for len(value) != 0 {
		n := copy(scratch[:], value)
		_, _ = writer.Write(scratch[:n])
		value = value[n:]
	}
}
