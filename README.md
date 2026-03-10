# vismo

The vismo tool is really helpful when you want to know where your live Kubernetes resources come from. You do not have to spend a lot of time trying to figure out what is going on. Instead you can use that time to fix things.

---

## What vismo does

- Vismo fetches any resource in the way that kubectl does. You can use the names and the same slash syntax. You can also use the -n flag.

- Vismo detects who manages each resource. This could be Helm or ArgoCD or Kustomize or Flux or plain kubectl. Sometimes it is a mix of these.

- Vismo traces field ownership. For example if you want to know who last changed the spec.replicas field vismo can tell you. It does this by looking at the Kubernetes managedFields.

- Vismo can blame an entire resource at once. Instead of asking about one field at a time you can get a full picture - every field, every owner, all in one go. Think of it like `git blame` but for your live Kubernetes objects.

---

## Installation

```bash
git clone https://github.com/Veinar/vismo
cd vismo
make build # this creates the bin/vismo file
```

To use vismo you need to have Go 1.25 or later installed. You also need to be able to reach a Kubernetes cluster. You can do this with a kubeconfig file or by running vismo inside the cluster.

---

## Usage

```bash
# Fetch a deployment and see who manages it
vismo get deploy/api -n production

# You can also use the form, which works like kubectl
vismo get deployment/api -n production

# If you want to know who last set the spec.replicas field and when
vismo get deploy/api -n production --field spec.replicas

# Get the same information as a JSON object (pipeable to jq)
vismo get deploy/api -n production --field spec.replicas -o json

# List all deployments in a namespace
vismo get deployments -n production

# Print the version of vismo
vismo version

# See who owns every single field in a deployment - all at once
vismo blame deploy/api -n production

# Same thing but rendered as an annotated tree with inline comments
vismo blame deploy/api -n production -o annotated

# Blame output as JSON
vismo blame deploy/api -n production -o json
```

### Flags

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--namespace` | `-n` | - | The Kubernetes namespace to use |
| `--all-namespaces` | `-A` | `false` | Whether to query across all namespaces |
| `--field` | - | - | The field path to trace ownership, like `spec.replicas` (only on `get`) |
| `--output` | `-o` | `text` | Output format for `get`: `text` for human-readable output, `json` for a machine-readable JSON object |
| `--output` | `-o` | `table` | Output format for `blame`: `table` for a clean aligned table, `annotated` for a YAML-like tree with inline comments, `json` for a machine-readable JSON object |
| `--kubeconfig` | - | `~/.kube/config` | The path to your kubeconfig file |
| `--log-level` | - | `warn` | How much log output you want: `debug`, `info`, `warn`, or `error` |

---

## Example output

```bash
vismo get deploy/api -n production --field spec.replicas
```

```
--- Resource YAML ---
apiVersion: apps/v1
kind: Deployment
...

--- Detected Sources ---
  1. Type: Helm
     Name: api
     chart: api-2.1.0

--- Field Ownership Trace ---
Field: spec.replicas
Final Value: 5

Ownership Trace (based on managedFields):
1. Manager: 'kubectl-scale'
   Operation: Update
   Timestamp: 2023-10-27T10:00:05Z
   (This is the final owner of the value)

2. Manager: 'helm'
   Operation: Update
   Timestamp: 2023-10-27T09:30:12Z
```

Here is what happened: Helm originally set the replicas field, but then `kubectl scale` ran later and overwrote it to 5. That is the final value, and `kubectl-scale` is the final owner. vismo read all of this from `managedFields` so you did not have to.

If you want to pipe the result into `jq` or process it in a script, add `-o json`:

```bash
vismo get deploy/api -n production --field spec.replicas -o json
```

```json
{
  "resource": {
    "apiVersion": "apps/v1",
    "kind": "Deployment",
    "metadata": {
      "name": "api",
      "namespace": "production"
    }
  },
  "sources": [
    {
      "type": "Helm",
      "name": "api",
      "details": {
        "chart": "api-2.1.0"
      }
    }
  ],
  "fieldTrace": {
    "fieldPath": "spec.replicas",
    "finalValue": 5,
    "owners": [
      {
        "manager": "kubectl-scale",
        "operation": "Update",
        "time": "2023-10-27T10:00:05Z",
        "apiVersion": "apps/v1",
        "hasTimestamp": true
      },
      {
        "manager": "helm",
        "operation": "Update",
        "time": "2023-10-27T09:30:12Z",
        "apiVersion": "apps/v1",
        "hasTimestamp": true
      }
    ]
  }
}
```

---

## vismo blame - the full picture at once

Sometimes you do not know which field to ask about. You just know something is wrong and you want to understand who touched what. That is exactly what `blame` is for.

```bash
vismo blame deploy/api -n production
```

```
--- Field Blame ---

FIELD                                              MANAGER          OPERATION  TIMESTAMP
metadata.annotations.kubectl.kubernetes.io/...    kubectl-client   Update     2024-01-10T08:00:00Z
spec.replicas                                      kubectl-scale    Update     2024-01-15T14:22:05Z
spec.selector.matchLabels.app                      helm             Apply      2024-01-08T10:00:00Z
spec.template.metadata.labels.app                 helm             Apply      2024-01-08T10:00:00Z
spec.template.spec.containers[name=api].image     helm             Apply      2024-01-08T10:00:00Z
```

Every field in one table. The manager shown is always the one who wrote it most recently, so if two tools have touched the same field you see who won.

If you prefer to see the actual values alongside the owners, use `-o annotated`:

```bash
vismo blame deploy/api -n production -o annotated
```

```
--- Field Blame (annotated) ---

spec:
  replicas: 5                          # kubectl-scale • Update • 2024-01-15T14:22:05Z
  selector:
    matchLabels:
      app: api                         # helm • Apply • 2024-01-08T10:00:00Z
  template:
    metadata:
      labels:
        app: api                       # helm • Apply • 2024-01-08T10:00:00Z
    spec:
      containers:
        - image: api:v2                # helm • Apply • 2024-01-08T10:00:00Z
```

This view is not valid YAML - it is a human-readable tree meant for eyeballing. Fields without a known owner are shown without any comment. It is a fast way to scan a resource and immediately spot anything that does not look right.

If a resource has no `managedFields` at all (which can happen on older clusters or with certain flags) vismo tells you clearly instead of showing an empty table.

---

## Debugging

If you get stuck you can run vismo with `--log-level=debug` to see every step it takes. This includes which API calls it makes, how the GVR is resolved, and which `managedFields` entries are scanned.

```bash
vismo get deploy/api -n production --log-level=debug
```

---

## Supported resource aliases

Vismo works with all the short names. These include deploy, sts, svc, po, cm, secret, ing, ds, rs, cj, job, pvc, pv, ns, sa and no. Also accepting plurals.