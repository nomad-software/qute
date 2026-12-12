// Command qutegen generates the binding packages (qtcore, qtgui, qtwidgets,
// qtopengl, qtopenglwidgets, qtsvg, qtsvgwidgets, qtmultimedia,
// qtmultimediawidgets, qtwebenginecore, qtwebenginewidgets), their ownership tests and COVERAGE.md from the
// checked-in IR (spec/ir) and the class and ownership specs (spec/classes,
// spec/overlays). It needs neither Qt nor libclang.
//
//	go run ./cmd/qutegen -root .
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	root := flag.String("root", ".", "repository root")
	cOut := flag.String("c-out", "", "if set, emit standalone C11/C++ shims into this directory")
	lumenOut := flag.String("lumen-out", "", "if set, emit Lumen bindings into this directory")
	onlyMods := flag.String("modules", "", "optional comma-separated module filter for -c-out/-lumen-out")
	flag.Parse()
	if *cOut != "" || *lumenOut != "" {
		if err := runExternal(*root, *cOut, *lumenOut, *onlyMods); err != nil {
			fmt.Fprintln(os.Stderr, "qutegen:", err)
			os.Exit(1)
		}
		return
	}
	if err := run(*root); err != nil {
		fmt.Fprintln(os.Stderr, "qutegen:", err)
		os.Exit(1)
	}
}

func runExternal(root, cOut, lumenOut, onlyMods string) error {
	g, err := load(root)
	if err != nil {
		return err
	}
	mods := g.modules
	if onlyMods != "" {
		want := map[string]bool{}
		for _, p := range strings.Split(onlyMods, ",") {
			p = strings.TrimSpace(p)
			if p != "" {
				want[p] = true
			}
		}
		var filtered []*Module
		for _, m := range g.modules {
			if want[m.Pkg] || want[m.Name] {
				filtered = append(filtered, m)
			}
		}
		if len(filtered) == 0 {
			return fmt.Errorf("no modules matched %q", onlyMods)
		}
		mods = filtered
	}
	if cOut != "" {
		if err := g.emitAllC(cOut, mods); err != nil {
			return err
		}
		fmt.Printf("qutegen: emitted C shims for %d module(s) to %s\n", len(mods), cOut)
	}
	if lumenOut != "" {
		if err := g.emitAllLumen(lumenOut, mods); err != nil {
			return err
		}
		fmt.Printf("qutegen: emitted Lumen bindings for %d module(s) to %s\n", len(mods), lumenOut)
	}
	return nil
}

func run(root string) error {
	g, err := load(root)
	if err != nil {
		return err
	}
	for _, m := range g.modules {
		if err := g.emitModule(m); err != nil {
			return err
		}
	}
	if err := g.writeReport(filepath.Join(root, "COVERAGE.md")); err != nil {
		return err
	}
	for _, w := range g.report.warnings {
		fmt.Fprintln(os.Stderr, "warning:", w)
	}
	n := 0
	for _, m := range g.modules {
		n += len(m.Classes)
	}
	fmt.Printf("qutegen: %d classes in %d packages\n", n, len(g.modules))
	return nil
}

// load reads the IR and specs and resolves every class, without writing
// anything.
func load(root string) (*Gen, error) {
	g := &Gen{root: root, byName: map[string]*Module{}, classes: map[string]*Class{},
		enums: map[string]*Enum{}, structs: map[string]*structDef{}, report: &Report{}}
	mods := []struct {
		name, pkg, pc string
		deps          []string
	}{
		{"QtCore", "qtcore", "Qt6Core", nil},
		{"QtGui", "qtgui", "Qt6Gui", []string{"QtCore"}},
		{"QtWidgets", "qtwidgets", "Qt6Widgets", []string{"QtCore", "QtGui"}},
		{"QtOpenGL", "qtopengl", "Qt6OpenGL", []string{"QtCore", "QtGui"}},
		{"QtOpenGLWidgets", "qtopenglwidgets", "Qt6OpenGLWidgets", []string{"QtCore", "QtGui", "QtWidgets", "QtOpenGL"}},
		{"QtSvg", "qtsvg", "Qt6Svg", []string{"QtCore", "QtGui"}},
		{"QtSvgWidgets", "qtsvgwidgets", "Qt6SvgWidgets", []string{"QtCore", "QtGui", "QtWidgets", "QtSvg"}},
		{"QtMultimedia", "qtmultimedia", "Qt6Multimedia", []string{"QtCore", "QtGui"}},
		{"QtMultimediaWidgets", "qtmultimediawidgets", "Qt6MultimediaWidgets", []string{"QtCore", "QtGui", "QtWidgets", "QtMultimedia"}},
		{"QtWebEngineCore", "qtwebenginecore", "Qt6WebEngineCore", []string{"QtCore", "QtGui"}},
		{"QtWebEngineWidgets", "qtwebenginewidgets", "Qt6WebEngineWidgets", []string{"QtCore", "QtGui", "QtWidgets", "QtWebEngineCore"}},
	}
	for _, md := range mods {
		ir, err := loadIR(filepath.Join(root, "spec", "ir", md.pkg+".json"))
		if err != nil {
			return nil, err
		}
		spec := &classSpec{}
		if err := loadYAML(filepath.Join(root, "spec", "classes", md.pkg+".yaml"), spec); err != nil {
			return nil, err
		}
		if spec.Module != md.name || spec.Package != md.pkg {
			return nil, fmt.Errorf("spec/classes/%s.yaml: module %q, package %q; want %q, %q",
				md.pkg, spec.Module, spec.Package, md.name, md.pkg)
		}
		ov := overlayFile{}
		if err := loadYAML(filepath.Join(root, "spec", "overlays", md.pkg+".yaml"), &ov); err != nil {
			return nil, err
		}
		m := &Module{Name: md.name, Pkg: md.pkg, ImportPath: modulePath + "/" + md.pkg, PkgConfig: md.pc,
			IR: ir, Spec: spec, Overlays: ov, Deps: depsOf(g, md.deps),
			imports: map[string]bool{}, pkgNames: map[string]string{}, usedOver: map[string]bool{}}
		if _, err := os.Stat(filepath.Join(root, md.pkg, "shim_manual.h")); err == nil {
			m.ShimManual = true
		}
		g.modules = append(g.modules, m)
		g.byName[md.name] = m
	}
	g.initStructs()
	if err := g.build(); err != nil {
		return nil, err
	}
	return g, nil
}

func depsOf(g *Gen, names []string) []*Module {
	var out []*Module
	for _, n := range names {
		out = append(out, g.byName[n])
	}
	return out
}
