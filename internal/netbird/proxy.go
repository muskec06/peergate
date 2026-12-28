package netbird

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// maxProxyRequest limits the body of a call through the proxy.
const maxProxyRequest = 4 << 20

// Proxy lets another program use the API through this client, so that its
// changes are audited like all others. The program authenticates with secret
// instead of the token of the client. It can read everything, but change only
// the collections in writable, for example "groups". The secret must not be
// empty, and the handler must be served on the loopback address only.
func (c *Client) Proxy(secret string, writable ...string) http.Handler {
	allowed := map[string]bool{}
	for _, w := range writable {
		allowed[w] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fail := func(status int, message string) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]any{"message": message, "code": status})
		}
		_, given, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		if secret == "" || subtle.ConstantTimeCompare([]byte(given), []byte(secret)) != 1 {
			fail(http.StatusUnauthorized, "peergate: wrong token")
			return
		}
		rest, ok := strings.CutPrefix(r.URL.EscapedPath(), "/api/")
		if !ok || r.URL.RawQuery != "" {
			fail(http.StatusNotFound, "peergate: this call is not supported")
			return
		}
		segments := strings.Split(strings.TrimSuffix(rest, "/"), "/")
		for i, s := range segments {
			var err error
			if segments[i], err = url.PathUnescape(s); err != nil {
				fail(http.StatusBadRequest, "peergate: invalid path")
				return
			}
		}
		var out json.RawMessage
		var err error
		switch r.Method {
		case http.MethodGet:
			out, err = get[json.RawMessage](r.Context(), c, segments...)
		case http.MethodPost, http.MethodPut, http.MethodDelete:
			if !allowed[segments[0]] {
				fail(http.StatusForbidden, "peergate: changes of "+segments[0]+" are not allowed here")
				return
			}
			action := "proxy." + strings.ToLower(r.Method)
			if r.Method == http.MethodDelete {
				err = c.delete(r.Context(), action, segments...)
				out = json.RawMessage("{}")
				break
			}
			body, readErr := io.ReadAll(http.MaxBytesReader(w, r.Body, maxProxyRequest))
			if readErr != nil || !json.Valid(body) {
				fail(http.StatusBadRequest, "peergate: the request is not JSON")
				return
			}
			var answer rawObject
			err = c.write(r.Context(), action, r.Method, json.RawMessage(body), &answer, segments...)
			out = answer.RawMessage
		default:
			fail(http.StatusMethodNotAllowed, "peergate: this call is not supported")
			return
		}
		if err != nil {
			var answer *APIError
			if errors.As(err, &answer) {
				fail(answer.Status, answer.Message)
			} else {
				fail(http.StatusBadGateway, err.Error())
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(out)
	})
}

// rawObject is an answer that is passed on as it is, but has an ID for the
// audit log.
type rawObject struct{ json.RawMessage }

func (o *rawObject) objectID() string {
	var ref Ref
	_ = json.Unmarshal(o.RawMessage, &ref)
	return ref.ID
}
