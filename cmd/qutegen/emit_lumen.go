package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

// emitAllLumen writes the importable Lumen qt6 library modules into outDir
// (e.g. /mnt/data/Projects/lumen/lumen/libs/qt6). Hand-written rt.lm, mod.lm,
// and app.lm are not overwritten.
func (g *Gen) emitAllLumen(outDir string, mods []*Module) error {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	for _, m := range mods {
		if err := g.emitModuleLumen(m, outDir); err != nil {
			return err
		}
	}
	return nil
}

func (g *Gen) emitModuleLumen(m *Module, outDir string) error {
	// 1. Emit <pkg>_types.lm (structs, drop, upcasts, enum constants).
	var tb buf
	g.emitLumenTypes(m, &tb)
	if err := writeFile(filepath.Join(outDir, m.Pkg+"_types.lm"), tb.Bytes()); err != nil {
		return err
	}

	// 2. Emit <pkg>/ directory with mod.lm + one .lm file per class.
	modDir := filepath.Join(outDir, m.Pkg)
	if err := os.MkdirAll(modDir, 0o755); err != nil {
		return err
	}
	var mb buf
	mb.p("// Generated Qt6 %s module for Lumen.", m.Name)
	mb.p("// Import types/enums from `qt6.%s_types` and individual classes from `qt6.%s.<class_lower>`.", m.Pkg, m.Pkg)
	mb.p("import qt6.%s_types;", m.Pkg)
	mb.p("")
	mb.p("pub func moduleName() -> str {")
	mb.p("    return %q;", m.Name)
	mb.p("}")
	if err := writeFile(filepath.Join(modDir, "mod.lm"), mb.Bytes()); err != nil {
		return err
	}

	for _, c := range m.Classes {
		if c.Opts.EnumsOnly {
			continue
		}
		var cb buf
		g.emitLumenClass(m, c, &cb)
		fname := strings.ToLower(c.Name) + ".lm"
		if err := writeFile(filepath.Join(modDir, fname), cb.Bytes()); err != nil {
			return err
		}
	}
	return nil
}

var lumenKeywords = map[string]bool{
	"import": true, "pub": true, "func": true, "struct": true, "enum": true,
	"interface": true, "impl": true, "type": true, "const": true, "extern": true,
	"export": true, "let": true, "var": true, "in": true, "inout": true,
	"own": true, "self": true, "Self": true, "return": true, "break": true,
	"continue": true, "if": true, "else": true, "match": true, "while": true,
	"for": true, "scope": true, "spawn": true, "unsafe": true, "true": true,
	"false": true, "as": true, "cast": true, "panic": true, "dispose": true,
	"drop": true, "void": true, "bool": true, "char": true, "str": true,
	"cstr": true, "i8": true, "i16": true, "i32": true, "i64": true,
	"isize": true, "u8": true, "u16": true, "u32": true, "u64": true,
	"usize": true, "f32": true, "f64": true, "null": true, "nil": true,
	"Option": true, "Result": true, "Some": true, "None": true, "Ok": true, "Err": true,
	"List": true, "String": true,
}

var lumenReservedLocals = map[string]bool{
	"rt": true, "ptr": true, "ffi": true, "raw": true, "res": true, "self_raw": true,
	"out": true, "buf": true, "lens": true, "arr": true, "keys": true, "vals": true,
	"qtcore_types": true, "qtgui_types": true, "qtwidgets_types": true,
	"qtopengl_types": true, "qtopenglwidgets_types": true, "qtsvg_types": true,
	"qtsvgwidgets_types": true, "qtmultimedia_types": true, "qtmultimediawidgets_types": true,
	"qtwebenginecore_types": true, "qtwebenginewidgets_types": true,
}

func lmLowerCamel(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	// Keep leading acronym lowercased cleanly: QWidget -> qWidget, GLVersion -> glVersion, SetText -> setText
	i := 0
	for i < len(r) && unicode.IsUpper(r[i]) {
		if i > 0 && i+1 < len(r) && unicode.IsLower(r[i+1]) {
			break
		}
		r[i] = unicode.ToLower(r[i])
		i++
	}
	return string(r)
}

func lmFnIdent(s string) string {
	s = lmLowerCamel(s)
	if s == "" || lumenKeywords[s] {
		return s + "_"
	}
	return s
}

func lmCtorName(className, goName string) string {
	if rest, ok := strings.CutPrefix(goName, "New"+className); ok {
		return "new" + rest
	}
	return goName
}

func lmStaticName(className, goName string) string {
	if rest, ok := strings.CutPrefix(goName, className); ok && rest != "" {
		return rest
	}
	return goName
}

func lmParamIdent(s string, idx int) string {
	if s == "" {
		return fmt.Sprintf("a%d", idx)
	}
	if lumenKeywords[s] || lumenReservedLocals[s] {
		return s + "_"
	}
	return s
}

func lmPrimType(c string) string {
	switch c {
	case "bool":
		return "bool"
	case "int":
		return "i32"
	case "unsigned int":
		return "u32"
	case "short":
		return "i16"
	case "unsigned short":
		return "u16"
	case "long", "long long":
		return "i64"
	case "unsigned long", "unsigned long long":
		return "u64"
	case "signed char":
		return "i8"
	case "unsigned char", "char":
		return "u8"
	case "float":
		return "f32"
	case "double":
		return "f64"
	}
	return "i32"
}

func lmZeroExpr(lmT string) string {
	switch lmT {
	case "bool":
		return "false"
	case "i8":
		return "0i8"
	case "u8":
		return "0u8"
	case "i16":
		return "0i16"
	case "u16":
		return "0u16"
	case "i32":
		return "0i32"
	case "u32":
		return "0u32"
	case "i64":
		return "0i64"
	case "u64":
		return "0u64"
	case "isize":
		return "0isize"
	case "usize":
		return "0usize"
	case "f32":
		return "0.0f32"
	case "f64":
		return "0.0"
	case "*inout void":
		return "rt.nullVoid()"
	case "*const u8":
		return "rt.nullConstU8()"
	case "rt.Qt6cStr":
		return "rt.Qt6cStr { data: unsafe(cast!(*inout u8)(0usize)), len: 0isize }"
	case "rt.Qt6cList":
		return "rt.Qt6cList { data: rt.nullVoid(), len: 0isize }"
	case "rt.Qt6cMap":
		return "rt.Qt6cMap { keys: rt.Qt6cList { data: rt.nullVoid(), len: 0isize }, values: rt.Qt6cList { data: rt.nullVoid(), len: 0isize } }"
	case "rt.QPoint":
		return "rt.QPoint { x: 0, y: 0 }"
	case "rt.QPointF":
		return "rt.QPointF { x: 0.0, y: 0.0 }"
	case "rt.QSize":
		return "rt.QSize { width: 0, height: 0 }"
	case "rt.QSizeF":
		return "rt.QSizeF { width: 0.0, height: 0.0 }"
	case "rt.QRect":
		return "rt.QRect { x: 0, y: 0, width: 0, height: 0 }"
	case "rt.QRectF":
		return "rt.QRectF { x: 0.0, y: 0.0, width: 0.0, height: 0.0 }"
	case "rt.QMargins":
		return "rt.QMargins { left: 0, top: 0, right: 0, bottom: 0 }"
	case "rt.QMarginsF":
		return "rt.QMarginsF { left: 0.0, top: 0.0, right: 0.0, bottom: 0.0 }"
	case "rt.QColor":
		return "rt.QColor { r: 0u8, g: 0u8, b: 0u8, a: 0u8 }"
	}
	return "0i32"
}

func lmValueHasDtor(c *Class) bool {
	return c.Kind == KindValue && c.HasDtor && (c.IR.Dtor == nil || c.IR.Dtor.Access == "public")
}

func lmPlainHasDtor(c *Class) bool {
	return c.Kind == KindPlain && c.HasDtor && (c.IR.Dtor == nil || c.IR.Dtor.Access == "public")
}

func lmTypeMod(m *Module) string {
	return m.Pkg + "_types"
}

// ---- <pkg>_types.lm --------------------------------------------------------

func (g *Gen) emitLumenTypes(m *Module, b *buf) {
	b.p("// Code generated by qutegen -lumen-out from spec/ and spec/ir/. DO NOT EDIT.")
	b.p("// Handle structs, owned value types (+ drop), primary-base upcasts, and enums for %s.\n", m.Name)

	// Collect all transitive dep modules referenced by primary ancestors.
	depSet := map[string]bool{}
	for _, c := range m.Classes {
		if c.Opts.EnumsOnly {
			continue
		}
		for a := c.Base; a != nil; a = a.Base {
			if a.Module != m {
				depSet[a.Module.Pkg] = true
			}
		}
	}
	var deps []string
	for p := range depSet {
		deps = append(deps, p)
	}
	sort.Strings(deps)

	b.p("import qt6.rt;")
	for _, d := range deps {
		b.p("import qt6.%s_types;", d)
	}
	b.p("")

	// Re-export POD structs owned by this module (QtCore / QtGui).
	for _, s := range g.structList() {
		if s.module == m {
			b.p("pub type %s = rt.%s;", s.name, s.name)
		}
	}
	b.p("")

	// Extern C delete/clone declarations for KindValue classes in this module.
	var extLines []string
	for _, c := range m.Classes {
		if c.Opts.EnumsOnly || c.Kind != KindValue {
			continue
		}
		if lmValueHasDtor(c) {
			extLines = append(extLines, fmt.Sprintf("    func qt6c_%s_delete(self: *inout void);", c.Name))
		}
		if !c.Sliced {
			extLines = append(extLines, fmt.Sprintf("    func qt6c_%s_clone(self: *const void) -> *inout void;", c.Name))
		}
	}
	if len(extLines) > 0 {
		b.p("extern \"C\" {")
		for _, l := range extLines {
			b.p("%s", l)
		}
		b.p("}\n")
	}

	claimed := map[string]bool{}
	for _, s := range g.structList() {
		if s.module == m {
			claimed[s.name] = true
		}
	}

	for _, c := range m.Classes {
		if c.Opts.EnumsOnly {
			continue
		}
		claimed[c.Name] = true
		if c.Kind == KindValue {
			b.p("pub struct %s {", c.Name)
			b.p("    pub raw: *inout void,")
			b.p("}")
			if lmValueHasDtor(c) {
				b.p("func drop(self: inout %s) {", c.Name)
				b.p("    if unsafe(cast!(usize)(self.raw) != 0usize) {")
				b.p("        unsafe(qt6c_%s_delete(self.raw));", c.Name)
				b.p("        self.raw = rt.nullVoid();")
				b.p("    }")
				b.p("}")
			}
			b.p("pub func isNull(self: in %s) -> bool {", c.Name)
			b.p("    return unsafe(cast!(usize)(self.raw) == 0usize);")
			b.p("}")
			if !c.Sliced {
				b.p("pub func clone(self: in %s) -> %s {", c.Name, c.Name)
				b.p("    return %s { raw: unsafe(qt6c_%s_clone(unsafe(cast!(*const void)(self.raw)))) };", c.Name, c.Name)
				b.p("}")
			}
			b.p("")
		} else {
			b.p("pub struct %s {", c.Name)
			b.p("    pub h: rt.Handle,")
			b.p("}")
			b.p("pub func %s.null() -> %s {", c.Name, c.Name)
			b.p("    return %s { h: rt.nullHandle() };", c.Name)
			b.p("}")
			b.p("pub func isNull(self: %s) -> bool {", c.Name)
			b.p("    return rt.isNull(self.h);")
			b.p("}")
			b.p("pub func isAlive(self: %s) -> bool {", c.Name)
			b.p("    return rt.isAlive(self.h);")
			b.p("}")
			for a := c.Base; a != nil; a = a.Base {
				targetT := a.Name
				if a.Module != m {
					targetT = lmTypeMod(a.Module) + "." + a.Name
				}
				b.p("pub func as%s(self: %s) -> %s {", a.Name, c.Name, targetT)
				b.p("    return %s { h: self.h };", targetT)
				b.p("}")
			}
			b.p("")
		}
	}

	// Enum constants
	for _, e := range m.Enums {
		valPrefix := ""
		if i := strings.LastIndex(e.cpp, "::"); i >= 0 {
			scope := e.cpp[:i]
			if scope != "Qt" {
				valPrefix = strings.ReplaceAll(scope, "::", "")
			}
		}
		if e.ir.Scoped {
			valPrefix += e.ir.Name
		}
		for _, v := range e.ir.Values {
			n := valPrefix + v.Name
			if claimed[n] || lumenKeywords[n] {
				n = valPrefix + e.ir.Name + v.Name
				if claimed[n] || lumenKeywords[n] {
					n = "E_" + n
					if claimed[n] {
						continue
					}
				}
			}
			claimed[n] = true
			if v.Value == -9223372036854775808 {
				b.p("pub const %s: i64 = -9223372036854775807i64 - 1i64;", n)
			} else {
				b.p("pub const %s: i64 = %di64;", n, v.Value)
			}
		}
	}
	if len(m.IR.GLConstants) > 0 {
		keys := make([]string, 0, len(m.IR.GLConstants))
		for k := range m.IR.GLConstants {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if claimed[k] {
				continue
			}
			claimed[k] = true
			b.p("pub const %s: u64 = %du64;", k, m.IR.GLConstants[k])
		}
	}
}

// ---- <pkg>/<class_lower>.lm ------------------------------------------------

type lmClassCtx struct {
	g             *Gen
	m             *Module
	c             *Class
	typeDeps      map[string]bool
	needPtr       bool
	needFfi       bool
	externs       []string
	extSeen       map[string]bool
	usedFns       map[string]bool
	usedStaticFns map[string]bool
	body          buf
}

func (lc *lmClassCtx) refClass(cls *Class) string {
	lc.typeDeps[cls.Module.Pkg] = true
	return lmTypeMod(cls.Module) + "." + cls.Name
}

func (lc *lmClassCtx) addExtern(sig string, name string) {
	if lc.extSeen[name] {
		return
	}
	lc.extSeen[name] = true
	lc.externs = append(lc.externs, "    "+sig)
}

func (lc *lmClassCtx) claimFn(base string) string {
	name := lmFnIdent(base)
	if !lc.usedFns[name] {
		lc.usedFns[name] = true
		return name
	}
	for i := 2; ; i++ {
		cand := fmt.Sprintf("%s%d", name, i)
		if !lc.usedFns[cand] {
			lc.usedFns[cand] = true
			return cand
		}
	}
}

func (lc *lmClassCtx) claimStaticFn(base string) string {
	name := lmFnIdent(base)
	if !lc.usedStaticFns[name] {
		lc.usedStaticFns[name] = true
		return name
	}
	for i := 2; ; i++ {
		cand := fmt.Sprintf("%s%d", name, i)
		if !lc.usedStaticFns[cand] {
			lc.usedStaticFns[cand] = true
			return cand
		}
	}
}

// lmExtType returns the Lumen type used in extern "C" declarations for a single C value.
func (lc *lmClassCtx) lmExtType(c *conv) string {
	switch c.k {
	case kPrim:
		return lmPrimType(c.prim.c)
	case kEnum, kFlags, kDur, kTime:
		return "i64"
	case kChar:
		return "u32"
	case kString, kBytes, kPath:
		return "rt.Qt6cStr"
	case kStrList, kList:
		return "rt.Qt6cList"
	case kMap:
		return "rt.Qt6cMap"
	case kStruct:
		return "rt." + c.st.name
	case kValue, kObj, kRaw, kOpt:
		return "*inout void"
	case kCStr:
		return "*const u8"
	case kStrArray:
		return "*const void"
	case kVoid, kSelf:
		return "void"
	}
	return "*inout void"
}

func (lc *lmClassCtx) lmCbExtFnType(params []*conv, ret *conv, withSelf bool, outMask []bool) string {
	var ps []string
	if withSelf {
		ps = append(ps, "*inout void")
	}
	for i, p := range params {
		if i < len(outMask) && outMask[i] {
			ps = append(ps, "*inout "+lc.lmExtType(p))
		} else {
			ps = append(ps, lc.lmExtType(p))
		}
	}
	ps = append(ps, "*inout void")
	r := ""
	if ret != nil && ret.k != kVoid {
		r = " -> " + lc.lmExtType(ret)
	}
	return fmt.Sprintf("func(%s)%s", strings.Join(ps, ", "), r)
}

func (lc *lmClassCtx) lmExtParamsForMethod(mm *Method, self bool) []string {
	var ps []string
	if self {
		ps = append(ps, "self: *inout void")
	}
	for _, p := range mm.Params {
		switch {
		case p.Out:
			ps = append(ps, fmt.Sprintf("%s_out: *inout %s", p.CName, lc.lmExtType(p.T)))
		case p.InOut:
			ps = append(ps, lc.lmExtParamForConv(p.T, p.CName)...)
			ps = append(ps, fmt.Sprintf("%s_out: *inout %s", p.CName, lc.lmExtType(p.T)))
		default:
			ps = append(ps, lc.lmExtParamForConv(p.T, p.CName)...)
		}
	}
	for i, t := range mm.PairRet {
		ps = append(ps, fmt.Sprintf("r%d_out: *inout %s", i, lc.lmExtType(t)))
	}
	return ps
}

func (lc *lmClassCtx) lmExtParamForConv(c *conv, n string) []string {
	switch c.k {
	case kString, kBytes, kPath:
		return []string{n + ": *const u8", n + "_len: isize"}
	case kStrList:
		return []string{n + ": *const u8", n + "_lens: *const isize", n + "_n: isize"}
	case kList:
		return []string{n + ": *const void", n + "_n: isize"}
	case kMap:
		return []string{n + ": *const void", n + "_v: *const void", n + "_n: isize"}
	case kFunc:
		fnT := lc.lmCbExtFnType(c.fparams, c.elem, false, nil)
		return []string{n + ": " + fnT, n + "_ud: *inout void", n + "_destroy: func(*inout void)"}
	}
	return []string{n + ": " + lc.lmExtType(c)}
}

func (lc *lmClassCtx) lmExtRet(mm *Method) string {
	if mm.Ret == nil || mm.Ret.k == kVoid || mm.Ret.k == kSelf {
		return ""
	}
	return " -> " + lc.lmExtType(mm.Ret)
}

// lmPubType returns the public Lumen type for a value/return type.
func (lc *lmClassCtx) lmPubType(c *conv) string {
	switch c.k {
	case kPrim:
		return lmPrimType(c.prim.c)
	case kEnum, kFlags, kDur, kTime:
		return "i64"
	case kChar:
		return "u32"
	case kString, kPath:
		return "String"
	case kBytes:
		return "List!(u8)"
	case kStrList, kStrArray:
		return "List!(String)"
	case kStruct:
		return "rt." + c.st.name
	case kValue:
		return lc.refClass(c.cls)
	case kObj:
		return lc.refClass(c.cls)
	case kOpt:
		return lc.refClass(c.elem.cls)
	case kCStr:
		return "String"
	case kRaw:
		return "*inout void"
	case kList:
		return "List!(" + lc.lmPubType(c.elem) + ")"
	case kMap:
		return fmt.Sprintf("(List!(%s), List!(%s))", lc.lmPubType(c.key), lc.lmPubType(c.elem))
	}
	return "*inout void"
}

// lmPubParamDecls returns the Lumen parameter declaration(s) for a method parameter.
func (lc *lmClassCtx) lmPubParamDecls(p *Param, pname string) []string {
	if p.Out {
		return []string{fmt.Sprintf("%s: inout %s", pname, lc.lmPubType(p.T))}
	}
	if p.InOut {
		return []string{fmt.Sprintf("%s: inout %s", pname, lc.lmPubType(p.T))}
	}
	switch p.T.k {
	case kString, kPath:
		return []string{pname + ": in str"}
	case kBytes:
		return []string{pname + ": in [u8]"}
	case kStrList, kStrArray:
		return []string{pname + ": in [String]"}
	case kCStr:
		return []string{pname + ": cstr"}
	case kValue:
		return []string{pname + ": in " + lc.refClass(p.T.cls)}
	case kObj:
		return []string{pname + ": " + lc.refClass(p.T.cls)}
	case kList:
		return []string{pname + ": in [" + lc.lmPubType(p.T.elem) + "]"}
	case kMap:
		return []string{
			pname + "_keys: in [" + lc.lmPubType(p.T.key) + "]",
			pname + "_vals: in [" + lc.lmPubType(p.T.elem) + "]",
		}
	case kFunc:
		fnT := lc.lmCbExtFnType(p.T.fparams, p.T.elem, false, nil)
		return []string{
			pname + ": " + fnT,
			pname + "_ud: *inout void",
			pname + "_destroy: func(*inout void)",
		}
	default:
		return []string{pname + ": " + lc.lmPubType(p.T)}
	}
}

func (lc *lmClassCtx) emitArgPrep(p *Param, pname, ctx string) (pre []string, cArgs []string, post []string) {
	c := p.T
	if p.Out {
		et := lc.lmExtType(c)
		ov := "_o_" + pname
		pre = append(pre, fmt.Sprintf("var %s: %s = %s;", ov, et, lmZeroExpr(et)))
		cArgs = append(cArgs, fmt.Sprintf("unsafe(__addrOfMut!(%s)(%s))", et, ov))
		post = append(post, fmt.Sprintf("%s = %s;", pname, lc.lmFromCExpr(c, ov, p.Rule, "")))
		return
	}
	if p.InOut {
		// Pass input value + out pointer, then write back.
		inPre, inArgs, _ := lc.emitConvInArg(c, pname, ctx, true)
		pre = append(pre, inPre...)
		cArgs = append(cArgs, inArgs...)
		et := lc.lmExtType(c)
		ov := "_o_" + pname
		pre = append(pre, fmt.Sprintf("var %s: %s = %s;", ov, et, lmZeroExpr(et)))
		cArgs = append(cArgs, fmt.Sprintf("unsafe(__addrOfMut!(%s)(%s))", et, ov))
		post = append(post, fmt.Sprintf("%s = %s;", pname, lc.lmFromCExpr(c, ov, p.Rule, "")))
		return
	}
	inPre, inArgs, inPost := lc.emitConvInArg(c, pname, ctx, false)
	pre = append(pre, inPre...)
	cArgs = append(cArgs, inArgs...)
	post = append(post, inPost...)
	if c.k == kObj {
		if p.Rule == "transfer-to-cpp" {
			post = append(post, fmt.Sprintf("rt.markParented(%s.h);", pname))
		} else if p.Rule == "transfer-to-go" {
			post = append(post, fmt.Sprintf("rt.markOwned(%s.h);", pname))
		}
	}
	return
}

func (lc *lmClassCtx) emitConvInArg(c *conv, pname, ctx string, isInOut bool) (pre []string, cArgs []string, post []string) {
	switch c.k {
	case kPrim, kEnum, kFlags, kChar, kDur, kTime, kStruct, kRaw:
		cArgs = append(cArgs, pname)
	case kCStr:
		if isInOut {
			// InOut cstr is unlikely, fallback to strPtr
			cArgs = append(cArgs, fmt.Sprintf("rt.strPtr(%s)", pname))
		} else {
			cArgs = append(cArgs, pname+".ptr()")
		}
	case kString, kPath:
		cArgs = append(cArgs, fmt.Sprintf("rt.strPtr(%s)", pname), fmt.Sprintf("rt.strLen(%s)", pname))
	case kBytes:
		if isInOut {
			// pname is inout List!(u8)
			cArgs = append(cArgs, fmt.Sprintf("rt.bytesPtr(%s[0usize..%s.len()])", pname, pname), fmt.Sprintf("cast!(isize)(%s.len())", pname))
		} else {
			cArgs = append(cArgs, fmt.Sprintf("rt.bytesPtr(%s)", pname), fmt.Sprintf("rt.bytesLen(%s)", pname))
		}
	case kValue:
		cArgs = append(cArgs, pname+".raw")
	case kObj:
		cArgs = append(cArgs, fmt.Sprintf("rt.usePtrOrNull(%s.h, %q)", pname, ctx))
	case kStrList:
		bVar, lVar := "_sb_"+pname, "_sl_"+pname
		bpVar, lpVar := "_sbp_"+pname, "_slp_"+pname
		pre = append(pre,
			fmt.Sprintf("var %s = List.new!(u8)();", bVar),
			fmt.Sprintf("var %s = List.new!(isize)();", lVar),
		)
		if isInOut {
			pre = append(pre, fmt.Sprintf("rt.packStrList(%s[0usize..%s.len()], %s, %s);", pname, pname, bVar, lVar))
		} else {
			pre = append(pre, fmt.Sprintf("rt.packStrList(%s, %s, %s);", pname, bVar, lVar))
		}
		pre = append(pre,
			fmt.Sprintf("var %s = rt.nullConstU8();", bpVar),
			fmt.Sprintf("if %s.len() > 0usize { %s = unsafe(__slicePtr!(u8)(%s)); }", bVar, bpVar, bVar),
			fmt.Sprintf("var %s = unsafe(cast!(*const isize)(0usize));", lpVar),
			fmt.Sprintf("if %s.len() > 0usize { %s = unsafe(__slicePtr!(isize)(%s)); }", lVar, lpVar, lVar),
		)
		cArgs = append(cArgs, bpVar, lpVar, fmt.Sprintf("cast!(isize)(%s.len())", lVar))
	case kStrArray:
		lc.needFfi = true
		cVar, pVar := "_sa_"+pname, "_sap_"+pname
		pre = append(pre,
			fmt.Sprintf("var %s = List.new!(ffi.CString)();", cVar),
			fmt.Sprintf("var %s = List.new!(*const u8)();", pVar),
			fmt.Sprintf("for _i in 0usize..%s.len() {", pname),
			fmt.Sprintf("    let _cs = ffi.CString.new(%s[_i]).orPanic(\"interior NUL in string array\");", pname),
			fmt.Sprintf("    %s.push(_cs.asPtr());", pVar),
			fmt.Sprintf("    %s.push(_cs);", cVar),
			"}",
			fmt.Sprintf("%s.push(rt.nullConstU8());", pVar),
		)
		cArgs = append(cArgs, fmt.Sprintf("unsafe(cast!(*const void)(__slicePtr!(*const u8)(%s)))", pVar))
	case kList:
		sliceExpr := pname
		if isInOut {
			sliceExpr = fmt.Sprintf("%s[0usize..%s.len()]", pname, pname)
		}
		lPre, ptrExpr, lenExpr := lc.emitPackSlice(c.elem, sliceExpr, "_l_"+pname, ctx)
		pre = append(pre, lPre...)
		cArgs = append(cArgs, ptrExpr, lenExpr)
	case kMap:
		kPre, kPtr, kLen := lc.emitPackSlice(c.key, pname+"_keys", "_mk_"+pname, ctx)
		vPre, vPtr, _ := lc.emitPackSlice(c.elem, pname+"_vals", "_mv_"+pname, ctx)
		pre = append(pre, kPre...)
		pre = append(pre, vPre...)
		cArgs = append(cArgs, kPtr, vPtr, kLen)
	case kFunc:
		cArgs = append(cArgs, pname, pname+"_ud", pname+"_destroy")
	}
	return
}

func (lc *lmClassCtx) emitPackSlice(elem *conv, sliceExpr, prefix, ctx string) (pre []string, ptrExpr, lenExpr string) {
	pVar := prefix + "_p"
	lenExpr = fmt.Sprintf("cast!(isize)(%s.len())", sliceExpr)
	switch elem.k {
	case kPrim, kEnum, kFlags, kChar, kDur, kTime, kStruct, kRaw:
		et := lc.lmExtType(elem)
		pre = append(pre,
			fmt.Sprintf("var %s = rt.nullConstVoid();", pVar),
			fmt.Sprintf("if %s.len() > 0usize { %s = unsafe(cast!(*const void)(__slicePtr!(%s)(%s))); }", sliceExpr, pVar, et, sliceExpr),
		)
		ptrExpr = pVar
	case kObj:
		arr := prefix + "_a"
		pre = append(pre,
			fmt.Sprintf("var %s = List.withCap!(*inout void)(%s.len());", arr, sliceExpr),
			fmt.Sprintf("for _i in 0usize..%s.len() { %s.push(rt.usePtrOrNull(%s[_i].h, %q)); }", sliceExpr, arr, sliceExpr, ctx),
			fmt.Sprintf("var %s = rt.nullConstVoid();", pVar),
			fmt.Sprintf("if %s.len() > 0usize { %s = unsafe(cast!(*const void)(__slicePtr!(*inout void)(%s))); }", arr, pVar, arr),
		)
		ptrExpr = pVar
	case kValue:
		arr := prefix + "_a"
		pre = append(pre,
			fmt.Sprintf("var %s = List.withCap!(*inout void)(%s.len());", arr, sliceExpr),
			fmt.Sprintf("for _i in 0usize..%s.len() { %s.push(%s[_i].raw); }", sliceExpr, arr, sliceExpr),
			fmt.Sprintf("var %s = rt.nullConstVoid();", pVar),
			fmt.Sprintf("if %s.len() > 0usize { %s = unsafe(cast!(*const void)(__slicePtr!(*inout void)(%s))); }", arr, pVar, arr),
		)
		ptrExpr = pVar
	case kString, kPath:
		arr := prefix + "_a"
		pre = append(pre,
			fmt.Sprintf("var %s = List.withCap!(rt.Qt6cStr)(%s.len());", arr, sliceExpr),
			fmt.Sprintf("for _i in 0usize..%s.len() { %s.push(rt.Qt6cStr { data: unsafe(cast!(*inout u8)(rt.strPtr(%s[_i]))), len: rt.strLen(%s[_i]) }); }", sliceExpr, arr, sliceExpr, sliceExpr),
			fmt.Sprintf("var %s = rt.nullConstVoid();", pVar),
			fmt.Sprintf("if %s.len() > 0usize { %s = unsafe(cast!(*const void)(__slicePtr!(rt.Qt6cStr)(%s))); }", arr, pVar, arr),
		)
		ptrExpr = pVar
	case kBytes:
		arr := prefix + "_a"
		pre = append(pre,
			fmt.Sprintf("var %s = List.withCap!(rt.Qt6cStr)(%s.len());", arr, sliceExpr),
			fmt.Sprintf("for _i in 0usize..%s.len() { let _len = %s[_i].len(); %s.push(rt.Qt6cStr { data: unsafe(cast!(*inout u8)(rt.bytesPtr(%s[_i][0usize.._len]))), len: cast!(isize)(_len) }); }", sliceExpr, sliceExpr, arr, sliceExpr),
			fmt.Sprintf("var %s = rt.nullConstVoid();", pVar),
			fmt.Sprintf("if %s.len() > 0usize { %s = unsafe(cast!(*const void)(__slicePtr!(rt.Qt6cStr)(%s))); }", arr, pVar, arr),
		)
		ptrExpr = pVar
	default:
		pre = append(pre, fmt.Sprintf("var %s = rt.nullConstVoid();", pVar))
		ptrExpr = pVar
	}
	return
}

func (lc *lmClassCtx) lmFromCExpr(c *conv, expr, rule, selfExpr string) string {
	switch c.k {
	case kPrim, kEnum, kFlags, kChar, kDur, kTime, kStruct, kRaw:
		return expr
	case kCStr:
		return fmt.Sprintf("rt.cstrToString(%s)", expr)
	case kString, kPath:
		return fmt.Sprintf("rt.takeStr(%s)", expr)
	case kBytes:
		return fmt.Sprintf("rt.takeBytes(%s)", expr)
	case kStrList:
		return fmt.Sprintf("rt.takeStrList(%s)", expr)
	case kValue:
		return fmt.Sprintf("%s { raw: %s }", lc.refClass(c.cls), expr)
	case kOpt:
		return fmt.Sprintf("%s { raw: %s }", lc.refClass(c.elem.cls), expr)
	case kObj:
		wrapFn := "rt.wrapBorrowed"
		if rule == "transfer-to-go" {
			wrapFn = "rt.wrapOwned"
		}
		isQ := "false"
		if c.cls.QObject {
			isQ = "true"
		}
		return fmt.Sprintf("%s { h: %s(%s, %s) }", lc.refClass(c.cls), wrapFn, expr, isQ)
	case kSelf:
		return selfExpr
	}
	return expr
}

func (lc *lmClassCtx) emitUnpackListStmts(elem *conv, listExpr, outVar, rule string, depth int) []string {
	et := lc.lmExtType(elem)
	pt := lc.lmPubType(elem)
	arrV := fmt.Sprintf("_arr%d", depth)
	nV := fmt.Sprintf("_n%d", depth)
	iV := fmt.Sprintf("_i%d", depth)
	eV := fmt.Sprintf("_e%d", depth)
	var stmts []string
	stmts = append(stmts,
		fmt.Sprintf("var %s = List.new!(%s)();", outVar, pt),
		fmt.Sprintf("if %s.len > 0isize && unsafe(cast!(usize)(%s.data) != 0usize) {", listExpr, listExpr),
		fmt.Sprintf("    let %s = unsafe(cast!(*const %s)(%s.data));", arrV, et, listExpr),
		fmt.Sprintf("    let %s = cast!(usize)(%s.len);", nV, listExpr),
		fmt.Sprintf("    for %s in 0usize..%s {", iV, nV),
		fmt.Sprintf("        let %s = unsafe(*(%s.offset(cast!(isize)(%s))));", eV, arrV, iV),
	)
	if elem.k == kList {
		subV := fmt.Sprintf("_sub%d", depth+1)
		for _, sub := range lc.emitUnpackListStmts(elem.elem, eV, subV, rule, depth+1) {
			stmts = append(stmts, "        "+sub)
		}
		stmts = append(stmts, fmt.Sprintf("        %s.push(%s);", outVar, subV))
	} else {
		stmts = append(stmts, fmt.Sprintf("        %s.push(%s);", outVar, lc.lmFromCExpr(elem, eV, rule, "")))
	}
	stmts = append(stmts,
		"    }",
		"}",
		fmt.Sprintf("rt.freeList(%s);", listExpr),
	)
	return stmts
}

func (lc *lmClassCtx) emitLumenMethod(mm *Method, isCtor, isStatic, isSubCtor bool, cFuncName, customFnName string) {
	c := lc.c
	selfT := lc.refClass(c)
	isVal := c.Kind == KindValue

	// Extern declaration
	extParams := lc.lmExtParamsForMethod(mm, !isCtor && !isStatic && !isSubCtor)
	extRet := lc.lmExtRet(mm)
	if isCtor || isSubCtor {
		extRet = " -> *inout void"
	}
	lc.addExtern(fmt.Sprintf("func %s(%s)%s;", cFuncName, strings.Join(extParams, ", "), extRet), cFuncName)

	// Public function signature
	isQual := isCtor || isStatic || isSubCtor
	var fnName string
	switch {
	case isCtor || isSubCtor:
		fnName = lc.claimStaticFn(lmCtorName(c.Name, customFnName))
	case isStatic:
		fnName = lc.claimStaticFn(lmStaticName(c.Name, customFnName))
	default:
		fnName = lc.claimFn(customFnName)
	}
	var pubParams []string
	if !isQual {
		if isVal {
			if mm.IR.Const {
				pubParams = append(pubParams, "self: in "+selfT)
			} else {
				pubParams = append(pubParams, "self: inout "+selfT)
			}
		} else {
			pubParams = append(pubParams, "self: "+selfT)
		}
	}

	pNames := make([]string, len(mm.Params))
	usedP := map[string]bool{"self": true}
	for i, p := range mm.Params {
		pn := lmParamIdent(p.GoName, i)
		if usedP[pn] {
			pn = fmt.Sprintf("%s_%d", pn, i)
		}
		usedP[pn] = true
		pNames[i] = pn
		pubParams = append(pubParams, lc.lmPubParamDecls(p, pn)...)
	}

	pubRet := ""
	switch {
	case isCtor || isSubCtor:
		pubRet = " -> " + selfT
	case len(mm.PairRet) == 2:
		pubRet = fmt.Sprintf(" -> (%s, %s)", lc.lmPubType(mm.PairRet[0]), lc.lmPubType(mm.PairRet[1]))
	case mm.Ret == nil || mm.Ret.k == kVoid:
		pubRet = ""
	case mm.Ret.k == kSelf:
		if !isVal {
			pubRet = " -> " + selfT
		}
	default:
		pubRet = " -> " + lc.lmPubType(mm.Ret)
	}

	ctxName := c.Name + "." + fnName
	var pre, cArgs, post []string
	if !isCtor && !isStatic && !isSubCtor {
		if isVal {
			cArgs = append(cArgs, "self.raw")
		} else {
			pre = append(pre, fmt.Sprintf("let self_raw = rt.usePtr(self.h, %q);", ctxName))
			cArgs = append(cArgs, "self_raw")
		}
	}
	parentParam := ""
	for i, p := range mm.Params {
		pPre, pArgs, pPost := lc.emitArgPrep(p, pNames[i], ctxName)
		pre = append(pre, pPre...)
		cArgs = append(cArgs, pArgs...)
		post = append(post, pPost...)
		if (isCtor || isSubCtor) && p.Rule == "transfer-this" && p.T.k == kObj {
			parentParam = pNames[i]
		}
	}
	if len(mm.PairRet) == 2 {
		for i, t := range mm.PairRet {
			et := lc.lmExtType(t)
			pre = append(pre, fmt.Sprintf("var _pr%d: %s = %s;", i, et, lmZeroExpr(et)))
			cArgs = append(cArgs, fmt.Sprintf("unsafe(__addrOfMut!(%s)(_pr%d))", et, i))
		}
	}

	if isQual {
		lc.body.p("pub func %s.%s(%s)%s {", c.Name, fnName, strings.Join(pubParams, ", "), pubRet)
	} else {
		lc.body.p("pub func %s(%s)%s {", fnName, strings.Join(pubParams, ", "), pubRet)
	}
	for _, s := range pre {
		lc.body.p("    %s", s)
	}
	callExpr := fmt.Sprintf("unsafe(%s(%s))", cFuncName, strings.Join(cArgs, ", "))

	switch {
	case isCtor || isSubCtor:
		lc.body.p("    let raw = %s;", callExpr)
		for _, s := range post {
			lc.body.p("    %s", s)
		}
		if isVal {
			lc.body.p("    return %s { raw: raw };", selfT)
		} else {
			isQ := "false"
			if c.QObject {
				isQ = "true"
			}
			if parentParam != "" {
				lc.body.p("    if !rt.isNull(%s.h) {", parentParam)
				lc.body.p("        return %s { h: rt.wrapParented(raw, %s) };", selfT, isQ)
				lc.body.p("    }")
			}
			lc.body.p("    return %s { h: rt.wrapOwned(raw, %s) };", selfT, isQ)
		}
	case len(mm.PairRet) == 2:
		lc.body.p("    %s;", callExpr)
		for _, s := range post {
			lc.body.p("    %s", s)
		}
		lc.body.p("    return (%s, %s);",
			lc.lmFromCExpr(mm.PairRet[0], "_pr0", mm.RetRule, ""),
			lc.lmFromCExpr(mm.PairRet[1], "_pr1", mm.RetRule, ""))
	case mm.Ret == nil || mm.Ret.k == kVoid:
		lc.body.p("    %s;", callExpr)
		for _, s := range post {
			lc.body.p("    %s", s)
		}
	case mm.Ret.k == kSelf:
		lc.body.p("    %s;", callExpr)
		for _, s := range post {
			lc.body.p("    %s", s)
		}
		if !isVal {
			lc.body.p("    return self;")
		}
	case mm.Ret.k == kList:
		lc.body.p("    let res = %s;", callExpr)
		for _, s := range post {
			lc.body.p("    %s", s)
		}
		for _, s := range lc.emitUnpackListStmts(mm.Ret.elem, "res", "_out_list", mm.RetRule, 0) {
			lc.body.p("    %s", s)
		}
		lc.body.p("    return _out_list;")
	case mm.Ret.k == kMap:
		lc.body.p("    let res = %s;", callExpr)
		for _, s := range post {
			lc.body.p("    %s", s)
		}
		for _, s := range lc.emitUnpackListStmts(mm.Ret.key, "res.keys", "_out_k", mm.RetRule, 0) {
			lc.body.p("    %s", s)
		}
		for _, s := range lc.emitUnpackListStmts(mm.Ret.elem, "res.values", "_out_v", "transfer-to-go", 1) {
			lc.body.p("    %s", s)
		}
		lc.body.p("    return (_out_k, _out_v);")
	default:
		lc.body.p("    let res = %s;", callExpr)
		for _, s := range post {
			lc.body.p("    %s", s)
		}
		lc.body.p("    return %s;", lc.lmFromCExpr(mm.Ret, "res", mm.RetRule, "self"))
	}
	lc.body.p("}\n")
}

func (g *Gen) emitLumenClass(m *Module, c *Class, b *buf) {
	lc := &lmClassCtx{
		g:             g,
		m:             m,
		c:             c,
		typeDeps:      map[string]bool{m.Pkg: true},
		extSeen:       map[string]bool{},
		usedFns:       map[string]bool{},
		usedStaticFns: map[string]bool{},
	}
	selfT := lc.refClass(c)

	// Re-export the class struct type. Non-value handle classes inherit
	// <Class>.null() through this alias from <pkg>_types.lm.
	lc.body.p("pub type %s = %s;\n", c.Name, selfT)
	if c.Kind != KindValue {
		lc.usedStaticFns["null"] = true
	}

	// Delete helper for QObject / KindPlain
	if c.QObject {
		fn := lc.claimFn("delete")
		lc.body.p("pub func %s(self: %s) -> bool {", fn, selfT)
		lc.body.p("    return rt.deleteQObject(self.h);")
		lc.body.p("}\n")
	} else if lmPlainHasDtor(c) {
		delC := "qt6c_" + c.Name + "_delete"
		lc.addExtern(fmt.Sprintf("func %s(self: *inout void);", delC), delC)
		fn := lc.claimFn("delete")
		lc.body.p("func _deleteThunk(p: *inout void) {")
		lc.body.p("    unsafe(%s(p));", delC)
		lc.body.p("}")
		lc.body.p("pub func %s(self: %s) -> bool {", fn, selfT)
		lc.body.p("    return rt.deletePlain(self.h, _deleteThunk);")
		lc.body.p("}\n")
	}

	// Cast / downcast helpers
	if c.QObject {
		castC := "qt6c_" + c.Name + "_cast"
		lc.addExtern(fmt.Sprintf("func %s(obj: *inout void) -> *inout void;", castC), castC)
		qobjT := lc.refClass(g.classes["QObject"])
		fn := lc.claimStaticFn("castFromQObject")
		lc.body.p("pub func %s.%s(obj: %s) -> %s {", c.Name, fn, qobjT, selfT)
		lc.body.p("    let p = rt.usePtrOrNull(obj.h, %q);", c.Name+".castFromQObject")
		lc.body.p("    let raw = unsafe(%s(p));", castC)
		lc.body.p("    return %s { h: rt.wrapBorrowed(raw, true) };", selfT)
		lc.body.p("}\n")
	} else if c.Event && c.Base != nil {
		castC := "qt6c_" + c.Name + "_cast"
		lc.addExtern(fmt.Sprintf("func %s(obj: *inout void) -> *inout void;", castC), castC)
		qevT := lc.refClass(g.classes["QEvent"])
		fn := lc.claimStaticFn("castFromQEvent")
		lc.body.p("pub func %s.%s(obj: %s) -> %s {", c.Name, fn, qevT, selfT)
		lc.body.p("    let p = rt.usePtrOrNull(obj.h, %q);", c.Name+".castFromQEvent")
		lc.body.p("    let raw = unsafe(%s(p));", castC)
		lc.body.p("    return %s { h: rt.wrapBorrowed(raw, false) };", selfT)
		lc.body.p("}\n")
	} else if valueCast(c) {
		castC := "qt6c_" + c.Name + "_cast"
		lc.addExtern(fmt.Sprintf("func %s(obj: *inout void) -> *inout void;", castC), castC)
		rootT := lc.refClass(c.Root)
		fn := lc.claimStaticFn("castFrom" + c.Root.Name)
		lc.body.p("pub func %s.%s(obj: in %s) -> %s {", c.Name, fn, rootT, selfT)
		lc.body.p("    let raw = unsafe(%s(obj.raw));", castC)
		lc.body.p("    return %s { raw: raw };", selfT)
		lc.body.p("}\n")
	}

	// Secondary base upcasts
	for _, s := range c.Secondary {
		offC := fmt.Sprintf("qt6c_%s_offset_%s", c.Name, s.Name)
		lc.addExtern(fmt.Sprintf("func %s() -> isize;", offC), offC)
		secT := lc.refClass(s)
		fn := lc.claimFn("as" + s.Name)
		lc.body.p("pub func %s(self: %s) -> %s {", fn, selfT, secT)
		lc.body.p("    let p = rt.usePtr(self.h, %q);", c.Name+".as"+s.Name)
		lc.body.p("    let sp = rt.offsetPtr(p, unsafe(%s()));", offC)
		lc.body.p("    return %s { h: rt.wrapBorrowed(sp, false) };", secT)
		lc.body.p("}\n")
	}

	// Constructors
	for _, mm := range c.Ctors {
		lc.emitLumenMethod(mm, true, false, false, qt6cName(mm.CName), mm.GoName)
	}
	// Subclass constructors (for abstract / protected-ctor classes)
	if c.Opts.Subclass && c.Shim {
		for _, sc := range c.SubCtors {
			lc.emitLumenMethod(sc.M, false, false, true, qt6cName(sc.CName), sc.GoName)
		}
	}
	// Methods & statics
	for _, mm := range c.Methods {
		lc.emitLumenMethod(mm, false, false, false, qt6cName(mm.CName), mm.GoName)
	}
	for _, mm := range c.Statics {
		lc.emitLumenMethod(mm, false, true, false, qt6cName(mm.CName), mm.GoName)
	}

	// Signals
	for _, sg := range c.Signals {
		cFn := qt6cSignalName(sg)
		var fparams []*conv
		for _, p := range sg.Params {
			fparams = append(fparams, p.T)
		}
		cbT := lc.lmCbExtFnType(fparams, nil, false, nil)
		lc.addExtern(fmt.Sprintf("func %s(self: *inout void, cb: %s, ud: *inout void, destroy: func(*inout void)) -> *inout void;", cFn, cbT), cFn)
		sigStem := sg.GoName
		if !strings.HasPrefix(sigStem, "On") {
			sigStem = "On" + sigStem
		}
		fnName := lc.claimFn(sigStem)
		lc.body.p("pub func %s(self: %s, cb: %s, ud: *inout void, destroy: func(*inout void)) -> rt.Connection {", fnName, selfT, cbT)
		lc.body.p("    let self_raw = rt.usePtr(self.h, %q);", c.Name+"."+fnName)
		lc.body.p("    let conn = unsafe(%s(self_raw, cb, ud, destroy));", cFn)
		lc.body.p("    return rt.Connection { raw: conn };")
		lc.body.p("}\n")
	}

	// Virtual overrides + super callers
	if c.Opts.Subclass && c.Shim {
		stems := virtSlotNames(c)
		for i, v := range c.Virtuals {
			stem := stems[i]
			ovC := fmt.Sprintf("qt6c_%s_override_%s", c.Name, stem)
			var fparams []*conv
			var outMask []bool
			for _, p := range v.Params {
				fparams = append(fparams, p.T)
				outMask = append(outMask, p.Out || p.InOut)
			}
			cbT := lc.lmCbExtFnType(fparams, v.Ret, true, outMask)
			lc.addExtern(fmt.Sprintf("func %s(self: *inout void, cb: %s, ud: *inout void, destroy: func(*inout void));", ovC, cbT), ovC)
			ovFn := lc.claimFn("override" + stem)
			lc.body.p("pub func %s(self: %s, cb: %s, ud: *inout void, destroy: func(*inout void)) {", ovFn, selfT, cbT)
			lc.body.p("    let self_raw = rt.usePtr(self.h, %q);", c.Name+"."+ovFn)
			lc.body.p("    unsafe(%s(self_raw, cb, ud, destroy));", ovC)
			lc.body.p("}\n")
			if !v.IR.Pure {
				supC := fmt.Sprintf("qt6c_%s_super_%s", c.Name, stem)
				lc.emitLumenMethod(v, false, false, false, supC, "super"+stem)
			}
		}
	}

	// Assemble final file header + imports + externs + body.
	b.p("// Code generated by qutegen -lumen-out from spec/ and spec/ir/. DO NOT EDIT.")
	b.p("// Lumen bindings for %s (%s).\n", c.Name, m.Name)

	if lc.needFfi {
		b.p("import std.ffi;")
	}
	if lc.needPtr {
		b.p("import std.ptr;")
	}
	if lc.needFfi || lc.needPtr {
		b.p("")
	}
	var deps []string
	for p := range lc.typeDeps {
		deps = append(deps, p)
	}
	sort.Strings(deps)
	for _, d := range deps {
		b.p("import qt6.%s_types;", d)
	}
	b.p("import qt6.rt;\n")

	if len(lc.externs) > 0 {
		b.p("extern \"C\" {")
		for _, e := range lc.externs {
			b.p("%s", e)
		}
		b.p("}\n")
	}
	b.Write(lc.body.Bytes())
}
