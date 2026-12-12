package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// emitAllC writes standalone C11 headers and C++17 shims for the selected Qt
// modules into outDir (e.g. /mnt/data/Projects/c/qt6c).
func (g *Gen) emitAllC(outDir string, mods []*Module) error {
	incDir := filepath.Join(outDir, "include", "qt6c")
	genDir := filepath.Join(outDir, "src", "gen")
	if err := os.MkdirAll(incDir, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(genDir, 0o755); err != nil {
		return err
	}
	if err := writeFile(filepath.Join(incDir, "qt6c_common.h"), []byte(qt6cCommonHeader)); err != nil {
		return err
	}
	for _, m := range mods {
		if err := g.emitModuleC(m, incDir, genDir); err != nil {
			return err
		}
	}
	return nil
}

func (g *Gen) emitModuleC(m *Module, incDir, genDir string) error {
	var h, cpp buf
	g.emitCHeader(m, &h)
	if err := writeFile(filepath.Join(incDir, m.Pkg+".h"), h.Bytes()); err != nil {
		return err
	}
	g.emitCCpp(m, &cpp)
	if err := writeFile(filepath.Join(genDir, m.Pkg+"_gen.cpp"), cpp.Bytes()); err != nil {
		return err
	}
	return nil
}

// qt6cName converts qute's internal C symbol name (qute_*) to qt6c_*.
func qt6cName(s string) string {
	if strings.HasPrefix(s, "qute_") {
		return "qt6c_" + strings.TrimPrefix(s, "qute_")
	}
	return "qt6c_" + s
}

// qt6cPrim maps a qute primitive C spelling to a fixed-width C11 type so C and
// Lumen ABI layouts match identically.
func qt6cPrim(c string) string {
	switch c {
	case "bool":
		return "bool"
	case "int":
		return "int32_t"
	case "unsigned int":
		return "uint32_t"
	case "short":
		return "int16_t"
	case "unsigned short":
		return "uint16_t"
	case "long", "long long":
		return "int64_t"
	case "unsigned long", "unsigned long long":
		return "uint64_t"
	case "signed char":
		return "int8_t"
	case "unsigned char", "char":
		return "uint8_t"
	case "float":
		return "float"
	case "double":
		return "double"
	}
	return c
}

func qt6cStructType(name string) string {
	return strings.Replace(name, "qute_", "qt6c_", 1)
}

func qt6cCType(c *conv) string {
	switch c.k {
	case kPrim:
		return qt6cPrim(c.prim.c)
	case kEnum, kFlags:
		return "int64_t"
	case kString, kBytes, kPath:
		return "qt6c_str"
	case kStrList, kList:
		return "qt6c_list"
	case kChar:
		return "uint32_t"
	case kStruct:
		return qt6cStructType(c.st.cType)
	case kValue, kObj, kRaw, kOpt:
		return "void *"
	case kCStr:
		return "const char *"
	case kVoid, kSelf:
		return "void"
	case kDur, kTime:
		return "int64_t"
	case kMap:
		return "qt6c_map"
	case kStrArray:
		return "const void *"
	}
	panic(fmt.Sprintf("qt6cCType: unhandled kind %d (%s)", c.k, c.cpp))
}

func qt6cOutCType(c *conv) string {
	if c.k == kValue {
		return "void *"
	}
	return qt6cCType(c)
}

func qt6cRetCType(mm *Method) string {
	if mm.Ret == nil || mm.Ret.k == kVoid || mm.Ret.k == kSelf {
		return "void"
	}
	return qt6cCType(mm.Ret)
}

func qt6cElemCType(c *conv) string {
	switch c.k {
	case kString, kBytes, kPath:
		return "qt6c_str"
	case kValue, kObj, kRaw, kOpt:
		return "void *"
	}
	return qt6cCType(c)
}

func qt6cCbParamType(c *conv) string {
	if c.k == kValue || c.k == kObj || c.k == kRaw || c.k == kOpt {
		return "void *"
	}
	return qt6cCType(c)
}

func qt6cFuncCbTypedefName(funcName, paramName string) string {
	return funcName + "_" + paramName + "_cb"
}

func qt6cParams(funcName string, c *conv, n string) []string {
	switch c.k {
	case kString, kBytes, kPath:
		return []string{"const char *" + n, "ptrdiff_t " + n + "_len"}
	case kStrList:
		return []string{"const char *" + n, "const ptrdiff_t *" + n + "_lens", "ptrdiff_t " + n + "_n"}
	case kList:
		return []string{"const void *" + n, "ptrdiff_t " + n + "_n"}
	case kMap:
		return []string{"const void *" + n, "const void *" + n + "_v", "ptrdiff_t " + n + "_n"}
	case kFunc:
		cbT := qt6cFuncCbTypedefName(funcName, n)
		return []string{cbT + " " + n, "void *" + n + "_ud", "qt6c_destroy_fn " + n + "_destroy"}
	}
	return []string{qt6cCType(c) + " " + n}
}

func qt6cMethodCParams(funcName string, mm *Method, self bool) []string {
	var ps []string
	if self {
		ps = append(ps, "void *self")
	}
	for _, p := range mm.Params {
		switch {
		case p.Out:
			ps = append(ps, qt6cOutCType(p.T)+" *"+p.CName+"_out")
		case p.InOut:
			ps = append(ps, qt6cParams(funcName, p.T, p.CName)...)
			ps = append(ps, qt6cOutCType(p.T)+" *"+p.CName+"_out")
		default:
			ps = append(ps, qt6cParams(funcName, p.T, p.CName)...)
		}
	}
	for i, t := range mm.PairRet {
		ps = append(ps, fmt.Sprintf("%s *r%d_out", qt6cOutCType(t), i))
	}
	return ps
}

func qt6cFuncTypedefsForMethod(funcName string, mm *Method) []string {
	var out []string
	for _, p := range mm.Params {
		if p.T.k != kFunc {
			continue
		}
		cbT := qt6cFuncCbTypedefName(funcName, p.CName)
		var args []string
		for i, fp := range p.T.fparams {
			args = append(args, fmt.Sprintf("%s p%d", qt6cCbParamType(fp), i))
		}
		args = append(args, "void *userdata")
		retT := "void"
		if p.T.elem != nil && p.T.elem.k != kVoid {
			retT = qt6cCType(p.T.elem)
		}
		out = append(out, fmt.Sprintf("typedef %s (*%s)(%s);", retT, cbT, strings.Join(args, ", ")))
	}
	return out
}

// virtSlotNames returns a unique readable stem per virtual method on c.
func virtSlotNames(c *Class) []string {
	used := map[string]int{}
	out := make([]string, len(c.Virtuals))
	for i, v := range c.Virtuals {
		name := v.GoName
		if name == "" {
			name = exportName(v.IR.Name)
		}
		used[name]++
		if used[name] > 1 {
			name = fmt.Sprintf("%s_%d", name, v.VIndex)
		}
		out[i] = name
	}
	return out
}

func qt6cVirtCbDecl(cls, stem string, v *Method) string {
	cbT := fmt.Sprintf("qt6c_%s_%s_cb", cls, stem)
	args := []string{"void *self"}
	for _, p := range v.Params {
		if p.Out || p.InOut {
			args = append(args, qt6cOutCType(p.T)+" *"+p.CName)
		} else {
			args = append(args, qt6cCbParamType(p.T)+" "+p.CName)
		}
	}
	args = append(args, "void *userdata")
	retT := "void"
	if v.Ret != nil && v.Ret.k != kVoid {
		retT = qt6cCType(v.Ret)
	}
	return fmt.Sprintf("typedef %s (*%s)(%s);", retT, cbT, strings.Join(args, ", "))
}

type qt6cCFunc struct {
	typedefs  []string
	decl      string
	body      string
	anyThread bool
}

// qt6cCbArgPrep builds statements converting a C++ callback argument (named expr)
// into a C local named varName, plus any cleanup statements to run after the C
// callback returns. Strings, bytes, and value classes are passed as zero-copy
// borrowed views valid for the duration of the callback.
func (g *Gen) qt6cCbArgPrep(c *conv, expr, varName string) (prep []string, cleanup []string) {
	switch c.k {
	case kString:
		tmp := varName + "_utf8"
		if c.bytes {
			prep = append(prep, fmt.Sprintf("QByteArray %s = (%s).toString().toUtf8();", tmp, expr))
		} else {
			prep = append(prep, fmt.Sprintf("QByteArray %s = (%s).toUtf8();", tmp, expr))
		}
		prep = append(prep, fmt.Sprintf("qt6c_str %s = { const_cast<char *>(%s.constData()), %s.size() };", varName, tmp, tmp))
	case kBytes:
		tmp := varName + "_ba"
		if c.span {
			prep = append(prep, fmt.Sprintf("qt6c_str %s = { const_cast<char *>(reinterpret_cast<const char *>((%s).data())), static_cast<ptrdiff_t>((%s).size()) };", varName, expr, expr))
		} else if c.bytes {
			prep = append(prep, fmt.Sprintf("QByteArray %s = (%s).toByteArray();", tmp, expr))
			prep = append(prep, fmt.Sprintf("qt6c_str %s = { const_cast<char *>(%s.constData()), %s.size() };", varName, tmp, tmp))
		} else {
			prep = append(prep, fmt.Sprintf("const QByteArray &%s = %s;", tmp, expr))
			prep = append(prep, fmt.Sprintf("qt6c_str %s = { const_cast<char *>(%s.constData()), %s.size() };", varName, tmp, tmp))
		}
	case kValue:
		if c.ptr {
			prep = append(prep, fmt.Sprintf("void *%s = const_cast<void *>(static_cast<const void *>(%s));", varName, expr))
		} else {
			prep = append(prep, fmt.Sprintf("void *%s = const_cast<void *>(static_cast<const void *>(&(%s)));", varName, expr))
		}
	case kStrList:
		prep = append(prep, fmt.Sprintf("qt6c_list %s = %s;", varName, g.qt6cCppRet(c, expr)))
		cleanup = append(cleanup, fmt.Sprintf("qt6c_strlist_free(%s);", varName))
	case kList:
		prep = append(prep, fmt.Sprintf("qt6c_list %s = %s;", varName, g.qt6cCppRet(c, expr)))
		cleanup = append(cleanup, qt6cFreeListExpr(c.elem, varName))
	case kMap:
		prep = append(prep, fmt.Sprintf("qt6c_map %s = %s;", varName, g.qt6cCppRet(c, expr)))
		cleanup = append(cleanup, qt6cFreeListExpr(c.key, varName+".keys"), qt6cFreeListExpr(c.elem, varName+".values"))
	case kPath:
		tmp := varName + "_ps"
		prep = append(prep, fmt.Sprintf("std::string %s = (%s).string();", tmp, expr))
		prep = append(prep, fmt.Sprintf("qt6c_str %s = { const_cast<char *>(%s.data()), static_cast<ptrdiff_t>(%s.size()) };", varName, tmp, tmp))
	case kOpt:
		prep = append(prep, fmt.Sprintf("void *%s = %s;", varName, g.qt6cCppRet(c, expr)))
		cleanup = append(cleanup, fmt.Sprintf("delete static_cast<%s *>(%s);", c.elem.cls.Cpp, varName))
	default:
		prep = append(prep, fmt.Sprintf("%s %s = %s;", qt6cCbParamType(c), varName, g.qt6cCppRet(c, expr)))
	}
	return
}

func qt6cFreeListExpr(elem *conv, varName string) string {
	switch elem.k {
	case kString, kBytes, kPath:
		return fmt.Sprintf("qt6c_strlist_free(%s);", varName)
	case kValue:
		return fmt.Sprintf("{ auto _d = static_cast<void **>(%s.data); for (ptrdiff_t _i = 0; _i < %s.len; _i++) delete static_cast<%s *>(_d[_i]); std::free(_d); }", varName, varName, elem.cls.Cpp)
	default:
		return fmt.Sprintf("std::free(%s.data);", varName)
	}
}

func (g *Gen) qt6cCppArg(c *conv, n string) string {
	switch c.k {
	case kPrim:
		return fmt.Sprintf("static_cast<%s>(%s)", c.prim.cast, n)
	case kEnum:
		return fmt.Sprintf("static_cast<%s>(%s)", c.enum.cpp, n)
	case kFlags:
		if c.twoFlags {
			return fmt.Sprintf("%s(QFlag(int(%s)))", c.base, n)
		}
		return fmt.Sprintf("QFlags<%s>::fromInt(static_cast<QFlags<%s>::Int>(%s))", c.enum.cpp, c.enum.cpp, n)
	case kString:
		return fmt.Sprintf("QString::fromUtf8(%s, %s_len)", n, n)
	case kBytes:
		if c.span {
			e := c.elem.base
			return fmt.Sprintf("QSpan<%s>(reinterpret_cast<%s *>(const_cast<char *>(%s)), %s_len)", e, e, n, n)
		}
		if c.bytes {
			return fmt.Sprintf("QByteArrayView(%s, %s_len)", n, n)
		}
		return fmt.Sprintf("QByteArray(%s, %s_len)", n, n)
	case kStrList:
		return fmt.Sprintf("qt6c_qstrlist(%s, %s_lens, %s_n)", n, n, n)
	case kChar:
		if c.wrap != "" {
			return fmt.Sprintf("static_cast<%s>(%s)", c.wrap, n)
		}
		return fmt.Sprintf("QChar(static_cast<char32_t>(%s))", n)
	case kStruct:
		return fmt.Sprintf("qt6c_to_%s(%s)", c.st.name, n)
	case kValue:
		if c.ptr && c.cnst {
			return fmt.Sprintf("static_cast<const %s *>(%s)", c.cls.Cpp, n)
		}
		if c.ptr {
			return fmt.Sprintf("static_cast<%s *>(%s)", c.cls.Cpp, n)
		}
		if !c.cls.DefCtor || c.inplace {
			return fmt.Sprintf("*static_cast<%s *>(%s)", c.cls.Cpp, n)
		}
		return fmt.Sprintf("(%s ? *static_cast<%s *>(%s) : %s())", n, c.cls.Cpp, n, c.cls.Cpp)
	case kObj:
		if c.ref {
			return fmt.Sprintf("*static_cast<%s *>(%s)", c.cls.Cpp, n)
		}
		return fmt.Sprintf("static_cast<%s *>(%s)", c.cls.Cpp, n)
	case kCStr:
		return n
	case kRaw:
		return fmt.Sprintf("(%s)(%s)", c.cpp, n)
	case kDur:
		return fmt.Sprintf("std::chrono::duration_cast<%s>(std::chrono::nanoseconds(%s))", c.base, n)
	case kTime:
		return fmt.Sprintf("%s(std::chrono::duration_cast<%s::duration>(std::chrono::milliseconds(%s)))", c.base, c.base, n)
	case kPath:
		return fmt.Sprintf("std::filesystem::path(std::string(%s, %s_len))", n, n)
	case kStrArray:
		return fmt.Sprintf("static_cast<const char *const *>(%s)", n)
	case kMap:
		kd, vd := g.qt6cMapElemCpp(c.key, "kd[i]"), g.qt6cMapElemCpp(c.elem, "vd[i]")
		op := "m.insert(%s, %s)"
		if c.pairs {
			op = "m.append({%s, %s})"
		}
		return fmt.Sprintf("[&] { %s m; auto kd = static_cast<%s const *>(%s); auto vd = static_cast<%s const *>(%s_v); for (ptrdiff_t i = 0; i < %s_n; i++) "+op+"; return m; }()",
			c.base, qt6cElemCType(c.key), n, qt6cElemCType(c.elem), n, n, kd, vd)
	case kFunc:
		var decl, prep, cleanup, callArgs []string
		for i, fp := range c.fparams {
			pn := fmt.Sprintf("p%d", i)
			cn := fmt.Sprintf("c%d", i)
			decl = append(decl, fmt.Sprintf("%s %s", fp.cpp, pn))
			pr, cl := g.qt6cCbArgPrep(fp, pn, cn)
			prep = append(prep, pr...)
			cleanup = append(cleanup, cl...)
			callArgs = append(callArgs, cn)
		}
		callArgs = append(callArgs, "_g->userdata")
		var bodyParts []string
		bodyParts = append(bodyParts, prep...)
		if c.elem == nil || c.elem.k == kVoid {
			bodyParts = append(bodyParts, fmt.Sprintf("_cb(%s);", strings.Join(callArgs, ", ")))
			bodyParts = append(bodyParts, cleanup...)
		} else {
			bodyParts = append(bodyParts, fmt.Sprintf("auto _r = _cb(%s);", strings.Join(callArgs, ", ")))
			bodyParts = append(bodyParts, cleanup...)
			bodyParts = append(bodyParts, fmt.Sprintf("return %s;", g.qt6cCppVirtRet(c.elem, "_r")))
		}
		retCpp := "void"
		if c.elem != nil && c.elem.k != kVoid {
			retCpp = c.elem.cpp
		}
		return fmt.Sprintf("(%s ? %s([_cb = %s, _g = std::make_shared<qt6c_cb_guard>(%s_ud, %s_destroy)](%s) -> %s { %s }) : ([&] { if (%s_destroy) %s_destroy(%s_ud); return %s(); }()))",
			n, c.base, n, n, n, strings.Join(decl, ", "), retCpp, strings.Join(bodyParts, " "), n, n, n, c.base)
	case kList:
		var dt, el string
		switch {
		case c.elem.k == kObj || c.elem.k == kValue:
			dt, el = "void *", g.qt6cCppArg(c.elem, "d[i]")
		case c.elem.k == kString:
			dt, el = "qt6c_str", "QString::fromUtf8(d[i].data, d[i].len)"
		case c.elem.k == kBytes:
			dt, el = "qt6c_str", "QByteArray(d[i].data, d[i].len)"
		default:
			dt, el = qt6cCType(c.elem), g.qt6cCppArg(c.elem, "d[i]")
		}
		ex := fmt.Sprintf("[&] { QList<%s> l; auto d = static_cast<%s const *>(%s); l.reserve(%s_n); for (ptrdiff_t i = 0; i < %s_n; i++) l.append(%s); return l; }()",
			c.elem.cppBase(), dt, n, n, n, el)
		if c.wrap != "" {
			ex = c.wrap + "(" + ex + ")"
		}
		if c.span {
			ex = fmt.Sprintf("QSpan<const %s>(%s)", c.elem.base, ex)
		}
		return ex
	}
	panic(fmt.Sprintf("qt6cCppArg: unhandled kind %d", c.k))
}

func (g *Gen) qt6cMapElemCpp(c *conv, e string) string {
	switch c.k {
	case kString:
		return fmt.Sprintf("QString::fromUtf8(%s.data, %s.len)", e, e)
	case kBytes:
		return fmt.Sprintf("QByteArray(%s.data, %s.len)", e, e)
	}
	return g.qt6cCppArg(c, e)
}

func (g *Gen) qt6cCppRet(c *conv, e string) string {
	switch c.k {
	case kPrim:
		return fmt.Sprintf("static_cast<%s>(%s)", qt6cPrim(c.prim.c), e)
	case kEnum:
		return fmt.Sprintf("static_cast<int64_t>(%s)", e)
	case kFlags:
		if c.twoFlags {
			return fmt.Sprintf("static_cast<int64_t>(int(%s))", e)
		}
		return fmt.Sprintf("static_cast<int64_t>((%s).toInt())", e)
	case kString:
		if c.bytes {
			return fmt.Sprintf("qt6c_ret_str((%s).toString())", e)
		}
		return fmt.Sprintf("qt6c_ret_str(%s)", e)
	case kBytes:
		if c.bytes {
			return fmt.Sprintf("qt6c_ret_bytes((%s).toByteArray())", e)
		}
		return fmt.Sprintf("qt6c_ret_bytes(%s)", e)
	case kStrList:
		return fmt.Sprintf("qt6c_ret_strlist(%s)", e)
	case kChar:
		if c.wrap != "" {
			return fmt.Sprintf("static_cast<uint32_t>(%s)", e)
		}
		return fmt.Sprintf("static_cast<uint32_t>((%s).unicode())", e)
	case kStruct:
		return fmt.Sprintf("qt6c_from_%s(%s)", c.st.name, e)
	case kValue:
		if c.ptr {
			return fmt.Sprintf("[&]() -> void * { auto p = %s; return p ? static_cast<void *>(new %s(*p)) : nullptr; }()", e, c.cls.Cpp)
		}
		return fmt.Sprintf("static_cast<void *>(new %s(%s))", c.cls.Cpp, e)
	case kObj:
		if c.qptr {
			return fmt.Sprintf("(void *)((%s).data())", e)
		}
		if c.ref {
			return fmt.Sprintf("(void *)(&(%s))", e)
		}
		return fmt.Sprintf("(void *)(%s)", e)
	case kCStr:
		return e
	case kRaw:
		return fmt.Sprintf("(void *)(%s)", e)
	case kDur:
		return fmt.Sprintf("static_cast<int64_t>(std::chrono::duration_cast<std::chrono::nanoseconds>(%s).count())", e)
	case kTime:
		return fmt.Sprintf("static_cast<int64_t>(std::chrono::duration_cast<std::chrono::milliseconds>((%s).time_since_epoch()).count())", e)
	case kPath:
		return fmt.Sprintf("qt6c_ret_bytes(QByteArray::fromStdString((%s).string()))", e)
	case kOpt:
		return fmt.Sprintf("[&]() -> void * { auto o = %s; return o ? static_cast<void *>(new %s(*o)) : nullptr; }()", e, c.elem.cls.Cpp)
	case kMap:
		if c.pairs {
			return fmt.Sprintf("qt6c_ret_pairs<%s, %s>(%s, [](const auto &v) { return %s; }, [](const auto &v) { return %s; })",
				qt6cElemCType(c.key), qt6cElemCType(c.elem), e, g.qt6cCppRet(c.key, "v"), g.qt6cCppRet(c.elem, "v"))
		}
		return fmt.Sprintf("qt6c_ret_map<%s, %s>(%s, [](const auto &v) { return %s; }, [](const auto &v) { return %s; })",
			qt6cElemCType(c.key), qt6cElemCType(c.elem), e, g.qt6cCppRet(c.key, "v"), g.qt6cCppRet(c.elem, "v"))
	case kList:
		ec := qt6cElemCType(c.elem)
		return fmt.Sprintf("qt6c_ret_list<%s>(%s, [](const auto &v) { return %s; })", ec, e, g.qt6cCppRet(c.elem, "v"))
	}
	panic(fmt.Sprintf("qt6cCppRet: unhandled kind %d", c.k))
}

func (g *Gen) qt6cCppVirtRet(c *conv, n string) string {
	switch c.k {
	case kString:
		return fmt.Sprintf("qt6c_take_qstr(%s)", n)
	case kBytes:
		return fmt.Sprintf("qt6c_take_qbytes(%s)", n)
	case kStrList:
		return fmt.Sprintf("qt6c_take_qstrlist(%s)", n)
	case kObj:
		if c.ref {
			return fmt.Sprintf("*static_cast<%s *>(%s)", c.cls.Cpp, n)
		}
		return fmt.Sprintf("static_cast<%s *>(%s)", c.cls.Cpp, n)
	case kValue:
		if c.ptr || c.ref {
			return g.qt6cCppArg(c, n)
		}
		// Callback transfers ownership of a freshly heap-allocated value (or null -> default).
		if c.cls.DefCtor {
			return fmt.Sprintf("[&]() -> %s { if (!%s) return %s(); std::unique_ptr<%s> _u(static_cast<%s *>(%s)); return std::move(*_u); }()",
				c.cls.Cpp, n, c.cls.Cpp, c.cls.Cpp, c.cls.Cpp, n)
		}
		return fmt.Sprintf("[&]() -> %s { std::unique_ptr<%s> _u(static_cast<%s *>(%s)); return std::move(*_u); }()",
			c.cls.Cpp, c.cls.Cpp, c.cls.Cpp, n)
	case kList:
		ex := fmt.Sprintf("qt6c_take_list<%s, %s>(%s, [](%s e) { return %s; })",
			c.elem.cppBase(), qt6cElemCType(c.elem), n, qt6cElemCType(c.elem), g.qt6cTakeElem(c.elem, "e"))
		if c.wrap != "" {
			ex = c.wrap + "(" + ex + ")"
		}
		return ex
	case kMap:
		return fmt.Sprintf("qt6c_take_map<%s, %s, %s>(%s, [](%s k) { return %s; }, [](%s e) { return %s; })",
			c.base, qt6cElemCType(c.key), qt6cElemCType(c.elem), n, qt6cElemCType(c.key), g.qt6cTakeElem(c.key, "k"), qt6cElemCType(c.elem), g.qt6cTakeElem(c.elem, "e"))
	}
	return g.qt6cCppArg(c, n)
}

func (g *Gen) qt6cTakeElem(c *conv, e string) string {
	switch c.k {
	case kString:
		return fmt.Sprintf("qt6c_take_qstr(%s)", e)
	case kBytes:
		return fmt.Sprintf("qt6c_take_qbytes(%s)", e)
	case kValue:
		if !c.ptr && !c.ref {
			return g.qt6cCppVirtRet(c, e)
		}
	}
	return g.qt6cCppArg(c, e)
}

func (g *Gen) qt6cCppCall(params []*Param) (pre, args, post []string) {
	for i, p := range params {
		t := fmt.Sprintf("t%d", i)
		switch {
		case p.Out || p.InOut:
			if p.InOut {
				pre = append(pre, fmt.Sprintf("%s %s = %s;", p.CppT, t, g.qt6cCppArg(p.T, p.CName)))
			} else {
				pre = append(pre, fmt.Sprintf("%s %s{};", p.CppT, t))
			}
			if p.ByPtr {
				args = append(args, "&"+t)
			} else {
				args = append(args, t)
			}
			post = append(post, fmt.Sprintf("if (%s_out) *%s_out = %s;", p.CName, p.CName, g.qt6cCppRet(p.T, t)))
		case p.Pair == "array":
			pre = append(pre, fmt.Sprintf("auto %s = %s;", t, g.qt6cCppArg(p.T, p.CName)))
			args = append(args, fmt.Sprintf("%s.constData()", t), fmt.Sprintf("%s.size()", t))
		case p.Pair == "bytes":
			args = append(args, fmt.Sprintf("reinterpret_cast<const %s *>(%s)", p.T.base, p.CName), p.CName+"_len")
		case p.Pair == "buffer":
			args = append(args, fmt.Sprintf("const_cast<char *>(%s)", p.CName), p.CName+"_len")
		default:
			args = append(args, g.qt6cCppArg(p.T, p.CName))
		}
	}
	return
}

func (g *Gen) qt6cCppBody(ret *conv, call string, pre, post []string) string {
	var b []string
	b = append(b, pre...)
	if ret == nil || ret.k == kVoid || ret.k == kSelf {
		b = append(b, call+";")
		b = append(b, post...)
		return strings.Join(b, "\n\t")
	}
	if len(post) == 0 {
		b = append(b, "return "+g.qt6cCppRet(ret, call)+";")
		return strings.Join(b, "\n\t")
	}
	b = append(b, "auto &&r = "+call+";")
	b = append(b, post...)
	b = append(b, "return "+g.qt6cCppRet(ret, "r")+";")
	return strings.Join(b, "\n\t")
}

// qt6cRewriteOverlay adapts overlay C++ snippets that mention qute_* helpers or shims.
func qt6cRewriteOverlay(expr string) string {
	return strings.ReplaceAll(expr, "qute_", "qt6c_")
}

func (g *Gen) qt6cClassCFuncs(c *Class) []qt6cCFunc {
	var out []qt6cCFunc
	if c.Opts.EnumsOnly {
		return nil
	}
	add := func(typedefs []string, decl, body string, anyThr bool) {
		out = append(out, qt6cCFunc{typedefs: typedefs, decl: decl, body: body, anyThread: anyThr})
	}
	cls, cpp := c.Name, c.Cpp
	self := fmt.Sprintf("static_cast<%s *>(self)", cpp)
	ctorClass := cpp
	if c.Shim && (c.Kind != KindObject || c.Opts.Subclass) {
		ctorClass = "qt6c_" + cls
	}
	for _, mm := range c.Ctors {
		fn := qt6cName(mm.CName)
		pre, args, _ := g.qt6cCppCall(mm.Params)
		build := fmt.Sprintf("new %s(%s)", ctorClass, strings.Join(args, ", "))
		if mm.Overlay != nil && mm.Overlay.Cpp != "" {
			build = expandCpp(strings.ReplaceAll(qt6cRewriteOverlay(mm.Overlay.Cpp), "$class", ctorClass), self, args)
		}
		add(qt6cFuncTypedefsForMethod(fn, mm),
			cDecl("void *", fn, qt6cMethodCParams(fn, mm, false)),
			strings.Join(append(pre, fmt.Sprintf("return static_cast<%s *>(%s);", cpp, build)), "\n\t"),
			anyThread(c, mm))
	}
	if c.Opts.Subclass && c.Shim {
		var hidden []string
		for _, e := range protectedEnums(c) {
			hidden = append(hidden, regexp.QuoteMeta(e))
		}
		var prot *regexp.Regexp
		if len(hidden) > 0 {
			prot = regexp.MustCompile(`\b(?:` + strings.Join(hidden, "|") + `)\b`)
		}
		addProt := func(typedefs []string, decl, body string) {
			if prot != nil {
				body = prot.ReplaceAllStringFunc(body, func(e string) string { return "qt6c_" + cls + "::" + lastName(e) })
			}
			add(typedefs, decl, body, false)
		}
		// Constructors for abstract / protected-ctor subclasses
		for _, sc := range c.SubCtors {
			fn := qt6cName(sc.CName)
			pre, args, _ := g.qt6cCppCall(sc.M.Params)
			addProt(qt6cFuncTypedefsForMethod(fn, sc.M),
				cDecl("void *", fn, qt6cMethodCParams(fn, sc.M, false)),
				strings.Join(append(pre, fmt.Sprintf("return static_cast<%s *>(new qt6c_%s(%s));", cpp, cls, strings.Join(args, ", "))), "\n\t"))
		}
		// Per-virtual override installers + super callers
		stems := virtSlotNames(c)
		for i, v := range c.Virtuals {
			stem := stems[i]
			cbT := fmt.Sprintf("qt6c_%s_%s_cb", cls, stem)
			ovName := fmt.Sprintf("qt6c_%s_override_%s", cls, stem)
			ovDecl := cDecl("void", ovName, []string{"void *self", cbT + " cb", "void *userdata", "qt6c_destroy_fn destroy"})
			ovBody := fmt.Sprintf("static_cast<qt6c_%s *>(static_cast<%s *>(self))->qt6c_set_override(%d, reinterpret_cast<void *>(cb), userdata, destroy);",
				cls, cpp, v.VIndex)
			addProt([]string{qt6cVirtCbDecl(cls, stem, v)}, ovDecl, ovBody)
			if !v.IR.Pure {
				supName := fmt.Sprintf("qt6c_%s_super_%s", cls, stem)
				pre, args, post := g.qt6cCppCall(v.Params)
				call := fmt.Sprintf("static_cast<qt6c_%s *>(static_cast<%s *>(self))->qt6c_super_%d(%s)", cls, cpp, v.VIndex, strings.Join(args, ", "))
				addProt(qt6cFuncTypedefsForMethod(supName, v),
					cDecl(qt6cRetCType(v), supName, qt6cMethodCParams(supName, v, true)),
					g.qt6cCppBody(v.Ret, call, pre, post))
			}
		}
		// Protected non-virtuals
		for _, v := range c.Protected {
			fn := qt6cName(v.CName)
			var args []string
			for _, p := range v.Params {
				args = append(args, g.qt6cCppArg(p.T, p.CName))
			}
			call := fmt.Sprintf("static_cast<qt6c_%s *>(static_cast<%s *>(self))->%s(%s)", cls, cpp, v.IR.Name, strings.Join(args, ", "))
			body := call + ";"
			if v.Ret.k != kVoid {
				body = "return " + g.qt6cCppRet(v.Ret, call) + ";"
			}
			addProt(qt6cFuncTypedefsForMethod(fn, v),
				cDecl(qt6cRetCType(v), fn, qt6cMethodCParams(fn, v, true)),
				body)
		}
	}
	if c.Kind != KindObject && c.HasDtor && (c.IR.Dtor == nil || c.IR.Dtor.Access == "public") {
		add(nil, cDecl("void", "qt6c_"+cls+"_delete", []string{"void *self"}), fmt.Sprintf("delete %s;", self), c.Opts.Reentrant)
	}
	if c.Kind == KindValue && !c.Sliced {
		add(nil, cDecl("void *", "qt6c_"+cls+"_clone", []string{"const void *self"}),
			fmt.Sprintf("return qt6c_clone_val<%s>(self);", cpp),
			c.Opts.Reentrant)
	}
	if c.QBase {
		add(nil, cDecl("void *", "qt6c_"+cls+"_qobject", []string{"void *self"}),
			fmt.Sprintf("return static_cast<void *>(dynamic_cast<QObject *>(%s));", self), false)
	}
	if c.QObject {
		add(nil, cDecl("void *", "qt6c_"+cls+"_cast", []string{"void *obj"}),
			fmt.Sprintf("return static_cast<void *>(qobject_cast<%s *>(static_cast<QObject *>(obj)));", cpp), false)
	}
	if valueCast(c) {
		add(nil, cDecl("void *", "qt6c_"+cls+"_cast", []string{"void *obj"}),
			fmt.Sprintf("return static_cast<void *>(%s<%s *>(static_cast<%s *>(obj)));", c.Root.Opts.Cast, cpp, c.Root.Cpp), c.Opts.Reentrant)
	}
	if c.Event && c.Base != nil {
		add(nil, cDecl("void *", "qt6c_"+cls+"_cast", []string{"void *obj"}),
			fmt.Sprintf("return static_cast<void *>(dynamic_cast<%s *>(static_cast<QEvent *>(obj)));", cpp), false)
	}
	for _, mm := range append(append([]*Method{}, c.Methods...), c.Statics...) {
		fn := qt6cName(mm.CName)
		pre, args, post := g.qt6cCppCall(mm.Params)
		if mm.Field == "get" {
			add(nil, cDecl(qt6cRetCType(mm), fn, qt6cMethodCParams(fn, mm, true)), "return "+g.qt6cCppRet(mm.Ret, self+"->"+mm.IR.Name)+";", anyThread(c, mm))
			continue
		}
		if mm.Field == "set" {
			add(nil, cDecl("void", fn, qt6cMethodCParams(fn, mm, true)), fmt.Sprintf("%s->%s = %s;", self, mm.IR.Name, args[0]), anyThread(c, mm))
			continue
		}
		var call string
		if mm.Overlay != nil && mm.Overlay.Cpp != "" {
			call = expandCpp(qt6cRewriteOverlay(mm.Overlay.Cpp), self, args)
		} else if mm.IR.Static {
			call = fmt.Sprintf("%s::%s(%s)", cpp, mm.IR.Name, strings.Join(args, ", "))
		} else {
			call = fmt.Sprintf("%s->%s(%s)", self, mm.IR.Name, strings.Join(args, ", "))
		}
		if len(mm.PairRet) == 2 {
			body := strings.Join(append(pre, "auto &&r = "+call+";",
				"if (r0_out) *r0_out = "+g.qt6cCppRet(mm.PairRet[0], "r.first")+";",
				"if (r1_out) *r1_out = "+g.qt6cCppRet(mm.PairRet[1], "r.second")+";"), "\n\t")
			add(qt6cFuncTypedefsForMethod(fn, mm), cDecl("void", fn, qt6cMethodCParams(fn, mm, !mm.IR.Static)), body, anyThread(c, mm))
			continue
		}
		add(qt6cFuncTypedefsForMethod(fn, mm),
			cDecl(qt6cRetCType(mm), fn, qt6cMethodCParams(fn, mm, !mm.IR.Static)),
			g.qt6cCppBody(mm.Ret, call, pre, post),
			anyThread(c, mm))
	}
	for _, sg := range c.Signals {
		out = append(out, g.qt6cSignalCFunc(c, sg))
	}
	return out
}

func qt6cSignalName(sg *Method) string {
	return qt6cName(sg.CName)
}

func (g *Gen) qt6cSignalCFunc(c *Class, sg *Method) qt6cCFunc {
	cls := c.Cpp
	fn := qt6cSignalName(sg)
	cbT := fn + "_cb"
	overloaded := 0
	for i := range c.IR.Methods {
		if c.IR.Methods[i].Name == sg.IR.Name {
			overloaded++
		}
	}
	ptr := fmt.Sprintf("&%s::%s", cls, sg.IR.Name)
	if overloaded > 1 {
		var ts []string
		for _, p := range sg.IR.Params {
			ts = append(ts, p.Type.Canonical)
		}
		ptr = fmt.Sprintf("static_cast<void (%s::*)(%s)>(%s)", cls, strings.Join(ts, ", "), ptr)
	}
	var cbArgs, lparams, prep, cleanup, callArgs []string
	for i, p := range sg.Params {
		cbArgs = append(cbArgs, fmt.Sprintf("%s %s", qt6cCbParamType(p.T), p.CName))
		lparams = append(lparams, fmt.Sprintf("%s %s", p.T.cpp, p.CName))
		cn := fmt.Sprintf("c%d", i)
		pr, cl := g.qt6cCbArgPrep(p.T, p.CName, cn)
		prep = append(prep, pr...)
		cleanup = append(cleanup, cl...)
		callArgs = append(callArgs, cn)
	}
	cbArgs = append(cbArgs, "void *userdata")
	callArgs = append(callArgs, "_g->userdata")
	td := fmt.Sprintf("typedef void (*%s)(%s);", cbT, strings.Join(cbArgs, ", "))
	var lbody []string
	lbody = append(lbody, prep...)
	lbody = append(lbody, fmt.Sprintf("_cb(%s);", strings.Join(callArgs, ", ")))
	lbody = append(lbody, cleanup...)
	body := fmt.Sprintf("if (!cb) { if (destroy) destroy(userdata); return nullptr; }\n"+
		"\tauto _g = std::make_shared<qt6c_cb_guard>(userdata, destroy);\n"+
		"\tauto obj = static_cast<%s *>(self);\n"+
		"\treturn new QMetaObject::Connection(QObject::connect(obj, %s, obj, [_cb = cb, _g](%s) { %s }));",
		cls, ptr, strings.Join(lparams, ", "), strings.Join(lbody, " "))
	decl := cDecl("void *", fn, []string{"void *self", cbT + " cb", "void *userdata", "qt6c_destroy_fn destroy"})
	return qt6cCFunc{typedefs: []string{td}, decl: decl, body: body}
}

func (g *Gen) emitCHeader(m *Module, b *buf) {
	guard := "QT6C_" + strings.ToUpper(m.Pkg) + "_H"
	b.p("// Code generated by qutegen -c-out from spec/ and spec/ir/. DO NOT EDIT.")
	b.p("#ifndef %s\n#define %s\n", guard, guard)
	b.p("#include \"qt6c_common.h\"\n")
	b.p("#ifdef __cplusplus\nextern \"C\" {\n#endif\n")

	// Enums as C11 int64_t constants
	claimed := map[string]bool{}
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
			if claimed[n] {
				n = valPrefix + e.ir.Name + v.Name
				if claimed[n] {
					continue
				}
			}
			claimed[n] = true
			if v.Value == -9223372036854775808 {
				b.p("#define QT6C_%s INT64_MIN", n)
			} else {
				b.p("#define QT6C_%s INT64_C(%d)", n, v.Value)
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
			b.p("#define QT6C_%s UINT64_C(%d)", k, m.IR.GLConstants[k])
		}
	}

	b.p("\nconst char *qt6c_%s_check_layout(void);", m.Pkg)
	for _, c := range m.Classes {
		for _, s := range c.Secondary {
			b.p("ptrdiff_t qt6c_%s_offset_%s(void);", c.Name, s.Name)
		}
	}
	for _, c := range m.Classes {
		if c.Opts.EnumsOnly {
			continue
		}
		b.p("\n// %s", c.Name)
		for _, f := range g.qt6cClassCFuncs(c) {
			for _, td := range f.typedefs {
				b.p("%s", td)
			}
			b.p("%s;", f.decl)
		}
	}
	b.p("\n#ifdef __cplusplus\n}\n#endif\n\n#endif")
}

func (g *Gen) emitCCpp(m *Module, b *buf) {
	var body buf
	g.emitCCppBody(m, &body)
	b.p("// Code generated by qutegen -c-out from spec/ and spec/ir/. DO NOT EDIT.")
	b.p("#include \"qt6c/%s.h\"", m.Pkg)
	b.p("#include \"qt6c/qt6c_rt.h\"\n")
	for _, inc := range g.includes(m, body.String()) {
		b.p("#include <%s>", inc)
	}
	if m.ShimManual {
		b.p("\n#include \"%s_shim_manual.h\"", m.Pkg)
	}
	b.Write(body.Bytes())
}

func (g *Gen) emitCCppBody(m *Module, b *buf) {
	b.p("\n#include <QtCore/QCoreApplication>\n#include <QtCore/QThread>\n#include <cstring>\n#include <memory>\n#include <type_traits>\n#include <utility>\n")
	b.p("static inline void qt6c_gui_only() { qt6c_rt_check_gui_thread(); }\n")
	b.p("template <class B, class D, class = void> struct qt6c_fixed_base : std::false_type {};")
	b.p("template <class B, class D> struct qt6c_fixed_base<B, D, std::void_t<decltype(static_cast<D *>(std::declval<B *>()))>> : std::true_type {};\n")
	for _, c := range m.Classes {
		if c.Shim {
			g.emitCShimClass(c, b)
		}
	}
	b.p("extern \"C\" {\n")
	b.p("const char *qt6c_%s_check_layout(void) {", m.Pkg)
	for _, c := range m.Classes {
		if c.Base == nil || c.Opts.EnumsOnly {
			continue
		}
		b.p("\t{ %s *d = reinterpret_cast<%s *>(uintptr_t(0x10000)); %s *bp = d; if (reinterpret_cast<uintptr_t>(bp) != 0x10000) return %q; }", c.Cpp, c.Cpp, c.Base.Cpp, c.Name)
	}
	b.p("\treturn nullptr;\n}\n")
	for _, c := range m.Classes {
		for _, s := range c.Secondary {
			b.p("static_assert(qt6c_fixed_base<%s, %s>::value, \"%s: %s is a virtual or ambiguous base\");", s.Cpp, c.Cpp, c.Name, s.Name)
			b.p("ptrdiff_t qt6c_%s_offset_%s(void) {", c.Name, s.Name)
			b.p("\t%s *d = reinterpret_cast<%s *>(uintptr_t(0x10000));\n\t%s *bp = d;", c.Cpp, c.Cpp, s.Cpp)
			b.p("\treturn ptrdiff_t(reinterpret_cast<uintptr_t>(bp)) - 0x10000;\n}")
		}
	}
	b.p("")
	for _, c := range m.Classes {
		if c.Opts.EnumsOnly {
			continue
		}
		b.p("// ---- %s", c.Name)
		for _, f := range g.qt6cClassCFuncs(c) {
			if f.anyThread {
				b.p("%s {\n\t%s\n}", f.decl, f.body)
			} else {
				b.p("%s {\n\tqt6c_gui_only();\n\t%s\n}", f.decl, f.body)
			}
		}
		b.p("")
	}
	b.p("} // extern \"C\"")
}

func (g *Gen) emitCShimClass(c *Class, b *buf) {
	cls := c.Name
	nv := len(c.Virtuals)
	b.p("class qt6c_%s : public %s {\npublic:", cls, c.Cpp)
	b.p("\ttemplate <class... A> explicit qt6c_%s(A &&...a) : %s(std::forward<A>(a)...) {}", cls, c.Cpp)
	if c.Opts.Subclass && nv > 0 {
		b.p("\tstruct vt_t { void *fn[%d] = {}; void *ud[%d] = {}; qt6c_destroy_fn dtor[%d] = {}; };", nv, nv, nv)
		b.p("\tvt_t *qt6c_vt = nullptr;")
		b.p("\tvoid qt6c_set_override(int i, void *fn, void *ud, qt6c_destroy_fn dtor) {")
		b.p("\t\tif (!qt6c_vt) qt6c_vt = new vt_t();")
		b.p("\t\tif (qt6c_vt->dtor[i]) qt6c_vt->dtor[i](qt6c_vt->ud[i]);")
		b.p("\t\tqt6c_vt->fn[i] = fn; qt6c_vt->ud[i] = ud; qt6c_vt->dtor[i] = dtor;")
		b.p("\t}")
	}
	if c.Kind != KindObject || (c.Opts.Subclass && nv > 0) {
		b.p("\t~qt6c_%s() override {", cls)
		if c.Opts.Subclass && nv > 0 {
			b.p("\t\tif (qt6c_vt) {")
			b.p("\t\t\tfor (int i = 0; i < %d; i++) { if (qt6c_vt->dtor[i]) qt6c_vt->dtor[i](qt6c_vt->ud[i]); }", nv)
			b.p("\t\t\tdelete qt6c_vt;")
			b.p("\t\t\tqt6c_vt = nullptr;")
			b.p("\t\t}")
		}
		if c.Kind != KindObject {
			b.p("\t\tqt6c_rt_notify_dead(static_cast<void *>(static_cast<%s *>(this)));", c.Cpp)
		}
		b.p("\t}")
	}
	for _, e := range protectedEnums(c) {
		b.p("\tusing %s;", e)
	}
	protNames := map[string]bool{}
	for _, v := range c.Protected {
		if !protNames[v.IR.Name] {
			protNames[v.IR.Name] = true
			b.p("\tusing %s::%s;", v.Owner.Cpp, v.IR.Name)
		}
	}
	stems := virtSlotNames(c)
	for vi, v := range c.Virtuals {
		stem := stems[vi]
		cbT := fmt.Sprintf("qt6c_%s_%s_cb", cls, stem)
		var decl, names []string
		for _, p := range v.Params {
			decl = append(decl, fmt.Sprintf("%s %s", v.IR.Params[indexOf(v, p)].Type.Canonical, p.CName))
			names = append(names, p.CName)
		}
		cst := ""
		if v.IR.Const {
			cst = " const"
		}
		rt := v.IR.Return.Canonical
		b.p("\t%s %s(%s)%s override {", rt, v.IR.Name, strings.Join(decl, ", "), cst)
		b.p("\t\tif (qt6c_vt && qt6c_vt->fn[%d]) {", v.VIndex)
		b.p("\t\t\tauto _cb = reinterpret_cast<%s>(qt6c_vt->fn[%d]);", cbT, v.VIndex)
		callArgs := []string{fmt.Sprintf("const_cast<void *>(static_cast<const void *>(static_cast<const %s *>(this)))", c.Cpp)}
		var back, cleanup []string
		for i, p := range v.Params {
			cn := fmt.Sprintf("c%d", i)
			switch {
			case p.Out || p.InOut:
				ct := qt6cOutCType(p.T)
				switch {
				case p.InOut && p.ByPtr:
					b.p("\t\t\t%s %s{};\n\t\t\tif (%s) { %s = %s; }", ct, cn, p.CName, cn, g.qt6cCppRet(p.T, "*"+p.CName))
				case p.InOut:
					b.p("\t\t\t%s %s = %s;", ct, cn, g.qt6cCppRet(p.T, p.CName))
				default:
					b.p("\t\t\t%s %s{};", ct, cn)
				}
				if p.ByPtr {
					callArgs = append(callArgs, fmt.Sprintf("%s ? &%s : nullptr", p.CName, cn))
					back = append(back, fmt.Sprintf("if (%s) { *%s = %s; }", p.CName, p.CName, g.qt6cCppVirtRet(p.T, cn)))
				} else {
					callArgs = append(callArgs, "&"+cn)
					back = append(back, fmt.Sprintf("%s = %s;", p.CName, g.qt6cCppVirtRet(p.T, cn)))
				}
			default:
				pr, cl := g.qt6cCbArgPrep(p.T, p.CName, cn)
				for _, line := range pr {
					b.p("\t\t\t%s", line)
				}
				cleanup = append(cleanup, cl...)
				callArgs = append(callArgs, cn)
			}
		}
		callArgs = append(callArgs, fmt.Sprintf("qt6c_vt->ud[%d]", v.VIndex))
		if v.Ret.k == kVoid {
			b.p("\t\t\t_cb(%s);", strings.Join(callArgs, ", "))
			for _, line := range cleanup {
				b.p("\t\t\t%s", line)
			}
			for _, line := range back {
				b.p("\t\t\t%s", line)
			}
			b.p("\t\t\treturn;")
		} else {
			b.p("\t\t\tauto _r = _cb(%s);", strings.Join(callArgs, ", "))
			for _, line := range cleanup {
				b.p("\t\t\t%s", line)
			}
			for _, line := range back {
				b.p("\t\t\t%s", line)
			}
			b.p("\t\t\treturn %s;", g.qt6cCppVirtRet(v.Ret, "_r"))
		}
		b.p("\t\t}")
		if v.IR.Pure {
			if v.Ret.k == kVoid {
				b.p("\t\treturn;")
			} else if strings.HasSuffix(v.IR.Return.Canonical, "&") {
				b.p("\t\tstatic std::remove_cv_t<std::remove_reference_t<%s>> qt6c_zero{};\n\t\treturn qt6c_zero;", v.IR.Return.Canonical)
			} else {
				b.p("\t\treturn {};")
			}
		} else {
			call := fmt.Sprintf("%s::%s(%s)", v.Owner.Cpp, v.IR.Name, strings.Join(names, ", "))
			if v.Ret.k == kVoid {
				b.p("\t\t%s;", call)
			} else {
				b.p("\t\treturn %s;", call)
			}
		}
		b.p("\t}")
		if !v.IR.Pure {
			b.p("\t%s qt6c_super_%d(%s)%s { return %s::%s(%s); }", rt, v.VIndex, strings.Join(decl, ", "), cst, v.Owner.Cpp, v.IR.Name, strings.Join(names, ", "))
		}
	}
	b.p("};\n")
}

const qt6cCommonHeader = `// Code generated by qutegen -c-out. DO NOT EDIT.
// Shared C11 ABI types for qt6c.
#ifndef QT6C_COMMON_H
#define QT6C_COMMON_H

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>
#include <stdlib.h>

typedef void (*qt6c_destroy_fn)(void *userdata);

// Owned or borrowed UTF-8 / byte slice.
typedef struct { char *data; ptrdiff_t len; } qt6c_str;
// Owned or borrowed contiguous array of C elements.
typedef struct { void *data; ptrdiff_t len; } qt6c_list;
// Parallel key/value arrays for QMap / QHash / QList<std::pair>.
typedef struct { qt6c_list keys; qt6c_list values; } qt6c_map;

typedef struct { int32_t x, y; } qt6c_point;
typedef struct { double x, y; } qt6c_pointf;
typedef struct { int32_t w, h; } qt6c_size;
typedef struct { double w, h; } qt6c_sizef;
typedef struct { int32_t x, y, w, h; } qt6c_rect;
typedef struct { double x, y, w, h; } qt6c_rectf;
typedef struct { int32_t l, t, r, b; } qt6c_margins;
typedef struct { double l, t, r, b; } qt6c_marginsf;
typedef struct { uint8_t r, g, b, a; } qt6c_color;

// Generational handle for liveness-checked QObject / non-value references.
typedef struct { uint32_t slot; uint32_t gen; } qt6c_handle;

static inline void qt6c_str_free(qt6c_str s) { free(s.data); }
static inline void qt6c_list_free(qt6c_list l) { free(l.data); }
static inline void qt6c_strlist_free(qt6c_list l) {
    qt6c_str *d = (qt6c_str *)l.data;
    if (d) {
        for (ptrdiff_t i = 0; i < l.len; i++) {
            free(d[i].data);
        }
        free(d);
    }
}
static inline void qt6c_map_free(qt6c_map m) {
    free(m.keys.data);
    free(m.values.data);
}

#ifdef __cplusplus
#include <QtCore/QByteArray>
#include <QtCore/QList>
#include <QtCore/QMargins>
#include <QtCore/QPoint>
#include <QtCore/QPointer>
#include <QtCore/QRect>
#include <QtCore/QSize>
#include <QtCore/QString>
#include <chrono>
#include <cstring>
#include <filesystem>
#include <functional>
#include <memory>
#include <optional>

template <class T> inline void *qt6c_clone_val(const void *self) {
    if (!self) return nullptr;
    if constexpr (std::is_copy_constructible_v<T>) {
        return static_cast<void *>(new T(*static_cast<const T *>(self)));
    } else {
        return nullptr;
    }
}

struct qt6c_cb_guard {
    void *userdata;
    qt6c_destroy_fn destroy;
    qt6c_cb_guard(void *u, qt6c_destroy_fn d) : userdata(u), destroy(d) {}
    ~qt6c_cb_guard() {
        if (destroy) destroy(userdata);
    }
    qt6c_cb_guard(const qt6c_cb_guard &) = delete;
    qt6c_cb_guard &operator=(const qt6c_cb_guard &) = delete;
};

inline qt6c_str qt6c_ret_bytes(const QByteArray &b) {
    qt6c_str s;
    s.len = b.size();
    s.data = static_cast<char *>(std::malloc(s.len ? size_t(s.len) : 1));
    if (s.len) std::memcpy(s.data, b.constData(), size_t(s.len));
    return s;
}
inline qt6c_str qt6c_ret_str(const QString &q) { return qt6c_ret_bytes(q.toUtf8()); }
inline qt6c_list qt6c_ret_strlist(const QList<QString> &l) {
    qt6c_list r;
    r.len = l.size();
    auto d = static_cast<qt6c_str *>(std::malloc(sizeof(qt6c_str) * (r.len ? size_t(r.len) : 1)));
    for (ptrdiff_t i = 0; i < r.len; i++) d[i] = qt6c_ret_str(l[i]);
    r.data = d;
    return r;
}
template <class C, class L, class F> inline qt6c_list qt6c_ret_list(const L &l, F f) {
    qt6c_list r;
    r.len = l.size();
    C *d = static_cast<C *>(std::malloc(sizeof(C) * (r.len ? size_t(r.len) : 1)));
    ptrdiff_t i = 0;
    for (const auto &v : l) d[i++] = f(v);
    r.data = d;
    return r;
}
template <class KC, class VC, class M, class KF, class VF> inline qt6c_map qt6c_ret_map(const M &m, KF kf, VF vf) {
    qt6c_map r;
    ptrdiff_t n = m.size();
    KC *k = static_cast<KC *>(std::malloc(sizeof(KC) * (n ? size_t(n) : 1)));
    VC *v = static_cast<VC *>(std::malloc(sizeof(VC) * (n ? size_t(n) : 1)));
    ptrdiff_t i = 0;
    for (auto it = m.cbegin(); it != m.cend(); ++it, ++i) {
        k[i] = kf(it.key());
        v[i] = vf(it.value());
    }
    r.keys = qt6c_list{k, n};
    r.values = qt6c_list{v, n};
    return r;
}
template <class KC, class VC, class L, class KF, class VF> inline qt6c_map qt6c_ret_pairs(const L &l, KF kf, VF vf) {
    qt6c_map r;
    ptrdiff_t n = l.size();
    KC *k = static_cast<KC *>(std::malloc(sizeof(KC) * (n ? size_t(n) : 1)));
    VC *v = static_cast<VC *>(std::malloc(sizeof(VC) * (n ? size_t(n) : 1)));
    ptrdiff_t i = 0;
    for (const auto &p : l) {
        k[i] = kf(p.first);
        v[i] = vf(p.second);
        i++;
    }
    r.keys = qt6c_list{k, n};
    r.values = qt6c_list{v, n};
    return r;
}
inline QList<QString> qt6c_qstrlist(const char *d, const ptrdiff_t *lens, ptrdiff_t n) {
    QList<QString> l;
    l.reserve(n);
    for (ptrdiff_t i = 0; i < n; i++) {
        l.append(QString::fromUtf8(d, lens[i]));
        d += lens[i];
    }
    return l;
}
inline QString qt6c_take_qstr(qt6c_str s) {
    QString q = QString::fromUtf8(s.data, s.len);
    std::free(s.data);
    return q;
}
inline QByteArray qt6c_take_qbytes(qt6c_str s) {
    QByteArray q(s.data, s.len);
    std::free(s.data);
    return q;
}
inline QList<QString> qt6c_take_qstrlist(qt6c_list l) {
    QList<QString> out;
    auto d = static_cast<qt6c_str *>(l.data);
    for (ptrdiff_t i = 0; i < l.len; i++) out.append(qt6c_take_qstr(d[i]));
    std::free(l.data);
    return out;
}
template <class Q, class C, class F> inline QList<Q> qt6c_take_list(qt6c_list l, F f) {
    QList<Q> out;
    out.reserve(l.len);
    auto d = static_cast<C *>(l.data);
    for (ptrdiff_t i = 0; i < l.len; i++) out.append(f(d[i]));
    std::free(l.data);
    return out;
}
template <class M, class KC, class VC, class KF, class VF> inline M qt6c_take_map(qt6c_map m, KF kf, VF vf) {
    M out;
    auto k = static_cast<KC *>(m.keys.data);
    auto v = static_cast<VC *>(m.values.data);
    for (ptrdiff_t i = 0; i < m.keys.len; i++) out.insert(kf(k[i]), vf(v[i]));
    std::free(m.keys.data);
    std::free(m.values.data);
    return out;
}

inline QPoint qt6c_to_QPoint(qt6c_point c) { return QPoint(c.x, c.y); }
inline qt6c_point qt6c_from_QPoint(const QPoint &v) { return qt6c_point{v.x(), v.y()}; }
inline QPointF qt6c_to_QPointF(qt6c_pointf c) { return QPointF(c.x, c.y); }
inline qt6c_pointf qt6c_from_QPointF(const QPointF &v) { return qt6c_pointf{v.x(), v.y()}; }
inline QSize qt6c_to_QSize(qt6c_size c) { return QSize(c.w, c.h); }
inline qt6c_size qt6c_from_QSize(const QSize &v) { return qt6c_size{v.width(), v.height()}; }
inline QSizeF qt6c_to_QSizeF(qt6c_sizef c) { return QSizeF(c.w, c.h); }
inline qt6c_sizef qt6c_from_QSizeF(const QSizeF &v) { return qt6c_sizef{v.width(), v.height()}; }
inline QRect qt6c_to_QRect(qt6c_rect c) { return QRect(c.x, c.y, c.w, c.h); }
inline qt6c_rect qt6c_from_QRect(const QRect &v) { return qt6c_rect{v.x(), v.y(), v.width(), v.height()}; }
inline QRectF qt6c_to_QRectF(qt6c_rectf c) { return QRectF(c.x, c.y, c.w, c.h); }
inline qt6c_rectf qt6c_from_QRectF(const QRectF &v) { return qt6c_rectf{v.x(), v.y(), v.width(), v.height()}; }
inline QMargins qt6c_to_QMargins(qt6c_margins c) { return QMargins(c.l, c.t, c.r, c.b); }
inline qt6c_margins qt6c_from_QMargins(const QMargins &v) { return qt6c_margins{v.left(), v.top(), v.right(), v.bottom()}; }
inline QMarginsF qt6c_to_QMarginsF(qt6c_marginsf c) { return QMarginsF(c.l, c.t, c.r, c.b); }
inline qt6c_marginsf qt6c_from_QMarginsF(const QMarginsF &v) { return qt6c_marginsf{v.left(), v.top(), v.right(), v.bottom()}; }

#ifdef QT_GUI_LIB
#include <QtGui/QColor>
inline QColor qt6c_to_QColor(qt6c_color c) { return QColor(c.r, c.g, c.b, c.a); }
inline qt6c_color qt6c_from_QColor(const QColor &v) {
    if (!v.isValid()) return qt6c_color{0, 0, 0, 0};
    QColor c = v.toRgb();
    return qt6c_color{uint8_t(c.red()), uint8_t(c.green()), uint8_t(c.blue()), uint8_t(c.alpha())};
}
#endif
#endif

#endif
`
