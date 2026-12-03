package handlers

import (
	"caddyui/internal/caddy"
	"caddyui/internal/persist"
	"caddyui/internal/stream"
)

type Handler struct {
	caddy   *caddy.Client
	persist *persist.Store
	streams *stream.Manager
}

// New builds the handlers. store may be nil or disabled, in which case config
// changes are not written to disk.
func New(c *caddy.Client, store *persist.Store) *Handler {
	return &Handler{
		caddy:   c,
		persist: store,
		streams: stream.NewManager(),
	}
}

// persistRunning writes Caddy's current running config to disk when
// persistence is enabled. Call it after every successful config change. It
// returns a sentence to append to the success message and the message kind
// ("success", or "warn" when the change applied but the save failed).
func (h *Handler) persistRunning() (note, kind string) {
	if !h.persist.Enabled() {
		return "", "success"
	}
	raw, err := h.caddy.GetConfig("")
	if err == nil {
		err = h.persist.Save(raw)
	}
	if err != nil {
		return " Warning: not saved to " + h.persist.Path() + " (" + err.Error() + "), so it will be lost when Caddy restarts.", "warn"
	}
	return " Saved to " + h.persist.Path() + ".", "success"
}
