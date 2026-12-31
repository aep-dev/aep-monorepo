package examples

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
)

// CurlRenderer renders OperationExamples as copy-pasteable shell cURL commands.
type CurlRenderer struct{}

func (CurlRenderer) Name() string { return "curl" }

// RenderSnippet translates ex into a cURL snippet with server URL, auth header
// placeholders, query args, headers, and formatted JSON body.
func (CurlRenderer) RenderSnippet(spec *model.Spec, ex *OperationExample, opts SnippetOptions) (*Snippet, error) {
	if spec == nil || ex == nil {
		return nil, nil
	}

	baseURL := strings.TrimRight(strings.TrimSpace(spec.ServerURL), "/")
	if baseURL == "" {
		baseURL = "https://api.example.com"
	}
	relPath := buildConcreteURLPath(ex)
	fullURL := baseURL + relPath

	if len(ex.QueryArgs) > 0 {
		q := url.Values{}
		for _, qa := range ex.QueryArgs {
			if qa.Value == nil || qa.Value.Kind == ValueNull {
				continue
			}
			q.Add(qa.Name, scalarToQueryString(qa.Value))
		}
		if encoded := q.Encode(); encoded != "" {
			fullURL += "?" + encoded
		}
	}

	method := strings.ToUpper(ex.HTTPMethod)
	var lines []string
	if method == "GET" {
		lines = append(lines, fmt.Sprintf("curl %s", shellSingleQuote(fullURL)))
	} else {
		lines = append(lines, fmt.Sprintf("curl -X %s %s", method, shellSingleQuote(fullURL)))
	}

	// Auth header placeholder from primary auth scheme (double quotes intentionally
	// allow env-var placeholders like $TOKEN / $API_KEY to expand in the user's shell).
	if len(spec.AuthSchemes) > 0 {
		auth := spec.AuthSchemes[0]
		switch auth.Kind {
		case model.AuthKindBearer, model.AuthKindOAuth2, model.AuthKindOIDC:
			lines = append(lines, `  -H "Authorization: Bearer $TOKEN"`)
		case model.AuthKindAPIKey:
			if strings.EqualFold(auth.In, "header") && auth.ParamName != "" {
				lines = append(lines, fmt.Sprintf(`  -H "%s: $API_KEY"`, escapeDoubleQuotedShell(auth.ParamName)))
			}
		case model.AuthKindBasic:
			lines = append(lines, `  -u "$USERNAME:$PASSWORD"`)
		}
	}

	for _, h := range ex.Headers {
		lines = append(lines, fmt.Sprintf("  -H %s", shellSingleQuote(h.Name+": "+h.Value)))
	}

	if ex.RequestBody != nil {
		ct := ex.ContentType
		if ct == "" {
			ct = "application/json"
		}
		lines = append(lines, fmt.Sprintf("  -H %s", shellSingleQuote("Content-Type: "+ct)))
		bodyJSON, err := ex.RequestBody.MarshalPrettyJSON()
		if err != nil {
			return nil, fmt.Errorf("marshaling cURL request body: %w", err)
		}
		lines = append(lines, fmt.Sprintf("  -d %s", shellSingleQuote(bodyJSON)))
	}

	var b strings.Builder
	for i, line := range lines {
		b.WriteString(line)
		if i < len(lines)-1 {
			b.WriteString(" \\\n")
		}
	}

	return &Snippet{
		Lang:   "shell",
		Label:  "cURL",
		Source: b.String(),
	}, nil
}

func buildConcreteURLPath(ex *OperationExample) string {
	// Substitute path placeholders in ex.PathKey with concrete example values so
	// any PathPrefix (e.g. "/v1") and custom method ":action" suffix are preserved.
	p := ex.PathKey
	for _, pa := range ex.ParentArgs {
		p = strings.ReplaceAll(p, "{"+pa.Param.RawName+"}", url.PathEscape(pa.Value))
	}
	if ex.Pattern.IDParam != nil && ex.ResourceID != "" {
		p = strings.ReplaceAll(p, "{"+ex.Pattern.IDParam.RawName+"}", url.PathEscape(ex.ResourceID))
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return p
}

func scalarToQueryString(v *Value) string {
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

func escapeDoubleQuotedShell(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`, "`", "\\`")
	return r.Replace(s)
}
