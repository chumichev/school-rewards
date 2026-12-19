package push

import (
	"encoding/json"
	"strings"
	"testing"
)

// The browser posts PushSubscription.toJSON() as is; the API decodes strictly.
func TestSubscriptionAcceptsBrowserJSON(t *testing.T) {
	for _, body := range []string{
		`{"endpoint":"https://fcm.googleapis.com/x","expirationTime":null,"keys":{"p256dh":"k","auth":"a"}}`,
		`{"endpoint":"https://updates.push.services.mozilla.com/x","expirationTime":1767225600000,"keys":{"p256dh":"k","auth":"a"}}`,
	} {
		var sub Subscription
		dec := json.NewDecoder(strings.NewReader(body))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&sub); err != nil {
			t.Fatalf("%s: %v", body, err)
		}
		if sub.Keys.P256dh != "k" || sub.Keys.Auth != "a" {
			t.Fatalf("keys not parsed: %+v", sub)
		}
	}
}
