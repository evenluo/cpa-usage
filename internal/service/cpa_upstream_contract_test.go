//go:build cpacontract

package service

// Upstream drift check for the CPA usage queue contract.
//
// Run against a CPA source checkout (the weekly cpa-contract workflow uses the
// latest release tag):
//
//	CPA_SOURCE_DIR=/path/to/CLIProxyAPI go test -tags cpacontract -run TestCPAUpstream ./internal/service
//
// The check is static: it parses CPA's producer types and constants rather
// than running CPA, so it needs no Redis and no credentials. It fails when a
// field our decoder reads is no longer produced, or when the Accounting v2
// version or quality vocabulary changes.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// cpaProducerDirs hold the CPA types that marshal a usage queue message.
var cpaProducerDirs = []string{
	"internal/redisqueue",
	"sdk/cliproxy/usage",
}

type cpaProducerSource struct {
	jsonFields map[string]bool
	constants  map[string]string
}

func TestCPAUpstreamQueueFieldsStillProduced(t *testing.T) {
	src := loadCPAProducerSource(t)

	var missing []string
	for _, name := range consumedJSONFields(reflect.TypeOf(queuedUsageDetail{})) {
		if !src.jsonFields[name] {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("CPA no longer produces usage fields our decoder reads: %s", strings.Join(missing, ", "))
	}
}

func TestCPAUpstreamAccountingVersionUnchanged(t *testing.T) {
	src := loadCPAProducerSource(t)

	got, ok := src.constants["TokenAccountingSchemaVersion"]
	if !ok {
		t.Fatal("CPA TokenAccountingSchemaVersion constant not found; the accounting contract moved")
	}
	// validateQueuedAccounting admits accounting_version and token_breakdown
	// schema_version 2 only.
	if got != "2" {
		t.Fatalf("CPA TokenAccountingSchemaVersion = %s, decoder admits 2 only", got)
	}
}

func TestCPAUpstreamAccountingQualityVocabularyUnchanged(t *testing.T) {
	src := loadCPAProducerSource(t)

	var got []string
	for name, value := range src.constants {
		if strings.HasPrefix(name, "TokenAccountingQuality") {
			got = append(got, value)
		}
	}
	sort.Strings(got)
	want := []string{"complete", "inconsistent", "unclassified"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("CPA token accounting qualities = %v, decoder expects %v", got, want)
	}
}

func loadCPAProducerSource(t *testing.T) cpaProducerSource {
	t.Helper()
	root := os.Getenv("CPA_SOURCE_DIR")
	if root == "" {
		t.Skip("CPA_SOURCE_DIR not set")
	}
	src := cpaProducerSource{jsonFields: map[string]bool{}, constants: map[string]string{}}
	fset := token.NewFileSet()
	for _, dir := range cpaProducerDirs {
		files, err := filepath.Glob(filepath.Join(root, dir, "*.go"))
		if err != nil {
			t.Fatalf("list %s: %v", dir, err)
		}
		if len(files) == 0 {
			t.Fatalf("no Go files in CPA %s; the producer moved", dir)
		}
		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatalf("parse %s: %v", path, err)
			}
			collectCPAProducerFacts(file, src)
		}
	}
	return src
}

func collectCPAProducerFacts(file *ast.File, src cpaProducerSource) {
	ast.Inspect(file, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.StructType:
			for _, field := range n.Fields.List {
				if field.Tag == nil {
					continue
				}
				tag, err := strconv.Unquote(field.Tag.Value)
				if err != nil {
					continue
				}
				if name := jsonFieldName(reflect.StructTag(tag)); name != "" {
					src.jsonFields[name] = true
				}
			}
		case *ast.GenDecl:
			if n.Tok != token.CONST {
				return true
			}
			for _, spec := range n.Specs {
				value, ok := spec.(*ast.ValueSpec)
				if !ok || len(value.Names) != len(value.Values) {
					continue
				}
				for i, ident := range value.Names {
					lit, ok := value.Values[i].(*ast.BasicLit)
					if !ok {
						continue
					}
					text := lit.Value
					if lit.Kind == token.STRING {
						if unquoted, err := strconv.Unquote(text); err == nil {
							text = unquoted
						}
					}
					src.constants[ident.Name] = text
				}
			}
		}
		return true
	})
}

// consumedJSONFields lists every JSON key the decoder reads, following
// embedded and nested structs.
func consumedJSONFields(typ reflect.Type) []string {
	seen := map[string]bool{}
	var walk func(reflect.Type)
	walk = func(t reflect.Type) {
		for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice {
			t = t.Elem()
		}
		if t.Kind() != reflect.Struct || t.PkgPath() == "time" {
			return
		}
		for i := 0; i < t.NumField(); i++ {
			field := t.Field(i)
			name := jsonFieldName(field.Tag)
			if field.Anonymous && name == "" {
				walk(field.Type)
				continue
			}
			if name == "" {
				continue
			}
			seen[name] = true
			walk(field.Type)
		}
	}
	walk(typ)
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func jsonFieldName(tag reflect.StructTag) string {
	value, ok := tag.Lookup("json")
	if !ok {
		return ""
	}
	name, _, _ := strings.Cut(value, ",")
	if name == "-" {
		return ""
	}
	return name
}
