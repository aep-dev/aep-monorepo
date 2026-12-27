package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/aep-dev/aep-monorepo/aepgen/internal/config"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/gen"
	_ "github.com/aep-dev/aep-monorepo/aepgen/internal/gen/golang"
	_ "github.com/aep-dev/aep-monorepo/aepgen/internal/gen/terraform"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/loader"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/manifest"
	"github.com/aep-dev/aep-monorepo/aepgen/internal/model"
	"github.com/spf13/cobra"
)

// NewRootCommand constructs the aepgen CLI command tree.
func NewRootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:           "aepgen",
		Short:         "AEP-native client library and Terraform provider generator",
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	root.AddCommand(
		newInspectCommand(),
		newIRCommand(),
		newGenerateCommand(),
		newDocsCommand(),
	)
	return root
}

func newInspectCommand() *cobra.Command {
	var (
		serverURL  string
		pathPrefix string
		asJSON     bool
	)

	cmd := &cobra.Command{
		Use:   "inspect <spec>",
		Short: "Inspect an OpenAPI spec or aepc resource YAML and display detected AEP resources",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			loaded, err := loader.Load(args[0], loader.Options{
				ServerURL:  serverURL,
				PathPrefix: pathPrefix,
			})
			if err != nil {
				return err
			}
			spec, err := model.Lower(loaded.API, loaded.OpenAPI)
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			if asJSON {
				b, err := json.MarshalIndent(spec, "", "  ")
				if err != nil {
					return err
				}
				_, err = fmt.Fprintln(out, string(b))
				return err
			}
			return writeInspectSummary(out, loaded, spec)
		},
	}

	cmd.Flags().StringVar(&serverURL, "server-url", "", "Override API server URL")
	cmd.Flags().StringVar(&pathPrefix, "path-prefix", "", "Strip leading path prefix from OpenAPI paths")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output lowered spec summary as JSON")
	return cmd
}

func writeInspectSummary(out io.Writer, loaded *loader.LoadedSpec, spec *model.Spec) error {
	fmt.Fprintf(out, "API:        %s\n", spec.Name)
	fmt.Fprintf(out, "Source:     %s (%s)\n", loaded.Source, loaded.SourceKind)
	fmt.Fprintf(out, "Server URL: %s\n", spec.ServerURL)
	if len(spec.AuthSchemes) > 0 {
		names := make([]string, 0, len(spec.AuthSchemes))
		for _, a := range spec.AuthSchemes {
			names = append(names, fmt.Sprintf("%s (%s)", a.Name, a.Kind))
		}
		fmt.Fprintf(out, "Auth:       %s\n", strings.Join(names, ", "))
	}
	fmt.Fprintf(out, "Resources:  %d\n", len(spec.Resources))
	fmt.Fprintf(out, "Types:      %d\n\n", len(spec.Types))

	tw := tabwriter.NewWriter(out, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "RESOURCE\tPATTERNS\tMETHODS\tCUSTOM\tFEATURES")
	for _, r := range spec.Resources {
		var pats []string
		for _, p := range r.Patterns {
			pats = append(pats, p.Template)
		}
		var methods []string
		if r.Methods.Create != nil {
			methods = append(methods, "Create")
		}
		if r.Methods.Get != nil {
			methods = append(methods, "Get")
		}
		if r.Methods.List != nil {
			methods = append(methods, "List")
		}
		if r.Methods.Update != nil {
			methods = append(methods, "Update")
		}
		if r.Methods.Apply != nil {
			methods = append(methods, "Apply")
		}
		if r.Methods.Delete != nil {
			methods = append(methods, "Delete")
		}
		var custom []string
		for _, cm := range r.CustomMethods {
			custom = append(custom, ":"+cm.Name)
		}
		var feats []string
		if r.HasETag {
			feats = append(feats, "etag")
		}
		if r.HasAnyLRO() {
			feats = append(feats, "lro")
		}
		if r.IsMultiPattern {
			feats = append(feats, "multi-pattern")
		}
		if r.Methods.Create != nil && r.Methods.Create.SupportsUserSettableID {
			feats = append(feats, "user-id")
		}
		if r.Methods.Create != nil && r.Methods.Create.SupportsRequestID {
			feats = append(feats, "request-id")
		}
		if r.Methods.List != nil && r.Methods.List.SupportsFilter {
			feats = append(feats, "filter")
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n",
			r.Singular,
			strings.Join(pats, ", "),
			strings.Join(methods, ","),
			strings.Join(custom, ","),
			strings.Join(feats, ","),
		)
	}
	return tw.Flush()
}

func newIRCommand() *cobra.Command {
	var (
		serverURL  string
		pathPrefix string
		outFile    string
	)

	cmd := &cobra.Command{
		Use:   "ir <spec>",
		Short: "Export the deterministic lowered JSON IR for an OpenAPI spec or aepc YAML",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			loaded, err := loader.Load(args[0], loader.Options{
				ServerURL:  serverURL,
				PathPrefix: pathPrefix,
			})
			if err != nil {
				return err
			}
			spec, err := model.Lower(loaded.API, loaded.OpenAPI)
			if err != nil {
				return err
			}
			data, err := spec.ToJSON()
			if err != nil {
				return err
			}
			if outFile != "" {
				return os.WriteFile(outFile, data, 0o644)
			}
			_, err = cmd.OutOrStdout().Write(data)
			return err
		},
	}

	cmd.Flags().StringVar(&serverURL, "server-url", "", "Override API server URL")
	cmd.Flags().StringVar(&pathPrefix, "path-prefix", "", "Strip leading path prefix from OpenAPI paths")
	cmd.Flags().StringVarP(&outFile, "out", "o", "", "Write IR JSON to file instead of stdout")
	return cmd
}

func newGenerateCommand() *cobra.Command {
	var (
		configPath      string
		lang            string
		outDir          string
		serverURL       string
		pathPrefix      string
		module          string
		pkg             string
		provider        string
		registryAddress string
		goSDKModule     string
		version         string
		force           bool
		dryRun          bool
	)

	cmd := &cobra.Command{
		Use:   "generate [spec]",
		Short: "Generate a client library or Terraform provider from an AEP spec",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if configPath != "" {
				return runConfigGenerate(cmd.OutOrStdout(), configPath, force, dryRun)
			}
			if len(args) != 1 {
				return fmt.Errorf("spec path or URL is required (or specify --config)")
			}
			if strings.TrimSpace(lang) == "" {
				return fmt.Errorf("--lang is required (available: %s)", strings.Join(gen.List(), ", "))
			}
			if strings.TrimSpace(outDir) == "" {
				return fmt.Errorf("--out is required")
			}

			loaded, err := loader.Load(args[0], loader.Options{
				ServerURL:  serverURL,
				PathPrefix: pathPrefix,
			})
			if err != nil {
				return err
			}
			spec, err := model.Lower(loaded.API, loaded.OpenAPI)
			if err != nil {
				return err
			}

			opts := gen.Options{
				Module:          module,
				Package:         pkg,
				Provider:        provider,
				RegistryAddress: registryAddress,
				GoSDKModule:     goSDKModule,
				Version:         version,
			}
			return executeTarget(cmd.OutOrStdout(), spec, lang, outDir, opts, force, dryRun)
		},
	}

	cmd.Flags().StringVarP(&configPath, "config", "c", "", "Path to aepgen.yaml multi-target configuration file")
	cmd.Flags().StringVar(&lang, "lang", "", "Target language/platform (e.g. go, terraform)")
	cmd.Flags().StringVarP(&outDir, "out", "o", "", "Output directory")
	cmd.Flags().StringVar(&serverURL, "server-url", "", "Override API server URL")
	cmd.Flags().StringVar(&pathPrefix, "path-prefix", "", "Strip leading path prefix from OpenAPI paths")
	cmd.Flags().StringVar(&module, "module", "", "Go module path (e.g. github.com/acme/sdk-go)")
	cmd.Flags().StringVar(&pkg, "package", "", "Package name override")
	cmd.Flags().StringVar(&provider, "provider", "", "Terraform provider short name (e.g. bookstore)")
	cmd.Flags().StringVar(&registryAddress, "registry-address", "", "Terraform Registry provider address")
	cmd.Flags().StringVar(&goSDKModule, "go-sdk-module", "", "External Go SDK module for Terraform provider (omits embedded internal/sdk)")
	cmd.Flags().StringVar(&version, "version", "0.1.0", "Generated package or provider version")
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite hand-modified generated files")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Report file changes without writing to disk")
	return cmd
}

func runConfigGenerate(out io.Writer, configPath string, force, dryRun bool) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	loaded, err := loader.Load(cfg.Spec, loader.Options{
		ServerURL:  cfg.ServerURL,
		PathPrefix: cfg.PathPrefix,
	})
	if err != nil {
		return err
	}
	spec, err := model.Lower(loaded.API, loaded.OpenAPI)
	if err != nil {
		return err
	}
	for _, t := range cfg.Targets {
		if err := executeTarget(out, spec, t.Lang, t.Out, t.ToGenOptions(), force, dryRun); err != nil {
			return err
		}
	}
	return nil
}

func executeTarget(out io.Writer, spec *model.Spec, lang, outDir string, opts gen.Options, force, dryRun bool) error {
	generator, err := gen.Get(lang)
	if err != nil {
		return err
	}
	files, err := generator.Generate(spec, opts)
	if err != nil {
		return fmt.Errorf("generating %s target: %w", generator.Name(), err)
	}
	res, err := manifest.Write(outDir, files, manifest.WriteOptions{
		Target: generator.Name(),
		Force:  force,
		DryRun: dryRun,
	})
	if err != nil {
		return err
	}
	mode := ""
	if dryRun {
		mode = " (dry-run)"
	}
	fmt.Fprintf(out, "Generated %s target in %s%s: %d created, %d updated, %d unchanged, %d deleted\n",
		generator.Name(), outDir, mode,
		len(res.Created), len(res.Updated), len(res.Unchanged), len(res.Deleted),
	)
	return nil
}
