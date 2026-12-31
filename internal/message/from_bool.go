// Package message provides functions for generating formatted messages for assertions.
package message

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/constant"
	"go/format"
	"go/token"
	"go/types"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/krostar/test/internal/code"
)

// FromBool generates a customized message string based on a boolean result and caller information.
//
// `callerStackIndex` specifies the depth in the call stack to retrieve the caller information.
// This is used to identify the source code location of the assertion.
// `result` is the boolean value for which to generate the message.
//
// It returns a formatted message string and an error if one occurred during the process.
// The message string will be tailored based on the expression used in the assertion.
func FromBool(callerStackIndex int, result bool) (string, error) {
	caller, ok := resolveCaller(callerStackIndex)
	if !ok {
		return "", errors.New("no caller information available")
	}

	pkgPathToPkg, err := code.GetPackageAST(filepath.Clean(filepath.Dir(caller.File)))
	if err != nil {
		return "", fmt.Errorf("unable to get package AST: %v", err)
	}

	expr, _, pkg, err := code.GetCallerCallExpr(pkgPathToPkg, caller)
	if err != nil {
		return "", fmt.Errorf("unable to get call expr from caller: %v", err)
	}

	var arg ast.Expr
	switch l := len(expr.Args); {
	case l == 1: // interpret as custom checker like Assert(checker(t, ...))
		arg = expr.Args[0]
	case l >= 2: // interpret as regular call like Assert(t, bool, msg...)
		arg = expr.Args[1]
	default:
		return "", fmt.Errorf("unexpected call expr arguments number %d", l)
	}

	msg, err := customizeASTExprRepr(pkg, result, arg)
	if err != nil {
		return genericASTExprToString(pkg, expr), fmt.Errorf("unable to get arg repr: %v", err)
	}

	return msg, nil
}

// resolveCaller resolves, in a single stack walk, both the source location of the assertion
// call site and the name of the assertion function being invoked.
//
// stackIndex identifies the assertion function's frame (e.g. Assert/Require) using the same
// convention as runtime.Caller seen from FromBool. The frame immediately above it is the user
// code that wrote the call, that is where the call expression lives (File/Line); while the
// assertion frame itself provides FuncName. Reading both from one CallersFrames iterator keeps
// them anchored to a single skip value, instead of two indices that must be kept in lockstep.
func resolveCaller(stackIndex int) (code.Caller, bool) {
	// +2 converts FromBool's runtime.Caller convention to runtime.Callers as seen from here:
	// +1 for runtime.Callers vs runtime.Caller skip semantics, +1 for this frame.
	var pcs [16]uintptr

	n := runtime.Callers(stackIndex+2, pcs[:])
	if n == 0 {
		return code.Caller{}, false
	}

	frames := runtime.CallersFrames(pcs[:n])

	frame, more := frames.Next() // the assertion function (e.g. Assert)
	if !more {
		return code.Caller{}, false
	}

	callFrame, _ := frames.Next() // the code that called the assertion

	// shortFuncName reduces a fully-qualified runtime function name to its final identifier,
	// e.g. "github.com/krostar/test.Assert" -> "Assert".
	shortFuncName := func(name string) string {
		if _, after, found := strings.CutLast(name, "."); found {
			return after
		}
		return name
	}

	return code.Caller{
		File:     callFrame.File,
		Line:     callFrame.Line,
		FuncName: shortFuncName(frame.Function),
	}, true
}

// customizeASTExprRepr generates a representation of an AST expression,
// customizing it based on the type and context of the expression.
//
// `pkg` provides type information for the expression.
// `result` is the result of the assertion, used to tailor the message.
// `expr` is the AST expression to represent.
//
// It returns the formatted string representation of the expression and
// an error if any occurred during the processing.
//
//nolint:goconst // some hardcoded values could be consts, but for readability reasons it seems better to keep them raw
func customizeASTExprRepr(pkg *packages.Package, result bool, expr ast.Expr) (string, error) {
	typ := pkg.TypesInfo.TypeOf(expr)

	switch expr := expr.(type) {
	case *ast.BinaryExpr:
		x, y := genericASTExprToString(pkg, expr.X), genericASTExprToString(pkg, expr.Y)

		switch {
		case expr.Op == token.LAND || expr.Op == token.LOR:
			var err error
			if x, err = customizeASTExprRepr(pkg, result, expr.X); err != nil {
				return "", fmt.Errorf("unable to get LAND/LOR %T.X custom repr: %v", expr, err)
			}

			if y, err = customizeASTExprRepr(pkg, result, expr.Y); err != nil {
				return "", fmt.Errorf("unable to get LAND/LOR %T.Y custom repr: %v", expr, err)
			}

			var sep string
			switch expr.Op {
			case token.LAND:
				if result {
					sep = ", and "
				} else {
					sep = ", or "
				}
			case token.LOR:
				if result {
					sep = ", or "
				} else {
					sep = ", and "
				}
			default:
				return "", fmt.Errorf("unhandled binary operator %v", expr.Op)
			}

			return x + sep + y, nil
		case expr.Op == token.EQL || expr.Op == token.NEQ:
			resultIsEqual := (expr.Op == token.EQL && result) || (expr.Op == token.NEQ && !result)
			xIsFunc := isExprFunc(pkg, expr.X)
			xIsFuncRetuningError := isExprFuncReturningOnlyError(pkg, expr.X)
			yIsNil := isExprNil(pkg, expr.Y)
			yIsBool, yBoolValue := isExprBool(pkg, expr.Y), getExprBoolValue(pkg, expr.Y)

			switch {
			case xIsFunc && xIsFuncRetuningError && yIsNil && resultIsEqual:
				return x + " returned no error", nil
			case xIsFunc && xIsFuncRetuningError && yIsNil && !resultIsEqual:
				return x + " returned an error", nil
			case xIsFunc && yIsNil && resultIsEqual:
				return x + " returned nil", nil
			case xIsFunc && yIsNil && !resultIsEqual:
				return x + " returned not nil", nil
			case xIsFunc && yIsBool && yBoolValue != nil:
				return fmt.Sprintf("%s returned %t", x, *yBoolValue == resultIsEqual), nil
			case !xIsFunc && yIsNil && resultIsEqual:
				return x + " is nil", nil
			case !xIsFunc && yIsNil && !resultIsEqual:
				return x + " is not nil", nil
			case !xIsFunc && yIsBool && resultIsEqual && yBoolValue != nil:
				return fmt.Sprintf("%s is %t", x, *yBoolValue), nil
			case !xIsFunc && yIsBool && resultIsEqual && yBoolValue == nil:
				return fmt.Sprintf("%s is equal to %s", x, y), nil
			case !xIsFunc && yIsBool && !resultIsEqual && yBoolValue != nil:
				return fmt.Sprintf("%s is not %t", x, *yBoolValue), nil
			case !xIsFunc && yIsBool && !resultIsEqual && yBoolValue == nil:
				return fmt.Sprintf("%s is not equal to %s", x, y), nil
			default:
				if resultIsEqual {
					return x + " is equal to " + y, nil
				}
				return x + " is not equal to " + y, nil
			}
		case (expr.Op == token.GTR && result) || (expr.Op == token.LEQ && !result):
			return x + " is greater than " + y, nil
		case (expr.Op == token.GEQ && !result) || (expr.Op == token.LSS && result):
			return x + " is less than " + y, nil
		case (expr.Op == token.GEQ && result) || (expr.Op == token.LSS && !result):
			return x + " is greater than or equal to " + y, nil
		case (expr.Op == token.GTR && !result) || (expr.Op == token.LEQ && result):
			return x + " is less than or equal to " + y, nil
		default:
			return "", fmt.Errorf("unhandled binary operator %v", expr.Op)
		}

	case *ast.CallExpr:
		// a type conversion such as bool(v) is syntactically a call, but nothing is "returned"
		if tv, ok := pkg.TypesInfo.Types[expr.Fun]; ok && tv.IsType() {
			return fmt.Sprintf("%s is %t", genericASTExprToString(pkg, expr), result), nil
		}

		var p, t string
		switch fun := expr.Fun.(type) {
		case *ast.FuncLit:
			return fmt.Sprintf("%s returned %t", genericASTExprToString(pkg, expr), result), nil
		case *ast.Ident:
			var err error
			if p, t, err = getIdentSelector(pkg, fun); err != nil {
				return "", fmt.Errorf("unable to get func ident selector from %T: %v", expr, err)
			}
		case *ast.SelectorExpr:
			var err error
			if p, t, err = getIdentSelector(pkg, fun.Sel); err != nil {
				return "", fmt.Errorf("unable to get func.Sel selector from %T: %v", expr, err)
			}
		default:
			// callable resolved dynamically (e.g. funcs[0](), get()()): there is no
			// static selector to match a known helper, so leave p/t empty and fall
			// through to the generic "function ... returned %t" representation below.
		}

		// the helpers below are described with their two arguments, which the ast does not
		// have when they are the results of a single call, like strings.Contains(pair())
		if len(expr.Args) != 2 {
			return fmt.Sprintf("function %s returned %t", genericASTExprToString(pkg, expr), result), nil
		}

		describeArgs := func(positive, negative string) (string, error) {
			verb := negative
			if result {
				verb = positive
			}

			return fmt.Sprintf("%s %s %s", genericASTExprToString(pkg, expr.Args[0]), verb, genericASTExprToString(pkg, expr.Args[1])), nil
		}

		switch p + "." + t {
		case "bytes.Contains", "slices.Contains", "strings.Contains":
			return describeArgs("contains", "does not contain")
		case "bytes.HasPrefix", "strings.HasPrefix":
			return describeArgs("starts with", "does not start with")
		case "bytes.HasSuffix", "strings.HasSuffix":
			return describeArgs("ends with", "does not end with")
		case "bytes.Equal", "maps.Equal", "reflect.DeepEqual", "slices.Equal":
			return describeArgs("is equal to", "is not equal to")
		case "bytes.EqualFold", "strings.EqualFold":
			return describeArgs("is equal (ignoring case) to", "is not equal (ignoring case) to")
		case "errors.Is":
			if result {
				return fmt.Sprintf("%s's error tree contains %s", genericASTExprToString(pkg, expr.Args[0]), genericASTExprToString(pkg, expr.Args[1])), nil
			}
			return fmt.Sprintf("%s is not in the error tree of %s", genericASTExprToString(pkg, expr.Args[1]), genericASTExprToString(pkg, expr.Args[0])), nil
		case "errors.As":
			target := pkg.TypesInfo.TypeOf(expr.Args[1])
			if pointer, isPointer := target.Underlying().(*types.Pointer); isPointer {
				target = pointer.Elem()
			}

			if result {
				return fmt.Sprintf("%s can be defined as %s", genericASTExprToString(pkg, expr.Args[0]), target), nil
			}
			return fmt.Sprintf("%s cannot be defined as %s", genericASTExprToString(pkg, expr.Args[0]), target), nil
		default:
			return fmt.Sprintf("function %s returned %t", genericASTExprToString(pkg, expr), result), nil
		}

	case *ast.Ident:
		obj := pkg.TypesInfo.ObjectOf(expr)
		switch obj := obj.(type) {
		case *types.Var:
			return fmt.Sprintf("var %s is %t", obj.Name(), result), nil
		case *types.Const:
			if typ, ok := typ.(*types.Basic); ok && (typ.Kind() == types.Bool || typ.Kind() == types.UntypedBool) && obj.Parent() == types.Universe {
				return "literal " + obj.Name(), nil
			}
			return fmt.Sprintf("const %s is %t", obj.Name(), result), nil
		default:
			return "", fmt.Errorf("unexpected ident obj of type %T", obj)
		}

	case *ast.FuncLit:
		// A bare function literal (not a call) can appear as the arg when getASTCallExprAtLine
		// picks the wrong outer CallExpr (e.g. when Assert is nested inside a func literal on
		// the same source line). Return a graceful fallback rather than an error.
		return fmt.Sprintf("func literal is %t", result), nil

	case *ast.ParenExpr:
		return customizeASTExprRepr(pkg, result, expr.X)

	case *ast.SelectorExpr, *ast.IndexExpr, *ast.StarExpr, *ast.TypeAssertExpr:
		return fmt.Sprintf("%s is %t", genericASTExprToString(pkg, expr), result), nil

	case *ast.UnaryExpr:
		switch expr.Op {
		case token.NOT:
			return customizeASTExprRepr(pkg, !result, expr.X)
		case token.ARROW:
			return fmt.Sprintf("%s is %t", genericASTExprToString(pkg, expr), result), nil
		default:
			return "", fmt.Errorf("unhandled unary operator %v", expr.Op)
		}

	default:
		return "", fmt.Errorf("unhandled expr type %T", expr)
	}
}

func genericASTExprToString(pkg *packages.Package, expr ast.Expr) string {
	var buf bytes.Buffer
	if err := format.Node(&buf, pkg.Fset, expr); err != nil {
		return fmt.Sprintf("<error formatting expression: %v>", err)
	}
	return buf.String()
}

func isExprNil(pkg *packages.Package, expr ast.Expr) bool {
	if expr == nil {
		return false
	}

	ident, ok := expr.(*ast.Ident)
	if !ok {
		return false
	}

	_, ok = pkg.TypesInfo.ObjectOf(ident).(*types.Nil)
	return ok
}

func isExprBool(pkg *packages.Package, expr ast.Expr) bool {
	if expr == nil {
		return false
	}

	typ := pkg.TypesInfo.TypeOf(expr)

	basic, ok := typ.(*types.Basic)
	if !ok {
		return false
	}

	return basic.Kind() == types.Bool || basic.Kind() == types.UntypedBool
}

func isExprFunc(_ *packages.Package, expr ast.Expr) bool {
	if expr == nil {
		return false
	}

	_, ok := expr.(*ast.CallExpr)
	return ok
}

func isExprFuncReturningOnlyError(pkg *packages.Package, expr ast.Expr) bool {
	if expr == nil {
		return false
	}

	cae, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}

	typ := pkg.TypesInfo.TypeOf(cae.Fun)
	if typ == nil {
		return false
	}

	sig, ok := typ.(*types.Signature)
	if !ok {
		return false
	}

	t := sig.Results()
	if t.Len() != 1 {
		return false
	}

	return types.Identical(t.At(0).Type(), types.Universe.Lookup("error").Type())
}

func getIdentSelector(pkg *packages.Package, expr *ast.Ident) (string, string, error) {
	if expr == nil {
		return "", "", nil
	}

	obj := pkg.TypesInfo.ObjectOf(expr)
	if obj == nil {
		return "", "", errors.New("ident object is nil")
	}

	if obj.Pkg() == nil {
		return "", obj.Name(), nil
	}

	return obj.Pkg().Path(), obj.Name(), nil
}

func getExprBoolValue(pkg *packages.Package, expr ast.Expr) *bool {
	if pkg == nil || expr == nil {
		return nil
	}

	if tv, ok := pkg.TypesInfo.Types[expr]; ok && tv.IsValue() {
		if tv.Value != nil && tv.Value.Kind() == constant.Bool {
			return new(constant.BoolVal(tv.Value))
		}
	}

	return nil
}
