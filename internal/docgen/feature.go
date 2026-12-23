package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"gopkg.in/yaml.v3"
)

type devcontainerFeature struct {
	ID               string                   `json:"id"`
	Version          string                   `json:"version"`
	Name             string                   `json:"name"`
	DocumentationURL string                   `json:"documentationURL"`
	Description      string                   `json:"description"`
	Options          map[string]featureOption `json:"options"`
	InstallsAfter    []string                 `json:"installsAfter"`
}

type featureOption struct {
	Type        string `json:"type"`
	Default     string `json:"default"`
	Description string `json:"description"`
}

type docsManifestRef struct {
	Products map[string]struct {
		Kinds []struct {
			Kind string `yaml:"kind"`
			Ref  string `yaml:"ref"`
		} `yaml:"kinds"`
	} `yaml:"products"`
}

func generateFeatureReference(root string) ([]byte, error) {
	featPath := filepath.Join(root, "features", "src", "trowel", "devcontainer-feature.json")
	raw, err := os.ReadFile(featPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", featPath, err)
	}
	var feat devcontainerFeature
	if err := json.Unmarshal(raw, &feat); err != nil {
		return nil, fmt.Errorf("parse %s: %w", featPath, err)
	}
	if feat.ID == "" || feat.Name == "" || feat.Description == "" {
		return nil, fmt.Errorf("%s: id, name, and description are required", featPath)
	}

	featureRef, err := readFeatureRef(filepath.Join(root, "docs", "user", "docs.yml"))
	if err != nil {
		return nil, err
	}

	b := newPage("Dev container Feature reference", "features/src/trowel/devcontainer-feature.json and docs/user/docs.yml")
	fmt.Fprintf(b, "%s\n\n", escapeCell(feat.Description))

	b.WriteString("## Feature metadata\n\n")
	b.WriteString("| Property | Value |\n")
	b.WriteString("| --- | --- |\n")
	fmt.Fprintf(b, "| OCI reference | `%s` |\n", featureRef)
	fmt.Fprintf(b, "| Feature ID | `%s` |\n", feat.ID)
	fmt.Fprintf(b, "| Display name | %s |\n", escapeCell(feat.Name))
	b.WriteString("| Supported platforms | Debian or Ubuntu with s6-overlay 3 (`/init` as PID 1) on `amd64` and `arm64` |\n\n")

	b.WriteString("## Options\n\n")
	b.WriteString("| Option | Type | Default | Description |\n")
	b.WriteString("| --- | --- | --- | --- |\n")
	optNames := make([]string, 0, len(feat.Options))
	for k := range feat.Options {
		optNames = append(optNames, k)
	}
	sort.Strings(optNames)
	for _, k := range optNames {
		opt := feat.Options[k]
		if opt.Type == "" || opt.Description == "" {
			return nil, fmt.Errorf("%s: option %q must have non-empty type and description", featPath, k)
		}
		fmt.Fprintf(b, "| `%s` | `%s` | `%s` | %s |\n", k, opt.Type, opt.Default, escapeCell(opt.Description))
	}
	b.WriteString("\n")

	b.WriteString("## Installation order (`installsAfter`)\n\n")
	b.WriteString("The Dev Container CLI installs this Feature after the following Features when they are present in the same container:\n\n")
	for _, dep := range feat.InstallsAfter {
		fmt.Fprintf(b, "- `%s`\n", dep)
	}
	b.WriteString("\n")

	b.WriteString("## Installed files\n\n")
	b.WriteString("| Path | Purpose |\n")
	b.WriteString("| --- | --- |\n")
	b.WriteString("| `/usr/local/bin/trowel` | The Trowel binary, verified against the release `checksums.txt`. |\n")
	b.WriteString("| `/usr/local/bin/trowel-service` | Service launcher that loads `/run/openbao/secrets/trowel.env` when present and runs `trowel -config /etc/trowel/config.yml`. |\n")
	b.WriteString("| `/etc/trowel/config.yml` | Starter configuration written from `listen` and `natsUrl`. |\n")
	b.WriteString("| `/etc/trowel/conf.d` | Empty snippet directory watched by Trowel for hot reloads. |\n")
	b.WriteString("| `/etc/s6-overlay/s6-rc.d/trowel` | s6-overlay longrun service in the `user` bundle; depends on `ansible-setup` and `openbao-secrets` when those services exist. |\n\n")

	b.WriteString("For setup steps, mounting a custom configuration directory, and integrating with OpenBao Agent or Ansible, see [Run Trowel in a dev container](../run-in-a-dev-container.md).\n")

	return b.Bytes(), nil
}

func readFeatureRef(docsYMLPath string) (string, error) {
	raw, err := os.ReadFile(docsYMLPath)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", docsYMLPath, err)
	}
	var m docsManifestRef
	if err := yaml.Unmarshal(raw, &m); err != nil {
		return "", fmt.Errorf("parse %s: %w", docsYMLPath, err)
	}
	p, ok := m.Products[productKey]
	if !ok {
		return "", fmt.Errorf("%s: missing product %q", docsYMLPath, productKey)
	}
	for _, k := range p.Kinds {
		if k.Kind == "devcontainer-feature" && k.Ref != "" {
			return k.Ref, nil
		}
	}
	return "", fmt.Errorf("%s: products.%s has no devcontainer-feature kind with ref", docsYMLPath, productKey)
}
