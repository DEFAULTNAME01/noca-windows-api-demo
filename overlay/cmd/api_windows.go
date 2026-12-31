// SPDX-License-Identifier: LicenseRef-MITNC-1.1
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
//go:build windows

package cmd

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/spf13/cobra"
)

const (
	apiPackLimit  = 12 << 20
	apiReplyLimit = 4 << 20
	apiTextLimit  = 1 << 20
)

var (
	apiModel      = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_./:+-]{0,127}$")
	apiInvalid    = errors.New("invalid or oversized API input")
	apiIncomplete = errors.New("invalid, incomplete or unsuccessful Responses reply")
)

func newAPICommand() *cobra.Command {
	cmd := &cobra.Command{Use: "api", Short: "Transform Responses JSON locally on stdin and stdout"}
	for _, op := range []struct {
		name, help string
		limit      int64
		convert    func([]byte) (any, error)
	}{
		{"pack", "Wrap model, text and optional inline image as a Responses request", apiPackLimit, apiPack},
		{"unpack", "Read completed Responses JSON or SSE and extract text", apiReplyLimit, apiUnpack},
	} {
		cmd.AddCommand(&cobra.Command{Use: op.name, Short: op.help, Args: cobra.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
			data, err := io.ReadAll(io.LimitReader(c.InOrStdin(), op.limit+1))
			if err != nil || len(data) == 0 || int64(len(data)) > op.limit || !utf8.Valid(data) {
				return apiInvalid
			}
			result, err := op.convert(bytes.TrimSpace(data))
			if err != nil {
				return err
			}
			enc := json.NewEncoder(c.OutOrStdout())
			enc.SetEscapeHTML(false)
			return enc.Encode(result)
		}})
	}
	return cmd
}

// The standard decoder accepts repeated object names. Reject them, including
// escaped aliases in nested objects, before interpreting any payload.
func apiJSON(data []byte, v any) bool {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var walk func(int) bool
	walk = func(depth int) bool {
		if depth > 32 {
			return false
		}
		token, err := dec.Token()
		if err != nil {
			return false
		}
		d, ok := token.(json.Delim)
		if !ok {
			return true
		}
		if d != '{' && d != '[' {
			return false
		}
		seen := map[string]bool{}
		for dec.More() {
			if d == '{' {
				name, e := dec.Token()
				key, valid := name.(string)
				// Struct decoding matches names case-insensitively.
				folded := strings.ToUpper(key)
				if e != nil || !valid || seen[folded] || len(seen) >= 4096 {
					return false
				}
				seen[folded] = true
			}
			if !walk(depth + 1) {
				return false
			}
		}
		_, err = dec.Token()
		return err == nil
	}
	return walk(0) && json.Unmarshal(data, v) == nil
}

func apiPack(data []byte) (any, error) {
	var fields map[string]json.RawMessage
	if !apiJSON(data, &fields) {
		return nil, apiInvalid
	}
	for k, v := range fields {
		switch k {
		case "model", "text", "stream", "image":
		default:
			return nil, apiInvalid
		}
		if string(v) == "null" {
			return nil, apiInvalid
		}
	}
	var model, text, image string
	var stream bool
	if json.Unmarshal(fields["model"], &model) != nil || !apiModel.MatchString(model) ||
		json.Unmarshal(fields["text"], &text) != nil || len(text) > 64<<10 || strings.TrimSpace(text) == "" {
		return nil, apiInvalid
	}
	if b := fields["stream"]; b != nil && json.Unmarshal(b, &stream) != nil {
		return nil, apiInvalid
	}
	var input any = text
	if b := fields["image"]; b != nil {
		if json.Unmarshal(b, &image) != nil {
			return nil, apiInvalid
		}
		kind, encoded, ok := strings.Cut(image, ",")
		if !ok || encoded == "" || strings.ContainsAny(encoded, "\r\n") {
			return nil, apiInvalid
		}
		switch kind {
		case "data:image/png;base64", "data:image/jpeg;base64", "data:image/webp;base64":
		default:
			return nil, apiInvalid
		}
		if raw, err := base64.StdEncoding.Strict().DecodeString(encoded); err != nil || len(raw) > 8<<20 {
			return nil, apiInvalid
		}
		content := []map[string]string{{"type": "input_text", "text": text}, {"type": "input_image", "image_url": image}}
		input = []any{map[string]any{"role": "user", "content": content}}
	}
	return map[string]any{"model": model, "input": input, "store": false, "stream": stream}, nil
}

// Standard metadata is ignored. Only assistant output_text is returned.
type apiResponse struct {
	Status            string
	Error             any
	IncompleteDetails any    `json:"incomplete_details"`
	OutputText        string `json:"output_text"`
	Output            []struct {
		Type, Status, Role string
		Content            []struct{ Type, Text string }
	}
}

func (r apiResponse) readText() (string, error) {
	if r.Error != nil || r.IncompleteDetails != nil || r.Status != "" && r.Status != "completed" {
		return "", apiIncomplete
	}
	var b strings.Builder
	for _, m := range r.Output {
		if m.Type != "" && m.Type != "message" || m.Role != "" && m.Role != "assistant" {
			continue
		}
		if m.Status != "" && m.Status != "completed" {
			return "", apiIncomplete
		}
		for _, part := range m.Content {
			if part.Type == "refusal" {
				return "", apiIncomplete
			}
			if part.Type == "output_text" {
				b.WriteString(part.Text)
			}
		}
	}
	if r.OutputText != "" {
		return r.OutputText, nil
	}
	return b.String(), nil
}

func apiUnpack(data []byte) (any, error) {
	var text string
	var err error
	if bytes.HasPrefix(data, []byte("{")) {
		var r apiResponse
		if !apiJSON(data, &r) {
			return nil, apiIncomplete
		}
		text, err = r.readText()
	} else {
		text, err = apiStream(data)
	}
	if err != nil || len(text) > apiTextLimit || strings.TrimSpace(text) == "" {
		return nil, apiIncomplete
	}
	return map[string]string{"text": text}, nil
}

func apiStream(data []byte) (string, error) {
	var delta strings.Builder
	var final, event string
	complete, done := false, false
	for len(data) > 0 {
		line, rest, _ := bytes.Cut(data, []byte("\n"))
		data = rest
		line = bytes.TrimSpace(line)
		if len(line) == 0 || line[0] == ':' {
			continue
		}
		key, payload, ok := bytes.Cut(line, []byte(":"))
		payload = bytes.TrimSpace(payload)
		if !ok || done {
			return "", apiIncomplete
		}
		switch string(key) {
		case "id", "retry":
			continue
		case "event":
			if event != "" {
				return "", apiIncomplete
			}
			event = string(payload)
			continue
		case "data":
		default:
			return "", apiIncomplete
		}
		if bytes.Equal(payload, []byte("[DONE]")) {
			if !complete || event != "" {
				return "", apiIncomplete
			}
			done = true
			continue
		}
		var frame struct {
			Type, Delta string
			Error       any
			Response    *apiResponse
		}
		if complete || !apiJSON(payload, &frame) || frame.Error != nil || event != "" && event != frame.Type {
			return "", apiIncomplete
		}
		event = ""
		switch frame.Type {
		case "response.created", "response.in_progress", "response.output_item.added", "response.output_item.done",
			"response.content_part.added", "response.content_part.done", "response.output_text.done":
			if frame.Response != nil && frame.Response.Error != nil {
				return "", apiIncomplete
			}
		case "response.output_text.delta":
			delta.WriteString(frame.Delta)
			if delta.Len() > apiTextLimit {
				return "", apiIncomplete
			}
		case "response.completed":
			if frame.Response != nil {
				var err error
				final, err = frame.Response.readText()
				if err != nil {
					return "", err
				}
			}
			complete = true
		default:
			return "", apiIncomplete
		}
	}
	if !complete || event != "" {
		return "", apiIncomplete
	}
	if final != "" {
		return final, nil
	}
	return delta.String(), nil
}
