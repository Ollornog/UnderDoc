// SPDX-License-Identifier: MIT

package web

import (
	"encoding/json"
	"reflect"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
)

// Tolerant arguments (T-37). Agents send a list in more than one form: as a JSON list, as one string of words, or as a
// JSON list inside a string ("[\"a\",\"b\"]"), at times with empty elements. A tool takes every form, so an agent does not
// fail on the shape of its arguments.

// flexList is a list of strings an agent may send as a list, as a string with the elements apart by spaces or commas, or
// as a JSON list inside a string. Empty elements are dropped. A list that was sent is never nil, also when empty, so a tool
// tells "no tags" from tags not named.
type flexList []string

func (l *flexList) UnmarshalJSON(data []byte) error {
	var list []string
	if err := json.Unmarshal(data, &list); err != nil {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		list = splitList(s)
	}
	out := []string{}
	for _, v := range list {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	*l = out
	return nil
}

// splitList reads a list sent as one string: a JSON list in it, else its elements apart by commas, or by spaces where
// there is no comma.
func splitList(s string) []string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "[") {
		var list []string
		if json.Unmarshal([]byte(s), &list) == nil {
			return list
		}
		s = strings.Trim(s, "[]")
	}
	if strings.Contains(s, ",") {
		return strings.Split(s, ",")
	}
	return strings.Fields(s)
}

// flexListSchema is how a flexList shows in the input schema of a tool: a list of strings, or a string.
var flexListSchema = &jsonschema.Schema{AnyOf: []*jsonschema.Schema{
	{Type: "array", Items: &jsonschema.Schema{Type: "string"}},
	{Type: "string"},
}}

// inputSchema is the input schema of a tool taking In, with every flexList taking a list or a string. It is made once
// per type, when the server starts.
func inputSchema[In any]() *jsonschema.Schema {
	schema, err := jsonschema.ForType(reflect.TypeFor[In](), &jsonschema.ForOptions{
		TypeSchemas: map[reflect.Type]*jsonschema.Schema{reflect.TypeFor[flexList](): flexListSchema}})
	if err != nil {
		panic("the input schema of a tool: " + err.Error())
	}
	return schema
}
