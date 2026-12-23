package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

type buildFile struct {
	path        string
	source      []byte
	ast         *ast.File
	annotations []buildAnnotation
}

type buildAnnotation struct {
	value      annotation
	comment    *ast.Comment
	lines      []int
	roleLines  []int
	stateLines []int
}

type buildModel struct {
	binding string
	pos     token.Pos
	model   types.Type
	name    string
}

type buildConstructor struct {
	binding string
	pos     token.Pos
	name    string
	file    *buildFile
}

type buildCollection struct {
	name        string
	kind        string
	typeSrc     string
	elementType types.Type
	owner       types.Type
	ownerPkg    string
	ownerName   string
	structure   *ast.StructType
	file        *buildFile
	line        int
}

type buildCollectionOperationHelper struct {
	kind, operation, name, declaration string
	imports                            []string
	elementType                        types.Type
	file                               *buildFile
}

type buildPackage struct {
	info               packageInfo
	fset               *token.FileSet
	files              []*buildFile
	pkg                *types.Package
	typesInfo          *types.Info
	models             []buildModel
	constructors       []buildConstructor
	roleSets           []buildRoleSet
	roleProblems       map[*buildFile][]buildProblem
	collections        []buildCollection
	collectionProblems map[*buildFile][]buildProblem
	collectionUses     map[buildCollectionUse]bool
	collectionHelpers  []buildCollectionOperationHelper
}

type generatedFile struct {
	path     string
	original string
	lines    []int
	inserted []bool
}

func runBuild(args []string, stdout, stderr io.Writer) (resultErr error) {
	flags, err := buildFlags(args)
	if err != nil {
		return err
	}
	selected, err := listPackages(args, nil, stderr)
	if err != nil {
		return err
	}
	if len(selected) == 0 {
		return fmt.Errorf("meta build: no packages selected")
	}
	for _, pkg := range selected {
		if len(pkg.CgoFiles) != 0 {
			return fmt.Errorf("meta build: NYI: cgo package %s", pkg.ImportPath)
		}
		for _, name := range pkg.GoFiles {
			_, diagnostics, _, err := lintFile(filepath.Join(pkg.Dir, name))
			if err != nil {
				return err
			}
			for _, d := range diagnostics {
				fmt.Fprintf(stderr, "%s:%d:%d: %s\n", d.File, d.Line, d.Column, d.Message)
			}
			if len(diagnostics) != 0 {
				return fmt.Errorf("meta build: annotation syntax errors")
			}
		}
	}
	deps, err := listPackages(args, []string{"-deps", "-export"}, stderr)
	if err != nil {
		return err
	}
	exports := make(map[string]string)
	for _, pkg := range deps {
		if pkg.Export != "" {
			exports[pkg.ImportPath] = pkg.Export
		}
	}
	tmp, err := os.MkdirTemp("", "meta-build-")
	if err != nil {
		return fmt.Errorf("meta build: creating temporary directory: %w", err)
	}
	defer func() {
		if err := os.RemoveAll(tmp); err != nil {
			if resultErr == nil {
				resultErr = fmt.Errorf("meta build: removing temporary files: %w", err)
			} else {
				fmt.Fprintf(stderr, "meta build: removing temporary files: %v\n", err)
			}
		}
	}()

	overlay := struct {
		Replace map[string]string
	}{Replace: make(map[string]string)}
	var generated []generatedFile
	selectedPaths := make(map[string]bool)
	var packages []*buildPackage
	uses := make(map[buildCollectionUse]bool)
	for _, info := range selected {
		selectedPaths[info.ImportPath] = true
		pkg, err := loadBuildPackage(info, exports)
		if err != nil {
			return err
		}
		packages = append(packages, pkg)
		collectBuildCollectionUses(pkg, uses)
		pkg.collectionUses = uses
		if err := checkBuildCollectionLiterals(pkg, uses); err != nil {
			return err
		}
	}
	for _, info := range deps {
		if info.Standard || selectedPaths[info.ImportPath] {
			continue
		}
		files, err := dependencyCollectionFiles(info, uses)
		if err != nil {
			return err
		}
		for _, file := range files {
			path := filepath.Join(tmp, fmt.Sprintf("dependency-%d.go", len(overlay.Replace)))
			if err := os.WriteFile(path, file.source, 0600); err != nil {
				return fmt.Errorf("meta build: writing dependency overlay: %w", err)
			}
			overlay.Replace[file.path] = path
		}
	}
	checked, unchecked, constructorProbes, roleProbes, stateProbes, unsupported := 0, 0, 0, 0, 0, 0
	for _, pkg := range packages {
		for _, file := range pkg.files {
			source, lineMap, inserted, count, skipped, constructors, roles, states, problems := expandBuildFile(pkg, file)
			checked += count
			unchecked += skipped
			constructorProbes += constructors
			roleProbes += roles
			stateProbes += states
			for _, problem := range problems {
				fmt.Fprintf(stderr, "%s:%d: %s\n", file.path, problem.line, problem.message)
			}
			unsupported += len(problems)
			if _, exists := overlay.Replace[file.path]; exists {
				return fmt.Errorf("meta build: NYI: source file %s belongs to multiple selected packages", file.path)
			}
			path := filepath.Join(tmp, fmt.Sprintf("expanded-%d.go", len(generated)))
			if err := os.WriteFile(path, source, 0600); err != nil {
				return fmt.Errorf("meta build: writing expanded source: %w", err)
			}
			overlay.Replace[file.path] = path
			generated = append(generated, generatedFile{path, file.path, lineMap, inserted})
		}
	}
	data, err := json.Marshal(overlay)
	if err != nil {
		return fmt.Errorf("meta build: encoding overlay: %w", err)
	}
	overlayPath := filepath.Join(tmp, "overlay.json")
	if err := os.WriteFile(overlayPath, data, 0600); err != nil {
		return fmt.Errorf("meta build: writing overlay: %w", err)
	}
	failed := false
	for i, pkg := range selected {
		buildArgs := []string{"build", "-overlay", overlayPath, "-o", filepath.Join(tmp, fmt.Sprintf("output-%d", i))}
		buildArgs = append(buildArgs, flags...)
		buildArgs = append(buildArgs, pkg.ImportPath)
		cmd := exec.Command("go", buildArgs...)
		var output bytes.Buffer
		cmd.Stdout, cmd.Stderr = &output, &output
		err := cmd.Run()
		if output.Len() != 0 {
			writeBuildDiagnostics(stderr, output.String(), generated)
		}
		if err != nil {
			fmt.Fprintf(stderr, "meta build: compiling %s: %v\n", pkg.ImportPath, err)
			failed = true
		}
	}
	totalChecked := checked + constructorProbes + roleProbes + stateProbes
	elementLabel := "elements"
	if totalChecked == 1 {
		elementLabel = "element"
	}
	fmt.Fprintf(stdout, "meta build: %d checked %s\n", totalChecked, elementLabel)
	fmt.Fprintf(stdout, "• Conditions: %d\n", checked)
	fmt.Fprintf(stdout, "• Model constructor invocations: %d\n", constructorProbes)
	fmt.Fprintf(stdout, "• Role transitions: %d\n", roleProbes)
	fmt.Fprintf(stdout, "• Collection state operands: %d\n", stateProbes)
	if unchecked != 0 {
		fmt.Fprintf(stdout, "• Other annotation items not checked: %d\n", unchecked)
	}
	if unsupported != 0 || failed {
		return fmt.Errorf("meta build: %d unsupported or unresolved check(s); compilation failed: %t", unsupported, failed)
	}
	return nil
}

func buildFlags(args []string) ([]string, error) {
	valueFlags := map[string]bool{"-tags": true, "-mod": true, "-modfile": true, "-p": true, "-gcflags": true, "-asmflags": true, "-ldflags": true, "-buildvcs": true}
	boolFlags := map[string]bool{"-race": true, "-trimpath": true, "-a": true, "-v": true}
	var flags []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") {
			for _, rest := range args[i:] {
				if strings.HasPrefix(rest, "-") || strings.HasSuffix(rest, ".go") {
					return nil, fmt.Errorf("meta build: NYI: package argument %q", rest)
				}
			}
			break
		}
		name, _, equals := strings.Cut(arg, "=")
		switch {
		case boolFlags[name]:
			flags = append(flags, arg)
		case valueFlags[name]:
			flags = append(flags, arg)
			if !equals {
				i++
				if i == len(args) {
					return nil, fmt.Errorf("meta build: %s requires a value", name)
				}
				flags = append(flags, args[i])
			}
		default:
			return nil, fmt.Errorf("meta build: NYI: build flag %s", name)
		}
	}
	return flags, nil
}

func loadBuildPackage(info packageInfo, exports map[string]string) (*buildPackage, error) {
	p := &buildPackage{info: info, fset: token.NewFileSet()}
	var astFiles []*ast.File
	for _, name := range info.GoFiles {
		path := filepath.Join(info.Dir, name)
		source, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("meta build: reading %s: %w", path, err)
		}
		file, err := parser.ParseFile(p.fset, path, source, parser.ParseComments|parser.AllErrors)
		if err != nil {
			return nil, fmt.Errorf("meta build: parsing %s: %w", path, err)
		}
		bf := &buildFile{path: path, source: source, ast: file}
		for _, group := range file.Comments {
			for _, comment := range group.List {
				if strings.HasPrefix(comment.Text, "//line ") || strings.HasPrefix(comment.Text, "/*line ") {
					return nil, fmt.Errorf("meta build: NYI: //line directives in %s", path)
				}
				if !looksLikeAnnotation(comment.Text) {
					continue
				}
				start := p.fset.Position(comment.Pos()).Offset
				end := bytes.Index(source[start+2:], []byte("*/"))
				if end < 0 {
					return nil, fmt.Errorf("meta build: unterminated annotation in %s", path)
				}
				raw := string(source[start : start+end+4])
				a, err := parseAnnotation(raw)
				if err != nil {
					return nil, fmt.Errorf("meta build: parsing annotation in %s: %w", path, err)
				}
				var lines []int
				var roleLines []int
				var stateLines []int
				for i, line := range strings.Split(raw, "\n") {
					line = strings.TrimSpace(line)
					if strings.HasPrefix(line, "*   (?)") || strings.HasPrefix(line, "*   (!)") {
						lines = append(lines, p.fset.PositionFor(comment.Pos(), false).Line+i)
					}
					if strings.HasPrefix(line, "*   (=)role:") {
						roleLines = append(roleLines, p.fset.PositionFor(comment.Pos(), false).Line+i)
					}
					if strings.HasPrefix(line, "*   (+)state[") || strings.HasPrefix(line, "*   (+)state:") {
						stateLines = append(stateLines, p.fset.PositionFor(comment.Pos(), false).Line+i)
					}
				}
				bf.annotations = append(bf.annotations, buildAnnotation{a, comment, lines, roleLines, stateLines})
			}
		}
		p.files = append(p.files, bf)
		astFiles = append(astFiles, file)
	}
	lookup := func(path string) (io.ReadCloser, error) {
		export, ok := exports[path]
		if !ok {
			return nil, fmt.Errorf("missing Go export data for %s", path)
		}
		return os.Open(export)
	}
	infoMap := &types.Info{
		Defs:      make(map[*ast.Ident]types.Object),
		Uses:      make(map[*ast.Ident]types.Object),
		Types:     make(map[ast.Expr]types.TypeAndValue),
		Instances: make(map[*ast.Ident]types.Instance),
		Scopes:    make(map[ast.Node]*types.Scope),
	}
	config := types.Config{Importer: importer.ForCompiler(p.fset, "gc", lookup)}
	pkg, err := config.Check(info.ImportPath, p.fset, astFiles, infoMap)
	if err != nil {
		return nil, fmt.Errorf("meta build: type checking original package: %w", err)
	}
	p.pkg = pkg
	p.typesInfo = infoMap
	for _, file := range p.files {
		for _, a := range file.annotations {
			if a.value.Kind != "summary" {
				continue
			}
			target := nextBuildTarget(file.ast, a.comment.End())
			switch a.value.SummaryLabel {
			case "data-model":
				decl, ok := target.(*ast.GenDecl)
				if !ok || decl.Tok != token.TYPE || len(decl.Specs) != 1 {
					continue
				}
				spec, ok := decl.Specs[0].(*ast.TypeSpec)
				if !ok || infoMap.Defs[spec.Name] == nil {
					continue
				}
				for _, binding := range a.value.Bindings {
					p.models = append(p.models, buildModel{binding, a.comment.Pos(), infoMap.Defs[spec.Name].Type(), spec.Name.Name})
				}
			case "constructor":
				decl, ok := target.(*ast.FuncDecl)
				if !ok || decl.Recv != nil {
					continue
				}
				for _, binding := range a.value.Bindings {
					p.constructors = append(p.constructors, buildConstructor{binding, a.comment.Pos(), decl.Name.Name, file})
				}
			}
		}
	}
	p.roleSets, p.roleProblems = collectBuildRoleSets(p)
	p.collections, p.collectionProblems = collectBuildCollections(p)
	return p, nil
}

func nextBuildTarget(file *ast.File, after token.Pos) ast.Node {
	var candidates []ast.Node
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl, *ast.GenDecl:
			candidates = append(candidates, n)
		case *ast.BlockStmt:
			for _, statement := range n.List {
				candidates = append(candidates, statement)
			}
		}
		return true
	})
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].Pos() < candidates[j].Pos() })
	for _, candidate := range candidates {
		if candidate.Pos() >= after {
			return candidate
		}
	}
	return nil
}
