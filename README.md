# OpenTelemetry Exporter Creator Demo

This repo serves as a demo of the new functionality added to the Otel Collector Contrib [PR-45993](https://github.com/open-telemetry/opentelemetry-collector-contrib/pull/45993). A running example can be explored [here](https://thelastdomainanyonewouldthinkof.com). 

A Kubernetes-based demonstration of dynamic exporter creation in OpenTelemetry Collector using Custom Resource Definitions (CRDs). This project showcases how exporters can be created and managed at runtime based on Kubernetes resources, enabling flexible telemetry routing without collector restarts.

## Overview

This application demonstrates a complete observability stack where:
- **Telemetry generators** emit metrics with resource attributes
- **OpenTelemetry Collector** dynamically creates exporters based on Exporter CRD instances
- **Metrics are routed** to different backends (Prometheus, InfluxDB) based on resource attributes
- **A web UI** allows users to manage exporters through a REST API
- **Grafana** visualizes the collected metrics
- **API** allows users to dynamically create exporters

## Architecture

```
Telemetrygen Pods (alpha/beta/gamma)
    ↓ OTLP (gen={alpha,beta,gamma})
OpenTelemetry Collector
    ├─ OTLP Receiver
    ├─ Resource Processor (adds pod_name)
    ├─ Batch Processor
    └─ Exporter Creator (routes by gen attribute)
        ├─ Prometheus Remote Write Exporter
        └─ InfluxDB Exporter
    ↓
Prometheus / InfluxDB
    ↓
Grafana (Visualization)
    ↓
Nginx (Frontend + Reverse Proxy)
```

## Components

### Core Components

#### 1. **Exporter CRD** (`components/exporter_crd/`)
- **Custom Resource Definition** for dynamically creating exporters
- Defines schema for exporter types (Prometheus Remote Write, InfluxDB, OTLP, etc.)
- Supports resource attribute-based routing
- Fields: `exporterType`, `endpoint`, `config`, `tls`, `resourceAttributes`, `enabled`

#### 2. **OpenTelemetry Collector** (`components/collector/`)
- Receives metrics via OTLP (gRPC:4317, HTTP:4318)
- Uses `k8s_observer` extension to discover Exporter CRD instances
- Uses `exporter_creator` exporter to dynamically create exporters
- Routes metrics based on `generator` resource attribute
- Exposes internal metrics on port 8888
- Includes RBAC (Role, RoleBinding, ServiceAccount) for CRD access

#### 3. **Telemetry Generators** (`components/generator/`)
- Three generator deployments (alpha, beta, gamma) using `telemetrygen`
- Each emits metrics with `generator={alpha|beta|gamma}` resource attribute
- Uses Kustomize overlays for generator-specific configuration
- Base configuration in `base/`, overlays in `overlay/{alpha,beta,gamma}/`

### Storage & Visualization

#### 4. **Prometheus** (`components/prometheus/`)
- Time-series database for metrics storage
- Receives metrics via Prometheus Remote Write
- Scrapes collector's internal metrics endpoint
- Exposed on port 9090

#### 5. **InfluxDB** (`components/influxdb/`)
- Alternative time-series database
- Receives metrics via InfluxDB Line Protocol
- Exposed on port 8086
- Uses token-based authentication (InfluxDB 2.x)

#### 6. **Grafana** (`components/grafana/`)
- Visualization and monitoring dashboard
- Configured with datasources for Prometheus and InfluxDB
- Dashboard provisioning from ConfigMap
- Embedded in the web UI via iframe
- Exposed on port 3000

### Frontend & API

#### 7. **Nginx** (`components/nginx/`)
- Reverse proxy for Grafana and API service
- Serves static HTML frontend (`index.html`)
- Rate limiting for API (1 request/second)
- CORS headers for API and Grafana
- Exposed on port 80

#### 8. **API Service** (`api/` and `components/api/`)
- **Go-based REST API** for managing Exporter CRDs
- Endpoints: `/api/generator/{alpha,beta,gamma}/exporter/{influxdb,prometheusremotewrite}`
- Methods: GET, POST, DELETE
- Uses Kubernetes dynamic client to manage CRDs
- RBAC configured for CRD management
- Docker image: `ghcr.io/stuart23/exporter-api:latest`
- Built via Makefile

#### 9. **Web UI** (`components/nginx/index.html`)
- Static HTML page describing the application
- Network diagram showing metrics flow
- Checkbox interface for managing exporters
- Embedded Grafana dashboard
- JavaScript for API interaction

### Infrastructure

#### 10. **Ingress** (`components/ingress/`)
- Kubernetes Ingress resource for external access
- TLS secret configuration (external file)
- Note: Ingress resources are not included in the repo (see `.gitignore`)

#### 11. **Terraform** (`terraform/`)
- Complete EKS cluster setup with internet-facing ingress
- VPC with public and private subnets
- AWS Load Balancer Controller for ALB-based ingress
- Node groups with auto-scaling
- OIDC provider for IAM integration
- See `terraform/README.md` for details

## How It Works

### Dynamic Exporter Creation

1. **CRD Discovery**: The `k8s_observer` extension watches for Exporter CRD instances in the `default` namespace
2. **Exporter Creation**: When a CRD is created, `exporter_creator` dynamically instantiates the appropriate exporter
3. **Routing**: Metrics are routed to exporters based on matching the `generator` resource attribute with the CRD's `spec.resourceAttributes.generator` value
4. **Management**: The API service allows users to create/delete exporters via REST API, which creates/deletes CRD instances

### Metrics Flow

1. **Generation**: Telemetrygen pods emit metrics with `gen={alpha,beta,gamma}` labels
2. **Collection**: OpenTelemetry Collector receives metrics via OTLP
3. **Processing**: Resource processor adds `collector_pod_name`, batch processor groups by `generator`
4. **Routing**: Exporter creator routes metrics to exporters based on `generator` attribute
5. **Export**: Metrics are sent to Prometheus (Remote Write) or InfluxDB (Line Protocol)
6. **Visualization**: Grafana queries both backends for visualization

## Deployment

### Prerequisites

- Kubernetes cluster (or use Terraform to create EKS)
- `kubectl` configured
- `kustomize` (or `kubectl` with `-k` flag support)

### Quick Start

1. **Deploy all components**:
   ```bash
   kubectl apply -k env/
   ```

2. **Build and push API image** (if needed):
   ```bash
   make push
   ```

3. **Access the application**:
   - If using port-forward: `kubectl port-forward svc/nginx 8088:80`
   - If using ingress: Access via the configured ingress hostname

### Component-Specific Deployment

Deploy individual components:
```bash
# Collector
kubectl apply -k components/collector

# Generators
kubectl apply -k components/generator/overlay/alpha
kubectl apply -k components/generator/overlay/beta
kubectl apply -k components/generator/overlay/gamma

# Storage
kubectl apply -k components/prometheus
kubectl apply -k components/influxdb

# Visualization
kubectl apply -k components/grafana

# Frontend
kubectl apply -k components/nginx
kubectl apply -k components/api
```

## Configuration

### Exporter CRD

Example Exporter CRD instance:
```yaml
apiVersion: telemetry.opentelemetry.io/v1alpha1
kind: Exporter
metadata:
  name: alpha-prometheus-exporter
spec:
  exporterType: prometheusremotewrite
  endpoint: http://prometheus:9090/api/v1/write
  resourceAttributes:
    generator: alpha
  enabled: true
```

### Collector Configuration

Key features:
- `k8s_observer`: Discovers Exporter CRDs
- `exporter_creator`: Creates exporters dynamically
- Routing based on `generator` resource attribute
- Internal metrics exposed on port 8888

### API Endpoints

- `GET /api/generator/{generator}/exporter/{type}` - Check if exporter exists
- `POST /api/generator/{generator}/exporter/{type}` - Create exporter
- `DELETE /api/generator/{generator}/exporter/{type}` - Delete exporter

Where:
- `generator`: `alpha`, `beta`, or `gamma`
- `type`: `prometheusremotewrite` or `influxdb`

## Examples

See `examples/` directory for:
- Example Exporter CRD instances
- Collector configuration examples
- Usage documentation

## Development

### Building the API

```bash
# Build Docker image
make build

# Build and push to registry
make push
```

### Project Structure

```
.
├── api/                    # Go API service source code
│   ├── main.go            # API implementation
│   ├── go.mod             # Go dependencies
│   └── Dockerfile         # Container image definition
├── components/            # Kubernetes components
│   ├── api/              # API service manifests
│   ├── collector/        # OpenTelemetry Collector
│   ├── exporter/         # Example exporter CRD instances
│   ├── exporter_crd/     # Exporter CRD definition
│   ├── generator/        # Telemetry generators (base + overlays)
│   ├── grafana/         # Grafana deployment
│   ├── influxdb/        # InfluxDB deployment
│   ├── ingress/         # Ingress configuration
│   ├── nginx/           # Nginx reverse proxy
│   └── prometheus/      # Prometheus deployment
├── env/                  # Environment kustomization
├── examples/             # Example configurations
├── terraform/            # EKS cluster Terraform config
├── Makefile             # Build automation
└── README.md            # This file
```

## Notes

- The collector uses a custom image with `exportercreator` exporter: `ghcr.io/stuart23/otel-collector-creator:latest`
- Ingress TLS certificates are excluded from the repo (see `.gitignore`)
- The API service requires RBAC permissions to manage Exporter CRDs
- All components are deployed to the `default` namespace

## License

This project is provided as-is for demonstration purposes.
