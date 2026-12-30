package adapters

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

func decodeJSONBounded(content []byte, limits Limits) (any, error) {
	if int64(len(content)) > limits.MaxInputBytes {
		return nil, ErrInputTooLarge
	}
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()
	var root any
	if err := decoder.Decode(&root); err != nil {
		return nil, fmt.Errorf("%w: invalid JSON: %v", ErrInvalidInput, err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return nil, fmt.Errorf("%w: JSON must contain one value", ErrInvalidInput)
	}
	nodes := 0
	if err := inspectJSONValue(root, 1, limits, &nodes); err != nil {
		return nil, err
	}
	return root, nil
}

func inspectJSONValue(value any, depth int, limits Limits, nodes *int) error {
	if depth > limits.MaxJSONDepth {
		return ErrLimitExceeded
	}
	*nodes++
	if *nodes > limits.MaxJSONNodes {
		return ErrLimitExceeded
	}
	switch typed := value.(type) {
	case map[string]any:
		for _, child := range typed {
			if err := inspectJSONValue(child, depth+1, limits, nodes); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range typed {
			if err := inspectJSONValue(child, depth+1, limits, nodes); err != nil {
				return err
			}
		}
	}
	return nil
}
