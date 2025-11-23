package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

type ValidationError struct {
	Line int
	Msg  string
}

func fail(file string, verr ValidationError) {
	if verr.Line > 0 {
		fmt.Fprintf(os.Stderr, "%s:%d %s\n", file, verr.Line, verr.Msg)
	} else {
		fmt.Fprintf(os.Stderr, "%s: %s\n", file, verr.Msg)
	}
	os.Exit(1)
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("yaml file path is not set")
		os.Exit(1)
	}
	path := os.Args[1]

	content, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "cannot read file content: %v\n", err)
		os.Exit(1)
	}

	var root yaml.Node
	if err := yaml.Unmarshal(content, &root); err != nil {
		fmt.Fprintf(os.Stderr, "cannot unmarshal file content: %v\n", err)
		os.Exit(1)
	}

	if len(root.Content) == 0 {
		fmt.Fprintf(os.Stderr, "%s: empty file\n", path)
		os.Exit(1)
	}

	doc := root.Content[0]

	if doc.Kind != yaml.MappingNode {
		fail(path, ValidationError{Line: doc.Line, Msg: "document root must be a map"})
	}

	// validate top-level fields
	toplevel := map[string]*yaml.Node{}
	for i := 0; i < len(doc.Content); i += 2 {
		key := doc.Content[i]
		val := doc.Content[i+1]
		toplevel[key.Value] = val
	}

	// apiVersion
	if n, ok := toplevel["apiVersion"]; !ok {
		fail(path, ValidationError{Msg: "apiVersion is required"})
	} else {
		if n.Kind != yaml.ScalarNode || n.Value != "v1" {
			fail(path, ValidationError{Line: n.Line, Msg: "apiVersion has unsupported value '" + n.Value + "'"})
		}
	}

	// kind
	if n, ok := toplevel["kind"]; !ok {
		fail(path, ValidationError{Msg: "kind is required"})
	} else {
		if n.Kind != yaml.ScalarNode || n.Value != "Pod" {
			fail(path, ValidationError{Line: n.Line, Msg: "kind has unsupported value '" + n.Value + "'"})
		}
	}

	// metadata
	metadata, ok := toplevel["metadata"]
	if !ok {
		fail(path, ValidationError{Msg: "metadata is required"})
	}
	validateMetadata(path, metadata)

	// spec
	spec, ok := toplevel["spec"]
	if !ok {
		fail(path, ValidationError{Msg: "spec is required"})
	}
	validateSpec(path, spec)

	os.Exit(0)
}

func validateMetadata(path string, n *yaml.Node) {
	if n.Kind != yaml.MappingNode {
		fail(path, ValidationError{Line: n.Line, Msg: "metadata must be a map"})
	}

	fields := map[string]*yaml.Node{}
	for i := 0; i < len(n.Content); i += 2 {
		key := n.Content[i]
		val := n.Content[i+1]
		fields[key.Value] = val
	}

	name, ok := fields["name"]
	if !ok {
		fail(path, ValidationError{Msg: "metadata.name is required"})
	}
	if name.Kind != yaml.ScalarNode || name.Value == "" {
		fail(path, ValidationError{Line: name.Line, Msg: "metadata.name must be string"})
	}
}

// ========================
// SPEC
// ========================
func validateSpec(path string, n *yaml.Node) {
	if n.Kind != yaml.MappingNode {
		fail(path, ValidationError{Line: n.Line, Msg: "spec must be a map"})
	}

	fields := map[string]*yaml.Node{}
	for i := 0; i < len(n.Content); i += 2 {
		key := n.Content[i]
		val := n.Content[i+1]
		fields[key.Value] = val
	}

	// os (optional)
	if osNode, ok := fields["os"]; ok {
		if osNode.Kind != yaml.ScalarNode {
			fail(path, ValidationError{Line: osNode.Line, Msg: "spec.os must be string"})
		}
		if osNode.Value != "linux" && osNode.Value != "windows" {
			fail(path, ValidationError{Line: osNode.Line, Msg: "os has unsupported value '" + osNode.Value + "'"})
		}
	}

	// containers (required)
	containers, ok := fields["containers"]
	if !ok {
		fail(path, ValidationError{Msg: "spec.containers is required"})
	}

	if containers.Kind != yaml.SequenceNode {
		fail(path, ValidationError{Line: containers.Line, Msg: "containers must be a list"})
	}

	for _, c := range containers.Content {
		validateContainer(path, c)
	}
}

// ========================
// CONTAINER
// ========================
var snake = regexp.MustCompile(`^[a-z0-9]+(?:_[a-z0-9]+)*$`)
var memoryRe = regexp.MustCompile(`^[0-9]+(Gi|Mi|Ki)$`)

func validateContainer(path string, n *yaml.Node) {
	if n.Kind != yaml.MappingNode {
		fail(path, ValidationError{Line: n.Line, Msg: "container must be a map"})
	}

	fields := map[string]*yaml.Node{}
	for i := 0; i < len(n.Content); i += 2 {
		key := n.Content[i]
		val := n.Content[i+1]
		fields[key.Value] = val
	}

	// name required, snake_case
	name, ok := fields["name"]
	if !ok {
		fail(path, ValidationError{Msg: "containers.name is required"})
	}
	if !snake.MatchString(name.Value) {
		fail(path, ValidationError{
			Line: name.Line,
			Msg:  fmt.Sprintf("containers.name has invalid format '%s'", name.Value),
		})
	}

	// image required
	img, ok := fields["image"]
	if !ok {
		fail(path, ValidationError{Msg: "containers.image is required"})
	}
	if !strings.HasPrefix(img.Value, "registry.bigbrother.io/") || !strings.Contains(img.Value, ":") {
		fail(path, ValidationError{
			Line: img.Line,
			Msg:  fmt.Sprintf("containers.image has invalid format '%s'", img.Value),
		})
	}

	// ports
	if ports, ok := fields["ports"]; ok {
		if ports.Kind != yaml.SequenceNode {
			fail(path, ValidationError{Line: ports.Line, Msg: "ports must be a list"})
		}
		for _, p := range ports.Content {
			validatePort(path, p)
		}
	}

	// probes
	if r, ok := fields["readinessProbe"]; ok {
		validateProbe(path, r)
	}
	if l, ok := fields["livenessProbe"]; ok {
		validateProbe(path, l)
	}

	// resources
	res, ok := fields["resources"]
	if !ok {
		fail(path, ValidationError{Msg: "containers.resources is required"})
	}
	validateResources(path, res)
}

// ========================
// PORT
// ========================
func validatePort(path string, n *yaml.Node) {
	if n.Kind != yaml.MappingNode {
		fail(path, ValidationError{Line: n.Line, Msg: "port must be a map"})
	}

	fields := map[string]*yaml.Node{}
	for i := 0; i < len(n.Content); i += 2 {
		key := n.Content[i]
		val := n.Content[i+1]
		fields[key.Value] = val
	}

	cp, ok := fields["containerPort"]
	if !ok {
		fail(path, ValidationError{Msg: "containerPort is required"})
	}
	if cp.Kind != yaml.ScalarNode {
		fail(path, ValidationError{Line: cp.Line, Msg: "containerPort must be int"})
	}

	var port int
	fmt.Sscanf(cp.Value, "%d", &port)
	if port <= 0 || port >= 65536 {
		fail(path, ValidationError{Line: cp.Line, Msg: "containerPort value out of range"})
	}

	if proto, ok := fields["protocol"]; ok {
		if proto.Value != "TCP" && proto.Value != "UDP" {
			fail(path, ValidationError{
				Line: proto.Line,
				Msg:  fmt.Sprintf("protocol has unsupported value '%s'", proto.Value),
			})
		}
	}
}

// ========================
// PROBE
// ========================
func validateProbe(path string, n *yaml.Node) {
	if n.Kind != yaml.MappingNode {
		fail(path, ValidationError{Line: n.Line, Msg: "probe must be a map"})
	}

	fields := map[string]*yaml.Node{}
	for i := 0; i < len(n.Content); i += 2 {
		key := n.Content[i]
		val := n.Content[i+1]
		fields[key.Value] = val
	}

	hg, ok := fields["httpGet"]
	if !ok {
		fail(path, ValidationError{Msg: "httpGet is required"})
	}
	validateHTTPGet(path, hg)
}

// ========================
// HTTP GET ACTION
// ========================
func validateHTTPGet(path string, n *yaml.Node) {
	fields := map[string]*yaml.Node{}
	for i := 0; i < len(n.Content); i += 2 {
		key := n.Content[i]
		val := n.Content[i+1]
		fields[key.Value] = val
	}

	p, ok := fields["path"]
	if !ok {
		fail(path, ValidationError{Msg: "path is required"})
	}
	if !strings.HasPrefix(p.Value, "/") {
		fail(path, ValidationError{
			Line: p.Line,
			Msg:  fmt.Sprintf("path has invalid format '%s'", p.Value),
		})
	}

	port, ok := fields["port"]
	if !ok {
		fail(path, ValidationError{Msg: "port is required"})
	}
	var pt int
	fmt.Sscanf(port.Value, "%d", &pt)
	if pt <= 0 || pt >= 65536 {
		fail(path, ValidationError{Line: port.Line, Msg: "port value out of range"})
	}
}

// ========================
// RESOURCES
// ========================
func validateResources(path string, n *yaml.Node) {
	if n.Kind != yaml.MappingNode {
		fail(path, ValidationError{Line: n.Line, Msg: "resources must be a map"})
	}

	fields := map[string]*yaml.Node{}
	for i := 0; i < len(n.Content); i += 2 {
		key := n.Content[i]
		val := n.Content[i+1]
		fields[key.Value] = val
	}

	if lim, ok := fields["limits"]; ok {
		validateResourceMap(path, lim)
	}
	if req, ok := fields["requests"]; ok {
		validateResourceMap(path, req)
	}
}

func validateResourceMap(path string, n *yaml.Node) {
	m := map[string]*yaml.Node{}
	for i := 0; i < len(n.Content); i += 2 {
		key := n.Content[i]
		val := n.Content[i+1]
		m[key.Value] = val
	}

	for k, v := range m {
		switch k {
		case "cpu":
			var cpu int
			fmt.Sscanf(v.Value, "%d", &cpu)
			if cpu < 0 {
				fail(path, ValidationError{Line: v.Line, Msg: "cpu value out of range"})
			}

		case "memory":
			if !memoryRe.MatchString(v.Value) {
				fail(path, ValidationError{
					Line: v.Line,
					Msg:  fmt.Sprintf("memory has invalid format '%s'", v.Value),
				})
			}
		}
	}
}
