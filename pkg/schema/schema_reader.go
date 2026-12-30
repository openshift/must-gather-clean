package schema

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"sigs.k8s.io/yaml"
)

const jsonExtension = ".json"
const yamlLongExtension = ".yaml"
const yamlShortExtension = ".yml"

var supportedExtensions = []string{jsonExtension, yamlLongExtension, yamlShortExtension}

type UnsupportedFileTypeError struct {
	UsedExtension       string
	SupportedExtensions []string
}

func (u UnsupportedFileTypeError) Error() string {
	return fmt.Sprintf("unsupported extension \"%s\" found. Only [%s] are supported", u.UsedExtension, strings.Join(u.SupportedExtensions, ","))
}

func ReadConfigFromPath(path string) (*SchemaJson, error) {
	extension := filepath.Ext(path)
	isYaml := isYamlExtension(extension)
	if extension != jsonExtension && !isYaml {
		return nil, wrapError(UnsupportedFileTypeError{
			UsedExtension:       extension,
			SupportedExtensions: supportedExtensions,
		})
	}

	var bytes []byte
	bytes, err := os.ReadFile(path)
	if err != nil {
		return nil, wrapError(err)
	}

	if isYaml {
		bytes, err = yaml.YAMLToJSON(bytes)
		if err != nil {
			return nil, wrapError(err)
		}
	}

	schema := &SchemaJson{}
	err = schema.UnmarshalJSON(bytes)
	if err != nil {
		return nil, wrapError(err)
	}

	if len(schema.Config.Obfuscate) == 0 && len(schema.Config.Omit) == 0 {
		return nil, wrapError(fmt.Errorf("config is empty, at least one obfuscate or omit entry is required"))
	}

	for i, o := range schema.Config.Obfuscate {
		if _, ok := o.Replacement[""]; ok && o.Type == ObfuscateTypeKeywords {
			return nil, wrapError(fmt.Errorf("obfuscate entry %d (type %s): replacement contains an empty keyword", i+1, o.Type))
		}
	}

	return schema, nil
}

func isYamlExtension(extension string) bool {
	return extension == yamlLongExtension || extension == yamlShortExtension
}

func wrapError(err error) error {
	return fmt.Errorf("config-read: %w", err)
}
