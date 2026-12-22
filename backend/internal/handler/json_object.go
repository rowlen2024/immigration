package handler

import (
	"encoding/json"
	"io"
)

// encoding/json 默认接受重复键并保留最后一个。整批写入前拒绝歧义请求和多余的 JSON。
func readJSONObject(body io.Reader) (map[string]json.RawMessage, bool) {
	dec := json.NewDecoder(body)
	if token, err := dec.Token(); err != nil || token != json.Delim('{') {
		return nil, false
	}
	fields := make(map[string]json.RawMessage)
	for dec.More() {
		token, err := dec.Token()
		key, ok := token.(string)
		var raw json.RawMessage
		if err != nil || !ok || fields[key] != nil || dec.Decode(&raw) != nil {
			return nil, false
		}
		fields[key] = raw
	}
	end, err := dec.Token()
	return fields, err == nil && end == json.Delim('}') && dec.Decode(new(any)) == io.EOF
}
