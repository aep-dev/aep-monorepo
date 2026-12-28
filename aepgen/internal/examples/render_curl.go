package examples

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
)

// CurlRenderer renders OperationExamples as cURL shell commands.
type CurlRenderer struct{}

func (CurlRenderer) Name() string { return "curl" }

// RenderSnippet translates ex into a ready-to-run cURL command.
func (CurlRenderer) RenderSnippet(spec *model.Spec, ex *OperationExample, _ SnippetOptions) (*Snippet, error) {
	if spec == nil || ex == nil {
		return nil, nil
	}

	baseURL := strings.TrimRight(strings.TrimSpace(spec.ServerURL), "/")
	if baseURL == "" {
		baseURL = "https://api.example.com"
	}

	resolvedPath := substitutePath(ex)
	fullURL := baseURL + resolvedPath

	if len(ex.QueryArgs) > 0 {
		q := url.Values{}
		for _, qa := range ex.QueryArgs {
			if qa.Value != nil {
				q.Set(qa.Name, scalarToString(qa.Value))
			}
		}
		if encoded := q.Encode(); encoded != "" {
			fullURL += "?" + encoded
		}
	}

	method := strings.ToUpper(ex.HTTPMethod)
	var lines []string
	if method == "GET" {
		lines = append(lines, fmt.Sprintf("curl %q", fullURL))
	} else {
		lines = append(lines, fmt.Sprintf("curl -X %s %q", method, fullURL))
	}

	// Include primary auth scheme hint when declared.
	if len(spec.AuthSchemes) > 0 {
		switch spec.AuthSchemes[0].Kind {
		case model.AuthKindBearer, model.AuthKindOAuth2, model.AuthKindOIDC:
			lines = append(lines, `  -H "Authorization: Bearer $TOKEN"`)
		case model.AuthKindAPIKey:
			if strings.EqualFold(spec.AuthSchemes[0].In, "header") && spec.AuthSchemes[0].ParamName != "" {
				lines = append(lines, fmt.Sprintf(`  -H "%s: $API_KEY"`, spec.AuthSchemes[0].ParamName))
			}
		case model.AuthKindBasic:
			lines = append(lines, `  -u "$USERNAME:$PASSWORD"`)
		}
	}

	for _, h := range ex.Headers {
		lines = append(lines, fmt.Sprintf("  -H %q", h.Name+": "+h.Value))
	}

	if ex.RequestBody != nil {
		ct := ex.ContentType
		if ct == "" {
			ct = "application/json"
		}
		lines = append(lines, fmt.Sprintf(`  -H "Content-Type: %s"`, ct))
		bodyJSON, err := ex.RequestBody.MarshalPrettyJSON()
		if err != nil {
			return nil, fmt.Errorf("marshaling cURL body for %s %s: %w", ex.HTTPMethod, ex.PathKey, err)
		}
		lines = append(lines, fmt.Sprintf("  -d '%s'", strings.ReplaceAll(bodyJSON, "'", `'\''`)))
	}

	var sb strings.Builder
	for i, line := range lines {
		sb.WriteString(line)
		if i < len(lines)-1 {
			sb.WriteString(" \\\n")
		}
	}

	return &Snippet{
		Lang:   "shell",
		Label:  "cURL",
		Source: sb.String(),
	}, nil
}

func substitutePath(ex *OperationExample) string {
	p := ex.PathKey
	for _, pa := range ex.ParentArgs {
		p = strings.ReplaceAll(p, "{"+pa.Param.RawName+"}", url.PathEscape(pa.Value))
	}
	if ex.Pattern.IDParam != nil && ex.ResourceID != "" {
		p = strings.ReplaceAll(p, "{"+ex.Pattern.IDParam.RawName+"}", url.PathEscape(ex.ResourceID))
	}
	return p
}

func scalarToString(v *Value) string {
	if v == nil {
		return ""
	}
	switch v.Kind {
	case ValueString:
		return v.StringVal
	case ValueInt:
		return fmt.Sprintf("%d", v.IntVal)
	case ValueFloat:
		return fmt.Sprintf("%g", v.FloatVal)
	case ValueBool:
		if v.BoolVal {
			return "true"
		}
		return "false"
	case ValueEnum:
		return fmt.Sprintf("%v", v.EnumRaw)
	default:
		return ""
	}
}
