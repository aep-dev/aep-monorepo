package examples

import (
	"encoding/json"
	"fmt"
	"strings"

	aepcli "github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/cli"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
)

// AEPCLIRenderer renders OperationExamples as aepcli commands using the shared
// gating, flag naming, schema classification, and CSV rules from aep-lib-go/pkg/cli.
type AEPCLIRenderer struct{}

func (AEPCLIRenderer) Name() string { return "aepcli" }

// RenderSnippet translates ex into an aepcli shell command. Returns (nil, nil)
// for operations not exposed by aepcli (Apply/PUT, collection custom methods,
// singleton instance operations without a resource ID, or AEP-151 operations).
func (AEPCLIRenderer) RenderSnippet(spec *model.Spec, ex *OperationExample, opts SnippetOptions) (*Snippet, error) {
	if spec == nil || ex == nil || ex.Resource == nil || ex.Resource.IsOperation {
		return nil, nil
	}
	isCollectionCustom := ex.MethodKind == MethodCustom && (ex.CustomMethod == nil || ex.CustomMethod.IsCollection)
	if !aepcli.SupportsMethod(string(ex.MethodKind), isCollectionCustom, ex.ResourceID != "") {
		return nil, nil
	}

	cliPrefix := strings.TrimSpace(opts.CLI)
	if cliPrefix == "" {
		cliPrefix = "aepcli"
	}

	r := ex.Resource
	var head string
	switch ex.MethodKind {
	case MethodCreate:
		if r.Methods.Create != nil && r.Methods.Create.SupportsUserSettableID && ex.ResourceID != "" {
			head = fmt.Sprintf("%s %s create %s", cliPrefix, r.Singular, shellQuoteIfNeeded(ex.ResourceID))
		} else {
			head = fmt.Sprintf("%s %s create", cliPrefix, r.Singular)
		}
	case MethodGet:
		head = fmt.Sprintf("%s %s get %s", cliPrefix, r.Singular, shellQuoteIfNeeded(ex.ResourceID))
	case MethodList:
		head = fmt.Sprintf("%s %s list", cliPrefix, r.Singular)
	case MethodUpdate:
		head = fmt.Sprintf("%s %s update %s", cliPrefix, r.Singular, shellQuoteIfNeeded(ex.ResourceID))
	case MethodDelete:
		head = fmt.Sprintf("%s %s delete %s", cliPrefix, r.Singular, shellQuoteIfNeeded(ex.ResourceID))
	case MethodCustom:
		head = fmt.Sprintf("%s %s :%s %s", cliPrefix, r.Singular, ex.CustomMethod.Name, shellQuoteIfNeeded(ex.ResourceID))
	default:
		return nil, nil
	}

	var flags []string
	for _, pa := range ex.ParentArgs {
		flagName := aepcli.ParentFlagName(pa.Param.RawName)
		flags = append(flags, fmt.Sprintf("--%s %s", flagName, shellQuoteIfNeeded(pa.Value)))
	}

	// Body field flags for Create, Update, and POST Custom methods (per aep-lib-go/pkg/cli).
	emitBodyFlags := ex.MethodKind == MethodCreate || ex.MethodKind == MethodUpdate ||
		(ex.MethodKind == MethodCustom && ex.CustomMethod != nil && aepcli.CustomMethodSupportsBodyFlags(ex.CustomMethod.HTTPMethod))
	if emitBodyFlags && ex.RequestBody != nil && ex.RequestBody.Kind == ValueObject {
		for _, fv := range ex.RequestBody.Fields {
			if fv.Field == nil || fv.Value == nil || fv.Value.Kind == ValueNull {
				continue
			}
			flag, ok, err := formatCLIFieldFlag(fv.Field.JSONName, fv.Value)
			if err != nil {
				return nil, err
			}
			if ok {
				flags = append(flags, flag)
			}
		}
	}

	var lines []string
	if len(flags) == 0 {
		lines = append(lines, head)
	} else {
		lines = append(lines, head+" \\")
		for i, f := range flags {
			suffix := " \\"
			if i == len(flags)-1 {
				suffix = ""
			}
			lines = append(lines, "  "+f+suffix)
		}
	}

	return &Snippet{
		Lang:   "shell",
		Label:  "aepcli",
		Source: strings.Join(lines, "\n"),
	}, nil
}

func formatCLIFieldFlag(name string, v *Value) (string, bool, error) {
	switch v.Kind {
	case ValueNull:
		return "", false, nil
	case ValueString:
		return fmt.Sprintf("--%s %s", name, shellQuoteIfNeeded(v.StringVal)), true, nil
	case ValueInt:
		return fmt.Sprintf("--%s %d", name, v.IntVal), true, nil
	case ValueFloat:
		return fmt.Sprintf("--%s %g", name, v.FloatVal), true, nil
	case ValueBool:
		if v.BoolVal {
			return "--" + name, true, nil
		}
		return fmt.Sprintf("--%s=false", name), true, nil
	case ValueEnum:
		return fmt.Sprintf("--%s %s", name, shellQuoteIfNeeded(fmt.Sprintf("%v", v.EnumRaw))), true, nil
	case ValueArray:
		if len(v.Elements) == 0 {
			// Empty CSV fails csv.NewReader with io.EOF; omit empty array flags.
			return "", false, nil
		}
		// Match aep-lib-go/pkg/cli.SchemaFieldFlagKind: scalar arrays use RFC 4180 CSV,
		// while arrays of objects/nested arrays use JSONFlag.
		if isScalarArrayValue(v) {
			parts := make([]string, 0, len(v.Elements))
			for _, el := range v.Elements {
				if el == nil || el.Kind == ValueNull {
					continue
				}
				switch el.Kind {
				case ValueString:
					parts = append(parts, el.StringVal)
				case ValueInt:
					parts = append(parts, fmt.Sprintf("%d", el.IntVal))
				case ValueFloat:
					parts = append(parts, fmt.Sprintf("%g", el.FloatVal))
				case ValueBool:
					parts = append(parts, fmt.Sprintf("%t", el.BoolVal))
				case ValueEnum:
					parts = append(parts, fmt.Sprintf("%v", el.EnumRaw))
				}
			}
			encoded, ok, err := aepcli.FormatCSVArray(parts)
			if err != nil || !ok {
				return "", false, err
			}
			return fmt.Sprintf("--%s %s", name, shellQuoteIfNeeded(encoded)), true, nil
		}
		b, err := json.Marshal(v.ToJSONValue())
		if err != nil {
			return "", false, err
		}
		return fmt.Sprintf("--%s %s", name, shellSingleQuote(string(b))), true, nil
	case ValueObject, ValueMap, ValueRawJSON:
		b, err := json.Marshal(v.ToJSONValue())
		if err != nil {
			return "", false, err
		}
		return fmt.Sprintf("--%s %s", name, shellSingleQuote(string(b))), true, nil
	default:
		return "", false, nil
	}
}

func isScalarArrayValue(v *Value) bool {
	if v == nil {
		return false
	}
	if v.Type != nil && v.Type.Elem != nil {
		switch v.Type.Elem.Kind {
		case model.TypeString, model.TypeInt32, model.TypeInt64, model.TypeFloat32, model.TypeFloat64, model.TypeBool, model.TypeEnum:
			return true
		default:
			return false
		}
	}
	for _, el := range v.Elements {
		if el == nil || el.Kind == ValueNull {
			continue
		}
		switch el.Kind {
		case ValueString, ValueInt, ValueFloat, ValueBool, ValueEnum:
		default:
			return false
		}
	}
	return true
}

// shellQuoteIfNeeded returns s verbatim when it consists only of shell-safe
// literal characters, or POSIX single-quoted otherwise.
func shellQuoteIfNeeded(s string) string {
	if s == "" {
		return "''"
	}
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') ||
			r == '-' || r == '_' || r == '.' || r == '/' || r == ':' || r == ',' || r == '@') {
			return shellSingleQuote(s)
		}
	}
	return s
}

// shellSingleQuote produces a POSIX shell single-quoted literal safe against
// `$`, backtick, and backslash expansion.
func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
