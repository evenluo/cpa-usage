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
	"fmt"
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
	"time"
)

// cpaProducerPackages maps CPA source directories to their package names.
// The queue message root lives in redisqueue; it references the usage package
// through the coreusage import.
var cpaProducerPackages = map[string]string{
	"internal/redisqueue": "redisqueue",
	"sdk/cliproxy/usage":  "usage",
}

const (
	cpaQueueRootPackage = "redisqueue"
	cpaQueueRootType    = "queuedUsageDetail"
	cpaUsageImportName  = "coreusage"
)

type cpaProducerSource struct {
	// fields maps a dotted JSON path of the queue message to its JSON kind.
	fields    map[string]string
	constants map[string]string
}

func TestCPAUpstreamQueueFieldsStillProduced(t *testing.T) {
	src := loadCPAProducerSource(t)
	consumed := consumedJSONFields(reflect.TypeOf(queuedUsageDetail{}))
	if len(consumed) == 0 {
		t.Fatal("decoder exposes no JSON fields; the reflection walk is broken")
	}

	var problems []string
	for _, path := range sortedKeys(consumed) {
		want := consumed[path]
		got, ok := src.fields[path]
		switch {
		case !ok:
			problems = append(problems, path+" (no longer produced)")
		case got != want && got != "unknown":
			problems = append(problems, fmt.Sprintf("%s (CPA %s, decoder %s)", path, got, want))
		}
	}
	if len(problems) > 0 {
		t.Fatalf("CPA queue message drifted from the decoder: %s", strings.Join(problems, ", "))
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
	structs := map[string]*ast.StructType{}
	src := cpaProducerSource{fields: map[string]string{}, constants: map[string]string{}}
	fset := token.NewFileSet()
	for dir, pkg := range cpaProducerPackages {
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
			collectCPAProducerFacts(file, pkg, structs, src.constants)
		}
	}
	rootStruct, ok := structs[cpaQueueRootPackage+"."+cpaQueueRootType]
	if !ok {
		t.Fatalf("CPA %s.%s not found; the queue producer moved", cpaQueueRootPackage, cpaQueueRootType)
	}
	walkCPAStruct(rootStruct, cpaQueueRootPackage, "", structs, src.fields, map[*ast.StructType]bool{})
	return src
}

func collectCPAProducerFacts(file *ast.File, pkg string, structs map[string]*ast.StructType, constants map[string]string) {
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range gen.Specs {
			switch sp := spec.(type) {
			case *ast.TypeSpec:
				if st, ok := sp.Type.(*ast.StructType); ok {
					structs[pkg+"."+sp.Name.Name] = st
				}
			case *ast.ValueSpec:
				if gen.Tok != token.CONST || len(sp.Names) != len(sp.Values) {
					continue
				}
				for i, ident := range sp.Names {
					lit, ok := sp.Values[i].(*ast.BasicLit)
					if !ok {
						continue
					}
					text := lit.Value
					if lit.Kind == token.STRING {
						if unquoted, err := strconv.Unquote(text); err == nil {
							text = unquoted
						}
					}
					constants[ident.Name] = text
				}
			}
		}
	}
}

// walkCPAStruct records the dotted JSON path and JSON kind of every field the
// CPA queue message marshals, following embedded and nested structs.
func walkCPAStruct(st *ast.StructType, pkg, prefix string, structs map[string]*ast.StructType, out map[string]string, visiting map[*ast.StructType]bool) {
	if visiting[st] {
		return
	}
	visiting[st] = true
	defer delete(visiting, st)
	for _, field := range st.Fields.List {
		name := ""
		if field.Tag != nil {
			if tag, err := strconv.Unquote(field.Tag.Value); err == nil {
				name = jsonFieldName(reflect.StructTag(tag))
			}
		}
		kind, nested, nestedPkg := cpaFieldKind(field.Type, pkg, structs)
		if len(field.Names) == 0 && name == "" {
			if nested != nil {
				walkCPAStruct(nested, nestedPkg, prefix, structs, out, visiting)
			}
			continue
		}
		if name == "" {
			continue
		}
		path := prefix + name
		out[path] = kind
		if nested != nil {
			walkCPAStruct(nested, nestedPkg, path+".", structs, out, visiting)
		}
	}
}

// cpaFieldKind maps a CPA field type expression to its JSON kind and, for
// structs (also behind pointers or slices), the struct to descend into.
func cpaFieldKind(expr ast.Expr, pkg string, structs map[string]*ast.StructType) (string, *ast.StructType, string) {
	switch e := expr.(type) {
	case *ast.StarExpr:
		return cpaFieldKind(e.X, pkg, structs)
	case *ast.ArrayType:
		_, nested, nestedPkg := cpaFieldKind(e.Elt, pkg, structs)
		return "array", nested, nestedPkg
	case *ast.MapType:
		return "object", nil, ""
	case *ast.StructType:
		return "object", e, pkg
	case *ast.Ident:
		switch e.Name {
		case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "float32", "float64":
			return "number", nil, ""
		case "string":
			return "string", nil, ""
		case "bool":
			return "bool", nil, ""
		}
		if st, ok := structs[pkg+"."+e.Name]; ok {
			return "object", st, pkg
		}
	case *ast.SelectorExpr:
		if x, ok := e.X.(*ast.Ident); ok {
			switch {
			case x.Name == "time" && e.Sel.Name == "Time":
				return "string", nil, ""
			case x.Name == "http" && e.Sel.Name == "Header":
				return "object", nil, ""
			case x.Name == cpaUsageImportName:
				if st, ok := structs["usage."+e.Sel.Name]; ok {
					return "object", st, "usage"
				}
			}
		}
	}
	// Named non-struct types (e.g. string-based enums) are not resolved.
	return "unknown", nil, ""
}

// consumedJSONFields maps every dotted JSON path the decoder reads to its
// JSON kind, following embedded and nested structs.
func consumedJSONFields(typ reflect.Type) map[string]string {
	out := map[string]string{}
	var walk func(t reflect.Type, prefix string)
	walk = func(t reflect.Type, prefix string) {
		for i := 0; i < t.NumField(); i++ {
			field := t.Field(i)
			name := jsonFieldName(field.Tag)
			ft := field.Type
			for ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if field.Anonymous && name == "" {
				if ft.Kind() == reflect.Struct {
					walk(ft, prefix)
				}
				continue
			}
			if name == "" {
				continue
			}
			path := prefix + name
			out[path] = goJSONKind(ft)
			if ft.Kind() == reflect.Struct && ft != reflect.TypeOf(time.Time{}) {
				walk(ft, path+".")
			}
		}
	}
	walk(typ, "")
	return out
}

func goJSONKind(t reflect.Type) string {
	if t == reflect.TypeOf(time.Time{}) {
		return "string"
	}
	switch t.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return "number"
	case reflect.String:
		return "string"
	case reflect.Bool:
		return "bool"
	case reflect.Slice, reflect.Array:
		return "array"
	case reflect.Struct, reflect.Map:
		return "object"
	}
	return "unknown"
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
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
