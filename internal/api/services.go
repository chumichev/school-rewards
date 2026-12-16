package api

import "github.com/chumichev/school-rewards/internal/push"

// Services groups optional background services the API talks to; nil means "not available".
type Services struct {
	Push *push.Service
}
