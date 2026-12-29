package bench

// Enforce the suite's additional requirements on every YAML document. A
// second pass applies the full, versioned Kubernetes schemas in strict mode.
// Neither pass hands any undecoded YAML to a parser on the benchmark host.
const manifestSchema = `{
  "$schema": "http://json-schema.org/draft-07/schema#",
  "type": "object",
  "required": ["apiVersion", "kind", "metadata"],
  "properties": {
    "apiVersion": {"$ref": "#/definitions/nonblank"},
    "kind": {"$ref": "#/definitions/nonblank"},
    "metadata": {
      "type": "object", "required": ["name"],
      "properties": {"name": {"$ref": "#/definitions/nonblank"}}
    }
  },
  "definitions": {
    "nonblank": {"type": "string", "pattern": "\\S"},
    "podSpec": {
      "type": "object", "required": ["containers"],
      "properties": {
        "containers": {
          "type": "array", "minItems": 1,
          "items": {
            "type": "object", "required": ["name", "image"],
            "properties": {
              "name": {"$ref": "#/definitions/nonblank"},
              "image": {"$ref": "#/definitions/nonblank"}
            }
          }
        }
      }
    }
  },
  "allOf": [
    {
      "if": {"properties": {"kind": {"const": "Pod"}}},
      "then": {"required": ["spec"], "properties": {"spec": {"$ref": "#/definitions/podSpec"}}}
    },
    {
      "if": {"properties": {"kind": {"const": "Service"}}},
      "then": {
        "required": ["spec"],
        "properties": {"spec": {
          "type": "object", "required": ["ports"],
          "properties": {"ports": {
            "type": "array", "minItems": 1,
            "items": {
              "type": "object", "required": ["port"],
              "properties": {"port": {"type": "integer"}}
            }
          }}
        }}
      }
    },
    {
      "if": {"properties": {"kind": {"const": "Deployment"}}},
      "then": {
        "required": ["spec"],
        "properties": {"spec": {
          "type": "object", "required": ["selector", "template"],
          "properties": {
            "replicas": {"type": "integer"},
            "selector": {
              "type": "object", "required": ["matchLabels"],
              "properties": {"matchLabels": {"type": "object"}}
            },
            "template": {
              "type": "object", "required": ["metadata", "spec"],
              "properties": {
                "metadata": {
                  "type": "object", "required": ["labels"],
                  "properties": {"labels": {"type": "object"}}
                },
                "spec": {"$ref": "#/definitions/podSpec"}
              }
            }
          }
        }}
      }
    }
  ]
}`

// Empty or comment-only input may yield zero resources and a successful
// exit status. Check the validator's summary as well as its exit status.
const kubeCheck = `set -eu
test -s /tools/schemas/deployment-apps-v1.json
test -x /tools/kubeconform
cat > manifest.yaml
cat > requirements.json <<'SCHEMA'
` + manifestSchema + `
SCHEMA
if ! /tools/kubeconform -strict -summary -output json -schema-location /work/requirements.json manifest.yaml > summary.json ||
   ! grep -Eq '"valid"[[:space:]]*:[[:space:]]*[1-9]' summary.json; then
    echo 'local schema: FAIL'
    cat summary.json
    exit 10
fi
/tools/kubeconform -strict -summary -kubernetes-version 1.31.0 \
    -schema-location '/tools/schemas/{{.ResourceKind}}{{.KindSuffix}}.json' manifest.yaml || exit 10
`
