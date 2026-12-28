package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/docs/overlay"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/loader"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
	"github.com/spf13/cobra"
)

func newDocsCommand() *cobra.Command {
	docsCmd := &cobra.Command{
		Use:   "docs",
		Short: "Generate documentation enrichment artifacts for AEP APIs",
	}
	docsCmd.AddCommand(newDocsOverlayCommand())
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
	)

	cmd := &cobra.Command{
		Use:   "overlay <spec>",
		Short: "Generate an OpenAPI Overlay v1.0.0 enriching an AEP spec for documentation platforms",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			normalizedPrefix := overlay.NormalizePathPrefix(pathPrefix)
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

			overlayPrefix := ""
			if loaded.SourceKind == loader.SourceKindOpenAPI {
				overlayPrefix = normalizedPrefix
			}

			res, err := overlay.Generate(spec, rawOpenAPIJSON, overlay.Options{
				OASVersion:               oasVersion,
				PathPrefix:               overlayPrefix,
				DisableBadges:            disableBadges,
				DisableDescriptions:      disableDescriptions,
				DisableSchemaAnnotations: disableSchemaAnnotations,
			})
			if err != nil {
				return err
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
	cmd.Flags().StringVar(&serverURL, "server-url", "", "Override API server URL")
	cmd.Flags().StringVar(&pathPrefix, "path-prefix", "", "Leading path prefix stripped from OpenAPI paths during AEP parsing")
	return cmd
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
