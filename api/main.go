package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

var (
	exporterGVR = schema.GroupVersionResource{
		Group:    "telemetry.opentelemetry.io",
		Version:  "v1alpha1",
		Resource: "exporters",
	}
)

type API struct {
	dynamicClient dynamic.Interface
	namespace     string
}

func main() {
	namespace := os.Getenv("NAMESPACE")
	if namespace == "" {
		namespace = "default"
	}

	config, err := getKubeConfig()
	if err != nil {
		log.Fatalf("Failed to get kubeconfig: %v", err)
	}

	dynamicClient, err := dynamic.NewForConfig(config)
	if err != nil {
		log.Fatalf("Failed to create dynamic client: %v", err)
	}

	api := &API{
		dynamicClient: dynamicClient,
		namespace:     namespace,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/generator/", api.handleGeneratorExporter)
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("Starting API server on port %s", port)
	log.Fatal(http.ListenAndServe("0.0.0.0:"+port, mux))
}

func getEnvRequired(key string) string {
	value := os.Getenv(key)
	if value == "" {
		log.Fatalf("Required environment variable %s is not set", key)
	}
	return value
}

func getKubeConfig() (*rest.Config, error) {
	// Try in-cluster config first
	config, err := rest.InClusterConfig()
	if err == nil {
		return config, nil
	}

	// Fall back to kubeconfig file
	kubeconfig := os.Getenv("KUBECONFIG")
	if kubeconfig == "" {
		kubeconfig = filepath.Join(os.Getenv("HOME"), ".kube", "config")
	}

	return clientcmd.BuildConfigFromFlags("", kubeconfig)
}

func (a *API) handleGeneratorExporter(w http.ResponseWriter, r *http.Request) {
	// Parse path: /api/generator/{generator}/exporter/{exporterType}
	path := strings.TrimPrefix(r.URL.Path, "/api/generator/")
	parts := strings.Split(path, "/exporter/")
	if len(parts) != 2 {
		http.Error(w, "Invalid path format", http.StatusBadRequest)
		return
	}

	generator := parts[0]
	exporterType := parts[1]

	// Validate generator
	if generator != "alpha" && generator != "beta" && generator != "gamma" {
		http.Error(w, "Invalid generator. Must be alpha, beta, or gamma", http.StatusBadRequest)
		return
	}

	// Validate exporter type
	if exporterType != "influxdb" && exporterType != "prometheusremotewrite" {
		http.Error(w, "Invalid exporter type. Must be influxdb or prometheusremotewrite", http.StatusBadRequest)
		return
	}

	switch r.Method {
	case http.MethodGet:
		a.getExporter(w, r, generator, exporterType)
	case http.MethodPost:
		a.createExporter(w, r, generator, exporterType)
	case http.MethodDelete:
		a.deleteExporter(w, r, generator, exporterType)
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *API) getExporter(w http.ResponseWriter, r *http.Request, generator, exporterType string) {
	exporterName := fmt.Sprintf("%s-%s-exporter", generator, exporterType)

	_, err := a.dynamicClient.Resource(exporterGVR).Namespace(a.namespace).Get(
		context.TODO(), exporterName, metav1.GetOptions{},
	)
	if err != nil {
		http.Error(w, "Exporter not found", http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"status": "exists",
		"name":   exporterName,
	})
}

func (a *API) createExporter(w http.ResponseWriter, r *http.Request, generator, exporterType string) {
	exporterName := fmt.Sprintf("%s-%s-exporter", generator, exporterType)

	// Check if exporter already exists
	existing, err := a.dynamicClient.Resource(exporterGVR).Namespace(a.namespace).Get(
		context.TODO(), exporterName, metav1.GetOptions{},
	)
	if err == nil && existing != nil {
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{
			"status": "exists",
			"name":   exporterName,
		})
		return
	}

	// Create exporter CRD based on type
	var exporter *unstructured.Unstructured
	if exporterType == "prometheusremotewrite" {
		exporter = createPrometheusRemoteWriteExporter(exporterName, generator)
	} else {
		exporter = createInfluxDBExporter(exporterName, generator)
	}

	// Create the exporter
	created, err := a.dynamicClient.Resource(exporterGVR).Namespace(a.namespace).Create(
		context.TODO(), exporter, metav1.CreateOptions{},
	)
	if err != nil {
		log.Printf("Error creating exporter: %v", err)
		http.Error(w, fmt.Sprintf("Failed to create exporter: %v", err), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{
		"status": "created",
		"name":   created.GetName(),
	})
}

func (a *API) deleteExporter(w http.ResponseWriter, r *http.Request, generator, exporterType string) {
	exporterName := fmt.Sprintf("%s-%s-exporter", generator, exporterType)

	err := a.dynamicClient.Resource(exporterGVR).Namespace(a.namespace).Delete(
		context.TODO(), exporterName, metav1.DeleteOptions{},
	)
	if err != nil {
		log.Printf("Error deleting exporter: %v", err)
		http.Error(w, fmt.Sprintf("Failed to delete exporter: %v", err), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"status": "deleted",
		"name":   exporterName,
	})
}

func createPrometheusRemoteWriteExporter(name, generator string) *unstructured.Unstructured {
	return &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "telemetry.opentelemetry.io/v1alpha1",
			"kind":       "Exporter",
			"metadata": map[string]interface{}{
				"name":      name,
				"namespace": "default",
				"labels": map[string]interface{}{
					"app":       "prometheus",
					"generator": generator,
				},
			},
			"spec": map[string]interface{}{
				"exporterType": "prometheusremotewrite",
				"endpoint":     "http://prometheus:9090/api/v1/write",
				"tls": map[string]interface{}{
					"insecure":             true,
					"insecure_skip_verify": true,
				},
				"config": map[string]interface{}{
					"resource_to_telemetry_conversion": map[string]interface{}{
						"enabled": true,
					},
				},
				"resourceAttributes": map[string]interface{}{
					"generator": generator,
				},
				"enabled": true,
			},
		},
	}
}

func createInfluxDBExporter(name, generator string) *unstructured.Unstructured {
	return &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "telemetry.opentelemetry.io/v1alpha1",
			"kind":       "Exporter",
			"metadata": map[string]interface{}{
				"name":      name,
				"namespace": "default",
				"labels": map[string]interface{}{
					"app":       "influxdb",
					"generator": generator,
				},
			},
			"spec": map[string]interface{}{
				"exporterType": "influxdb",
				"endpoint":     "http://influxdb:8086",
				"tls": map[string]interface{}{
					"insecure":             true,
					"insecure_skip_verify": true,
				},
				"config": map[string]interface{}{
					"org":    getEnvRequired("INFLUXDB_ORG"),
					"bucket": getEnvRequired("INFLUXDB_BUCKET"),
					"token":  getEnvRequired("INFLUXDB_TOKEN"),
				},
				"resourceAttributes": map[string]interface{}{
					"generator": generator,
				},
				"enabled": true,
			},
		},
	}
}
