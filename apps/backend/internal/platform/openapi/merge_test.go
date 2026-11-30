package openapi

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMergeProperties_RefreshesNestedFieldsAndKeepsDescriptions(t *testing.T) {
	type obj = map[string]interface{}
	existing := obj{"tables": obj{"type": "array", "items": obj{"type": "object", "properties": obj{
		"page":    obj{"type": "string", "description": "Hand written"},
		"removed": obj{"type": "string"},
	}}}}
	generated := obj{"tables": obj{"type": "array", "items": obj{"type": "object", "properties": obj{
		"page":    obj{"type": "integer"},
		"caption": obj{"type": "string"},
	}}}}

	mergeProperties(existing, generated)

	assert.Equal(t, obj{"tables": obj{"type": "array", "items": obj{"type": "object", "properties": obj{
		"page":    obj{"type": "integer", "description": "Hand written"},
		"caption": obj{"type": "string"},
	}}}}, existing)
}
