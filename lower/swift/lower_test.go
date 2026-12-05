package swift

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	gotreesitter "github.com/odvcencio/gotreesitter"
	"m31labs.dev/gosx-native/grammar"
	"m31labs.dev/gosx-native/nir"
)

func TestLowerCounter(t *testing.T) {
	src, err := os.ReadFile("../../testdata/corpus/swift/counter.swift.gsx")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	lang, err := grammar.SwiftGSXLanguage()
	if err != nil {
		t.Fatalf("language: %v", err)
	}
	parser := gotreesitter.NewParser(lang)
	tree, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	defer tree.Release()

	mod, err := Lower(tree.RootNode(), src, lang)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}

	got, err := json.MarshalIndent(mod, "", "  ")
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	expected, err := os.ReadFile("../../testdata/expected/nir/counter.json")
	if err != nil {
		t.Fatalf("read expected: %v", err)
	}
	if strings.TrimSpace(string(got)) != strings.TrimSpace(string(expected)) {
		t.Fatalf("NIR mismatch.\nGot:\n%s\n\nExpected:\n%s", got, expected)
	}
}

func TestLowerEscapedString(t *testing.T) {
	src := []byte(`func Greeting() -> Node { return <text>{"hello \"world\""}</text> }`)
	lang, err := grammar.SwiftGSXLanguage()
	if err != nil {
		t.Fatal(err)
	}
	parser := gotreesitter.NewParser(lang)
	tree, err := parser.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	defer tree.Release()
	if tree.RootNode().HasError() {
		t.Fatal(tree.RootNode().SExpr(lang))
	}
	mod, err := Lower(tree.RootNode(), src, lang)
	if err != nil {
		t.Fatal(err)
	}
	if len(mod.Components) != 1 {
		t.Fatalf("components = %d", len(mod.Components))
	}
	element, ok := mod.Components[0].Body.(*nir.Element)
	if !ok || len(element.Children) != 1 {
		t.Fatalf("body = %#v", mod.Components[0].Body)
	}
	hole, ok := element.Children[0].(*nir.ExprHole)
	if !ok || hole.Expr.Literal == nil || hole.Expr.Literal.Value != `hello "world"` {
		t.Fatalf("child = %#v", element.Children[0])
	}
}

func TestLowerUsesAttributesOnBothElementForms(t *testing.T) {
	lang, err := grammar.SwiftGSXLanguage()
	if err != nil {
		t.Fatal(err)
	}
	for _, tag := range []string{
		`<UI.Badge label="A \"B\"" enabled count={3} />`,
		`<UI.Badge label="A \"B\"" enabled count={3}></UI.Badge>`,
	} {
		src := []byte("func Badge() -> Node { return " + tag + " }")
		tree, err := gotreesitter.NewParser(lang).Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		defer tree.Release()
		if tree.RootNode().HasError() {
			t.Fatal(tree.RootNode().SExpr(lang))
		}
		mod, err := Lower(tree.RootNode(), src, lang)
		if err != nil {
			t.Fatal(err)
		}
		element := mod.Components[0].Body.(*nir.Element)
		if element.Tag != "UI.Badge" || len(element.Attrs) != 3 {
			t.Fatalf("lowered element = %+v", element)
		}
		for i, want := range []nir.Literal{{Type: "string", Value: `A "B"`}, {Type: "bool", Value: "true"}, {Type: "int", Value: "3"}} {
			if actual := element.Attrs[i].Value.Literal; actual == nil || *actual != want {
				t.Fatalf("attribute %d = %+v, want %+v", i, actual, want)
			}
		}
	}
}

func TestLowerRejectsMismatchedClosingTag(t *testing.T) {
	src := []byte(`func Badge() -> Node { return <label>value</text> }`)
	lang, err := grammar.SwiftGSXLanguage()
	if err != nil {
		t.Fatal(err)
	}
	tree, err := gotreesitter.NewParser(lang).Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	defer tree.Release()
	if _, err := Lower(tree.RootNode(), src, lang); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("mismatched tag error = %v", err)
	}
}

func TestLowerSingleQuotedMarkupAttributes(t *testing.T) {
	src := []byte("func Badge() -> Node { return <badge title='A \"quote\" and it\\'s fine' empty='' /> }")
	lang, err := grammar.SwiftGSXLanguage()
	if err != nil {
		t.Fatal(err)
	}
	tree, err := gotreesitter.NewParser(lang).Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	defer tree.Release()
	if root := tree.RootNode(); root.HasErrorOrMissing() || tree.ParseStoppedEarly() {
		t.Fatalf("single-quoted attribute: %s", root.SExpr(lang))
	}
	mod, err := Lower(tree.RootNode(), src, lang)
	if err != nil {
		t.Fatal(err)
	}
	element := mod.Components[0].Body.(*nir.Element)
	if len(element.Attrs) != 2 {
		t.Fatalf("attributes = %+v", element.Attrs)
	}
	for i, want := range []string{"A \"quote\" and it's fine", ""} {
		attr := element.Attrs[i].Value.Literal
		if attr == nil || attr.Type != "string" || attr.Value != want {
			t.Errorf("attribute %d = %+v, want %q", i, attr, want)
		}
	}
}
