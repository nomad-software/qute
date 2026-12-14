package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// ---- Unit tests for C and Lumen naming, type parity, and helpers -----------

func TestQt6cNameAndRewrite(t *testing.T) {
	if got := qt6cName("qute_QWidget_show"); got != "qt6c_QWidget_show" {
		t.Errorf("qt6cName(qute_QWidget_show) = %q, want qt6c_QWidget_show", got)
	}
	if got := qt6cName("QWidget_show"); got != "qt6c_QWidget_show" {
		t.Errorf("qt6cName(QWidget_show) = %q, want qt6c_QWidget_show", got)
	}
	if got := qt6cStructType("qute_rectf"); got != "qt6c_rectf" {
		t.Errorf("qt6cStructType(qute_rectf) = %q, want qt6c_rectf", got)
	}
	if got := qt6cRewriteOverlay("qute_helper(qute_foo($self))"); got != "qt6c_helper(qt6c_foo($self))" {
		t.Errorf("qt6cRewriteOverlay = %q", got)
	}
}

func TestExternalPrimParity(t *testing.T) {
	cases := []struct {
		raw, wantC, wantLm string
	}{
		{"bool", "bool", "bool"},
		{"int", "int32_t", "i32"},
		{"unsigned int", "uint32_t", "u32"},
		{"short", "int16_t", "i16"},
		{"unsigned short", "uint16_t", "u16"},
		{"long", "int64_t", "i64"},
		{"long long", "int64_t", "i64"},
		{"unsigned long", "uint64_t", "u64"},
		{"unsigned long long", "uint64_t", "u64"},
		{"signed char", "int8_t", "i8"},
		{"unsigned char", "uint8_t", "u8"},
		{"char", "uint8_t", "u8"},
		{"float", "float", "f32"},
		{"double", "double", "f64"},
	}
	for _, tc := range cases {
		if got := qt6cPrim(tc.raw); got != tc.wantC {
			t.Errorf("qt6cPrim(%q) = %q, want %q", tc.raw, got, tc.wantC)
		}
		if got := lmPrimType(tc.raw); got != tc.wantLm {
			t.Errorf("lmPrimType(%q) = %q, want %q", tc.raw, got, tc.wantLm)
		}
		if z := lmZeroExpr(tc.wantLm); z == "" {
			t.Errorf("lmZeroExpr(%q) returned empty", tc.wantLm)
		}
	}
	for _, st := range []string{
		"*inout void", "*const u8", "rt.Qt6cStr", "rt.Qt6cList", "rt.Qt6cMap",
		"rt.QPoint", "rt.QPointF", "rt.QSize", "rt.QSizeF", "rt.QRect", "rt.QRectF",
		"rt.QMargins", "rt.QMarginsF", "rt.QColor",
	} {
		if z := lmZeroExpr(st); z == "0i32" {
			t.Errorf("lmZeroExpr(%q) fell back to 0i32", st)
		}
	}
}

func TestLumenIdentifiers(t *testing.T) {
	camelCases := map[string]string{
		"":           "",
		"SetText":    "setText",
		"QWidget":    "qWidget",
		"GLVersion":  "glVersion",
		"URL":        "url",
		"X":          "x",
		"isVisible":  "isVisible",
		"HTMLParser": "htmlParser",
	}
	for in, want := range camelCases {
		if got := lmLowerCamel(in); got != want {
			t.Errorf("lmLowerCamel(%q) = %q, want %q", in, got, want)
		}
	}

	if got := lmFnIdent("Type"); got != "type_" {
		t.Errorf("lmFnIdent(Type) = %q, want type_", got)
	}
	if got := lmFnIdent("Match"); got != "match_" {
		t.Errorf("lmFnIdent(Match) = %q, want match_", got)
	}
	if got := lmFnIdent("Drop"); got != "drop_" {
		t.Errorf("lmFnIdent(Drop) = %q, want drop_", got)
	}
	if got := lmFnIdent("Show"); got != "show" {
		t.Errorf("lmFnIdent(Show) = %q, want show", got)
	}

	if got := lmParamIdent("", 3); got != "a3" {
		t.Errorf("lmParamIdent('', 3) = %q, want a3", got)
	}
	if got := lmParamIdent("in", 0); got != "in_" {
		t.Errorf("lmParamIdent('in', 0) = %q, want in_", got)
	}
	if got := lmParamIdent("self_raw", 1); got != "self_raw_" {
		t.Errorf("lmParamIdent('self_raw', 1) = %q, want self_raw_", got)
	}
	if got := lmParamIdent("qtcore_types", 2); got != "qtcore_types_" {
		t.Errorf("lmParamIdent('qtcore_types', 2) = %q, want qtcore_types_", got)
	}
	if got := lmParamIdent("width", 0); got != "width" {
		t.Errorf("lmParamIdent('width', 0) = %q, want width", got)
	}

	ctorCases := [][3]string{
		{"QPushButton", "NewQPushButton", "new"},
		{"QPushButton", "NewQPushButtonWithText", "newWithText"},
		{"QPushButton", "NewQPushButtonWith", "newWith"},
		{"QDateTime", "NewQDateTimeIn", "newIn"},
		{"QDir", "NewQDirFull", "newFull"},
	}
	for _, tc := range ctorCases {
		if got := lmFnIdent(lmCtorName(tc[0], tc[1])); got != tc[2] {
			t.Errorf("lmFnIdent(lmCtorName(%q, %q)) = %q, want %q", tc[0], tc[1], got, tc[2])
		}
	}

	staticCases := [][3]string{
		{"QApplication", "QApplicationExec", "exec"},
		{"QApplication", "QApplicationFontFor", "fontFor"},
		{"QDir", "QDirMatch", "match_"},
		{"QBitArray", "QBitArrayFromBits", "fromBits"},
	}
	for _, tc := range staticCases {
		if got := lmFnIdent(lmStaticName(tc[0], tc[1])); got != tc[2] {
			t.Errorf("lmFnIdent(lmStaticName(%q, %q)) = %q, want %q", tc[0], tc[1], got, tc[2])
		}
	}
}

func TestVirtSlotNames(t *testing.T) {
	c := &Class{
		Virtuals: []*Method{
			{GoName: "Event", VIndex: 0, IR: &irMethod{Name: "event"}},
			{GoName: "Event", VIndex: 4, IR: &irMethod{Name: "event"}},
			{GoName: "", VIndex: 7, IR: &irMethod{Name: "paintEvent"}},
		},
	}
	got := virtSlotNames(c)
	want := []string{"Event", "Event_4", "PaintEvent"}
	if len(got) != len(want) {
		t.Fatalf("virtSlotNames len = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("virtSlotNames[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

// ---- runExternal CLI / module filtering ------------------------------------

func TestRunExternalModuleFilter(t *testing.T) {
	root := filepath.Join("..", "..")
	cDir := t.TempDir()
	lmDir := t.TempDir()

	// Filter by mixed package name and Qt module name with whitespace.
	if err := runExternal(root, cDir, lmDir, " qtcore , QtSvg "); err != nil {
		t.Fatalf("runExternal failed: %v", err)
	}
	for _, want := range []string{
		filepath.Join(cDir, "include", "qt6c", "qt6c_common.h"),
		filepath.Join(cDir, "include", "qt6c", "qtcore.h"),
		filepath.Join(cDir, "src", "gen", "qtcore_gen.cpp"),
		filepath.Join(cDir, "include", "qt6c", "qtsvg.h"),
		filepath.Join(cDir, "src", "gen", "qtsvg_gen.cpp"),
		filepath.Join(lmDir, "qtcore_types.lm"),
		filepath.Join(lmDir, "qtcore", "mod.lm"),
		filepath.Join(lmDir, "qtcore", "qobject.lm"),
		filepath.Join(lmDir, "qtsvg_types.lm"),
		filepath.Join(lmDir, "qtsvg", "mod.lm"),
	} {
		if _, err := os.Stat(want); err != nil {
			t.Errorf("expected generated file %s: %v", want, err)
		}
	}
	// Unselected modules must not be emitted.
	for _, unwanted := range []string{
		filepath.Join(cDir, "include", "qt6c", "qtwidgets.h"),
		filepath.Join(lmDir, "qtwidgets_types.lm"),
	} {
		if _, err := os.Stat(unwanted); !os.IsNotExist(err) {
			t.Errorf("unexpected file emitted for filtered-out module: %s", unwanted)
		}
	}

	// Unknown module filter must error cleanly.
	if err := runExternal(root, t.TempDir(), "", "qtdoesnotexist"); err == nil {
		t.Error("runExternal with unknown module filter returned nil, want error")
	}
}

// ---- Full 11-module C + Lumen generation & cross-checking ------------------

func TestExternalGeneratorsFullSuite(t *testing.T) {
	g := gen(t)
	cDir := t.TempDir()
	lmDir := t.TempDir()

	if err := g.emitAllC(cDir, g.modules); err != nil {
		t.Fatalf("emitAllC failed: %v", err)
	}
	if err := g.emitAllLumen(lmDir, g.modules); err != nil {
		t.Fatalf("emitAllLumen failed: %v", err)
	}

	// Verify all expected output files exist.
	t.Run("OutputLayout", func(t *testing.T) {
		if _, err := os.Stat(filepath.Join(cDir, "include", "qt6c", "qt6c_common.h")); err != nil {
			t.Fatalf("missing qt6c_common.h: %v", err)
		}
		for _, m := range g.modules {
			for _, p := range []string{
				filepath.Join(cDir, "include", "qt6c", m.Pkg+".h"),
				filepath.Join(cDir, "src", "gen", m.Pkg+"_gen.cpp"),
				filepath.Join(lmDir, m.Pkg+"_types.lm"),
				filepath.Join(lmDir, m.Pkg, "mod.lm"),
			} {
				if _, err := os.Stat(p); err != nil {
					t.Errorf("missing generated file %s: %v", p, err)
				}
			}
			for _, c := range m.Classes {
				p := filepath.Join(lmDir, m.Pkg, strings.ToLower(c.Name)+".lm")
				_, err := os.Stat(p)
				if c.Opts.EnumsOnly {
					if !os.IsNotExist(err) {
						t.Errorf("EnumsOnly class %s unexpectedly emitted %s", c.Name, p)
					}
				} else if err != nil {
					t.Errorf("missing Lumen class file %s: %v", p, err)
				}
			}
		}
	})

	// Parse C headers once so both hygiene and ABI checks can reuse them.
	allCFuncs := map[string]cFuncSig{}
	allCTypedefs := map[string]cCbSig{}

	t.Run("CHeaderAndCppHygiene", func(t *testing.T) {
		commonBytes, err := os.ReadFile(filepath.Join(cDir, "include", "qt6c", "qt6c_common.h"))
		if err != nil {
			t.Fatal(err)
		}
		commonStr := string(commonBytes)
		for _, want := range []string{
			"#ifndef QT6C_COMMON_H",
			"typedef void (*qt6c_destroy_fn)(void *userdata);",
			"qt6c_str;",
			"qt6c_list;",
			"qt6c_map;",
			"qt6c_point;",
			"qt6c_color;",
			"qt6c_handle;",
		} {
			if !strings.Contains(commonStr, want) {
				t.Errorf("qt6c_common.h missing %q", want)
			}
		}

		quteLeak := regexp.MustCompile(`\bqute_[A-Za-z0-9_]+\b`)
		for _, m := range g.modules {
			hPath := filepath.Join(cDir, "include", "qt6c", m.Pkg+".h")
			cppPath := filepath.Join(cDir, "src", "gen", m.Pkg+"_gen.cpp")
			hBytes, err := os.ReadFile(hPath)
			if err != nil {
				t.Fatal(err)
			}
			cppBytes, err := os.ReadFile(cppPath)
			if err != nil {
				t.Fatal(err)
			}
			hStr := string(hBytes)
			cppStr := string(cppBytes)

			guard := "QT6C_" + strings.ToUpper(m.Pkg) + "_H"
			if !strings.Contains(hStr, "#ifndef "+guard) || !strings.Contains(hStr, "#define "+guard) {
				t.Errorf("%s.h missing include guard %s", m.Pkg, guard)
			}
			if !strings.Contains(hStr, `#include "qt6c_common.h"`) {
				t.Errorf("%s.h missing qt6c_common.h include", m.Pkg)
			}
			if !strings.Contains(cppStr, fmt.Sprintf(`#include "qt6c/%s.h"`, m.Pkg)) {
				t.Errorf("%s_gen.cpp missing module header include", m.Pkg)
			}
			if m.ShimManual {
				wantInc := fmt.Sprintf(`#include "%s_shim_manual.h"`, m.Pkg)
				if !strings.Contains(cppStr, wantInc) {
					t.Errorf("%s_gen.cpp missing manual shim include %s", m.Pkg, wantInc)
				}
			}

			if match := quteLeak.FindString(hStr); match != "" {
				t.Errorf("%s.h leaked qute symbol %q", m.Pkg, match)
			}
			if match := quteLeak.FindString(cppStr); match != "" {
				t.Errorf("%s_gen.cpp leaked qute symbol %q", m.Pkg, match)
			}

			modFuncs, modTypedefs, dupFuncs, dupTypedefs := parseCHeader(t, m.Pkg+".h", hStr)
			for _, d := range dupFuncs {
				t.Errorf("%s.h duplicate function declaration %q", m.Pkg, d)
			}
			for _, d := range dupTypedefs {
				t.Errorf("%s.h duplicate typedef %q", m.Pkg, d)
			}
			for name, td := range modTypedefs {
				if _, exists := allCTypedefs[name]; exists {
					t.Errorf("cross-module duplicate C typedef %q in %s.h", name, m.Pkg)
				}
				allCTypedefs[name] = td
			}
			for name, fn := range modFuncs {
				if _, exists := allCFuncs[name]; exists {
					t.Errorf("cross-module duplicate C function %q in %s.h", name, m.Pkg)
				}
				allCFuncs[name] = fn
			}

			// Every declared function in <pkg>.h must be defined in <pkg>_gen.cpp.
			cppDefs := parseCCppExternDefs(cppStr)
			for name := range modFuncs {
				if !cppDefs[name] {
					t.Errorf("%s.h declares %s but %s_gen.cpp does not define it", m.Pkg, name, m.Pkg)
				}
			}
			for name := range cppDefs {
				if _, ok := modFuncs[name]; !ok {
					t.Errorf("%s_gen.cpp defines extern C function %s missing from %s.h", m.Pkg, name, m.Pkg)
				}
			}
		}
	})

	// Cross-check every extern "C" declaration in Lumen against the C headers.
	t.Run("CLumenABISymbolContract", func(t *testing.T) {
		if len(allCFuncs) == 0 {
			t.Fatal("no C functions parsed from headers")
		}
		checked := 0
		for _, m := range g.modules {
			files := []string{filepath.Join(lmDir, m.Pkg+"_types.lm")}
			for _, c := range m.Classes {
				if !c.Opts.EnumsOnly {
					files = append(files, filepath.Join(lmDir, m.Pkg, strings.ToLower(c.Name)+".lm"))
				}
			}
			for _, path := range files {
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				extFuncs := parseLumenExternFuncs(t, path, string(data))
				for _, lf := range extFuncs {
					checked++
					cf, ok := allCFuncs[lf.name]
					if !ok {
						t.Errorf("%s declares extern C %q which does not exist in any C header", filepath.Base(path), lf.name)
						continue
					}
					wantRet := cTypeToLumenABI(t, cf.ret, allCTypedefs)
					if lf.ret != wantRet {
						t.Errorf("%s: extern %s return type = %q, C header (%q) expects %q",
							filepath.Base(path), lf.name, lf.ret, cf.ret, wantRet)
					}
					if len(lf.params) != len(cf.params) {
						t.Errorf("%s: extern %s has %d params, C header has %d\n  lumen: %v\n  c:     %v",
							filepath.Base(path), lf.name, len(lf.params), len(cf.params), lf.params, cf.params)
						continue
					}
					for i := range lf.params {
						wantP := cTypeToLumenABI(t, cf.params[i], allCTypedefs)
						if lf.params[i] != wantP {
							t.Errorf("%s: extern %s param %d = %q, C header (%q) expects %q",
								filepath.Base(path), lf.name, i, lf.params[i], cf.params[i], wantP)
						}
					}
				}
			}
		}
		if checked < 1000 {
			t.Errorf("expected to cross-check thousands of extern C functions, only checked %d", checked)
		}
	})

	// Lumen hygiene: no duplicate declarations, all referenced imports present, no qute_ leaks.
	t.Run("LumenFileHygiene", func(t *testing.T) {
		quteLeak := regexp.MustCompile(`\bqute_[A-Za-z0-9_]+\b`)
		pubDeclRe := regexp.MustCompile(`(?m)^pub (?:func|struct|type|const) ([A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)?)`)
		pubFuncRe := regexp.MustCompile(`(?m)^pub func ([A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)?)\(([^)]*)\)`)
		typesModRefRe := regexp.MustCompile(`\b(qt[a-z]+_types)\.`)
		importRe := regexp.MustCompile(`(?m)^import ([^;]+);`)

		for _, m := range g.modules {
			// Check <pkg>_types.lm
			typesPath := filepath.Join(lmDir, m.Pkg+"_types.lm")
			tb, err := os.ReadFile(typesPath)
			if err != nil {
				t.Fatal(err)
			}
			ts := string(tb)
			if match := quteLeak.FindString(ts); match != "" {
				t.Errorf("%s_types.lm leaked qute symbol %q", m.Pkg, match)
			}
			imports := map[string]bool{}
			for _, im := range importRe.FindAllStringSubmatch(ts, -1) {
				imports[im[1]] = true
			}
			for _, ref := range typesModRefRe.FindAllStringSubmatch(ts, -1) {
				want := "qt6." + ref[1]
				if !imports[want] {
					t.Errorf("%s_types.lm references %s without importing %s", m.Pkg, ref[1], want)
				}
			}
			// Types, constants, and top-level non-method functions shouldn't collide in _types.lm.
			seenTop := map[string]bool{}
			topItemRe := regexp.MustCompile(`(?m)^pub (?:struct|type|const) ([A-Za-z_][A-Za-z0-9_]*)`)
			for _, dm := range topItemRe.FindAllStringSubmatch(ts, -1) {
				if seenTop[dm[1]] {
					t.Errorf("%s_types.lm duplicate top-level type/const %q", m.Pkg, dm[1])
				}
				seenTop[dm[1]] = true
			}

			// Check every <pkg>/<class>.lm
			for _, c := range m.Classes {
				if c.Opts.EnumsOnly {
					continue
				}
				cPath := filepath.Join(lmDir, m.Pkg, strings.ToLower(c.Name)+".lm")
				cb, err := os.ReadFile(cPath)
				if err != nil {
					t.Fatal(err)
				}
				cs := string(cb)
				if match := quteLeak.FindString(cs); match != "" {
					t.Errorf("%s/%s.lm leaked qute symbol %q", m.Pkg, strings.ToLower(c.Name), match)
				}
				cImports := map[string]bool{}
				for _, im := range importRe.FindAllStringSubmatch(cs, -1) {
					cImports[im[1]] = true
				}
				if !cImports["qt6.rt"] {
					t.Errorf("%s/%s.lm missing import qt6.rt", m.Pkg, strings.ToLower(c.Name))
				}
				for _, ref := range typesModRefRe.FindAllStringSubmatch(cs, -1) {
					want := "qt6." + ref[1]
					if !cImports[want] {
						t.Errorf("%s/%s.lm references %s without importing %s", m.Pkg, strings.ToLower(c.Name), ref[1], want)
					}
				}
				if strings.Contains(cs, "ffi.") && !cImports["std.ffi"] {
					t.Errorf("%s/%s.lm uses ffi. without importing std.ffi", m.Pkg, strings.ToLower(c.Name))
				}
				seenFn := map[string]bool{}
				for _, dm := range pubDeclRe.FindAllStringSubmatch(cs, -1) {
					if seenFn[dm[1]] {
						t.Errorf("%s/%s.lm duplicate pub declaration %q", m.Pkg, strings.ToLower(c.Name), dm[1])
					}
					seenFn[dm[1]] = true
				}
				for _, fm := range pubFuncRe.FindAllStringSubmatch(cs, -1) {
					fnName, params := fm[1], strings.TrimSpace(fm[2])
					hasSelf := strings.HasPrefix(params, "self:")
					if owner, _, isQual := strings.Cut(fnName, "."); isQual {
						if owner != c.Name {
							t.Errorf("%s/%s.lm type-qualified func %q has wrong owner (want %s)", m.Pkg, strings.ToLower(c.Name), fnName, c.Name)
						}
						if hasSelf {
							t.Errorf("%s/%s.lm type-qualified func %q illegally declares self", m.Pkg, strings.ToLower(c.Name), fnName)
						}
					} else if !hasSelf {
						t.Errorf("%s/%s.lm flat func %q does not take self (should be type-qualified)", m.Pkg, strings.ToLower(c.Name), fnName)
					}
				}
			}
		}
	})
}

// ---- Targeted codegen shape tests ------------------------------------------

func TestCShimVirtualOverridesAndZeroCopy(t *testing.T) {
	g := gen(t)

	// QPushButton::initStyleOption takes a QStyleOptionButton * and must pass it in place (no copy).
	pb := class(t, "QPushButton")
	var shimBuf buf
	g.emitCShimClass(pb, &shimBuf)
	shim := shimBuf.String()
	idx := strings.Index(shim, "void initStyleOption(")
	if idx < 0 {
		t.Fatal("qt6c_QPushButton shim missing initStyleOption override")
	}
	end := strings.Index(shim[idx:], "\n\t}")
	body := shim[idx : idx+end]
	if strings.Contains(body, "new QStyleOptionButton") {
		t.Errorf("qt6c_QPushButton::initStyleOption unexpectedly copies option:\n%s", body)
	}
	if !strings.Contains(body, "static_cast<const void *>(a0)") {
		t.Errorf("qt6c_QPushButton::initStyleOption does not pass pointer in place:\n%s", body)
	}
	if !strings.Contains(shim, "qt6c_set_override(") || !strings.Contains(shim, "qt6c_super_") {
		t.Error("qt6c_QPushButton shim missing override installer or super trampoline")
	}

	// QProxyStyle::drawControl must not copy QStyleOption (would slice derived options).
	ps := class(t, "QProxyStyle")
	var psBuf buf
	g.emitCShimClass(ps, &psBuf)
	psShim := psBuf.String()
	idx = strings.Index(psShim, "void drawControl(")
	if idx < 0 {
		t.Fatal("qt6c_QProxyStyle shim missing drawControl override")
	}
	end = strings.Index(psShim[idx:], "\n\t}")
	psBody := psShim[idx : idx+end]
	if strings.Contains(psBody, "new QStyleOption") {
		t.Errorf("qt6c_QProxyStyle::drawControl copies QStyleOption:\n%s", psBody)
	}
}

func TestCThreadGuardAndReentrant(t *testing.T) {
	g := gen(t)

	// QRegularExpression is Reentrant: its delete/clone/methods should omit qt6c_gui_only().
	var coreCpp buf
	g.emitCCppBody(g.byName["QtCore"], &coreCpp)
	coreStr := coreCpp.String()
	for _, fn := range []string{
		"void qt6c_QRegularExpression_delete(void *self) {",
		"void * qt6c_QRegularExpression_clone(const void *self) {",
	} {
		idx := strings.Index(coreStr, fn)
		if idx < 0 {
			t.Fatalf("QtCore cpp missing %s", fn)
		}
		end := strings.Index(coreStr[idx:], "\n}")
		if strings.Contains(coreStr[idx:idx+end], "qt6c_gui_only()") {
			t.Errorf("reentrant %s should not call qt6c_gui_only():\n%s", fn, coreStr[idx:idx+end])
		}
	}

	// QWidget is GUI-thread only: its methods must call qt6c_gui_only().
	var wCpp buf
	g.emitCCppBody(g.byName["QtWidgets"], &wCpp)
	wStr := wCpp.String()
	btnIdx := strings.Index(wStr, "void qt6c_QWidget_show(void *self) {")
	if btnIdx < 0 {
		t.Fatal("QtWidgets cpp missing qt6c_QWidget_show")
	}
	btnEnd := strings.Index(wStr[btnIdx:], "\n}")
	if !strings.Contains(wStr[btnIdx:btnIdx+btnEnd], "qt6c_gui_only()") {
		t.Errorf("GUI-thread QWidget_show missing qt6c_gui_only():\n%s", wStr[btnIdx:btnIdx+btnEnd])
	}
}

func TestCLumenLifecycleAndCasts(t *testing.T) {
	g := gen(t)

	// KindValue (not sliced): QFont has delete + clone in C and drop + clone in Lumen _types.lm.
	var guiH buf
	g.emitCHeader(g.byName["QtGui"], &guiH)
	guiHStr := guiH.String()
	if !strings.Contains(guiHStr, "void qt6c_QFont_delete(void *self);") {
		t.Error("qtgui.h missing qt6c_QFont_delete")
	}
	if !strings.Contains(guiHStr, "void * qt6c_QFont_clone(const void *self);") {
		t.Error("qtgui.h missing qt6c_QFont_clone")
	}

	var guiTypes buf
	g.emitLumenTypes(g.byName["QtGui"], &guiTypes)
	guiTypesStr := guiTypes.String()
	if !strings.Contains(guiTypesStr, "func drop(self: inout QFont)") {
		t.Error("qtgui_types.lm missing drop for QFont")
	}
	if !strings.Contains(guiTypesStr, "pub func clone(self: in QFont) -> QFont") {
		t.Error("qtgui_types.lm missing clone for QFont")
	}

	// Sliced KindValue: QStyleOption must not emit clone in C or Lumen.
	var wH buf
	g.emitCHeader(g.byName["QtWidgets"], &wH)
	wHStr := wH.String()
	if strings.Contains(wHStr, "qt6c_QStyleOption_clone(") {
		t.Error("qtwidgets.h unexpectedly emitted qt6c_QStyleOption_clone for sliced value class")
	}
	var wTypes buf
	g.emitLumenTypes(g.byName["QtWidgets"], &wTypes)
	wTypesStr := wTypes.String()
	if strings.Contains(wTypesStr, "pub func clone(self: in QStyleOption)") {
		t.Error("qtwidgets_types.lm unexpectedly emitted clone for sliced QStyleOption")
	}

	// Secondary base offset: QWidget -> QPaintDevice.
	if !strings.Contains(wHStr, "ptrdiff_t qt6c_QWidget_offset_QPaintDevice(void);") {
		t.Error("qtwidgets.h missing qt6c_QWidget_offset_QPaintDevice")
	}
	var wLm buf
	g.emitLumenClass(g.byName["QtWidgets"], class(t, "QWidget"), &wLm)
	if !strings.Contains(wLm.String(), "pub func asQPaintDevice(") {
		t.Error("qwidget.lm missing asQPaintDevice secondary upcast")
	}

	// QObject downcast + upcast + delete + virtual override + static ctors: QPushButton.
	if !strings.Contains(wTypesStr, "pub func QPushButton.null() -> QPushButton") {
		t.Error("qtwidgets_types.lm missing QPushButton.null static constructor")
	}
	if strings.Contains(wTypesStr, "pub func nullQPushButton(") {
		t.Error("qtwidgets_types.lm still emitted legacy nullQPushButton")
	}
	var pbLm buf
	g.emitLumenClass(g.byName["QtWidgets"], class(t, "QPushButton"), &pbLm)
	pbStr := pbLm.String()
	if strings.Contains(pbStr, "pub func null()") {
		t.Error("qpushbutton.lm should inherit QPushButton.null() via alias rather than emitting flat null()")
	}
	for _, want := range []string{
		"pub func delete(self: qtwidgets_types.QPushButton) -> bool",
		"pub func QPushButton.castFromQObject(obj: qtcore_types.QObject) -> qtwidgets_types.QPushButton",
		"pub func QPushButton.new(parent: qtwidgets_types.QWidget) -> qtwidgets_types.QPushButton",
		"pub func QPushButton.newWithText(",
		"pub func QPushButton.newWith(",
		"pub func overrideInitStyleOption(",
		"pub func superInitStyleOption(",
	} {
		if !strings.Contains(pbStr, want) {
			t.Errorf("qpushbutton.lm missing %q", want)
		}
	}
	// Static methods on handle and value classes (including keyword escaping).
	var appLm buf
	g.emitLumenClass(g.byName["QtWidgets"], class(t, "QApplication"), &appLm)
	if !strings.Contains(appLm.String(), "pub func QApplication.exec() -> i32") {
		t.Error("qapplication.lm missing QApplication.exec static method")
	}
	var dirLm buf
	g.emitLumenClass(g.byName["QtCore"], class(t, "QDir"), &dirLm)
	if !strings.Contains(dirLm.String(), "pub func QDir.match_(") {
		t.Error("qdir.lm missing QDir.match_ static method with keyword escaping")
	}
	// Signal binding on QAbstractButton.
	var abLm buf
	g.emitLumenClass(g.byName["QtWidgets"], class(t, "QAbstractButton"), &abLm)
	if !strings.Contains(abLm.String(), "pub func onClicked(") {
		t.Error("qabstractbutton.lm missing onClicked signal binder")
	}
	if !strings.Contains(wTypesStr, "pub func asQWidget(self: QPushButton) -> QWidget") {
		t.Error("qtwidgets_types.lm missing QPushButton.asQWidget upcast")
	}
	if !strings.Contains(wTypesStr, "pub func asQObject(self: QPushButton) -> qtcore_types.QObject") {
		t.Error("qtwidgets_types.lm missing QPushButton.asQObject transitive upcast")
	}

	// QEvent subclass downcast: QMouseEvent.
	var meLm buf
	g.emitLumenClass(g.byName["QtGui"], class(t, "QMouseEvent"), &meLm)
	if !strings.Contains(meLm.String(), "pub func QMouseEvent.castFromQEvent(obj: qtcore_types.QEvent) -> qtgui_types.QMouseEvent") {
		t.Error("qmouseevent.lm missing QMouseEvent.castFromQEvent")
	}
}

func TestCLumenSpecialShapes(t *testing.T) {
	g := gen(t)

	// In-out parameter: QStyle::polish(QPalette &).
	var stLm buf
	g.emitLumenClass(g.byName["QtWidgets"], class(t, "QStyle"), &stLm)
	stStr := stLm.String()
	if !strings.Contains(stStr, "inout qtgui_types.QPalette") || !strings.Contains(stStr, "__addrOfMut!") {
		t.Error("qstyle.lm missing inout QPalette / __addrOfMut! handling for polish(QPalette &)")
	}

	// Signal connection with userdata + destroy guard in C.
	var wCpp buf
	g.emitCCppBody(g.byName["QtWidgets"], &wCpp)
	if !strings.Contains(wCpp.String(), "std::make_shared<qt6c_cb_guard>(userdata, destroy)") {
		t.Error("QtWidgets cpp missing qt6c_cb_guard for signal connections")
	}

	// std::function callback parameter (kFunc): QWebEnginePage::RunJavaScriptFull.
	var webH, webCpp, webLm buf
	g.emitCHeader(g.byName["QtWebEngineCore"], &webH)
	g.emitCCppBody(g.byName["QtWebEngineCore"], &webCpp)
	g.emitLumenClass(g.byName["QtWebEngineCore"], class(t, "QWebEnginePage"), &webLm)
	if !strings.Contains(webH.String(), "qt6c_QWebEnginePage_runJavaScript_2_a2_cb") {
		t.Error("qtwebenginecore.h missing kFunc callback typedef for QWebEnginePage::RunJavaScriptFull")
	}
	if !strings.Contains(webCpp.String(), "if (a2_destroy) a2_destroy(a2_ud);") {
		t.Error("qtwebenginecore cpp missing null-callback destroy cleanup for kFunc")
	}
	if !strings.Contains(webLm.String(), "_destroy: func(*inout void)") {
		t.Error("qwebenginepage.lm missing callback destroy parameter")
	}

	// INT64_MIN enum constant formatting in both C and Lumen.
	fakeMod := &Module{
		Name: "QtFake",
		Pkg:  "qtfake",
		IR:   &irModule{},
		Enums: []*Enum{
			{
				cpp: "Qt::MinTest",
				ir: &irEnum{
					Name:   "MinTest",
					Scoped: true,
					Values: []irEnumValue{
						{Name: "MinVal", Value: -9223372036854775808},
						{Name: "PosVal", Value: 42},
					},
				},
			},
		},
	}
	var fh, fl buf
	g.emitCHeader(fakeMod, &fh)
	if !strings.Contains(fh.String(), "#define QT6C_MinTestMinVal INT64_MIN") {
		t.Errorf("C header did not format INT64_MIN safely:\n%s", fh.String())
	}
	if !strings.Contains(fh.String(), "#define QT6C_MinTestPosVal INT64_C(42)") {
		t.Errorf("C header did not format positive enum value:\n%s", fh.String())
	}
	g.emitLumenTypes(fakeMod, &fl)
	if !strings.Contains(fl.String(), "pub const MinTestMinVal: i64 = -9223372036854775807i64 - 1i64;") {
		t.Errorf("Lumen types did not format INT64_MIN safely:\n%s", fl.String())
	}

	// kStrArray argument marshaling must use ffi.CString.new (static constructor).
	lc := &lmClassCtx{
		g:             g,
		m:             g.byName["QtGui"],
		c:             class(t, "QPixmap"),
		typeDeps:      map[string]bool{"qtgui": true},
		extSeen:       map[string]bool{},
		usedFns:       map[string]bool{},
		usedStaticFns: map[string]bool{},
	}
	pre, _, _ := lc.emitConvInArg(&conv{k: kStrArray}, "xpm", "QPixmap.new", false)
	preJoined := strings.Join(pre, "\n")
	if !strings.Contains(preJoined, "ffi.CString.new(") {
		t.Errorf("kStrArray marshaling did not use ffi.CString.new:\n%s", preJoined)
	}
	if strings.Contains(preJoined, "ffi.cstringNew(") {
		t.Errorf("kStrArray marshaling still referenced removed ffi.cstringNew:\n%s", preJoined)
	}
}

// ---- Minimal parsers for the C <-> Lumen ABI cross-check -------------------

type cFuncSig struct {
	name   string
	ret    string
	params []string // raw C parameter types (variable names stripped)
}

type cCbSig struct {
	ret    string
	params []string
}

type lmFuncSig struct {
	name   string
	ret    string   // "" for void
	params []string // Lumen ABI parameter types
}

var (
	cTypedefFnRe = regexp.MustCompile(`^typedef (.+?) \(\*([A-Za-z_][A-Za-z0-9_]*)\)\((.*)\);$`)
	cFuncDeclRe  = regexp.MustCompile(`^([A-Za-z0-9_ *]+?)\b(qt6c_[A-Za-z0-9_]+)\((.*)\);$`)
	cppDefRe     = regexp.MustCompile(`(?m)^[A-Za-z0-9_ *]+?\b(qt6c_[A-Za-z0-9_]+)\([^)]*\)\s*\{`)
	lmExtFuncRe  = regexp.MustCompile(`^\s*func (qt6c_[A-Za-z0-9_]+)\((.*)\)(?:\s*->\s*(.+))?;$`)
)

func parseCHeader(t *testing.T, file, src string) (map[string]cFuncSig, map[string]cCbSig, []string, []string) {
	t.Helper()
	funcs := map[string]cFuncSig{}
	typedefs := map[string]cCbSig{}
	var dupFuncs, dupTypedefs []string

	for _, line := range strings.Split(src, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "#") || line == `extern "C" {` || line == "}" {
			continue
		}
		if m := cTypedefFnRe.FindStringSubmatch(line); m != nil {
			name := m[2]
			if _, exists := typedefs[name]; exists {
				dupTypedefs = append(dupTypedefs, name)
			}
			typedefs[name] = cCbSig{
				ret:    normCType(m[1]),
				params: parseCParamTypes(m[3]),
			}
			continue
		}
		if m := cFuncDeclRe.FindStringSubmatch(line); m != nil {
			name := m[2]
			if _, exists := funcs[name]; exists {
				dupFuncs = append(dupFuncs, name)
			}
			funcs[name] = cFuncSig{
				name:   name,
				ret:    normCType(m[1]),
				params: parseCParamTypes(m[3]),
			}
			continue
		}
		t.Errorf("%s: unrecognized C declaration line: %q", file, line)
	}
	return funcs, typedefs, dupFuncs, dupTypedefs
}

func parseCCppExternDefs(src string) map[string]bool {
	out := map[string]bool{}
	idx := strings.Index(src, `extern "C" {`)
	if idx < 0 {
		return out
	}
	for _, m := range cppDefRe.FindAllStringSubmatch(src[idx:], -1) {
		out[m[1]] = true
	}
	return out
}

func parseCParamTypes(paramList string) []string {
	paramList = strings.TrimSpace(paramList)
	if paramList == "" || paramList == "void" {
		return nil
	}
	parts := splitTopLevelBy(paramList, ',')
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		out = append(out, stripCParamName(p))
	}
	return out
}

func stripCParamName(param string) string {
	param = strings.TrimSpace(param)
	// Strip trailing identifier (e.g. "const char *a0" -> "const char *", "int32_t x" -> "int32_t", "void * *a0_out" -> "void **").
	i := len(param)
	for i > 0 && isIdentChar(param[i-1]) {
		i--
	}
	return normCType(param[:i])
}

func normCType(s string) string {
	s = strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	s = strings.ReplaceAll(s, " *", "*")
	s = strings.ReplaceAll(s, "* ", "*")
	return s
}

func isIdentChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

func parseLumenExternFuncs(t *testing.T, file, src string) []lmFuncSig {
	t.Helper()
	var out []lmFuncSig
	inExtern := false
	for _, line := range strings.Split(src, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == `extern "C" {` {
			inExtern = true
			continue
		}
		if inExtern && trimmed == "}" {
			inExtern = false
			continue
		}
		if !inExtern || trimmed == "" {
			continue
		}
		m := lmExtFuncRe.FindStringSubmatch(line)
		if m == nil {
			t.Errorf("%s: unrecognized Lumen extern line: %q", file, trimmed)
			continue
		}
		var params []string
		if pList := strings.TrimSpace(m[2]); pList != "" {
			for _, p := range splitTopLevelBy(pList, ',') {
				colon := strings.IndexByte(p, ':')
				if colon < 0 {
					t.Errorf("%s: extern param missing colon: %q", file, p)
					continue
				}
				params = append(params, strings.TrimSpace(p[colon+1:]))
			}
		}
		out = append(out, lmFuncSig{
			name:   m[1],
			ret:    strings.TrimSpace(m[3]),
			params: params,
		})
	}
	return out
}

func splitTopLevelBy(s string, sep byte) []string {
	var out []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case sep:
			if depth == 0 {
				out = append(out, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	if rest := strings.TrimSpace(s[start:]); rest != "" {
		out = append(out, rest)
	}
	return out
}

func cTypeToLumenABI(t *testing.T, ct string, typedefs map[string]cCbSig) string {
	t.Helper()
	switch ct {
	case "void":
		return ""
	case "bool":
		return "bool"
	case "int8_t":
		return "i8"
	case "uint8_t":
		return "u8"
	case "int16_t":
		return "i16"
	case "uint16_t":
		return "u16"
	case "int32_t":
		return "i32"
	case "uint32_t":
		return "u32"
	case "int64_t":
		return "i64"
	case "uint64_t":
		return "u64"
	case "ptrdiff_t":
		return "isize"
	case "size_t":
		return "usize"
	case "float":
		return "f32"
	case "double":
		return "f64"
	case "void*":
		return "*inout void"
	case "const void*":
		return "*const void"
	case "const char*":
		return "*const u8"
	case "const ptrdiff_t*":
		return "*const isize"
	case "qt6c_str":
		return "rt.Qt6cStr"
	case "qt6c_list":
		return "rt.Qt6cList"
	case "qt6c_map":
		return "rt.Qt6cMap"
	case "qt6c_point":
		return "rt.QPoint"
	case "qt6c_pointf":
		return "rt.QPointF"
	case "qt6c_size":
		return "rt.QSize"
	case "qt6c_sizef":
		return "rt.QSizeF"
	case "qt6c_rect":
		return "rt.QRect"
	case "qt6c_rectf":
		return "rt.QRectF"
	case "qt6c_margins":
		return "rt.QMargins"
	case "qt6c_marginsf":
		return "rt.QMarginsF"
	case "qt6c_color":
		return "rt.QColor"
	case "qt6c_destroy_fn":
		return "func(*inout void)"
	}
	if td, ok := typedefs[ct]; ok {
		ps := make([]string, len(td.params))
		for i, p := range td.params {
			ps[i] = cTypeToLumenABI(t, p, typedefs)
		}
		ret := cTypeToLumenABI(t, td.ret, typedefs)
		if ret != "" {
			return fmt.Sprintf("func(%s) -> %s", strings.Join(ps, ", "), ret)
		}
		return fmt.Sprintf("func(%s)", strings.Join(ps, ", "))
	}
	if strings.HasSuffix(ct, "*") {
		base := strings.TrimSuffix(ct, "*")
		if strings.HasPrefix(base, "const ") {
			return "*const " + cTypeToLumenABI(t, strings.TrimPrefix(base, "const "), typedefs)
		}
		return "*inout " + cTypeToLumenABI(t, base, typedefs)
	}
	t.Fatalf("unmapped C ABI type %q", ct)
	return ""
}
