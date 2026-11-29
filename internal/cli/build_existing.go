package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type imageOverwriteOptions struct{ enabled bool }

func (o *imageOverwriteOptions) bind(cmd *cobra.Command) {
	cmd.Flags().BoolVar(&o.enabled, "overwrite-images", true, "Rebuild images even when their exact local name:tag exists (false keeps existing images; prompted if omitted interactively)")
}

func (a *app) chooseImageOverwrite(cmd *cobra.Command, options imageOverwriteOptions) (imageOverwriteOptions, error) {
	if changed(cmd, "overwrite-images") || !a.prompt.interactive() {
		return options, nil
	}
	for {
		answer, err := a.prompt.line(cmd.Context(), "Overwrite local images with the exact same name and tag? [Y/n]")
		if err != nil {
			return options, err
		}
		switch strings.ToLower(answer) {
		case "", "y", "yes":
			options.enabled = true
		case "n", "no":
			options.enabled = false
		default:
			fmt.Fprintln(a.prompt.out, "Enter y or n.")
			continue
		}
		return options, nil
	}
}
