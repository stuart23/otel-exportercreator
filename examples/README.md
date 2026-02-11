# Exporter CRD Examples

This directory contains example Exporter CRD instances that can be used with the `exportercreator` exporter.

## Usage

1. **Install the CRD:**
   ```bash
   kubectl apply -f ../crds/
   ```

2. **Create exporter instances:**
   ```bash
   kubectl apply -f exporter-prometheus.yaml
   kubectl apply -f exporter-influxdb.yaml
   kubectl apply -f exporter-otlp.yaml
   ```

3. **Configure k8s_observer to watch the CRD:**
   ```yaml
   extensions:
     k8s_observer:
       observe_crds:
         - group: telemetry.opentelemetry.io
           version: v1alpha1
           kind: Exporter
   ```

4. **Configure exportercreator to use the CRD:**
   ```yaml
   exporters:
     exporter_creator:
       watch_observers: [k8s_observer]
       exporters:
         otlp/prometheus:
           rule: type == "k8s.crd" && kind == "Exporter" && spec["exporterType"] == "prometheusremotewrite"
           config:
             endpoint: '`spec["endpoint"]`'
             tls:
               insecure: '`spec["tls"]["insecure"]`'
         influxdb/custom:
           rule: type == "k8s.crd" && kind == "Exporter" && spec["exporterType"] == "influxdb"
           config:
             endpoint: '`spec["endpoint"]`'
             org: '`spec["config"]["org"]`'
             bucket: '`spec["config"]["bucket"]`'
             token: '`spec["config"]["token"]`'
   ```

## CRD Fields

- `exporterType`: The type of exporter (otlp, prometheusremotewrite, influxdb, etc.)
- `endpoint`: The endpoint URL for the exporter
- `config`: Additional exporter-specific configuration
- `tls`: TLS configuration settings
- `resourceAttributes`: Resource attributes to associate with this exporter
- `enabled`: Whether the exporter is enabled (default: true)
