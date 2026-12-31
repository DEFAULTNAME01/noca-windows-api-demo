// SPDX-License-Identifier: LicenseRef-MITNC-1.0
// Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
//go:build windows

package cmd

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func apiRunTest(t *testing.T, mode, body, want string) {
	t.Helper()
	c := newAPICommand()
	c.SilenceErrors = true
	c.SilenceUsage = true
	c.SetArgs([]string{mode})
	c.SetIn(strings.NewReader(body))
	var out bytes.Buffer
	c.SetOut(&out)
	c.SetErr(&out)
	err := c.Execute()
	if want == "" {
		if err == nil || out.Len() != 0 || strings.Contains(err.Error(), "private") {
			t.Fatal("expected a sanitized failure with no output")
		}
		return
	}
	var got, expected any
	if err != nil || json.Unmarshal(out.Bytes(), &got) != nil || json.Unmarshal([]byte(want), &expected) != nil || !reflect.DeepEqual(got, expected) {
		t.Fatalf("%s: wrong output %q (%v)", mode, out.String(), err)
	}
}

func TestAPIPack(t *testing.T) {
	apiRunTest(t, "pack", `{"model":"demo-model","text":"hello","stream":false}`, `{"model":"demo-model","input":"hello","stream":false,"store":false}`)
	apiRunTest(t, "pack", `{"model":"demo","text":"你好","image":"data:image/png;base64,iVBORw0KGgo=","stream":true}`, `{"model":"demo","input":[{"role":"user","content":[{"type":"input_text","text":"你好"},{"type":"input_image","image_url":"data:image/png;base64,iVBORw0KGgo="}]}],"stream":true,"store":false}`)
	for _, bad := range []string{
		`{"text":"hello"}`,
		`{"model":"m","text":"x","stream":null}`,
		`{"model":"m","text":"x","stream":"true"}`,
		`{"model":"m","text":"x","api_key":"private"}`,
		`{"model":"m","text":"x","model":"n"}`,
		`{"model":"m","text":"x","\u0074ext":"y"}`,
		`{"model":"m","text":"x","image":"https://example.invalid/a.png"}`,
		`{"model":"m","text":"x","image":"data:image/png;base64,XXX!"}`,
		`{"model":"m","text":"x"}{}`,
		`{"model":"m","text":"` + strings.Repeat("a", 65537) + `"}`,
		string([]byte{255}), strings.Repeat(" ", apiPackLimit+1),
	} {
		apiRunTest(t, "pack", bad, "")
	}
}

func TestAPIUnpack(t *testing.T) {
	const delta = "event: response.output_text.delta\r\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"Hi\"}\r\n\r\n"
	const complete = "data: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\"}}\n\n"
	const done = "data: [DONE]\n"
	const ok = `{"text":"Hi"}`
	apiRunTest(t, "unpack", `{"status":"completed","output_text":"Hi"}`, ok)
	apiRunTest(t, "unpack", `{"id":"demo","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"H"},{"type":"output_text","text":"i"}]}]}`, ok)
	apiRunTest(t, "unpack", delta+complete+done, ok)
	apiRunTest(t, "unpack", delta+`data: {"type":"response.completed","response":{"output_text":"Hi"}}`, ok)
	for _, bad := range []string{
		`{"status":"incomplete","output_text":"private"}`,
		`{"status":"failed","Status":"completed","output_text":"private"}`,
		`{"error":{"message":"private"},"Error":null,"output_text":"private"}`,
		`{"error":{"message":"private"},"output_text":"private"}`,
		`{"output":[{"content":[{"type":"output_text","text":"Hi","text":"private"}]}]}`,
		`{"output_text":"Hi","incomplete_details":{"reason":"private"}}`,
		delta, delta + done, delta + complete + complete, delta + complete + done + delta,
		delta + `data: {"type":"response.failed","error":"private"}`,
		delta + `data: {"type":"response.completed","response":{"status":"incomplete"}}`,
		delta + `data: {"type":"response.completed","response":{"error":"private"}}`,
		strings.Repeat(" ", apiReplyLimit+1),
	} {
		apiRunTest(t, "unpack", bad, "")
	}
}
