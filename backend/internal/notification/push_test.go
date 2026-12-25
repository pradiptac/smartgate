package notification_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pradiptac/smartgate/backend/internal/notification"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
	"github.com/pradiptac/smartgate/backend/internal/testkit"
)

func TestExpoPush(t *testing.T) {
	t.Parallel()
	gone := `{"status":"error","message":"\"a\" is not registered","details":{"error":"DeviceNotRegistered"}}`
	for name, test := range map[string]struct {
		status    int
		answer    string
		dead      string
		problem   string
		permanent bool
	}{
		"sent":            {status: 200, answer: `{"data":[{"status":"ok","id":"1"},{"status":"ok","id":"2"}]}`},
		"one phone gone":  {status: 200, answer: `{"data":[` + gone + `,{"status":"ok","id":"2"}]}`, dead: "a"},
		"all phones gone": {status: 200, answer: `{"data":[` + gone + `,` + gone + `]}`, dead: "a,b"},
		"too many":        {status: 200, answer: `{"data":[` + gone + `,{"status":"error","details":{"error":"MessageRateExceeded"}}]}`, dead: "a", problem: "MessageRateExceeded"},
		"no credentials":  {status: 200, answer: `{"data":[` + gone + `,{"status":"error","details":{"error":"InvalidCredentials"}}]}`, dead: "a", problem: "InvalidCredentials", permanent: true},
		"down":            {status: 503, problem: "503"},
		"slow down":       {status: 429, problem: "429"},
		"refused":         {status: 401, problem: "401", permanent: true},
		"nonsense":        {status: 200, answer: `<html>`, problem: "cannot be read", permanent: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var body []byte
			var key string
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ = io.ReadAll(r.Body)
				key = r.Header.Get("Authorization")
				w.WriteHeader(test.status)
				_, _ = io.WriteString(w, test.answer)
			}))
			defer provider.Close()
			push := &notification.ExpoPush{URL: provider.URL, AccessToken: "key", Client: provider.Client()}
			dead, err := push.Push(t.Context(), []string{"a", "b"}, notification.Push{Title: "Hello", Data: map[string]string{"type": "arrived"}})
			if got := strings.Join(dead, ","); got != test.dead {
				t.Errorf("dead: %q", got)
			}
			if (err == nil) != (test.problem == "") || err != nil && (!strings.Contains(err.Error(), test.problem) || outbox.IsPermanent(err) != test.permanent) {
				t.Errorf("error: %v", err)
			}
			var sent struct {
				To    []string          `json:"to"`
				Title string            `json:"title"`
				Data  map[string]string `json:"data"`
			}
			testkit.Must(t, json.Unmarshal(body, &sent))
			if key != "Bearer key" || len(sent.To) != 2 || sent.Title != "Hello" || sent.Data["type"] != "arrived" {
				t.Errorf("sent %s with %s", body, key)
			}
		})
	}
}
