package examples

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
)

// AEPCLIRenderer renders OperationExamples as aepcli commands matching the
// Cobra subcommand and flag conventions of aepcli/internal/service.
type AEPCLIRenderer struct{}

func (AEPCLIRenderer) Name() string { return "aepcli" }

// RenderSnippet translates ex into an aepcli shell command. Returns (nil, nil)
// for operations not exposed by aepcli (such as Apply/PUT, collection custom
// methods, or the AEP-151 operation resource).
func (AEPCLIRenderer) RenderSnippet(spec *model.Spec, ex *OperationExample, opts SnippetOptions) (*Snippet, error) {
	if spec == nil || ex == nil || ex.Resource == nil || ex.Resource.IsOperation {
		return nil, nil
	}
	if ex.MethodKind == MethodApply {
		return nil, nil
	}
	if ex.MethodKind == MethodCustom && (ex.CustomMethod == nil || ex.CustomMethod.IsCollection) {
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
	// Parent flags strip trailing "_id" per aepcli/internal/service/resource_definition.go.
	for _, pa := range ex.ParentArgs {
		flagName := strings.TrimSuffix(pa.Param.RawName, "_id")
		flags = append(flags, fmt.Sprintf("--%s %s", flagName, shellQuoteIfNeeded(pa.Value)))
	}

	// Body field flags for Create, Update, and POST Custom methods.
	if ex.RequestBody != nil && ex.RequestBody.Kind == ValueObject {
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

	if len(flags) == 0 {
		return &Snippet{
			Lang:   "shell",
			Label:  "aepcli",
			Source: head,
		}, nil
	}

	var sb strings.Builder
	sb.WriteString(head)
	for _, f := range flags {
		sb.WriteString(" \\\n  ")
		sb.WriteString(f)
	}

	return &Snippet{
		Lang:   "shell",
		Label:  "aepcli",
		Source: sb.String(),
	}, nil
}

func formatCLIFieldFlag(name string, v *Value) (string, bool, error) {
	switch v.Kind {
	case ValueString:
		return fmt.Sprintf("--%s %s", name, shellQuoteIfNeeded(v.StringVal)), true, nil
	case ValueInt:
		return fmt.Sprintf("--%s %d", name, v.IntVal), true, nil
	case ValueFloat:
		return fmt.Sprintf("--%s %g", name, v.FloatVal), true, nil
	case ValueBool:
		return fmt.Sprintf("--%s=%t", name, v.BoolVal), true, nil
	case ValueEnum:
		return fmt.Sprintf("--%s %s", name, shellQuoteIfNeeded(fmt.Sprintf("%v", v.EnumRaw))), true, nil
	case ValueArray:
		// Scalar arrays use CSV syntax (aepcli ArrayFlag); object arrays use compact JSON.
		allScalar := true
		parts := make([]string, 0, len(v.Elements))
		for _, elem := range v.Elements {
			if elem == nil {
				continue
			}
			switch elem.Kind {
			case ValueString, ValueInt, ValueFloat, ValueBool, ValueEnum:
				parts = append(parts, scalarToString(elem))
			default:
				allScalar = false
			}
		}
		if allScalar {
			return fmt.Sprintf("--%s %s", name, shellQuoteIfNeeded(strings.Join(parts, ","))), true, nil
		}
		jb, err := json.Marshal(v.ToJSONValue())
		if err != nil {
			return "", false, err
		}
		return fmt.Sprintf("--%s '%s'", name, strings.ReplaceAll(string(jb), "'", `'\''`)), true, nil
	case ValueObject, ValueMap, ValueRawJSON:
		jb, err := json.Marshal(v.ToJSONValue())
		if err != nil {
			return "", false, err
		}
		return fmt.Sprintf("--%s '%s'", name, strings.ReplaceAll(string(jb), "'", `'\''`)), true, nil
	default:
		return "", false, nil
	}
}

func shellQuoteIfNeeded(s string) string {
	if s == "" {
		return `""`
	}
	safe := true
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' || r == '/' || r == ':' || r == ',') {
			safe = false
			break
		}
	}
	if safe {
		return s
	}
	return fmt.Sprintf("%q", s)
}
