package bench

import (
	"fmt"
	"io"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The local rules cover suite-specific requirements that the upstream
// Kubernetes schemas leave optional. Every accepted document also goes
// through kubeconform in the offline sandbox.
func checkManifest(text string) error {
	decoder := yaml.NewDecoder(strings.NewReader(text))
	docs := 0
	for {
		var d map[string]any
		if err := decoder.Decode(&d); err == io.EOF {
			break
		} else if err != nil {
			return fmt.Errorf("YAML: %w", err)
		}
		if d == nil {
			continue
		}
		docs++
		if err := checkDocument(d); err != nil {
			return fmt.Errorf("document %d: %w", docs, err)
		}
	}
	if docs == 0 {
		return fmt.Errorf("empty YAML document")
	}
	return nil
}

func checkDocument(doc map[string]any) error {
	stringField := func(m map[string]any, key string) string {
		s, _ := m[key].(string)
		return strings.TrimSpace(s)
	}
	meta, _ := doc["metadata"].(map[string]any)
	kind := stringField(doc, "kind")
	if stringField(doc, "apiVersion") == "" || kind == "" || stringField(meta, "name") == "" {
		return fmt.Errorf("apiVersion, kind and metadata.name required")
	}
	spec, _ := doc["spec"].(map[string]any)
	switch kind {
	case "Service":
		ports, _ := spec["ports"].([]any)
		if len(ports) == 0 {
			return fmt.Errorf("Service.spec.ports required")
		}
		for i, item := range ports {
			p, _ := item.(map[string]any)
			if _, ok := p["port"].(int); !ok {
				return fmt.Errorf("ports[%d].port must be int", i)
			}
		}
	case "Deployment", "Pod":
		if kind == "Deployment" {
			for key, v := range spec {
				switch key {
				case "replicas":
					if _, ok := v.(int); !ok {
						return fmt.Errorf("Deployment.spec.replicas must be int")
					}
				case "selector", "template", "strategy", "minReadySeconds", "revisionHistoryLimit", "paused", "progressDeadlineSeconds":
				default:
					return fmt.Errorf("unknown Deployment.spec field %q", key)
				}
			}
			selector, _ := spec["selector"].(map[string]any)
			template, _ := spec["template"].(map[string]any)
			meta, _ := template["metadata"].(map[string]any)
			if _, ok := selector["matchLabels"].(map[string]any); !ok {
				return fmt.Errorf("Deployment.spec.selector.matchLabels required")
			}
			if _, ok := meta["labels"].(map[string]any); !ok {
				return fmt.Errorf("Deployment.spec.template.metadata.labels required")
			}
			spec, _ = template["spec"].(map[string]any)
		}
		containers, _ := spec["containers"].([]any)
		if len(containers) == 0 {
			return fmt.Errorf("%s containers list required", kind)
		}
		for i, item := range containers {
			container, _ := item.(map[string]any)
			if stringField(container, "image") == "" || stringField(container, "name") == "" {
				return fmt.Errorf("container[%d] requires name and image", i)
			}
		}
	}
	return nil
}
