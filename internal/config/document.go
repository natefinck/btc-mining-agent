package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// A change names a YAML field, such as api.port, and its typed replacement.
type Change struct {
	Field string
	Value any
}

type Document struct {
	Config
	path     string
	original []byte
	updated  []byte
}

// Read applies changes before validation, so flags can supply missing values.
// Only explicitly changed fields are written back by Save.
func Read(path string, changes []Change) (Document, error) {
	var doc Document
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return doc, err
	}
	doc.path = path
	doc.original, err = os.ReadFile(path)
	if err != nil {
		return doc, err
	}
	data := doc.original
	if len(changes) != 0 {
		var root yaml.Node
		if err := yaml.Unmarshal(data, &root); err != nil {
			return doc, err
		}
		if len(root.Content) != 1 || root.Content[0].Kind != yaml.MappingNode {
			return doc, errors.New("configuration must be a YAML mapping")
		}
		// Decode the original stream strictly, including duplicate keys and trailing documents.
		if err := decodeYAML(data, &Config{}); err != nil {
			return doc, err
		}
		for _, change := range changes {
			if err := setField(root.Content[0], change); err != nil {
				return doc, err
			}
		}
		var out bytes.Buffer
		encoder := yaml.NewEncoder(&out)
		encoder.SetIndent(2)
		if err := encoder.Encode(&root); err != nil {
			return doc, err
		}
		doc.updated = out.Bytes()
		data = doc.updated
	}
	doc.Config, err = decode(path, data)
	return doc, err
}

func setField(root *yaml.Node, change Change) error {
	fields := strings.Split(change.Field, ".")
	for i, field := range fields {
		if root.Kind != yaml.MappingNode {
			return fmt.Errorf("expected a mapping for %s", change.Field)
		}
		var node *yaml.Node
		for j := 0; j < len(root.Content); j += 2 {
			if root.Content[j].Value == field {
				node = root.Content[j+1]
				break
			}
		}
		if node == nil {
			node = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: field}, node)
		}
		if i < len(fields)-1 {
			root = node
			continue
		}
		var replacement yaml.Node
		if err := replacement.Encode(change.Value); err != nil {
			return err
		}
		replacement.HeadComment, replacement.LineComment, replacement.FootComment = node.HeadComment, node.LineComment, node.FootComment
		replacement.Anchor = node.Anchor
		if replacement.Tag == node.Tag && node.Kind == yaml.ScalarNode {
			replacement.Style = node.Style
		}
		*node = replacement
	}
	return nil
}

func (doc Document) Save() error {
	if doc.updated == nil {
		return nil
	}
	info, err := os.Stat(doc.path)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(doc.path), ".mining-agent-config-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err := f.Chmod(info.Mode().Perm()); err != nil {
		return err
	}
	if _, err := f.Write(doc.updated); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	current, err := os.ReadFile(doc.path)
	if err != nil {
		return err
	}
	if !bytes.Equal(current, doc.original) {
		return errors.New("configuration changed during startup, retry with the latest file")
	}
	return os.Rename(f.Name(), doc.path)
}
