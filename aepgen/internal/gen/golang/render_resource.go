package golang

import (
	"fmt"
	"strings"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
)

type clientServiceView struct {
	PascalPlural string
	Singular     string
}

type clientView struct {
	PackageName   string
	RuntimeImport string
	ServerURL     string
	SpecName      string
	Services      []clientServiceView
}

func buildClientView(pkgName, runtimeImport string, spec *model.Spec) clientView {
	v := clientView{
		PackageName:   pkgName,
		RuntimeImport: runtimeImport,
		ServerURL:     spec.ServerURL,
		SpecName:      spec.Name,
	}
	for _, r := range spec.Resources {
		if r.IsOperation {
			continue
		}
		v.Services = append(v.Services, clientServiceView{
			PascalPlural: r.PascalPlural,
			Singular:     r.Singular,
		})
	}
	return v
}

type transportCallView struct {
	HTTPMethodExpr string
	PathExpr       string
	QueryExpr      string
	HeadersExpr    string
	ContentType    string
	BodyExpr       string
	IdempotentExpr string
	IsLongRunning  bool
	RespInner      string
}

func newTransportCall(spec transportCallView) transportCallView {
	if spec.HeadersExpr == "" {
		spec.HeadersExpr = "cfg.headers"
	}
	if spec.IsLongRunning && spec.RespInner == "" {
		spec.RespInner = "struct{}"
	}
	return spec
}

type createMethodView struct {
	SigArgs             string
	RetType             string
	DelegatesToByParent bool
	ParentExpr          string
	ParentTemplate      string
	SupportsRequestID   bool
	Call                transportCallView
}

type getMethodView struct {
	Call         transportCallView
	HasGetByID   bool
	ByIDSig      string
	ByIDPathExpr string
}

type listMethodView struct {
	ItemsField         string
	NextPageTokenField string
	HasUnreachable     bool
	SupportsFilter     bool
	SupportsOrderBy    bool
	SupportsSkip       bool
	SigPrefix          string
	CallPrefix         string
	Call               transportCallView
}

type updateMethodView struct {
	RetType string
	Call    transportCallView
}

type applyMethodView struct {
	RetType string
	Call    transportCallView
}

type deleteMethodView struct {
	Doc           string
	RetSignature  string
	SupportsForce bool
	Call          transportCallView
}

type customMethodView struct {
	Name         string
	PascalName   string
	SigArgs      string
	RetSignature string
	HasReq       bool
	Call         transportCallView
}

type resourceView struct {
	PackageName    string
	RuntimeImport  string
	StdImports     []string
	Singular       string
	Plural         string
	PascalSingular string
	PascalPlural   string
	Description    string
	ReadFields     []structFieldView
	HasCreateInput bool
	CreateFields   []structFieldView
	HasUpdate      bool
	UpdateFields   []structFieldView
	Create         *createMethodView
	Get            *getMethodView
	List           *listMethodView
	Update         *updateMethodView
	Apply          *applyMethodView
	Delete         *deleteMethodView
	CustomMethods  []customMethodView
}

func customMethodHTTPConst(method string) (string, error) {
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case "GET":
		return "http.MethodGet", nil
	case "POST":
		return "http.MethodPost", nil
	case "PUT":
		return "http.MethodPut", nil
	case "PATCH":
		return "http.MethodPatch", nil
	case "DELETE":
		return "http.MethodDelete", nil
	default:
		return "", fmt.Errorf("unsupported custom method HTTP verb %q", method)
	}
}

func buildResourceView(pkgName, runtimeImport string, r *model.Resource) (resourceView, error) {
	needsJSON := false
	needsIter := r.Methods.List != nil
	needsStrconv := r.Methods.List != nil || (r.Methods.Delete != nil && r.Methods.Delete.SupportsForce)
	needsURL := r.Methods.Create != nil || r.Methods.List != nil || (r.Methods.Delete != nil && r.Methods.Delete.SupportsForce)
	needsStrings := false
	needsFmt := false
	needsContext := r.Methods.Get != nil || r.Methods.List != nil || r.Methods.Create != nil ||
		r.Methods.Update != nil || r.Methods.Apply != nil || r.Methods.Delete != nil || len(r.CustomMethods) > 0
	needsHTTP := needsContext

	v := resourceView{
		PackageName:    pkgName,
		RuntimeImport:  runtimeImport,
		Singular:       r.Singular,
		Plural:         r.Plural,
		PascalSingular: r.PascalSingular,
		PascalPlural:   r.PascalPlural,
		Description:    r.Description,
		HasCreateInput: r.Methods.Create != nil || r.Methods.Apply != nil,
		HasUpdate:      r.Methods.Update != nil,
	}

	// 1. Read fields.
	usedRead := map[string]int{}
	hasPathField := false
	for _, f := range r.ReadFields {
		if f.JSONName == "path" {
			hasPathField = true
		}
		expr, nj := goTypeExpr(f.Type, false)
		if nj {
			needsJSON = true
		}
		tag := f.JSONName
		if !f.Required && f.JSONName != "path" {
			tag += ",omitempty"
		}
		v.ReadFields = append(v.ReadFields, structFieldView{
			FieldName:   uniqueGoFieldName(f.PascalName, usedRead),
			TypeExpr:    expr,
			Tag:         tag,
			Description: f.Description,
		})
	}
	if !hasPathField {
		pathFieldName := uniqueGoFieldName("Path", usedRead)
		v.ReadFields = append(v.ReadFields, structFieldView{
			FieldName:   pathFieldName,
			TypeExpr:    "string",
			Tag:         "path,omitempty",
			Description: fmt.Sprintf("%s is the server-assigned canonical AEP path of the %s.", pathFieldName, r.Singular),
		})
	}

	// 2. CreateInput fields.
	if v.HasCreateInput {
		usedCreate := map[string]int{}
		for _, f := range r.CreateFields {
			expr, nj := goTypeExpr(f.Type, false)
			if nj {
				needsJSON = true
			}
			tag := f.JSONName
			if !f.Required {
				if !isGoNillable(f.Type) {
					expr = "*" + expr
				}
				tag += ",omitempty"
			}
			v.CreateFields = append(v.CreateFields, structFieldView{
				FieldName:   uniqueGoFieldName(f.PascalName, usedCreate),
				TypeExpr:    expr,
				Tag:         tag,
				Description: f.Description,
			})
		}
	}

	// 3. UpdateInput fields.
	if v.HasUpdate {
		usedUpdate := map[string]int{}
		for _, f := range r.UpdateFields {
			inner, nj := goOptInnerType(f.Type)
			if nj {
				needsJSON = true
			}
			v.UpdateFields = append(v.UpdateFields, structFieldView{
				FieldName:   uniqueGoFieldName(f.PascalName, usedUpdate),
				TypeExpr:    inner,
				Tag:         f.JSONName + ",omitzero",
				Description: f.Description,
			})
		}
	}

	pat := r.PrimaryPattern()
	parentSig, parentPathExpr, parentNeedsFmt, parentNeedsStrings := buildCollectionPathHelpers(r, pat)

	// 4. Create.
	if r.Methods.Create != nil {
		retType := "*" + r.PascalSingular
		if r.Methods.Create.IsLongRunning {
			retType = fmt.Sprintf("*Operation[%s, any]", r.PascalSingular)
		}
		sigArgs := "ctx context.Context"
		if parentSig != "" {
			sigArgs += ", " + parentSig
		}
		sigArgs += fmt.Sprintf(", in *Create%sInput, opts ...RequestOption", r.PascalSingular)

		cm := &createMethodView{
			SigArgs:           sigArgs,
			RetType:           retType,
			SupportsRequestID: r.Methods.Create.SupportsRequestID,
		}
		if !r.IsMultiPattern && len(pat.ParentParams) > 0 {
			parentExpr, pNeedsFmt := buildParentPathExpr(pat)
			if pNeedsFmt {
				needsFmt = true
			}
			needsStrings = true
			cm.DelegatesToByParent = true
			cm.ParentExpr = parentExpr
			cm.ParentTemplate = pat.ParentTemplate
			cm.Call = newTransportCall(transportCallView{
				HTTPMethodExpr: "http.MethodPost",
				PathExpr:       fmt.Sprintf("strings.Trim(parent, \"/\") + \"/%s\"", pat.CollectionSegment),
				QueryExpr:      "q",
				BodyExpr:       "body",
				IdempotentExpr: `q.Get("request_id") != ""`,
				IsLongRunning:  r.Methods.Create.IsLongRunning,
				RespInner:      r.PascalSingular,
			})
		} else {
			if parentNeedsFmt {
				needsFmt = true
			}
			if parentNeedsStrings {
				needsStrings = true
			}
			cm.Call = newTransportCall(transportCallView{
				HTTPMethodExpr: "http.MethodPost",
				PathExpr:       parentPathExpr,
				QueryExpr:      "q",
				BodyExpr:       "body",
				IdempotentExpr: `q.Get("request_id") != ""`,
				IsLongRunning:  r.Methods.Create.IsLongRunning,
				RespInner:      r.PascalSingular,
			})
		}
		v.Create = cm
	}

	// 5. Get.
	if r.Methods.Get != nil {
		gm := &getMethodView{
			Call: newTransportCall(transportCallView{
				HTTPMethodExpr: "http.MethodGet",
				PathExpr:       "path",
				RespInner:      r.PascalSingular,
			}),
		}
		if !r.IsMultiPattern && pat.IDParam != nil {
			resSig, resPathExpr := buildResourceIDPathHelpers(pat)
			needsFmt = true
			gm.HasGetByID = true
			gm.ByIDSig = resSig
			gm.ByIDPathExpr = resPathExpr
		}
		v.Get = gm
	}

	// 6. List.
	if r.Methods.List != nil {
		if parentNeedsFmt {
			needsFmt = true
		}
		if parentNeedsStrings {
			needsStrings = true
		}
		sigPrefix := "ctx context.Context"
		callPrefix := "ctx"
		if parentSig != "" {
			sigPrefix += ", " + parentSig
			callPrefix += ", " + buildCollectionCallArgs(r, pat)
		}
		v.List = &listMethodView{
			ItemsField:         r.Methods.List.ItemsField,
			NextPageTokenField: r.Methods.List.NextPageTokenField,
			HasUnreachable:     r.Methods.List.HasUnreachable,
			SupportsFilter:     r.Methods.List.SupportsFilter,
			SupportsOrderBy:    r.Methods.List.SupportsOrderBy,
			SupportsSkip:       r.Methods.List.SupportsSkip,
			SigPrefix:          sigPrefix,
			CallPrefix:         callPrefix,
			Call: newTransportCall(transportCallView{
				HTTPMethodExpr: "http.MethodGet",
				PathExpr:       parentPathExpr,
				QueryExpr:      "q",
				RespInner:      r.PascalSingular + "Page",
			}),
		}
	}

	// 7. Update.
	if r.Methods.Update != nil {
		retType := "*" + r.PascalSingular
		if r.Methods.Update.IsLongRunning {
			retType = fmt.Sprintf("*Operation[%s, any]", r.PascalSingular)
		}
		v.Update = &updateMethodView{
			RetType: retType,
			Call: newTransportCall(transportCallView{
				HTTPMethodExpr: "http.MethodPatch",
				PathExpr:       "path",
				HeadersExpr:    "hdr",
				ContentType:    "application/merge-patch+json",
				BodyExpr:       "body",
				IsLongRunning:  r.Methods.Update.IsLongRunning,
				RespInner:      r.PascalSingular,
			}),
		}
	}

	// 8. Apply.
	if r.Methods.Apply != nil {
		retType := "*" + r.PascalSingular
		if r.Methods.Apply.IsLongRunning {
			retType = fmt.Sprintf("*Operation[%s, any]", r.PascalSingular)
		}
		v.Apply = &applyMethodView{
			RetType: retType,
			Call: newTransportCall(transportCallView{
				HTTPMethodExpr: "http.MethodPut",
				PathExpr:       "path",
				HeadersExpr:    "hdr",
				BodyExpr:       "body",
				IsLongRunning:  r.Methods.Apply.IsLongRunning,
				RespInner:      r.PascalSingular,
			}),
		}
	}

	// 9. Delete.
	if r.Methods.Delete != nil {
		dm := &deleteMethodView{
			Doc:           fmt.Sprintf("Delete removes the %s at path.", r.Singular),
			RetSignature:  "error",
			SupportsForce: r.Methods.Delete.SupportsForce,
		}
		if r.Methods.Delete.IsLongRunning {
			dm.Doc = fmt.Sprintf("Delete initiates a long-running deletion of the %s at path.", r.Singular)
			dm.RetSignature = "(*Operation[struct{}, any], error)"
		}
		queryExpr := ""
		if r.Methods.Delete.SupportsForce {
			queryExpr = "q"
		}
		dm.Call = newTransportCall(transportCallView{
			HTTPMethodExpr: "http.MethodDelete",
			PathExpr:       "path",
			QueryExpr:      queryExpr,
			HeadersExpr:    "hdr",
			IsLongRunning:  r.Methods.Delete.IsLongRunning,
		})
		v.Delete = dm
	}

	// 10. Custom methods.
	for _, cm := range r.CustomMethods {
		httpConst, err := customMethodHTTPConst(cm.HTTPMethod)
		if err != nil {
			return resourceView{}, fmt.Errorf("custom method %q: %w", cm.Name, err)
		}
		if httpConst == "http.MethodGet" && cm.RequestType != nil {
			return resourceView{}, fmt.Errorf("custom method %q uses GET with a request body schema, which is not supported", cm.Name)
		}

		if cm.IsCollection {
			if parentNeedsFmt {
				needsFmt = true
			}
			if parentNeedsStrings {
				needsStrings = true
			}
		} else {
			needsStrings = true
		}

		sigArgs := "ctx context.Context"
		var targetPathExpr string
		if cm.IsCollection {
			if parentSig != "" {
				sigArgs += ", " + parentSig
			}
			targetPathExpr = fmt.Sprintf("%s + \":%s\"", parentPathExpr, cm.Name)
		} else {
			sigArgs += ", path string"
			targetPathExpr = fmt.Sprintf("strings.TrimRight(path, \"/\") + \":%s\"", cm.Name)
		}

		hasReq := cm.RequestType != nil
		if hasReq {
			reqExpr, nj := goTypeExpr(cm.RequestType, false)
			if nj {
				needsJSON = true
			}
			sigArgs += ", in " + reqExpr
		}
		sigArgs += ", opts ...RequestOption"

		respInner := ""
		if cm.ResponseType != nil {
			respExpr, nj := goTypeExpr(cm.ResponseType, true)
			if nj {
				needsJSON = true
			}
			respInner = respExpr
		}

		retSig := "error"
		switch {
		case cm.IsLongRunning:
			inner := respInner
			if inner == "" {
				inner = "struct{}"
			}
			retSig = fmt.Sprintf("(*Operation[%s, any], error)", inner)
		case respInner != "":
			retSig = fmt.Sprintf("(*%s, error)", respInner)
		}

		bodyExpr := ""
		if hasReq {
			bodyExpr = "body"
		} else if httpConst == "http.MethodPost" || httpConst == "http.MethodPut" || httpConst == "http.MethodPatch" {
			bodyExpr = "struct{}{}"
		}

		v.CustomMethods = append(v.CustomMethods, customMethodView{
			Name:         cm.Name,
			PascalName:   cm.PascalName,
			SigArgs:      sigArgs,
			RetSignature: retSig,
			HasReq:       hasReq,
			Call: newTransportCall(transportCallView{
				HTTPMethodExpr: httpConst,
				PathExpr:       targetPathExpr,
				BodyExpr:       bodyExpr,
				IsLongRunning:  cm.IsLongRunning,
				RespInner:      respInner,
			}),
		})
	}

	if needsContext {
		v.StdImports = append(v.StdImports, "context")
	}
	if needsJSON {
		v.StdImports = append(v.StdImports, "encoding/json")
	}
	if needsFmt {
		v.StdImports = append(v.StdImports, "fmt")
	}
	if needsIter {
		v.StdImports = append(v.StdImports, "iter")
	}
	if needsHTTP {
		v.StdImports = append(v.StdImports, "net/http")
	}
	if needsURL {
		v.StdImports = append(v.StdImports, "net/url")
	}
	if needsStrconv {
		v.StdImports = append(v.StdImports, "strconv")
	}
	if needsStrings {
		v.StdImports = append(v.StdImports, "strings")
	}

	return v, nil
}

func buildParentPathExpr(pat model.Pattern) (expr string, needsFmt bool) {
	if len(pat.Segments) < 4 {
		return `""`, false
	}
	parentSegments := pat.Segments[:len(pat.Segments)-2]
	var tmplParts []string
	var fmtArgs []string
	paramIdx := 0
	for _, seg := range parentSegments {
		if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") {
			p := pat.ParentParams[paramIdx]
			paramIdx++
			argName := model.GoSafeIdent(p.CamelName)
			tmplParts = append(tmplParts, "%s")
			fmtArgs = append(fmtArgs, fmt.Sprintf("runtime.EscapeSegment(%s)", argName))
		} else {
			tmplParts = append(tmplParts, seg)
		}
	}
	if len(fmtArgs) == 0 {
		return fmt.Sprintf("%q", strings.Join(tmplParts, "/")), false
	}
	return fmt.Sprintf("fmt.Sprintf(%q, %s)", strings.Join(tmplParts, "/"), strings.Join(fmtArgs, ", ")), true
}

func buildCollectionPathHelpers(r *model.Resource, pat model.Pattern) (sig, pathExpr string, needsFmt, needsStrings bool) {
	if r.IsMultiPattern {
		return "parent string", fmt.Sprintf("strings.Trim(parent, \"/\") + \"/%s\"", pat.CollectionSegment), false, true
	}
	if len(pat.ParentParams) == 0 {
		return "", fmt.Sprintf("%q", pat.CollectionTemplate), false, false
	}

	var sigParts []string
	var fmtArgs []string
	var tmplParts []string
	paramIdx := 0
	limit := len(pat.Segments)
	if pat.IDParam != nil {
		limit--
	}
	for i := 0; i < limit; i++ {
		seg := pat.Segments[i]
		if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") {
			p := pat.ParentParams[paramIdx]
			paramIdx++
			argName := model.GoSafeIdent(p.CamelName)
			sigParts = append(sigParts, argName+" string")
			tmplParts = append(tmplParts, "%s")
			fmtArgs = append(fmtArgs, fmt.Sprintf("runtime.EscapeSegment(%s)", argName))
		} else {
			tmplParts = append(tmplParts, seg)
		}
	}
	return strings.Join(sigParts, ", "),
		fmt.Sprintf("fmt.Sprintf(%q, %s)", strings.Join(tmplParts, "/"), strings.Join(fmtArgs, ", ")),
		true,
		false
}

func buildCollectionCallArgs(r *model.Resource, pat model.Pattern) string {
	if r.IsMultiPattern {
		return "parent"
	}
	var args []string
	for _, p := range pat.ParentParams {
		args = append(args, model.GoSafeIdent(p.CamelName))
	}
	return strings.Join(args, ", ")
}

func buildResourceIDPathHelpers(pat model.Pattern) (sig, pathExpr string) {
	var sigParts []string
	var fmtArgs []string
	var tmplParts []string
	parentIdx := 0
	for i, seg := range pat.Segments {
		if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") {
			var p model.PathParam
			if i == len(pat.Segments)-1 && pat.IDParam != nil {
				p = *pat.IDParam
			} else {
				p = pat.ParentParams[parentIdx]
				parentIdx++
			}
			argName := model.GoSafeIdent(p.CamelName)
			sigParts = append(sigParts, argName+" string")
			tmplParts = append(tmplParts, "%s")
			fmtArgs = append(fmtArgs, fmt.Sprintf("runtime.EscapeSegment(%s)", argName))
		} else {
			tmplParts = append(tmplParts, seg)
		}
	}
	return strings.Join(sigParts, ", "),
		fmt.Sprintf("fmt.Sprintf(%q, %s)", strings.Join(tmplParts, "/"), strings.Join(fmtArgs, ", "))
}
