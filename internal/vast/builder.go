package vast

import (
	"github.com/jackchuka/mdschema/internal/parser"
	"github.com/jackchuka/mdschema/internal/schema"
)

// Builder transforms parser output + schema into a validation-ready AST.
type Builder struct {
	matcher  *PatternMatcher
	filename string // Document filename for expression matching
}

// NewBuilder creates a new VAST builder.
func NewBuilder() *Builder {
	return &Builder{
		matcher: NewPatternMatcher(),
	}
}

// Build creates a validation-ready AST from document and schema.
func (b *Builder) Build(doc *parser.Document, s *schema.Schema) *Tree {
	tree := &Tree{
		Document:          doc,
		Roots:             make([]*Node, 0),
		AllNodes:          make([]*Node, 0),
		UnmatchedSections: make([]*parser.Section, 0),
	}

	// Store document path for expression matching
	b.filename = doc.Path

	// Track which sections have been bound at each level
	boundSections := make(map[*parser.Section]bool)

	// Build nodes for each top-level schema element
	roots := b.bindScope(s.Structure, doc.Root.Children, nil, s.StructureOrdered(), boundSections)
	for _, node := range roots {
		tree.Roots = append(tree.Roots, node)
		tree.AllNodes = append(tree.AllNodes, node)
		if node.IsBound {
			b.collectAllNodes(node, &tree.AllNodes)
		}
	}

	// Collect unmatched sections
	b.collectUnmatched(doc.Root, boundSections, &tree.UnmatchedSections)

	return tree
}

// buildNode recursively builds a node and its children.
func (b *Builder) buildNode(element schema.StructureElement, section *parser.Section, parent *Node, order int, boundSections map[*parser.Section]bool) *Node {
	node := &Node{
		Element:  element,
		Section:  section,
		Parent:   parent,
		IsBound:  section != nil,
		Order:    order,
		Children: make([]*Node, 0),
	}

	if section != nil {
		boundSections[section] = true
		node.ActualOrder = section.StartLine
	}

	// Build children for THIS specific section
	if section != nil && len(element.Children) > 0 {
		node.Children = b.bindScope(element.Children, section.Children, node, element.ChildrenOrdered(), boundSections)
	}

	return node
}

// bindScope binds the schema elements of one scope (the root structure, or one
// element's children) to the sibling sections of that scope, and returns the
// resulting nodes in schema order.
func (b *Builder) bindScope(elements []schema.StructureElement, sections []*parser.Section, parent *Node, ordered bool, boundSections map[*parser.Section]bool) []*Node {
	matches := make([][]*parser.Section, len(elements))
	if ordered {
		// Each element only looks past the last section bound before it.
		lastMatchedLine := 0
		for i, element := range elements {
			matches[i] = b.findMatchesAfter(sections, element, boundSections, lastMatchedLine)
			if n := len(matches[i]); n > 0 {
				lastMatchedLine = matches[i][n-1].StartLine
			}
		}
	} else {
		matches = b.assignUnordered(sections, elements, boundSections)
	}

	nodes := make([]*Node, 0, len(elements))
	for i, element := range elements {
		nodes = append(nodes, b.buildNodes(element, matches[i], parent, i, boundSections)...)
	}
	return nodes
}

// assignUnordered assigns sections to the elements of an unordered scope.
// A heading can match several entries (e.g. "## Goals" and {pattern: "## .*"}),
// so assignment is deterministic: elements with a literal heading claim their
// sections first, then the remaining elements in schema order. Each element
// takes the earliest unclaimed matching sections in document order, up to its
// maximum count.
func (b *Builder) assignUnordered(sections []*parser.Section, elements []schema.StructureElement, boundSections map[*parser.Section]bool) [][]*parser.Section {
	matches := make([][]*parser.Section, len(elements))
	claimed := make(map[*parser.Section]bool)
	claim := func(i int) {
		maxMatches := getMaxMatches(elements[i])
		for _, section := range sections {
			if maxMatches > 0 && len(matches[i]) >= maxMatches {
				return
			}
			if boundSections[section] || claimed[section] || section.Heading == nil {
				continue
			}
			if b.matcher.MatchesHeading(section.Heading, elements[i].Heading, b.filename) {
				matches[i] = append(matches[i], section)
				claimed[section] = true
			}
		}
	}

	for i, element := range elements {
		if element.Heading.Literal != "" {
			claim(i)
		}
	}
	for i, element := range elements {
		if element.Heading.Literal == "" {
			claim(i)
		}
	}
	return matches
}

// findMatchesAfter finds the sections an element binds to in an ordered scope:
// all matches up to the element's maximum for multi-match elements, otherwise
// at most the first match.
func (b *Builder) findMatchesAfter(sections []*parser.Section, element schema.StructureElement, boundSections map[*parser.Section]bool, minLine int) []*parser.Section {
	if hasMultiMatch(element) {
		return b.findAllMatchesAfter(sections, element, boundSections, minLine, getMaxMatches(element))
	}
	if match := b.findFirstMatchAfter(sections, element, boundSections, minLine); match != nil {
		return []*parser.Section{match}
	}
	return nil
}

// buildNodes builds the nodes for one element from the sections it matched.
// With no matches it builds an unbound node, except for a multi-match element
// that requires none.
func (b *Builder) buildNodes(element schema.StructureElement, matches []*parser.Section, parent *Node, order int, boundSections map[*parser.Section]bool) []*Node {
	if len(matches) == 0 {
		if hasMultiMatch(element) && getMinMatches(element) == 0 {
			return nil
		}
		node := &Node{
			Element:  element,
			Parent:   parent,
			IsBound:  false,
			Order:    order,
			Children: make([]*Node, 0),
		}
		b.buildUnboundChildren(node, element.Children, boundSections)
		return []*Node{node}
	}

	nodes := make([]*Node, 0, len(matches))
	for j, match := range matches {
		node := b.buildNode(element, match, parent, order, boundSections)
		if hasMultiMatch(element) {
			node.MatchCount = len(matches)
			node.MatchIndex = j
		}
		nodes = append(nodes, node)
	}
	return nodes
}

// buildUnboundChildren creates unbound child nodes for a schema element with no matching section.
func (b *Builder) buildUnboundChildren(parent *Node, children []schema.StructureElement, boundSections map[*parser.Section]bool) {
	for i, childElement := range children {
		childNode := &Node{
			Element:  childElement,
			Section:  nil,
			Parent:   parent,
			IsBound:  false,
			Order:    i,
			Children: make([]*Node, 0),
		}
		parent.Children = append(parent.Children, childNode)
		// Recursively build unbound grandchildren
		b.buildUnboundChildren(childNode, childElement.Children, boundSections)
	}
}

// findFirstMatchAfter finds the first matching section after minLine, skipping already-bound sections.
func (b *Builder) findFirstMatchAfter(sections []*parser.Section, element schema.StructureElement, boundSections map[*parser.Section]bool, minLine int) *parser.Section {
	for _, section := range sections {
		// Skip already-bound sections to avoid double-matching
		if boundSections[section] {
			continue
		}
		if section.StartLine <= minLine {
			continue
		}
		if section.Heading != nil && b.matcher.MatchesHeading(section.Heading, element.Heading, b.filename) {
			return section
		}
	}

	return nil
}

// findAllMatchesAfter finds ALL matching sections after minLine, up to maxMatches (0 = unlimited).
func (b *Builder) findAllMatchesAfter(sections []*parser.Section, element schema.StructureElement, boundSections map[*parser.Section]bool, minLine int, maxMatches int) []*parser.Section {
	var matches []*parser.Section
	for _, section := range sections {
		// Skip already-bound sections to avoid double-matching
		if boundSections[section] {
			continue
		}
		if section.StartLine <= minLine {
			continue
		}
		if section.Heading != nil && b.matcher.MatchesHeading(section.Heading, element.Heading, b.filename) {
			matches = append(matches, section)
			if maxMatches > 0 && len(matches) >= maxMatches {
				break
			}
		}
	}
	return matches
}

// getMaxMatches returns the max matches allowed for an element (0 = unlimited).
func getMaxMatches(element schema.StructureElement) int {
	if element.Count != nil {
		return element.Count.Max
	}
	return 1 // Default: exactly one match
}

// getMinMatches returns the minimum matches required for an element.
func getMinMatches(element schema.StructureElement) int {
	if element.Count != nil {
		return element.Count.Min
	}
	if element.Optional {
		return 0
	}
	return 1 // Default: exactly one match required
}

// hasMultiMatch returns true if element can match more than once.
func hasMultiMatch(element schema.StructureElement) bool {
	if element.Count == nil {
		return false
	}
	// Multi-match if max > 1 or max is unlimited (0)
	return element.Count.Max != 1
}

// collectAllNodes recursively collects all nodes from a node's children.
func (b *Builder) collectAllNodes(n *Node, nodes *[]*Node) {
	for _, child := range n.Children {
		*nodes = append(*nodes, child)
		b.collectAllNodes(child, nodes)
	}
}

// collectUnmatched finds sections not bound to any schema element.
func (b *Builder) collectUnmatched(section *parser.Section, bound map[*parser.Section]bool, unmatched *[]*parser.Section) {
	if section.Heading != nil && !bound[section] {
		*unmatched = append(*unmatched, section)
	}
	for _, child := range section.Children {
		b.collectUnmatched(child, bound, unmatched)
	}
}
