package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/diagnostics"
	"github.com/aep-dev/aep-monorepo/aep-lib-go/pkg/openapi"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/docs/overlay"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/examples"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/gen"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/loader"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
	"github.com/spf13/cobra"
)

func newDocsCommand() *cobra.Command {
	docsCmd := &cobra.Command{
		Use:   "docs",
		Short: "Generate documentation enrichment artifacts for AEP APIs",
	}
	docsCmd.AddCommand(
		newDocsOverlayCommand(),
		newDocsExamplesCommand(),
	)
	return docsCmd
}

func newDocsOverlayCommand() *cobra.Command {
	var (
		outFile                  string
		mergedFile               string
		oasVersion               string
		serverURL                string
		pathPrefix               string
		disableBadges            bool
		disableDescriptions      bool
		disableSchemaAnnotations bool
		disableExamples          bool
		disableCodeSamples       bool
		noCurl                   bool
		goModule                 string
		goPackage                string
		cliPrefix                string
		terraformProvider        string
		strict                   bool
	)

	cmd := &cobra.Command{
		Use:   "overlay <spec>",
		Short: "Generate an OpenAPI Overlay v1.0.0 enriching an AEP spec for documentation platforms",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			normalizedPrefix := openapi.NormalizePathPrefix(pathPrefix)
			loaded, err := loader.Load(args[0], loader.Options{
				ServerURL:  serverURL,
				PathPrefix: normalizedPrefix,
			})
			if err != nil {
				return err
			}
			spec, err := model.Lower(loaded.API, loaded.OpenAPI)
			if err != nil {
				return err
			}
			rawOpenAPIJSON, err := loaded.OpenAPIJSON()
			if err != nil {
				return fmt.Errorf("obtaining OpenAPI JSON: %w", err)
			}
			oasDoc, err := loaded.OpenAPIDoc()
			if err != nil {
				return fmt.Errorf("obtaining OpenAPI document: %w", err)
			}

			overlayPrefix := ""
			if loaded.SourceKind == loader.SourceKindOpenAPI {
				overlayPrefix = normalizedPrefix
			}

			var codeSamples []overlay.SnippetTarget
			if !disableCodeSamples {
				if !noCurl {
					codeSamples = append(codeSamples, overlay.SnippetTarget{
						Renderer: examples.CurlRenderer{},
					})
				}
				if strings.TrimSpace(goModule) != "" || strings.TrimSpace(goPackage) != "" {
					renderer, ok := gen.GetSnippetRenderer("go")
					if !ok {
						return fmt.Errorf("go snippet renderer is not registered")
					}
					codeSamples = append(codeSamples, overlay.SnippetTarget{
						Renderer: renderer,
						Options: examples.SnippetOptions{
							Module:  strings.TrimSpace(goModule),
							Package: strings.TrimSpace(goPackage),
							Mode:    examples.SnippetModeCall,
						},
					})
				}
				if strings.TrimSpace(cliPrefix) != "" {
					codeSamples = append(codeSamples, overlay.SnippetTarget{
						Renderer: examples.AEPCLIRenderer{},
						Options: examples.SnippetOptions{
							CLI: strings.TrimSpace(cliPrefix),
						},
					})
				}
				if strings.TrimSpace(terraformProvider) != "" {
					renderer, ok := gen.GetSnippetRenderer("terraform")
					if !ok {
						return fmt.Errorf("terraform snippet renderer is not registered")
					}
					codeSamples = append(codeSamples, overlay.SnippetTarget{
						Renderer: renderer,
						Options: examples.SnippetOptions{
							Provider: strings.TrimSpace(terraformProvider),
						},
					})
				}
			}

			res, err := overlay.Generate(spec, rawOpenAPIJSON, overlay.Options{
				OASVersion:               oasVersion,
				PathPrefix:               overlayPrefix,
				OpenAPI:                  oasDoc,
				DisableBadges:            disableBadges,
				DisableDescriptions:      disableDescriptions,
				DisableSchemaAnnotations: disableSchemaAnnotations,
				CodeSamples:              codeSamples,
				DisableExamples:          disableExamples,
				DisableCodeSamples:       disableCodeSamples,
			})
			if err != nil {
				return err
			}

			writeDiagnostics(cmd.ErrOrStderr(), res.Diagnostics)
			if strict && len(res.Diagnostics) > 0 {
				return fmt.Errorf("example validation failed with %d diagnostic(s)", len(res.Diagnostics))
			}

			if outFile == "" && mergedFile == "" {
				if !res.HasActions() {
					fmt.Fprintln(cmd.ErrOrStderr(), "No overlay actions needed.")
					return nil
				}
				_, err = cmd.OutOrStdout().Write(res.OverlayYAML)
				return err
			}

			if outFile != "" {
				if !res.HasActions() {
					fmt.Fprintf(cmd.OutOrStdout(), "No overlay actions needed; skipped writing %s\n", outFile)
				} else {
					if err := writeOutputFile(outFile, res.OverlayYAML); err != nil {
						return err
					}
					fmt.Fprintf(cmd.OutOrStdout(), "Wrote OpenAPI overlay (%d actions) to %s\n", len(res.Overlay.Actions), outFile)
				}
			}

			if mergedFile != "" {
				mergedYAML, err := overlay.Apply(rawOpenAPIJSON, res.Overlay)
				if err != nil {
					return fmt.Errorf("applying overlay to produce merged spec: %w", err)
				}
				if err := writeOutputFile(mergedFile, mergedYAML); err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "Wrote merged OpenAPI spec to %s\n", mergedFile)
			}

			return nil
		},
	}

	cmd.Flags().StringVarP(&outFile, "out", "o", "", "Write OpenAPI Overlay YAML to file (defaults to stdout when --merged is also unset)")
	cmd.Flags().StringVar(&mergedFile, "merged", "", "Apply the generated overlay and write the merged OpenAPI YAML to file")
	cmd.Flags().StringVar(&oasVersion, "oas-version", overlay.OASVersion32, "Target OpenAPI version for tag metadata: \"3.2\" or \"3.1\"")
	cmd.Flags().BoolVar(&disableBadges, "no-badges", false, "Suppress x-badges and OAS 3.2 badge tags")
	cmd.Flags().BoolVar(&disableDescriptions, "no-descriptions", false, "Suppress appended AEP Markdown behavioral callouts")
	cmd.Flags().BoolVar(&disableSchemaAnnotations, "no-schema-annotations", false, "Suppress schema property annotations (x-order, readOnly/writeOnly, Immutable, references)")
	cmd.Flags().BoolVar(&disableExamples, "no-examples", false, "Suppress projected operation request/response example payloads")
	cmd.Flags().BoolVar(&disableCodeSamples, "no-code-samples", false, "Suppress operation x-codeSamples generation")
	cmd.Flags().BoolVar(&noCurl, "no-curl", false, "Suppress built-in cURL x-codeSamples")
	cmd.Flags().StringVar(&goModule, "go-module", "", "Go module path to enable Go SDK x-codeSamples (e.g. github.com/acme/bookstore-go)")
	cmd.Flags().StringVar(&goPackage, "go-package", "", "Go package name override for Go SDK x-codeSamples")
	cmd.Flags().StringVar(&cliPrefix, "cli", "", "CLI command prefix to enable aepcli x-codeSamples (e.g. \"aepcli bookstore\")")
	cmd.Flags().StringVar(&terraformProvider, "terraform", "", "Terraform provider short name to enable Terraform HCL x-codeSamples (e.g. bookstore)")
	cmd.Flags().BoolVar(&strict, "strict", false, "Fail if any human-authored example is missing or invalid")
	cmd.Flags().StringVar(&serverURL, "server-url", "", "Override API server URL")
	cmd.Flags().StringVar(&pathPrefix, "path-prefix", "", "Leading path prefix stripped from OpenAPI paths during AEP parsing")
	return cmd
}

func newDocsExamplesCommand() *cobra.Command {
	var (
		outFile    string
		serverURL  string
		pathPrefix string
		strict     bool
	)

	cmd := &cobra.Command{
		Use:   "examples <spec>",
		Short: "Extract and inspect the canonical Example IR JSON from human-authored OpenAPI examples",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			normalizedPrefix := openapi.NormalizePathPrefix(pathPrefix)
			loaded, err := loader.Load(args[0], loader.Options{
				ServerURL:  serverURL,
				PathPrefix: normalizedPrefix,
			})
			if err != nil {
				return err
			}
			spec, err := model.Lower(loaded.API, loaded.OpenAPI)
			if err != nil {
				return err
			}
			oasDoc, err := loaded.OpenAPIDoc()
			if err != nil {
				return fmt.Errorf("obtaining OpenAPI document: %w", err)
			}

			examplePrefix := ""
			if loaded.SourceKind == loader.SourceKindOpenAPI {
				examplePrefix = normalizedPrefix
			}

			catalog, err := examples.Build(spec, oasDoc, examples.BuildOptions{
				PathPrefix: examplePrefix,
			})
			if err != nil {
				return err
			}

			writeDiagnostics(cmd.ErrOrStderr(), catalog.Diagnostics)
			if strict && len(catalog.Diagnostics) > 0 {
				return fmt.Errorf("example validation failed with %d diagnostic(s)", len(catalog.Diagnostics))
			}

			data, err := catalog.ToJSON()
			if err != nil {
				return err
			}
			if outFile != "" {
				if err := writeOutputFile(outFile, data); err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "Wrote Example IR (%d operations) to %s\n", len(catalog.Operations), outFile)
				return nil
			}
			_, err = cmd.OutOrStdout().Write(data)
			return err
		},
	}

	cmd.Flags().StringVarP(&outFile, "out", "o", "", "Write Example IR JSON to file instead of stdout")
	cmd.Flags().StringVar(&serverURL, "server-url", "", "Override API server URL")
	cmd.Flags().StringVar(&pathPrefix, "path-prefix", "", "Leading path prefix stripped from OpenAPI paths during AEP parsing")
	cmd.Flags().BoolVar(&strict, "strict", false, "Fail if any human-authored example is missing or invalid")
	return cmd
}

func writeDiagnostics(w io.Writer, diags []diagnostics.Diagnostic) {
	for _, d := range diags {
		fmt.Fprintln(w, d.String())
	}
}

func writeOutputFile(path string, content []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("creating directory %q: %w", dir, err)
		}
	}
	return os.WriteFile(path, content, 0o644)
}
